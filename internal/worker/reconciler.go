package worker

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/go-logr/logr"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
	"github.com/cloudexp-io/kubernetes-rca/internal/util/logfields"
)

const (
	// AnnotationRetryCount tracks the number of retry attempts for an incident
	AnnotationRetryCount = "rca.cloudexp.io/retry-count"
	// AnnotationLastRetryAt tracks when the last retry attempt occurred
	AnnotationLastRetryAt = "rca.cloudexp.io/last-retry-at"
)

// IncidentReconciler reconciles Incident objects with Pending state.
type IncidentReconciler struct {
	client.Client
	Scheme              *runtime.Scheme
	Analyzer            *Analyzer
	NotificationManager *NotificationManager
	TargetNamespaces    []string
	RetryConfig         RetryConfig
	MaxIncidentAge      time.Duration
}

// +kubebuilder:rbac:groups=rca.cloudexp.io,resources=incidents,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=rca.cloudexp.io,resources=incidents/status,verbs=get;update;patch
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
	if !r.shouldProcessNamespace(incident.Namespace) {
		return ctrl.Result{}, nil
	}

	// Process incidents in Pending state (for analysis), Notified state (for monitoring),
	// or Resolved state (for resolution notifications)
	currentState := incident.Status.Summary.State

	// Handle Resolved state: send resolution notification if not already sent
	if currentState == v1alpha1.IncidentStateResolved && r.NotificationManager != nil {
		return r.handleResolvedIncident(ctx, logger, &incident)
	}

	// Handle Notified state: nothing to do, just return (resolution detection happens in controller)
	if currentState == v1alpha1.IncidentStateNotified {
		return ctrl.Result{}, nil
	}

	// Handle Analyzed state: send notifications if not already sent
	if currentState == v1alpha1.IncidentStateAnalyzed && r.NotificationManager != nil {
		// Check if notifications have already been sent for this fingerprint
		// This prevents duplicate notifications when the incident is reconciled multiple times
		if !r.hasNotificationForCurrentFingerprint(ctx, &incident) {
			logger.Info("analyzed incident has no notifications for current fingerprint, sending notifications",
				"incident", incident.Name)
			r.sendNotificationsForAnalyzedIncident(ctx, logger, &incident)
		} else {
			logger.V(1).Info("notification already sent for current fingerprint, updating state to Notified",
				"incident", incident.Name)
			// If notification was already sent but state is still Analyzed, update to Notified
			// This can happen if the state update failed previously
			if r.hasSuccessfulNotification(&incident) {
				incident.Status.Summary.State = v1alpha1.IncidentStateNotified
				if err := r.Status().Update(ctx, &incident); err != nil {
					logger.Error(err, "failed to update incident state to Notified",
						"incident", incident.Name)
				}
			}
		}
		return ctrl.Result{}, nil
	}

	// Only process Pending state incidents for analysis
	if currentState != v1alpha1.IncidentStatePending {
		return ctrl.Result{}, nil
	}

	// Continue with Pending state processing (analysis flow)
	return r.processPendingIncident(ctx, logger, req, &incident)
}

