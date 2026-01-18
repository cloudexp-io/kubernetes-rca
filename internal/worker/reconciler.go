package worker

import (
	"context"
	"time"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/util/logfields"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// IncidentReconciler reconciles Incident objects with Pending state.
type IncidentReconciler struct {
	client.Client
	Scheme           *runtime.Scheme
	Analyzer         *Analyzer
	MaxIncidentAge   time.Duration
	TargetNamespaces []string
}

// +kubebuilder:rbac:groups=rca.aimarjs.io,resources=incidents,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=rca.aimarjs.io,resources=incidents/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=core,resources=pods,verbs=get;list;watch
// +kubebuilder:rbac:groups=core,resources=pods/log,verbs=get
// +kubebuilder:rbac:groups=core,resources=events,verbs=get;list;watch

// Reconcile processes a Pending Incident by collecting evidence and running classification.
func (r *IncidentReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var incident v1alpha1.Incident
	if err := r.Get(ctx, req.NamespacedName, &incident); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// Add standard fields from incident to logger
	logger = logfields.WithIncident(logger, &incident)

	// Filter by namespace if target namespaces are configured
	if len(r.TargetNamespaces) > 0 {
		namespaceMatched := false
		for _, targetNS := range r.TargetNamespaces {
			if incident.Namespace == targetNS {
				namespaceMatched = true
				break
			}
		}
		if !namespaceMatched {
			return ctrl.Result{}, nil
		}
	}

	// Only process incidents in Pending state
	if incident.Status.Summary.State != v1alpha1.IncidentStatePending {
		return ctrl.Result{}, nil
	}

	// Filter out stale incidents: only process incidents created or last observed within configured time window
	// This prevents analyzing very old incidents where pods/evidence may no longer exist
	// Default is 24 hours (86400 seconds), configurable via WORKER_MAX_INCIDENT_AGE_SECONDS
	maxAge := r.MaxIncidentAge
	if maxAge == 0 {
		maxAge = 24 * time.Hour // Fallback default if not configured
	}

	now := time.Now()
	incidentTime := incident.CreationTimestamp.Time

	// Use LastObservedAt if available (more recent than creation)
	if incident.Status.Summary.LastObservedAt != nil {
		incidentTime = incident.Status.Summary.LastObservedAt.Time
	}

	age := now.Sub(incidentTime)
	if age > maxAge {
		logger.Info("skipping stale pending incident",
			"incident", incident.Name,
			"age", age.String(),
			"maxAge", maxAge.String())
		return ctrl.Result{}, nil
	}

	logger.Info("processing pending incident", "incident", incident.Name, "age", age.String())

	// Analyze the incident
	if err := r.Analyzer.Analyze(ctx, &incident); err != nil {
		logger.Error(err, "failed to analyze incident", "incident", incident.Name)
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *IncidentReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Incident{}).
		Complete(r)
}
