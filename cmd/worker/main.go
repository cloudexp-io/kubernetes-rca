package main

import (
	"flag"
	"os"
	"time"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/ai"
	"github.com/aimarjs/kubernetes-rca/internal/config"
	"github.com/aimarjs/kubernetes-rca/internal/worker"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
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
		// Get Vertex AI configuration from environment
		projectID := os.Getenv("GCP_PROJECT_ID")
		region := os.Getenv("GCP_REGION")
		if region == "" {
			region = "us-central1"
		}
		model := os.Getenv("AI_MODEL")
		if model == "" {
			model = "claude-3-5-sonnet@20241022"
		}

		if projectID == "" {
			setupLog.Error(nil, "AI_ENABLED is true but GCP_PROJECT_ID is not set")
			os.Exit(1)
		}

		vertexConfig := &ai.VertexProviderConfig{
			ProjectID:  projectID,
			Region:     region,
			Model:      model,
			Timeout:    60 * time.Second, // TODO: make configurable
			MaxRetries: 3,                 // TODO: make configurable
			RetryDelay: 1 * time.Second,   // TODO: make configurable
		}

		aiProvider, err = ai.NewVertexClaudeProvider(vertexConfig)
		if err != nil {
			setupLog.Error(err, "unable to create AI provider")
			os.Exit(1)
		}
		setupLog.Info("AI provider initialized", "provider", "vertex", "model", model, "threshold", cfg.AIConfidenceThreshold)
	} else {
		setupLog.Info("AI provider disabled")
	}

	// Create analyzer with AI configuration
	analyzerConfig := &worker.AnalyzerConfig{
		AIProvider:            aiProvider,
		AIEnabled:             cfg.AIEnabled,
		AIConfidenceThreshold: cfg.AIConfidenceThreshold,
	}
	analyzer := worker.NewAnalyzer(mgr.GetClient(), clientset, analyzerConfig)

	if err = (&worker.IncidentReconciler{
		Client:   mgr.GetClient(),
		Scheme:   mgr.GetScheme(),
		Analyzer: analyzer,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Incident")
		os.Exit(1)
	}

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}

	setupLog.Info("starting worker manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}
