// Package controller provides pod reconciliation and incident detection functionality.
package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"

	"github.com/go-logr/logr"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
	"github.com/cloudexp-io/kubernetes-rca/internal/config"
	"github.com/cloudexp-io/kubernetes-rca/internal/metrics"
	"github.com/cloudexp-io/kubernetes-rca/internal/util/logfields"
)

const (
	kindDeployment  = "Deployment"
	kindReplicaSet  = "ReplicaSet"
	kindStatefulSet = "StatefulSet"
	kindDaemonSet   = "DaemonSet"

	// Trigger types
	triggerTypeRestart          = "Restart"
	triggerTypeCrashLoopBackOff = "CrashLoopBackOff"

	// ResolutionCooldownPeriod is the minimum time an incident must be stable before being resolved.
	// Default: 15 minutes
	defaultResolutionCooldownPeriod = 15 * time.Minute
)

// PodReconciler reconciles Pod objects and creates/updates Incident resources.
type PodReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	Config *config.Config
}

// +kubebuilder:rbac:groups=core,resources=pods,verbs=get;list;watch
// +kubebuilder:rbac:groups=rca.cloudexp.io,resources=incidents,verbs=get;list;watch;create;update;patch
// +kubebuilder:rbac:groups=rca.cloudexp.io,resources=incidents/status,verbs=get;update;patch

// Reconcile processes a Pod and creates/updates an Incident if needed.
func (r *PodReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var pod corev1.Pod
	if err := r.Get(ctx, req.NamespacedName, &pod); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// Filter by namespace if target namespaces are configured
	if r.Config != nil && !r.Config.ShouldProcessNamespace(pod.Namespace) {
		return ctrl.Result{}, nil
	}

	// Check if pod has restarted or is in CrashLoopBackOff
	shouldProcess, triggerType, containerName := r.shouldProcessPod(&pod)
	if !shouldProcess {
		// Pod is healthy - check if any incidents for this workload should be resolved
		r.checkForResolution(ctx, logger, &pod)
		return ctrl.Result{}, nil
	}

	// Find the workload owner
	workloadRef := r.findWorkloadOwner(ctx, &pod)

	// Compute incident key
	incidentKey := r.computeIncidentKey(&pod, workloadRef, containerName, triggerType)

	// Check for existing incident within dedupe window
	// First try exact match, then try base key match (for CrashLoopBackOff/Restart normalization)
	existingIncident, err := r.findExistingIncident(
		ctx, pod.Namespace, incidentKey, workloadRef, containerName, triggerType)
	if err != nil {
		logger = logfields.WithPodAndIncidentKey(logger, &pod, incidentKey, workloadRef, containerName)
		logger.Error(err, "failed to find existing incident")
		return ctrl.Result{}, err
	}

	// For restart triggers, only create/update if restart count has increased
	if triggerType == triggerTypeRestart {
		if !r.hasRestartIncrement(&pod, containerName, existingIncident) {
			return ctrl.Result{}, nil
		}
	}

	now := metav1.Now()
	if existingIncident != nil {
		// Update existing incident
		logger = logfields.WithIncident(logger, existingIncident)

		// Check if we need to update spec (e.g., trigger type changed from CrashLoopBackOff to Restart)
		needsSpecUpdate := existingIncident.Spec.IncidentKey != incidentKey
		if needsSpecUpdate {
			logger.Info("updating incident key due to trigger type change",
				"oldKey", existingIncident.Spec.IncidentKey,
				"newKey", incidentKey,
				"oldTrigger", existingIncident.Spec.Trigger.Type,
				"newTrigger", triggerType)
			// Update the incident key to reflect the current trigger type
			// This ensures the key accurately represents the current state
			existingIncident.Spec.IncidentKey = incidentKey
			existingIncident.Spec.Trigger.Type = triggerType
			existingIncident.Spec.Trigger.FirstObservedAt = now
		}

		if err := r.updateIncident(ctx, existingIncident, &pod, containerName, now, needsSpecUpdate); err != nil {
			logger.Error(err, "failed to update incident", "incident", existingIncident.Name, "pod", pod.Name)
			return ctrl.Result{}, err
		}
		logger.Info("updated existing incident", "incident", existingIncident.Name, "pod", pod.Name)
		return ctrl.Result{}, nil
	}

	// Create new incident
	incident := r.newIncident(&pod, workloadRef, containerName, triggerType, incidentKey, now)
	logger = logfields.WithPodAndIncidentKey(logger, &pod, incidentKey, workloadRef, containerName)
	if err := r.createIncidentWithStatus(ctx, logger, incident, &pod, now); err != nil {
		return ctrl.Result{}, err
	}

	logger.Info("created new incident", "incident", incident.Name, "pod", pod.Name)
	metrics.RecordIncidentCreated()
	return ctrl.Result{}, nil
}

