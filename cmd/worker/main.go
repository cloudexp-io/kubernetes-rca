package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/ai"
	"github.com/aimarjs/kubernetes-rca/internal/config"
	"github.com/aimarjs/kubernetes-rca/internal/worker"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(v1alpha1.AddToScheme(scheme))
}

func main() {
	var metricsAddr string
	var enableLeaderElection bool
	var probeAddr string

	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "The address the metric endpoint binds to.")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	flag.BoolVar(&enableLeaderElection, "leader-elect", false, "Enable leader election for controller manager. Enabling this will ensure there is only one active controller manager.")
	opts := zap.Options{
		Development: true,
	}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme: scheme,
		Metrics: metricsserver.Options{
			BindAddress: metricsAddr,
		},
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "rca-worker.aimarjs.io",
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	// Create Kubernetes clientset for log collection
	clientset, err := kubernetes.NewForConfig(mgr.GetConfig())
	if err != nil {
		setupLog.Error(err, "unable to create clientset")
		os.Exit(1)
	}

	// Load configuration
	cfg := config.Load()

	// Initialize AI provider if enabled
	var aiProvider ai.Provider
	if cfg.AIEnabled {
		// Determine secret namespace (default to POD_NAMESPACE if available)
		secretNamespace := cfg.AIAPIKeySecretNamespace
		if secretNamespace == "" {
			secretNamespace = os.Getenv("POD_NAMESPACE")
		}

		// Load API key from secret if needed (for OpenAI/Anthropic)
		var apiKey string
		if cfg.AIProvider == "openai" || cfg.AIProvider == "anthropic" {
			if cfg.AIAPIKeySecretName == "" {
				setupLog.Error(nil, "AI_API_KEY_SECRET_NAME is required for openai/anthropic providers")
				os.Exit(1)
			}
			if secretNamespace == "" {
				setupLog.Error(nil, "AI_API_KEY_SECRET_NAMESPACE or POD_NAMESPACE is required for openai/anthropic providers")
				os.Exit(1)
			}

			// Load API key using clientset (works before manager cache is started)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			secret, err := clientset.CoreV1().Secrets(secretNamespace).Get(ctx, cfg.AIAPIKeySecretName, metav1.GetOptions{})
			cancel()
			if err != nil {
				setupLog.Error(err, "unable to load API key from secret", "secret", cfg.AIAPIKeySecretName, "namespace", secretNamespace)
				os.Exit(1)
			}

			secretKey := cfg.AIAPIKeySecretKey
			if secretKey == "" {
				secretKey = "api-key" // Default
			}

			apiKeyBytes, ok := secret.Data[secretKey]
			if !ok {
				setupLog.Error(nil, "secret does not contain key", "secret", cfg.AIAPIKeySecretName, "namespace", secretNamespace, "key", secretKey)
				os.Exit(1)
			}

			apiKey = string(apiKeyBytes)
			if apiKey == "" {
				setupLog.Error(nil, "API key in secret is empty", "secret", cfg.AIAPIKeySecretName, "namespace", secretNamespace, "key", secretKey)
				os.Exit(1)
			}
			if err != nil {
				setupLog.Error(err, "unable to load API key from secret")
				os.Exit(1)
			}
			setupLog.Info("API key loaded from secret", "secret", cfg.AIAPIKeySecretName, "namespace", secretNamespace)
		}

		// Validate provider-specific requirements
		if cfg.AIProvider == "vertex" && cfg.GCPProjectID == "" {
			setupLog.Error(nil, "GCP_PROJECT_ID is required for vertex provider")
			os.Exit(1)
		}

		// Create provider configuration
		providerConfig := &ai.ProviderConfig{
			Provider:   cfg.AIProvider,
			Model:      cfg.AIModel,
			APIKey:     apiKey,
			ProjectID:  cfg.GCPProjectID,
			Region:     cfg.GCPRegion,
			Timeout:    60 * time.Second, // TODO: make configurable
			MaxRetries: 3,                // TODO: make configurable
			RetryDelay: 1 * time.Second,  // TODO: make configurable
		}

		// Initialize provider (use background context for initialization)
		initCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		aiProvider, err = ai.NewProviderFromConfig(initCtx, mgr.GetClient(), providerConfig)
		cancel()
		if err != nil {
			setupLog.Error(err, "unable to create AI provider")
			os.Exit(1)
		}

		setupLog.Info("AI provider initialized",
			"provider", cfg.AIProvider,
			"model", cfg.AIModel,
			"threshold", cfg.AIConfidenceThreshold,
			"auth_method", getAuthMethod(cfg.AIProvider, apiKey != ""),
		)
	} else {
		setupLog.Info("AI provider disabled")
	}

	// Create analyzer with AI configuration
	analyzerConfig := &worker.AnalyzerConfig{
		AIProvider:            aiProvider,
		AIEnabled:             cfg.AIEnabled,
		AIConfidenceThreshold: cfg.AIConfidenceThreshold,
		AIProviderName:        cfg.AIProvider,
		AIModel:               cfg.AIModel,
	}
	analyzer := worker.NewAnalyzer(mgr.GetClient(), clientset, analyzerConfig)

	if err = (&worker.IncidentReconciler{
		Client:           mgr.GetClient(),
		Scheme:           mgr.GetScheme(),
		Analyzer:         analyzer,
		MaxIncidentAge:   cfg.MaxIncidentAge(),
		TargetNamespaces: cfg.TargetNamespaces,
		RetryConfig:      worker.DefaultRetryConfig(),
	}).SetupWithManager(mgr, cfg.MaxConcurrentReconciles); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Incident")
		os.Exit(1)
	}

	// Log namespace filtering configuration
	if len(cfg.TargetNamespaces) > 0 {
		setupLog.Info("namespace filtering enabled", "targetNamespaces", cfg.TargetNamespaces)
	} else {
		setupLog.Info("processing incidents from all namespaces (no filter configured)")
	}

	// Log concurrency configuration
	setupLog.Info("worker concurrency configured",
		"maxConcurrentReconciles", cfg.MaxConcurrentReconciles)

	// Health check: basic liveness probe
	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}

	// Readiness check: verify required components are initialized
	// This checks Kubernetes client connectivity and config, but NOT AI connectivity
	readinessCheck := func(req *http.Request) error {
		// Check 1: Verify controller-runtime client is working
		// Use Incident CRs which the worker definitely needs access to
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		var incidentList v1alpha1.IncidentList
		if err := mgr.GetClient().List(ctx, &incidentList, client.Limit(1)); err != nil {
			return fmt.Errorf("kubernetes client not ready: %w", err)
		}

		// Check 2: Verify clientset is working
		// Use pods which the worker needs for log collection (RBAC allows list/watch pods)
		// Try listing pods with a limit to keep it lightweight
		_, err := clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{Limit: 1})
		if err != nil {
			return fmt.Errorf("kubernetes clientset not ready: %w", err)
		}

		// Check 3: Verify config is loaded (config.Load() already succeeded, but verify it's not nil)
		if cfg == nil {
			return fmt.Errorf("config not loaded")
		}

		// Note: We intentionally do NOT check AI connectivity here
		// AI provider initialization failures should not block worker readiness
		// The worker can still process incidents with deterministic classification

		return nil
	}

	if err := mgr.AddReadyzCheck("readyz", readinessCheck); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}

	setupLog.Info("starting worker manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}

// getAuthMethod returns a human-readable description of the authentication method used.
func getAuthMethod(provider string, hasAPIKey bool) string {
	switch provider {
	case "vertex":
		return "workload-identity"
	case "openai", "anthropic":
		if hasAPIKey {
			return "api-key-from-secret"
		}
		return "unknown"
	default:
		return "unknown"
	}
}
