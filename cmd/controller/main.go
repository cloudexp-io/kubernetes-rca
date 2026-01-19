// Package main provides the controller entry point for the Kubernetes RCA operator.
package main

import (
	"context"
	"flag"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	dto "github.com/prometheus/client_model/go"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/config"
	"github.com/aimarjs/kubernetes-rca/internal/controller"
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

// filteredGatherer wraps a prometheus.Gatherer and only includes application-specific metrics
type filteredGatherer struct {
	gatherer prometheus.Gatherer
}

func (fg *filteredGatherer) Gather() ([]*dto.MetricFamily, error) {
	metricFamilies, err := fg.gatherer.Gather()
	if err != nil {
		return nil, err
	}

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

	// Deduplicate by metric name (keep first occurrence)
	seen := make(map[string]bool)
	filtered := make([]*dto.MetricFamily, 0, len(metricFamilies))
	for _, mf := range metricFamilies {
		name := mf.GetName()
		// Skip if we've already seen this metric name (deduplication)
		if seen[name] {
			continue
		}
		
		shouldInclude := false
		for _, prefix := range allowedPrefixes {
			if strings.HasPrefix(name, prefix) {
				shouldInclude = true
				break
			}
		}
		if shouldInclude {
			seen[name] = true
			filtered = append(filtered, mf)
		}
	}

	return filtered, nil
}

// startFilteredMetricsServer starts a custom HTTP server with filtered metrics
func startFilteredMetricsServer(addr string, stopCtx context.Context) {
	// Combine both registries: controller-runtime's and default (for application metrics via promauto)
	// The filtered gatherer will deduplicate and filter
	multiGatherer := prometheus.Gatherers{
		metrics.Registry,
		prometheus.DefaultGatherer,
	}
	filtered := &filteredGatherer{gatherer: multiGatherer}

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
	var metricsAddr string
	var enableLeaderElection bool
	var probeAddr string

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

	cfg, err := config.Load()
	if err != nil {
		setupLog.Error(err, "failed to load configuration")
		os.Exit(1)
	}

	// Disable controller-runtime's built-in metrics server
	// We'll create our own filtered metrics server instead
	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme: scheme,
		Metrics: metricsserver.Options{
			BindAddress: "0", // Disable built-in metrics server
		},
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "rca-controller.aimarjs.io",
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	if err = (&controller.PodReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
		Config: cfg,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "Pod")
		os.Exit(1)
	}

	// Log namespace filtering configuration
	if len(cfg.TargetNamespaces) > 0 {
		setupLog.Info("namespace filtering enabled", "targetNamespaces", cfg.TargetNamespaces)
	} else {
		setupLog.Info("monitoring all namespaces (no filter configured)")
	}

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}

	// Create signal handler context once (can only be called once)
	stopCtx := ctrl.SetupSignalHandler()

	// Create our own filtered metrics HTTP server
	startFilteredMetricsServer(metricsAddr, stopCtx)

	setupLog.Info("starting manager",
		"version", version,
		"gitCommit", gitCommit,
		"buildDate", buildDate,
	)
	if err := mgr.Start(stopCtx); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}