// shouldProcessPod checks if a pod should be processed for incident creation.
// Returns: shouldProcess, triggerType, containerName
// This is a lightweight check that identifies potential incidents.
// Further validation (e.g., restart count increment) happens after finding existing incidents.
func (r *PodReconciler) shouldProcessPod(pod *corev1.Pod) (shouldProcess bool, triggerType, containerName string) {
	// Check container statuses for CrashLoopBackOff or restarts
	for i := range pod.Status.ContainerStatuses {
		containerStatus := &pod.Status.ContainerStatuses[i]
		// Check for CrashLoopBackOff (always trigger immediately)
		if containerStatus.State.Waiting != nil {
			if containerStatus.State.Waiting.Reason == triggerTypeCrashLoopBackOff {
				return true, triggerTypeCrashLoopBackOff, containerStatus.Name
			}
		}

		// Check for restarts, but avoid creating incidents for very old restarts when the controller restarts.
		// Without this, a controller restart can create lots of low-signal "Unknown" incidents simply because
		// restartCount is non-zero from historical restarts.
		if containerStatus.RestartCount > 0 {
			// Only trigger if we have evidence the last restart was recent.
			// Use the controller's dedupe window as the default "freshness" threshold.
			freshness := time.Duration(3600) * time.Second
			if r.Config != nil && r.Config.DefaultDedupeWindowSeconds > 0 {
				freshness = time.Duration(r.Config.DefaultDedupeWindowSeconds) * time.Second
			}

			if containerStatus.LastTerminationState.Terminated != nil &&
				!containerStatus.LastTerminationState.Terminated.FinishedAt.IsZero() {
				finishedAt := containerStatus.LastTerminationState.Terminated.FinishedAt.Time
				if time.Since(finishedAt) <= freshness {
					return true, triggerTypeRestart, containerStatus.Name
				}
				// Old restart; ignore.
				continue
			}

			// If we don't have termination timestamps, keep behavior conservative: ignore (avoids false positives).
			continue
		}
	}

	return false, "", ""
}

// hasRestartIncrement checks if the pod's restart count has increased compared to the existing incident.
// Returns true if:
//   - No existing incident exists (first time seeing this restart)
//   - Existing incident's RestartCountDelta is less than current pod restart count
func (r *PodReconciler) hasRestartIncrement(
	pod *corev1.Pod,
	containerName string,
	existingIncident *v1alpha1.Incident,
) bool {
	// Find current restart count for the container
	var currentRestartCount int32
	for i := range pod.Status.ContainerStatuses {
		containerStatus := &pod.Status.ContainerStatuses[i]
		if containerStatus.Name == containerName {
			currentRestartCount = containerStatus.RestartCount
			break
		}
	}

	if currentRestartCount == 0 {
		return false // No restarts
	}

	// If no existing incident, any restart count > 0 is an increment
	if existingIncident == nil {
		return true
	}

	// If incident exists, check if restart count has increased
	if existingIncident.Status.Summary.RestartCountDelta == nil {
		// Incident exists but no restart count recorded yet, so this is new
		return true
	}

	// Restart count has increased if current > recorded
	return currentRestartCount > *existingIncident.Status.Summary.RestartCountDelta
}

