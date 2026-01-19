// Package main provides the controller entry point for the Kubernetes RCA operator.
package main

import (
	"flag"
	"os"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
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

// filteredGatherer wraps a prometheus.Gatherer and filters out verbose metrics
type filteredGatherer struct {
	gatherer prometheus.Gatherer
}

func (fg *filteredGatherer) Gather() ([]*dto.MetricFamily, error) {
	metricFamilies, err := fg.gatherer.Gather()
	if err != nil {
		return nil, err
	}

	// Filter out verbose Go runtime metrics
	filtered := make([]*dto.MetricFamily, 0, len(metricFamilies))
	verbosePrefixes := []string{
		"go_cpu_classes_",
		"go_gc_heap_allocs_by_size_",
		"go_gc_heap_frees_by_size_",
		"go_gc_scan_",
		"go_godebug_non_default_behavior_",
		"go_memory_classes_",
		"go_memstats_",
		"go_sched_latencies_",
		"go_sched_pauses_",
		"certwatcher_",
	}

	for _, mf := range metricFamilies {
		name := mf.GetName()
		shouldFilter := false
		for _, prefix := range verbosePrefixes {
			if strings.HasPrefix(name, prefix) {
				shouldFilter = true
				break
			}
		}
		if !shouldFilter {
			filtered = append(filtered, mf)
		}
	}

	return filtered, nil
}

// filterVerboseMetrics reduces metrics verbosity by wrapping the default gatherer
// with a filtered gatherer that excludes verbose Go runtime metrics.
func filterVerboseMetrics() {
	// Get the default registry
	reg := prometheus.DefaultRegisterer
	if registry, ok := reg.(*prometheus.Registry); ok {
		// Wrap the registry's gatherer with our filtered gatherer
		filtered := &filteredGatherer{gatherer: registry}
		// Replace the default gatherer
		prometheus.DefaultGatherer = filtered
		setupLog.Info("Filtered verbose Go runtime metrics from output")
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