// handleMaxRetriesExceeded transitions the incident to NeedsReview when max retries are exceeded.
func (r *IncidentReconciler) handleMaxRetriesExceeded(
	ctx context.Context,
	logger logr.Logger,
	incident *v1alpha1.Incident,
	retryCount int,
	retryConfig RetryConfig,
) (ctrl.Result, error) {
	logger.Info("max retries exceeded, transitioning incident to NeedsReview",
		"incident", incident.Name,
		"retryCount", retryCount,
		"maxRetries", retryConfig.MaxRetries)

	if err := r.patchIncidentToNeedsReview(
		ctx, incident, fmt.Sprintf("max retries (%d) exceeded", retryConfig.MaxRetries)); err != nil {
		logger.Error(err, "failed to transition incident to NeedsReview", "incident", incident.Name)
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

// handleRetry handles retry logic with exponential backoff.
func (r *IncidentReconciler) handleRetry(
	ctx context.Context,
	logger logr.Logger,
	incident *v1alpha1.Incident,
	retryCount int,
	retryConfig RetryConfig,
) (ctrl.Result, error) {
	delay := RetrySchedule(retryCount-1, retryConfig)
	logger.Info("retrying incident analysis with exponential backoff",
		"incident", incident.Name,
		"retryCount", retryCount,
		"delay", delay.String())

	if err := r.updateRetryAnnotations(ctx, incident, retryCount, time.Now()); err != nil {
		logger.Error(err, "failed to update retry annotations", "incident", incident.Name)
		// Continue anyway - annotation update failure shouldn't block retry
	}

	return ctrl.Result{RequeueAfter: delay}, nil
}

// handleAnalysisFailure handles analysis failure and retry logic.
func (r *IncidentReconciler) handleAnalysisFailure(
	ctx context.Context,
	logger logr.Logger,
	incident *v1alpha1.Incident,
	retryCount int,
	retryConfig RetryConfig,
	err error,
) (ctrl.Result, error) {
	logger.Error(err, "failed to analyze incident", "incident", incident.Name, "retryCount", retryCount)

	newRetryCount := retryCount + 1
	if updateErr := r.updateRetryAnnotations(ctx, incident, newRetryCount, time.Now()); updateErr != nil {
		logger.Error(updateErr, "failed to update retry annotations", "incident", incident.Name)
	}

	if !ShouldRetry(newRetryCount, retryConfig) {
		logger.Info("max retries exceeded after failure, transitioning incident to NeedsReview",
			"incident", incident.Name,
			"retryCount", newRetryCount,
			"maxRetries", retryConfig.MaxRetries)

		if patchErr := r.patchIncidentToNeedsReview(
			ctx, incident, fmt.Sprintf("analysis failed after %d retries: %v", newRetryCount, err)); patchErr != nil {
			logger.Error(patchErr, "failed to transition incident to NeedsReview", "incident", incident.Name)
			return ctrl.Result{}, fmt.Errorf("analysis failed and failed to transition to NeedsReview: %w", patchErr)
		}
		return ctrl.Result{}, nil
	}

	delay := RetrySchedule(retryCount, retryConfig)
	return ctrl.Result{RequeueAfter: delay}, nil
}

// handleAnalysisSuccess handles successful analysis.
func (r *IncidentReconciler) handleAnalysisSuccess(
	ctx context.Context,
	logger logr.Logger,
	incident *v1alpha1.Incident,
	retryCount int,
) (ctrl.Result, error) {
	if retryCount > 0 {
		if err := r.clearRetryAnnotations(ctx, incident); err != nil {
			logger.Error(err, "failed to clear retry annotations after success", "incident", incident.Name)
			// Non-fatal - incident was successfully analyzed
		}
	}
	return ctrl.Result{}, nil
}

// getRetryCount extracts the retry count from incident annotations
func (r *IncidentReconciler) getRetryCount(incident *v1alpha1.Incident) int {
	if incident.Annotations == nil {
		return 0
	}
	if countStr, ok := incident.Annotations[AnnotationRetryCount]; ok {
		if count, err := strconv.Atoi(countStr); err == nil {
			return count
		}
	}
	return 0
}

// updateRetryAnnotations updates retry-related annotations on the incident
func (r *IncidentReconciler) updateRetryAnnotations(
	ctx context.Context,
	incident *v1alpha1.Incident,
	retryCount int,
	lastRetryAt time.Time,
) error {
	key := client.ObjectKeyFromObject(incident)
	return retry.OnError(retry.DefaultBackoff, apierrors.IsConflict, func() error {
		var current v1alpha1.Incident
		if err := r.Get(ctx, key, &current); err != nil {
			return err
		}
		base := current.DeepCopy()

		// Initialize annotations map if needed
		if current.Annotations == nil {
			current.Annotations = make(map[string]string)
		}
		current.Annotations[AnnotationRetryCount] = strconv.Itoa(retryCount)
		current.Annotations[AnnotationLastRetryAt] = lastRetryAt.Format(time.RFC3339)

		return r.Patch(ctx, &current, client.MergeFrom(base))
	})
}

// clearRetryAnnotations removes retry-related annotations from the incident
func (r *IncidentReconciler) clearRetryAnnotations(ctx context.Context, incident *v1alpha1.Incident) error {
	key := client.ObjectKeyFromObject(incident)
	return retry.OnError(retry.DefaultBackoff, apierrors.IsConflict, func() error {
		var current v1alpha1.Incident
		if err := r.Get(ctx, key, &current); err != nil {
			return err
		}
		base := current.DeepCopy()

		if current.Annotations != nil {
			delete(current.Annotations, AnnotationRetryCount)
			delete(current.Annotations, AnnotationLastRetryAt)
		}

		return r.Patch(ctx, &current, client.MergeFrom(base))
	})
}

// patchIncidentToNeedsReview transitions the incident to NeedsReview state
func (r *IncidentReconciler) patchIncidentToNeedsReview(
	ctx context.Context,
	incident *v1alpha1.Incident,
	reason string,
) error {
	key := client.ObjectKeyFromObject(incident)
	return retry.OnError(retry.DefaultBackoff, apierrors.IsConflict, func() error {
		var current v1alpha1.Incident
		if err := r.Get(ctx, key, &current); err != nil {
			return err
		}
		base := current.DeepCopy()

		// Update status to NeedsReview
		current.Status.Summary.State = v1alpha1.IncidentStateNeedsReview
		current.Status.Summary.LastUpdatedAt = metav1.Now()

		// Ensure AI metadata exists and record the error
		if current.Status.AI == nil {
			current.Status.AI = &v1alpha1.AIMetadata{
				Errors: []string{reason},
			}
		} else {
			// Append error to existing errors (cap at 10 per API validation)
			if len(current.Status.AI.Errors) < 10 {
				current.Status.AI.Errors = append(current.Status.AI.Errors, reason)
			} else {
				// Replace oldest error if at capacity
				current.Status.AI.Errors = append(current.Status.AI.Errors[1:], reason)
			}
		}

		return r.Status().Patch(ctx, &current, client.MergeFrom(base))
	})
}

// shouldProcessNamespace checks if the namespace should be processed.
func (r *IncidentReconciler) shouldProcessNamespace(namespace string) bool {
	if len(r.TargetNamespaces) == 0 {
		return true
	}
	for _, targetNS := range r.TargetNamespaces {
		if namespace == targetNS {
			return true
		}
	}
	return false
}

// shouldProcessIncident checks if an incident should be processed based on its age.
func (r *IncidentReconciler) shouldProcessIncident(incident *v1alpha1.Incident, logger logr.Logger) bool {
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
		return false
	}

	return true
}

// SetupWithManager sets up the controller with the Manager.
// If maxConcurrentReconciles is > 0, it will be used to configure concurrency.
// Otherwise, controller-runtime defaults will be used (typically 1).
//
// Context cancellation during graceful shutdown:
// - Controller-runtime passes a context with cancellation to Reconcile
// - When manager shuts down (via ctrl.SetupSignalHandler()), the context is canceled
// - All long-running operations should respect ctx.Done() to ensure graceful shutdown
// - Status updates use client.MergeFrom() for safe partial updates, preventing inconsistent state
func (r *IncidentReconciler) SetupWithManager(mgr ctrl.Manager, maxConcurrentReconciles int) error {
	builder := ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Incident{})

	// Configure concurrency if specified (controller-runtime default is typically 1)
	if maxConcurrentReconciles > 0 {
		// WithOptions accepts controller.Options which includes MaxConcurrentReconciles
		builder = builder.WithOptions(controller.Options{MaxConcurrentReconciles: maxConcurrentReconciles})
	}

	return builder.Complete(r)
}