// findWorkloadOwner finds the owner workload (Deployment, StatefulSet, etc.) for a pod.
func (r *PodReconciler) findWorkloadOwner(ctx context.Context, pod *corev1.Pod) v1alpha1.WorkloadReference {
	ref := v1alpha1.WorkloadReference{}

	// Try to find owner through owner references
	for _, ownerRef := range pod.OwnerReferences {
		switch ownerRef.Kind {
		case kindReplicaSet:
			// ReplicaSet is owned by Deployment
			var rs appsv1.ReplicaSet
			if err := r.Get(ctx, types.NamespacedName{Namespace: pod.Namespace, Name: ownerRef.Name}, &rs); err == nil {
				for _, rsOwnerRef := range rs.OwnerReferences {
					if rsOwnerRef.Kind == kindDeployment {
						ref.Kind = kindDeployment
						ref.Name = rsOwnerRef.Name
						ref.UID = string(rsOwnerRef.UID)
						return ref
					}
				}
			}
			// If no Deployment owner, use ReplicaSet itself
			ref.Kind = kindReplicaSet
			ref.Name = ownerRef.Name
			ref.UID = string(ownerRef.UID)
			return ref

		case kindStatefulSet:
			ref.Kind = kindStatefulSet
			ref.Name = ownerRef.Name
			ref.UID = string(ownerRef.UID)
			return ref

		case kindDaemonSet:
			ref.Kind = kindDaemonSet
			ref.Name = ownerRef.Name
			ref.UID = string(ownerRef.UID)
			return ref

		case "Job":
			ref.Kind = "Job"
			ref.Name = ownerRef.Name
			ref.UID = string(ownerRef.UID)
			return ref
		}
	}

	// If no owner found, check pod labels for common workload selectors
	// Fallback: try to infer from labels
	if appName := pod.Labels["app"]; appName != "" {
		ref.Kind = "Deployment" // Best guess
		ref.Name = appName
		return ref
	}

	// Last resort: use pod name (not ideal but better than nothing)
	ref.Kind = "Deployment"
	ref.Name = pod.Name
	return ref
}

// computeIncidentKey computes a stable incident key from pod, workload, container, and trigger.
func (r *PodReconciler) computeIncidentKey(
	pod *corev1.Pod,
	workloadRef v1alpha1.WorkloadReference,
	containerName, triggerType string,
) string {
	// Base key components
	keyParts := []string{
		pod.Namespace,
		workloadRef.Kind,
		workloadRef.Name,
		containerName,
		triggerType,
	}

	// Add failure signature from container status if available
	for i := range pod.Status.ContainerStatuses {
		containerStatus := &pod.Status.ContainerStatuses[i]
		if containerStatus.Name == containerName {
			// Include termination reason and exit code if available
			if containerStatus.LastTerminationState.Terminated != nil {
				if reason := containerStatus.LastTerminationState.Terminated.Reason; reason != "" {
					keyParts = append(keyParts, reason)
				}
				if exitCode := containerStatus.LastTerminationState.Terminated.ExitCode; exitCode != 0 {
					keyParts = append(keyParts, strconv.Itoa(int(exitCode)))
				}
			}
			break
		}
	}

	// Create a stable key by hashing if too long, otherwise join
	keyStr := fmt.Sprintf("%s/%s/%s/%s:%s", keyParts[0], keyParts[1], keyParts[2], keyParts[3], keyParts[4])
	if len(keyStr) > 450 { // Leave room for hash prefix
		// Hash the key to keep it within 512 char limit
		hash := sha256.Sum256([]byte(keyStr))
		hashStr := hex.EncodeToString(hash[:])[:16]
		keyStr = fmt.Sprintf("%s/%s/%s/%s:%s:%s", keyParts[0], keyParts[1], keyParts[2], keyParts[3], keyParts[4], hashStr)
	}

	return keyStr
}

