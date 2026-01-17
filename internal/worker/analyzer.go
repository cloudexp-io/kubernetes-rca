package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/classifiers/deterministic"
	"github.com/aimarjs/kubernetes-rca/internal/collectors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// Analyzer orchestrates evidence collection and deterministic classification for incidents.
type Analyzer struct {
	client client.Client
}

// NewAnalyzer creates a new Analyzer instance.
func NewAnalyzer(k8sClient client.Client) *Analyzer {
	return &Analyzer{
		client: k8sClient,
	}
}

// Analyze processes a Pending incident by collecting evidence and running deterministic classification.
func (a *Analyzer) Analyze(ctx context.Context, incident *v1alpha1.Incident) error {
	logger := log.FromContext(ctx).WithValues("incident", incident.Name)

	// Update state to CollectingEvidence
	incident.Status.Summary.State = v1alpha1.IncidentStateCollectingEvidence
	incident.Status.Summary.LastUpdatedAt = metav1.Now()
	if err := a.client.Status().Update(ctx, incident); err != nil {
		logger.Error(err, "failed to update incident state to CollectingEvidence")
		return err
	}

	// Get pod name from affected pods (use first one)
	var podName string
	if len(incident.Status.Summary.AffectedPods) > 0 {
		podName = incident.Status.Summary.AffectedPods[0]
	} else {
		// If no affected pods, try to find a pod matching the workload
		var err error
		podName, err = a.findPodForIncident(ctx, incident)
		if err != nil {
			logger.Error(err, "failed to find pod for incident")
			return fmt.Errorf("no affected pods and could not find pod: %w", err)
		}
		if podName == "" {
			return fmt.Errorf("no affected pods found for incident")
		}
	}

	namespace := incident.Spec.Scope.Namespace
	containerName := incident.Spec.Scope.ContainerName
	incidentTime := incident.Spec.Trigger.FirstObservedAt

	// Collect evidence: pod status and events
	podSnapshot, err := collectors.CollectPodSnapshot(ctx, a.client, namespace, podName, containerName)
	if err != nil {
		logger.Error(err, "failed to collect pod snapshot", "pod", podName)
		return fmt.Errorf("failed to collect pod snapshot: %w", err)
	}

	// Collect events (±10 minutes, max 30 events)
	eventWindow := 10 * time.Minute
	eventSummary, err := collectors.CollectEvents(ctx, a.client, namespace, incidentTime, eventWindow, 30)
	if err != nil {
		logger.Error(err, "failed to collect events")
		// Continue even if events collection fails - we can still classify from pod status
	}

	// Run deterministic classification in order (first match wins)
	var classification *v1alpha1.IncidentClassification

	// 1. OOMKilled
	classification = deterministic.ClassifyOOMKilled(podSnapshot, eventSummary)

	// 2. Image pull error
	if classification == nil {
		classification = deterministic.ClassifyImagePullError(eventSummary)
	}

	// 3. Mount error
	if classification == nil {
		classification = deterministic.ClassifyMountError(eventSummary)
	}

	// 4. Probe failure
	if classification == nil {
		classification = deterministic.ClassifyProbeFailure(podSnapshot, eventSummary)
	}

	// If no deterministic classification, mark as Unknown
	if classification == nil {
		classification = &v1alpha1.IncidentClassification{
			Category:   "Unknown",
			Severity:   "Warning",
			Confidence: 0.5,
			PrimaryEvidence: []string{
				"insufficient evidence for deterministic classification",
			},
		}
	}

	classification.Timestamp = metav1.Now()

	// Update incident status - preserve existing summary fields
	incident.Status.Evidence = v1alpha1.EvidenceSnapshot{
		PodSnapshot:  podSnapshot,
		EventSummary: eventSummary,
	}
	incident.Status.Classification = classification
	incident.Status.Summary.State = v1alpha1.IncidentStateAnalyzed
	incident.Status.Summary.LastUpdatedAt = metav1.Now()
	// Preserve AffectedPods and RestartCountDelta if they exist

	if err := a.client.Status().Update(ctx, incident); err != nil {
		logger.Error(err, "failed to update incident status")
		return err
	}

	logger.Info("incident analyzed", "category", classification.Category, "severity", classification.Severity, "confidence", classification.Confidence)
	return nil
}

// findPodForIncident finds a pod matching the workload reference for the incident.
func (a *Analyzer) findPodForIncident(ctx context.Context, incident *v1alpha1.Incident) (string, error) {
	// This is a fallback - try to find any pod with labels matching the workload
	// For now, return empty - we'll rely on AffectedPods being populated by the controller
	// TODO: Implement pod lookup by workload labels if needed
	return "", nil
}