// processPendingIncident processes an incident in Pending state through analysis and notification.
func (r *IncidentReconciler) processPendingIncident(
	ctx context.Context,
	logger logr.Logger,
	req ctrl.Request,
	incident *v1alpha1.Incident,
) (ctrl.Result, error) {
	// Filter out stale incidents
	if !r.shouldProcessIncident(incident, logger) {
		return ctrl.Result{}, nil
	}

	logger.Info("processing pending incident", "incident", incident.Name)

	// Get current retry count from annotations
	retryCount := r.getRetryCount(incident)
	retryConfig := r.RetryConfig
	if retryConfig.MaxRetries == 0 {
		retryConfig = DefaultRetryConfig()
	}

	// Check if we've exceeded max retries
	if !ShouldRetry(retryCount, retryConfig) {
		return r.handleMaxRetriesExceeded(ctx, logger, incident, retryCount, retryConfig)
	}

	// If this is a retry (retryCount > 0), apply exponential backoff with jitter
	if retryCount > 0 {
		return r.handleRetry(ctx, logger, incident, retryCount, retryConfig)
	}

	// Analyze the incident
	err := r.Analyzer.Analyze(ctx, incident)
	if err != nil {
		return r.handleAnalysisFailure(ctx, logger, incident, retryCount, retryConfig, err)
	}

	// Reload incident to get updated status after analysis
	if err := r.Get(ctx, req.NamespacedName, incident); err != nil {
		logger.Error(err, "failed to reload incident after analysis")
		return ctrl.Result{}, err
	}

	// Send notifications if incident is analyzed
	// Note: We check state after reload to ensure we have the latest status
	if incident.Status.Summary.State == v1alpha1.IncidentStateAnalyzed {
		if r.NotificationManager != nil {
			r.sendNotificationsForAnalyzedIncident(ctx, logger, incident)
		} else {
			logger.Info("notification manager not initialized, skipping notifications",
				"incident", incident.Name)
		}
	} else {
		logger.Info("incident not in Analyzed state, skipping notifications",
			"incident", incident.Name,
			"state", incident.Status.Summary.State)
	}

	// Success - clear retry annotations
	return r.handleAnalysisSuccess(ctx, logger, incident, retryCount)
}