// computeBaseIncidentKey computes a normalized base key for the same workload/container,
// treating CrashLoopBackOff and Restart as equivalent triggers.
// This is used for deduplication across trigger type changes.
func (r *PodReconciler) computeBaseIncidentKey(
	workloadRef v1alpha1.WorkloadReference,
	containerName, triggerType string,
) string {
	// Normalize CrashLoopBackOff and Restart to the same base trigger
	normalizedTrigger := triggerType
	if triggerType == triggerTypeCrashLoopBackOff || triggerType == triggerTypeRestart {
		normalizedTrigger = triggerTypeRestart // Use "Restart" as the normalized form
	}

	// Base key: namespace/workloadKind/workloadName/containerName:normalizedTrigger
	// Note: We don't include namespace here since we search within a namespace
	return fmt.Sprintf("%s/%s/%s:%s", workloadRef.Kind, workloadRef.Name, containerName, normalizedTrigger)
}

// findExistingIncident finds an existing incident with the same key within the dedupe window.
// It first tries an exact match by incidentKey, then tries a base key match for the same
// workload/container (normalizing CrashLoopBackOff and Restart triggers).
//
// NOTE: This uses a List call because:
//   - IncidentKey is in spec, not a label/metadata field, so field selectors don't work
//   - CRDs don't support field selectors on spec fields (Kubernetes limitation)
//   - We don't know the incident name (it includes timestamp), so Get() isn't possible
//   - We need to check all incidents in namespace for deduplication
//
// Performance considerations:
//   - This loads all incidents in the namespace into memory
//   - Client-side filtering by IncidentKey and time window
//   - Early termination after finding first match to reduce processing
//   - Impact is bounded: incidents should transition to Resolved or be cleaned up
func (r *PodReconciler) findExistingIncident(
	ctx context.Context,
	namespace, incidentKey string,
	workloadRef v1alpha1.WorkloadReference,
	containerName, triggerType string,
) (*v1alpha1.Incident, error) {
	var incidentList v1alpha1.IncidentList
	// List all incidents in namespace - this is necessary because:
	// 1. IncidentKey is in spec (not indexable via field selectors)
	// 2. We don't know the incident name ahead of time
	// 3. CRD field selectors don't support spec fields
	if err := r.List(ctx, &incidentList, client.InNamespace(namespace)); err != nil {
		return nil, err
	}

	window := r.Config.DedupeWindow()
	now := time.Now()

	// Compute base key for normalized matching (CrashLoopBackOff/Restart)
	baseKey := r.computeBaseIncidentKey(workloadRef, containerName, triggerType)

	// Iterate through incidents and find matching key within dedupe window
	// Early termination: stop after finding first match (incident keys should be unique within window)
	for i := range incidentList.Items {
		incident := &incidentList.Items[i]

		// Check if incident is within dedupe window first (avoids parsing keys unnecessarily)
		dedupeWindow := window
		if incident.Spec.DedupeWindowSeconds != nil {
			dedupeWindow = time.Duration(*incident.Spec.DedupeWindowSeconds) * time.Second
		}

		incidentTime := incident.CreationTimestamp.Time
		if incident.Status.Summary.LastObservedAt != nil {
			incidentTime = incident.Status.Summary.LastObservedAt.Time
		}

		if now.Sub(incidentTime) > dedupeWindow {
			continue // Skip incidents outside dedupe window
		}

		// First try exact match by incidentKey
		if incident.Spec.IncidentKey == incidentKey {
			return incident, nil
		}

		// Try base key match for CrashLoopBackOff/Restart normalization
		// Extract base key from existing incident's key or compute it
		existingBaseKey := r.computeBaseIncidentKey(
			incident.Spec.WorkloadRef,
			incident.Spec.Scope.ContainerName,
			incident.Spec.Trigger.Type,
		)

		if existingBaseKey == baseKey {
			// Found matching incident by base key - return it for update
			return incident, nil
		}
	}

	return nil, nil
}

