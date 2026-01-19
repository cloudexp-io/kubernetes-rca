// Package main provides the controller entry point for the Kubernetes RCA operator.
package main

import (
	"flag"
	"os"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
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

// filterVerboseMetrics reduces metrics verbosity by unregistering the default
// verbose Go collector. This removes detailed Go runtime metrics (go_cpu_classes_*,
// go_gc_heap_*, go_memory_classes_*, go_godebug_*, etc.) while keeping essential
// metrics like controller_runtime_*, workqueue_*, and process_* metrics.
func filterVerboseMetrics() {
	// Gather all registered metrics to find Go collectors
	reg := prometheus.DefaultRegisterer
	if registry, ok := reg.(*prometheus.Registry); ok {
		metricFamilies, err := registry.Gather()
		if err != nil {
			return
		}
		
		// Find and unregister Go collectors by checking metric names
		hasGoMetrics := false
		for _, mf := range metricFamilies {
			name := mf.GetName()
			if strings.HasPrefix(name, "go_") || strings.HasPrefix(name, "certwatcher_") {
				hasGoMetrics = true
				break
			}
		}
		
		// If Go metrics are present, try to unregister the collector
		if hasGoMetrics {
			// Try multiple times with different collector instances
			// The collector might be registered with different options
			for i := 0; i < 3; i++ {
				goCollector := collectors.NewGoCollector()
				if prometheus.Unregister(goCollector) {
					setupLog.Info("Unregistered verbose Go runtime metrics collector")
					break
				}
			}
		}
	} else {
		// Fallback: try to unregister a new collector instance
		goCollector := collectors.NewGoCollector()
		_ = prometheus.Unregister(goCollector)
	}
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

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme: scheme,
		Metrics: metricsserver.Options{
			BindAddress: metricsAddr,
		},
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "rca-controller.aimarjs.io",
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	// Filter out verbose Go runtime metrics after manager is created
	// (controller-runtime may register collectors during manager creation)
	filterVerboseMetrics()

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

	setupLog.Info("starting manager",
		"version", version,
		"gitCommit", gitCommit,
		"buildDate", buildDate,
	)
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}
