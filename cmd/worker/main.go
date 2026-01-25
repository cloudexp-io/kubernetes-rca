// Package main provides the worker entry point for the Kubernetes RCA operator.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	dto "github.com/prometheus/client_model/go"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
	"github.com/cloudexp-io/kubernetes-rca/internal/ai"
	"github.com/cloudexp-io/kubernetes-rca/internal/config"
	"github.com/cloudexp-io/kubernetes-rca/internal/worker"
)

const (
	providerAnthropic = "anthropic"
	providerOpenAI    = "openai"
	providerVertex    = "vertex"
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")

	// Version information set at build time via -ldflags
	// Example: go build -ldflags "-X main.version=1.0.0 -X main.gitCommit=abc123"
	version   = "dev"
	gitCommit = "unknown"
	buildDate = "unknown"
)

func setupScheme() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(v1alpha1.AddToScheme(scheme))
}

// filteredGatherer collects from multiple gatherers, deduplicates, and filters metrics
type filteredGatherer struct {
	controllerRuntimeRegistry prometheus.Gatherer
	defaultGatherer           prometheus.Gatherer
}

func (fg *filteredGatherer) Gather() ([]*dto.MetricFamily, error) {
	// Only include metrics we care about: incidents, AI, notifications, and essential controller metrics
	allowedPrefixes := []string{
		"incidents_",           // incidents_created_total, incidents_analyzed_total
		"ai_",                  // ai_calls_total, ai_call_failures_total, ai_latency_seconds
		"evidence_collection_", // evidence_collection_failures_total
		"incident_processing_", // incident_processing_duration_seconds
		"notifications_",       // notifications_sent_total, notifications_failed_total
		"controller_runtime_",  // Essential controller-runtime metrics
		"workqueue_",           // Essential workqueue metrics
		"process_",             // Essential process metrics (CPU, memory, etc.)
	}

	// Collect from both gatherers separately to avoid MultiGatherer duplicate errors
	allFamilies := make([]*dto.MetricFamily, 0)

	// Collect from controller-runtime registry
	if crFamilies, err := fg.controllerRuntimeRegistry.Gather(); err == nil {
		allFamilies = append(allFamilies, crFamilies...)
	}

	// Collect from default gatherer (includes application metrics from promauto)
	if defFamilies, err := fg.defaultGatherer.Gather(); err == nil {
		allFamilies = append(allFamilies, defFamilies...)
	}

	// Deduplicate by metric name (keep first occurrence) and filter
	seen := make(map[string]*dto.MetricFamily)
	for _, mf := range allFamilies {
		name := mf.GetName()

		// Check if this metric should be included
		shouldInclude := false
		for _, prefix := range allowedPrefixes {
			if strings.HasPrefix(name, prefix) {
				shouldInclude = true
				break
			}
		}

		if shouldInclude {
			// Only keep the first occurrence (deduplication)
			if _, exists := seen[name]; !exists {
				seen[name] = mf
			}
		}
	}

	// Convert map values to slice
	filtered := make([]*dto.MetricFamily, 0, len(seen))
	for _, mf := range seen {
		filtered = append(filtered, mf)
	}

	return filtered, nil
}

// startFilteredMetricsServer starts a custom HTTP server with filtered metrics
func startFilteredMetricsServer(addr string, stopCtx context.Context) {
	// Use a gatherer that collects from both registries separately and deduplicates
	// This avoids the MultiGatherer duplicate error by handling deduplication ourselves
	filtered := &filteredGatherer{
		controllerRuntimeRegistry: metrics.Registry,
		defaultGatherer:           prometheus.DefaultGatherer,
	}

	// Create HTTP handler with filtered metrics
	handler := promhttp.HandlerFor(filtered, promhttp.HandlerOpts{})

	// Create HTTP server
	mux := http.NewServeMux()
	mux.Handle("/metrics", handler)

	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, // Prevent Slowloris attacks
	}

	// Start server in a goroutine
	go func() {
		setupLog.Info("Starting filtered metrics server", "address", addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			setupLog.Error(err, "metrics server error")
			os.Exit(1)
		}
	}()

	// Gracefully shutdown when context is canceled
	go func() {
		<-stopCtx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			setupLog.Error(err, "error shutting down metrics server")
		}
	}()
}