// newIncident creates a new Incident resource.
func (r *PodReconciler) newIncident(
	pod *corev1.Pod,
	workloadRef v1alpha1.WorkloadReference,
	containerName, triggerType, incidentKey string,
	now metav1.Time,
) *v1alpha1.Incident {
	incident := &v1alpha1.Incident{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("%s-%s-%d", pod.Name, containerName, now.Unix()),
			Namespace: pod.Namespace,
		},
		Spec: v1alpha1.IncidentSpec{
			WorkloadRef: workloadRef,
			Scope: v1alpha1.IncidentScope{
				Namespace:     pod.Namespace,
				ContainerName: containerName,
			},
			Trigger: v1alpha1.IncidentTrigger{
				Type:            triggerType,
				FirstObservedAt: now,
			},
			IncidentKey: incidentKey,
		},
		Status: v1alpha1.IncidentStatus{
			Summary: v1alpha1.IncidentSummary{
				State:          v1alpha1.IncidentStatePending,
				LastUpdatedAt:  now,
				LastObservedAt: &now,
				AffectedPods:   []string{pod.Name},
			},
		},
	}

	return incident
}

// updateIncidentStatusSummary updates the status summary fields of an incident.
func (r *PodReconciler) updateIncidentStatusSummary(
	incident *v1alpha1.Incident,
	pod *corev1.Pod,
	containerName string,
	now metav1.Time,
) {
	// Update last observed time
	incident.Status.Summary.LastObservedAt = &now
	incident.Status.Summary.LastUpdatedAt = now

	// Add pod to affected pods list if not already present
	podFound := false
	for _, affectedPod := range incident.Status.Summary.AffectedPods {
		if affectedPod == pod.Name {
			podFound = true
			break
		}
	}
	if !podFound && len(incident.Status.Summary.AffectedPods) < 20 {
		incident.Status.Summary.AffectedPods = append(incident.Status.Summary.AffectedPods, pod.Name)
	}

	// Update restart count delta from container status
	r.updateRestartCountDelta(incident, pod, containerName)

	// Ensure state is set - initialize to Pending if empty
	if incident.Status.Summary.State == "" {
		incident.Status.Summary.State = v1alpha1.IncidentStatePending
	}

	// Reset state to Pending if it was Resolved (incident reoccurred)
	if incident.Status.Summary.State == v1alpha1.IncidentStateResolved {
		incident.Status.Summary.State = v1alpha1.IncidentStatePending
	}
}

// updateRestartCountDelta updates the restart count delta from container status.
func (r *PodReconciler) updateRestartCountDelta(
	incident *v1alpha1.Incident,
	pod *corev1.Pod,
	containerName string,
) {
	// Track the maximum restart count seen (delta represents total restarts during this incident)
	for i := range pod.Status.ContainerStatuses {
		containerStatus := &pod.Status.ContainerStatuses[i]
		if containerStatus.Name == containerName {
			if incident.Status.Summary.RestartCountDelta == nil {
				delta := containerStatus.RestartCount
				incident.Status.Summary.RestartCountDelta = &delta
			} else if containerStatus.RestartCount > *incident.Status.Summary.RestartCountDelta {
				// Keep the maximum restart count seen
				*incident.Status.Summary.RestartCountDelta = containerStatus.RestartCount
			}
			break
		}
	}
}

// updateIncident updates an existing incident with new information.
// If updateSpec is true, it also updates the spec fields (IncidentKey, Trigger).
func (r *PodReconciler) updateIncident(
	ctx context.Context,
	incident *v1alpha1.Incident,
	pod *corev1.Pod,
	containerName string,
	now metav1.Time,
	updateSpec bool,
) error {
	// Patch status summary fields we changed, and optionally spec fields.
	// Retry on optimistic-lock conflicts to prevent clobbering fields written by the worker.
	key := types.NamespacedName{Namespace: incident.Namespace, Name: incident.Name}

	// Store spec changes before Get() refreshes the object
	specChanges := struct {
		IncidentKey          string
		TriggerType          string
		TriggerFirstObserved metav1.Time
	}{}
	if updateSpec {
		specChanges.IncidentKey = incident.Spec.IncidentKey
		specChanges.TriggerType = incident.Spec.Trigger.Type
		specChanges.TriggerFirstObserved = incident.Spec.Trigger.FirstObservedAt
	}

	return retry.OnError(retry.DefaultBackoff, apierrors.IsConflict, func() error {
		// Always work from the latest object
		if err := r.Get(ctx, key, incident); err != nil {
			return err
		}

		base := incident.DeepCopy()

		// Update spec fields if needed (e.g., trigger type changed)
		if updateSpec {
			incident.Spec.IncidentKey = specChanges.IncidentKey
			incident.Spec.Trigger.Type = specChanges.TriggerType
			incident.Spec.Trigger.FirstObservedAt = specChanges.TriggerFirstObserved
		}

		// Update status summary
		r.updateIncidentStatusSummary(incident, pod, containerName, now)

		// Update spec and status separately if spec needs updating
		if updateSpec {
			// Update spec using regular Patch (not Status().Patch)
			if err := r.Patch(ctx, incident, client.MergeFrom(base)); err != nil {
				return err
			}
			// Then update status
			return r.Status().Patch(ctx, incident, client.MergeFrom(base))
		}

		// Only update status if spec doesn't need updating
		return r.Status().Patch(ctx, incident, client.MergeFrom(base))
	})
}

