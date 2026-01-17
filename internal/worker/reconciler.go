package worker

import (
	"context"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// IncidentReconciler reconciles Incident objects with Pending state.
type IncidentReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Analyzer *Analyzer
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

	// Only process incidents in Pending state
	if incident.Status.Summary.State != v1alpha1.IncidentStatePending {
		return ctrl.Result{}, nil
	}

	logger.Info("processing pending incident", "incident", incident.Name)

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