func main() {
	setupScheme()

	metricsAddr, probeAddr, enableLeaderElection := setupFlags()
	mgr := createManager(probeAddr, enableLeaderElection)

	clientset := createClientset(mgr)
	cfg := loadConfig()
	analyzer := createAnalyzer(mgr, clientset, cfg)
	setupController(mgr, analyzer, cfg)
	logConfiguration(cfg)
	setupHealthChecks(mgr, clientset, cfg)

	// Create signal handler context once (can only be called once)
	stopCtx := ctrl.SetupSignalHandler()

	// Create our own filtered metrics HTTP server
	startFilteredMetricsServer(metricsAddr, stopCtx)

	startManager(mgr, stopCtx)
}

// setupFlags parses command-line flags and returns manager configuration.
func setupFlags() (metricsAddr, probeAddr string, enableLeaderElection bool) {
	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "The address the metric endpoint binds to.")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081",
		"The address the probe endpoint binds to.")
	flag.BoolVar(&enableLeaderElection, "leader-elect", false,
		"Enable leader election for controller manager. "+
			"Enabling this will ensure there is only one active controller manager.")
	opts := zap.Options{
		Development: true,
	}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))
	return
}

// createManager creates and returns the controller manager.
func createManager(probeAddr string, enableLeaderElection bool) ctrl.Manager {
	// Disable controller-runtime's built-in metrics server
	// We'll create our own filtered metrics server instead
	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme: scheme,
		Metrics: metricsserver.Options{
			BindAddress: "0", // Disable built-in metrics server
		},
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "rca-worker.cloudexp.io",
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}
	return mgr
}

// createClientset creates and returns the Kubernetes clientset.
func createClientset(mgr ctrl.Manager) *kubernetes.Clientset {
	clientset, err := kubernetes.NewForConfig(mgr.GetConfig())
	if err != nil {
		setupLog.Error(err, "unable to create clientset")
		os.Exit(1)
	}
	return clientset
}

// loadConfig loads and returns the configuration.
func loadConfig() *config.Config {
	cfg, err := config.Load()
	if err != nil {
		setupLog.Error(err, "failed to load configuration")
		os.Exit(1)
	}
	return cfg
}

// createAnalyzer creates and returns the analyzer.
func createAnalyzer(mgr ctrl.Manager, clientset *kubernetes.Clientset, cfg *config.Config) *worker.Analyzer {
	aiProvider := setupAIProvider(mgr.GetAPIReader(), cfg)
	analyzerConfig := &worker.AnalyzerConfig{
		AIProvider:            aiProvider,
		AIEnabled:             cfg.AIEnabled,
		AIConfidenceThreshold: cfg.AIConfidenceThreshold,
		AIProviderName:        cfg.AIProvider,
		AIModel:               cfg.AIModel,
	}
	return worker.NewAnalyzer(mgr.GetClient(), clientset, analyzerConfig)
}

// setupController sets up the incident controller.
func setupController(mgr ctrl.Manager, analyzer *worker.Analyzer, cfg *config.Config) {
	// Initialize notification manager if notifiers are configured
	var notificationManager *worker.NotificationManager
	if len(cfg.Notifiers) > 0 {
		var err error
		// Use APIReader (non-cached) for secret access to avoid requiring list permissions
		notificationManager, err = worker.NewNotificationManager(
			mgr.GetClient(),
			mgr.GetAPIReader(),
			cfg,
			mgr.GetScheme(),
		)
		if err != nil {
			setupLog.Error(err, "unable to create notification manager")
			// Don't exit - notifications are optional, continue without them
			setupLog.Info("continuing without notifications")
		} else {
			setupLog.Info("notifiers enabled", "notifiers", cfg.Notifiers)
		}
	}

	if err := (&worker.IncidentReconciler{
		Client:              mgr.GetClient(),
		Scheme:              mgr.GetScheme(),
		Analyzer:            analyzer,
		NotificationManager: notificationManager,
		MaxIncidentAge:      cfg.MaxIncidentAge(),
		TargetNamespaces:    cfg.TargetNamespaces,
		RetryConfig:         worker.DefaultRetryConfig(),
	}).SetupWithManager(mgr, cfg.MaxConcurrentReconciles); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Incident")
		os.Exit(1)
	}
}

// logConfiguration logs the worker configuration.
func logConfiguration(cfg *config.Config) {
	if len(cfg.TargetNamespaces) > 0 {
		setupLog.Info("namespace filtering enabled", "targetNamespaces", cfg.TargetNamespaces)
	} else {
		setupLog.Info("processing incidents from all namespaces (no filter configured)")
	}
	setupLog.Info("worker concurrency configured", "maxConcurrentReconciles", cfg.MaxConcurrentReconciles)
}