// createIncidentWithStatus creates an incident and sets its status after creation.
func (r *PodReconciler) createIncidentWithStatus(
	ctx context.Context,
	logger logr.Logger,
	incident *v1alpha1.Incident,
	pod *corev1.Pod,
	now metav1.Time,
) error {
	if err := r.Create(ctx, incident); err != nil {
		logger.Error(err, "failed to create incident", "pod", pod.Name, "incident", incident.Name)
		return err
	}

	// Refresh the incident from API server to get resourceVersion
	// The status field in Create() is ignored when status subresource is enabled
	// Retry Get() with exponential backoff to handle eventual consistency
	incidentKeyForGet := types.NamespacedName{Namespace: incident.Namespace, Name: incident.Name}
	var getErr error
	maxRetries := 3
	for attempt := 0; attempt < maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff: 100ms, 200ms, 400ms
			backoff := time.Duration(100*attempt) * time.Millisecond
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
		}

		getErr = r.Get(ctx, incidentKeyForGet, incident)
		if getErr == nil {
			break
		}

		if client.IgnoreNotFound(getErr) == nil {
			// NotFound error - retry
			logger.V(1).Info("incident not found after create, retrying", "attempt", attempt+1, "incident", incident.Name)
		} else {
			// Other error - don't retry
			break
		}
	}

	if getErr != nil {
		logger.Error(getErr, "failed to get incident after create", "incident", incident.Name, "attempts", maxRetries)
		return getErr
	}

	// Set status - status was ignored during Create()
	incident.Status = v1alpha1.IncidentStatus{
		Summary: v1alpha1.IncidentSummary{
			State:          v1alpha1.IncidentStatePending,
			LastUpdatedAt:  now,
			LastObservedAt: &now,
			AffectedPods:   []string{pod.Name},
		},
	}

	// Update status separately since the CRD uses status subresource
	// Use incident logger now that we have the full incident
	logger = logfields.WithIncident(logger, incident)
	if err := r.Status().Update(ctx, incident); err != nil {
		logger.Error(err, "failed to update incident status", "pod", pod.Name)
		return err
	}

	return nil
}