// sendNotificationsForAnalyzedIncident sends notifications for an analyzed incident and updates state.
func (r *IncidentReconciler) sendNotificationsForAnalyzedIncident(
	ctx context.Context,
	logger logr.Logger,
	incident *v1alpha1.Incident,
) {
	logger.Info("attempting to send notifications for analyzed incident",
		"incident", incident.Name,
		"state", incident.Status.Summary.State,
		"hasClassification", incident.Status.Classification != nil)

	if notifyErr := r.NotificationManager.SendNotifications(ctx, incident); notifyErr != nil {
		logger.Error(notifyErr, "failed to send notifications",
			"incident", incident.Name,
			"error", notifyErr.Error())
		// Don't fail the reconcile if notifications fail - analysis succeeded
		// But log it as an error so it's visible
		return
	}

	// Reload incident to get updated notification status
	if err := r.Get(ctx, client.ObjectKeyFromObject(incident), incident); err != nil {
		logger.Error(err, "failed to reload incident after sending notifications",
			"incident", incident.Name)
		// Continue anyway - notifications were sent
	}

	// Update state to Notified if at least one notification was successfully sent
	if r.hasSuccessfulNotification(incident) {
		incident.Status.Summary.State = v1alpha1.IncidentStateNotified
		logger.Info("incident state updated to Notified",
			"incident", incident.Name,
			"notificationCount", len(incident.Status.Notifications))
	} else {
		logger.Info("no successful notifications found, keeping state as Analyzed",
			"incident", incident.Name,
			"notificationCount", len(incident.Status.Notifications))
	}

	// Update incident status with notification results and state change
	if err := r.Status().Update(ctx, incident); err != nil {
		logger.Error(err, "failed to update incident status with notifications",
			"incident", incident.Name)
		// Non-fatal - notifications were sent, just status update failed
	}
}

// hasSuccessfulNotification checks if there are any successful notification deliveries.
func (r *IncidentReconciler) hasSuccessfulNotification(incident *v1alpha1.Incident) bool {
	if incident.Status.Notifications == nil {
		return false
	}

	for i := range incident.Status.Notifications {
		if incident.Status.Notifications[i].Status == v1alpha1.NotificationStatusSuccess {
			return true
		}
	}

	return false
}

// hasNotificationForCurrentFingerprint checks if a notification has already been sent
// for the current incident fingerprint (state + category + severity).
// This provides proper deduplication to prevent sending duplicate notifications
// when the incident is reconciled multiple times with the same state.
func (r *IncidentReconciler) hasNotificationForCurrentFingerprint(
	ctx context.Context,
	incident *v1alpha1.Incident,
) bool {
	if r.NotificationManager == nil {
		return false
	}
	return r.NotificationManager.HasNotificationForCurrentFingerprint(ctx, incident)
}

// handleResolvedIncident sends a resolution notification as a thread reply when an incident is resolved.
func (r *IncidentReconciler) handleResolvedIncident(
	ctx context.Context,
	logger logr.Logger,
	incident *v1alpha1.Incident,
) (ctrl.Result, error) {
	// Check if we've already sent a resolution notification
	hasResolutionNotification := false
	if incident.Status.Notifications != nil {
		for i := range incident.Status.Notifications {
			delivery := &incident.Status.Notifications[i]
			// Check if this notification was sent after the incident was resolved
			// (simple heuristic: if sent at or after the last updated time when resolved)
			if delivery.Status == v1alpha1.NotificationStatusSuccess &&
				incident.Status.Summary.State == v1alpha1.IncidentStateResolved &&
				!delivery.SentAt.Before(&incident.Status.Summary.LastUpdatedAt) {
				hasResolutionNotification = true
				break
			}
		}
	}

	if hasResolutionNotification {
		logger.V(1).Info("resolution notification already sent", "incident", incident.Name)
		return ctrl.Result{}, nil
	}

	// Send resolution notification as thread reply
	logger.Info("sending resolution notification", "incident", incident.Name)
	if err := r.NotificationManager.SendResolutionNotification(ctx, incident); err != nil {
		logger.Error(err, "failed to send resolution notification", "incident", incident.Name)
		// Non-fatal - incident is already resolved
		return ctrl.Result{}, nil
	}

	// Update status to record the resolution notification
	if err := r.Status().Update(ctx, incident); err != nil {
		logger.Error(err, "failed to update incident status with resolution notification", "incident", incident.Name)
		// Non-fatal
	}

	return ctrl.Result{}, nil
}