// setupHealthChecks sets up health and readiness checks.
func setupHealthChecks(mgr ctrl.Manager, clientset *kubernetes.Clientset, cfg *config.Config) {
	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	readinessCheck := createReadinessCheck(mgr.GetClient(), clientset, cfg)
	if err := mgr.AddReadyzCheck("readyz", readinessCheck); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}
}

// startManager starts the controller manager.
func startManager(mgr ctrl.Manager, stopCtx context.Context) {
	setupLog.Info("starting worker manager",
		"version", version,
		"gitCommit", gitCommit,
		"buildDate", buildDate,
	)
	if err := mgr.Start(stopCtx); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}

// setupAIProvider initializes the AI provider if enabled in the configuration.
func setupAIProvider(k8sClient client.Reader, cfg *config.Config) ai.Provider {
	if !cfg.AIEnabled {
		setupLog.Info("AI provider disabled")
		return nil
	}

	// Determine secret namespace (default to POD_NAMESPACE if available)
	secretNamespace := cfg.AIAPIKeySecretNamespace
	if secretNamespace == "" {
		secretNamespace = os.Getenv("POD_NAMESPACE")
	}

	// Validate provider-specific requirements
	validateProviderRequirements(cfg, secretNamespace)

	// Create registry with consistent timeout and retry configuration
	registryConfig := &ai.RegistryConfig{
		Timeout:    60 * time.Second, // TODO: make configurable
		MaxRetries: 3,                // TODO: make configurable
		RetryDelay: 1 * time.Second,  // TODO: make configurable
	}
	registry := ai.NewRegistry(k8sClient, registryConfig)

	// Build provider request
	providerRequest := buildProviderRequest(cfg, secretNamespace)

	// Initialize provider using registry (handles credential loading automatically)
	initCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	aiProvider, err := registry.CreateProvider(initCtx, providerRequest)
	cancel()
	if err != nil {
		setupLog.Error(err, "unable to create AI provider")
		os.Exit(1)
	}

	// Determine auth method for logging
	authMethod := "workload-identity"
	if cfg.AIProvider == providerOpenAI || cfg.AIProvider == providerAnthropic {
		authMethod = "api-key-from-secret"
	}

	setupLog.Info("AI provider initialized",
		"provider", cfg.AIProvider,
		"model", cfg.AIModel,
		"threshold", cfg.AIConfidenceThreshold,
		"auth_method", authMethod,
	)

	return aiProvider
}

// validateProviderRequirements validates provider-specific configuration requirements.
func validateProviderRequirements(cfg *config.Config, secretNamespace string) {
	if cfg.AIProvider == providerVertex && cfg.GCPProjectID == "" {
		setupLog.Error(nil, "GCP_PROJECT_ID is required for vertex provider")
		os.Exit(1)
	}

	if (cfg.AIProvider == providerOpenAI || cfg.AIProvider == providerAnthropic) && cfg.AIAPIKeySecretName == "" {
		setupLog.Error(nil, "AI_API_KEY_SECRET_NAME is required for openai/anthropic providers")
		os.Exit(1)
	}

	if (cfg.AIProvider == providerOpenAI || cfg.AIProvider == providerAnthropic) && secretNamespace == "" {
		setupLog.Error(nil, "AI_API_KEY_SECRET_NAMESPACE or POD_NAMESPACE is required for openai/anthropic providers")
		os.Exit(1)
	}
}

// buildProviderRequest creates a ProviderRequest from the configuration.
func buildProviderRequest(cfg *config.Config, secretNamespace string) *ai.ProviderRequest {
	providerRequest := &ai.ProviderRequest{
		Provider:  cfg.AIProvider,
		Model:     cfg.AIModel,
		ProjectID: cfg.GCPProjectID,
		Region:    cfg.GCPRegion,
	}

	// For API-key providers, set secret configuration
	if cfg.AIProvider == providerOpenAI || cfg.AIProvider == providerAnthropic {
		providerRequest.APIKeySecretName = cfg.AIAPIKeySecretName
		providerRequest.APIKeySecretNamespace = secretNamespace
		providerRequest.APIKeySecretKey = cfg.AIAPIKeySecretKey
	}

	return providerRequest
}

// createReadinessCheck returns a readiness check function that verifies required components are initialized.
func createReadinessCheck(
	k8sClient client.Client,
	clientset *kubernetes.Clientset,
	cfg *config.Config,
) healthz.Checker {
	return func(req *http.Request) error {
		// Check 1: Verify controller-runtime client is working
		// Use Incident CRs which the worker definitely needs access to
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		var incidentList v1alpha1.IncidentList
		if err := k8sClient.List(ctx, &incidentList, client.Limit(1)); err != nil {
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
}