// checkForResolution checks if any incidents for this workload should be resolved.
// This is called when a pod is healthy (not failing) to detect resolution.
func (r *PodReconciler) checkForResolution(
	ctx context.Context,
	logger logr.Logger,
	pod *corev1.Pod,
) {
	// Only check resolution if pod is Ready
	if !r.isPodReady(pod) {
		return
	}

	// Find the workload owner
	workloadRef := r.findWorkloadOwner(ctx, pod)

	// Find incidents for this workload that are in Notified or Analyzed state
	incidents, err := r.findIncidentsForWorkload(ctx, pod.Namespace, workloadRef)
	if err != nil {
		logger.V(1).Info("failed to find incidents for resolution check",
			"workload", workloadRef.Name,
			"error", err)
		return
	}

	cooldownPeriod := defaultResolutionCooldownPeriod
	if r.Config != nil && r.Config.DefaultDedupeWindowSeconds > 0 {
		// Use dedupe window as cooldown period (conservative approach)
		cooldownPeriod = time.Duration(r.Config.DefaultDedupeWindowSeconds) * time.Second
		// But cap it at a reasonable maximum (30 minutes)
		if cooldownPeriod > 30*time.Minute {
			cooldownPeriod = 30 * time.Minute
		}
	}

	now := time.Now()
	for i := range incidents {
		incident := &incidents[i]

		// Only check incidents in Notified or Analyzed state
		state := incident.Status.Summary.State
		if state != v1alpha1.IncidentStateNotified && state != v1alpha1.IncidentStateAnalyzed {
			continue
		}

		// Check if cooldown period has passed since last observed
		if incident.Status.Summary.LastObservedAt == nil {
			continue
		}

		lastObserved := incident.Status.Summary.LastObservedAt.Time
		timeSinceLastObserved := now.Sub(lastObserved)

		if timeSinceLastObserved < cooldownPeriod {
			logger.V(1).Info("incident not ready for resolution yet",
				"incident", incident.Name,
				"timeSinceLastObserved", timeSinceLastObserved,
				"cooldownPeriod", cooldownPeriod)
			continue
		}

		// Check if any affected pods are still failing
		if r.hasFailingPods(ctx, incident) {
			logger.V(1).Info("incident has failing pods, not resolving",
				"incident", incident.Name)
			continue
		}

		// All conditions met - resolve the incident
		logger.Info("resolving incident",
			"incident", incident.Name,
			"timeSinceLastObserved", timeSinceLastObserved,
			"cooldownPeriod", cooldownPeriod)

		if err := r.resolveIncident(ctx, incident); err != nil {
			logger.Error(err, "failed to resolve incident", "incident", incident.Name)
		}
	}
}

// isPodReady checks if a pod is in Ready condition.
func (r *PodReconciler) isPodReady(pod *corev1.Pod) bool {
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodReady {
			return condition.Status == corev1.ConditionTrue
		}
	}
	return false
}

// findIncidentsForWorkload finds all incidents for a given workload in Notified or Analyzed state.
func (r *PodReconciler) findIncidentsForWorkload(
	ctx context.Context,
	namespace string,
	workloadRef v1alpha1.WorkloadReference,
) ([]v1alpha1.Incident, error) {
	var incidentList v1alpha1.IncidentList
	if err := r.List(ctx, &incidentList, client.InNamespace(namespace)); err != nil {
		return nil, err
	}

	var matchingIncidents []v1alpha1.Incident
	for i := range incidentList.Items {
		incident := &incidentList.Items[i]
		// Match by workload kind and name
		if incident.Spec.WorkloadRef.Kind == workloadRef.Kind &&
			incident.Spec.WorkloadRef.Name == workloadRef.Name {
			// Only include Notified or Analyzed incidents
			state := incident.Status.Summary.State
			if state == v1alpha1.IncidentStateNotified || state == v1alpha1.IncidentStateAnalyzed {
				matchingIncidents = append(matchingIncidents, *incident)
			}
		}
	}

	return matchingIncidents, nil
}

// hasFailingPods checks if any pods for the workload are still failing.
// This checks both the affected pods from the incident and current pods for the workload,
// since after a deployment fix, new pods are created with different names.
func (r *PodReconciler) hasFailingPods(ctx context.Context, incident *v1alpha1.Incident) bool {
	workloadRef := incident.Spec.WorkloadRef
	namespace := incident.Namespace

	// First, check if any affected pods are still failing
	if len(incident.Status.Summary.AffectedPods) > 0 {
		// Check a sample of affected pods (limit to first 5 to avoid excessive API calls)
		maxPodsToCheck := 5
		podsToCheck := incident.Status.Summary.AffectedPods
		if len(podsToCheck) > maxPodsToCheck {
			podsToCheck = podsToCheck[:maxPodsToCheck]
		}

		allAffectedPodsDeleted := true
		for _, podName := range podsToCheck {
			var pod corev1.Pod
			key := types.NamespacedName{Namespace: namespace, Name: podName}
			if err := r.Get(ctx, key, &pod); err != nil {
				// Pod not found - might have been deleted
				continue
			}

			allAffectedPodsDeleted = false

			// Check if pod is in a failing state
			shouldProcess, _, _ := r.shouldProcessPod(&pod)
			if shouldProcess {
				// Pod is still failing
				return true
			}
		}

		// If all affected pods are deleted, check current pods for the workload
		if allAffectedPodsDeleted {
			return r.hasFailingPodsForWorkload(ctx, namespace, workloadRef)
		}
	}

	// If no affected pods, check current pods for the workload
	return r.hasFailingPodsForWorkload(ctx, namespace, workloadRef)
}

// hasFailingPodsForWorkload checks if any current pods for a workload are failing.
func (r *PodReconciler) hasFailingPodsForWorkload(
	ctx context.Context,
	namespace string,
	workloadRef v1alpha1.WorkloadReference,
) bool {
	// Get pods for the workload based on workload type
	var podList corev1.PodList
	var selector *metav1.LabelSelector

	switch workloadRef.Kind {
	case kindDeployment:
		// Get the Deployment to find its selector
		var dep appsv1.Deployment
		key := types.NamespacedName{Namespace: namespace, Name: workloadRef.Name}
		if err := r.Get(ctx, key, &dep); err != nil {
			// Deployment not found - can't check pods, assume no failing pods
			return false
		}
		selector = dep.Spec.Selector

	case kindStatefulSet:
		var sts appsv1.StatefulSet
		key := types.NamespacedName{Namespace: namespace, Name: workloadRef.Name}
		if err := r.Get(ctx, key, &sts); err != nil {
			return false
		}
		selector = sts.Spec.Selector

	case kindDaemonSet:
		var ds appsv1.DaemonSet
		key := types.NamespacedName{Namespace: namespace, Name: workloadRef.Name}
		if err := r.Get(ctx, key, &ds); err != nil {
			return false
		}
		selector = ds.Spec.Selector

	case kindReplicaSet:
		var rs appsv1.ReplicaSet
		key := types.NamespacedName{Namespace: namespace, Name: workloadRef.Name}
		if err := r.Get(ctx, key, &rs); err != nil {
			return false
		}
		selector = rs.Spec.Selector

	default:
		// For other workload types, fall back to checking affected pods only
		return false
	}

	if selector == nil {
		return false
	}

	// Use matchLabels directly (covers most common cases)
	// If selector has matchExpressions, we'll need to convert it, but for now
	// matchLabels is sufficient for Deployments, StatefulSets, etc.
	if len(selector.MatchLabels) == 0 {
		// No matchLabels - can't list pods without a selector
		return false
	}

	// List pods matching the selector labels
	if err := r.List(ctx, &podList,
		client.InNamespace(namespace),
		client.MatchingLabels(selector.MatchLabels)); err != nil {
		return false
	}

	// Check if any current pods are failing
	for i := range podList.Items {
		pod := &podList.Items[i]
		shouldProcess, _, _ := r.shouldProcessPod(pod)
		if shouldProcess {
			return true
		}
	}

	return false
}

// resolveIncident updates an incident's state to Resolved.
func (r *PodReconciler) resolveIncident(ctx context.Context, incident *v1alpha1.Incident) error {
	key := types.NamespacedName{Namespace: incident.Namespace, Name: incident.Name}
	return retry.OnError(retry.DefaultBackoff, apierrors.IsConflict, func() error {
		// Always work from the latest object
		if err := r.Get(ctx, key, incident); err != nil {
			return err
		}

		// Double-check state hasn't changed
		state := incident.Status.Summary.State
		if state != v1alpha1.IncidentStateNotified && state != v1alpha1.IncidentStateAnalyzed {
			// State changed, skip resolution
			return nil
		}

		base := incident.DeepCopy()
		now := metav1.Now()

		// Update state to Resolved
		incident.Status.Summary.State = v1alpha1.IncidentStateResolved
		incident.Status.Summary.LastUpdatedAt = now

		return r.Status().Patch(ctx, incident, client.MergeFrom(base))
	})
}

// SetupWithManager sets up the controller with the Manager.
func (r *PodReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&corev1.Pod{}).
		Complete(r)
}
