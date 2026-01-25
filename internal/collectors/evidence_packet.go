package collectors

import (
	"context"
	"time"

	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
	"github.com/cloudexp-io/kubernetes-rca/internal/metrics"
)

// EvidencePacketConfig configures evidence packet assembly.
type EvidencePacketConfig struct {
	// LogCollectionConfig configures log collection.
	LogCollectionConfig *LogCollectionConfig
	// EventTimeWindow is the time window around the incident to collect events.
	// Default: 10 minutes
	EventTimeWindow int64 // seconds
	// MaxEvents is the maximum number of events to collect.
	// Default: 30
	MaxEvents int
}

// DefaultEvidencePacketConfig returns default evidence packet configuration.
func DefaultEvidencePacketConfig() *EvidencePacketConfig {
	return &EvidencePacketConfig{
		EventTimeWindow:     600, // 10 minutes in seconds
		MaxEvents:           30,
		LogCollectionConfig: DefaultLogCollectionConfig(),
	}
}

// EvidencePacketBuilder helps build a bounded evidence packet.
type EvidencePacketBuilder struct {
	config        *EvidencePacketConfig
	k8sClient     client.Client
	clientset     kubernetes.Interface
	incident      *v1alpha1.Incident
	podName       string
	namespace     string
	containerName string
}

// NewEvidencePacketBuilder creates a new evidence packet builder.
func NewEvidencePacketBuilder(
	config *EvidencePacketConfig,
	k8sClient client.Client,
	clientset kubernetes.Interface,
	incident *v1alpha1.Incident,
	podName string,
) *EvidencePacketBuilder {
	if config == nil {
		config = DefaultEvidencePacketConfig()
	}

	return &EvidencePacketBuilder{
		config:        config,
		k8sClient:     k8sClient,
		clientset:     clientset,
		incident:      incident,
		podName:       podName,
		namespace:     incident.Spec.Scope.Namespace,
		containerName: incident.Spec.Scope.ContainerName,
	}
}

// Build assembles a complete evidence packet with all available evidence sources.
// It collects pod status, events, and logs (with size caps and redaction).
func (b *EvidencePacketBuilder) Build(ctx context.Context) (*v1alpha1.EvidenceSnapshot, error) {
	evidence := &v1alpha1.EvidenceSnapshot{}

	// 1. Collect pod snapshot (required)
	podSnapshot, err := CollectPodSnapshot(ctx, b.k8sClient, b.namespace, b.podName, b.containerName)
	if err != nil {
		metrics.RecordEvidenceCollectionFailure()
		return nil, err
	}
	evidence.PodSnapshot = podSnapshot

	// 2. Collect events (required)
	// Prefer the most recent observation time if available, because Kubernetes events are often short-lived.
	incidentTime := b.incident.Spec.Trigger.FirstObservedAt
	if b.incident.Status.Summary.LastObservedAt != nil &&
		b.incident.Status.Summary.LastObservedAt.After(incidentTime.Time) {
		incidentTime = *b.incident.Status.Summary.LastObservedAt
	}
	var eventWindowDuration time.Duration
	if b.config.EventTimeWindow > 0 {
		eventWindowDuration = time.Duration(b.config.EventTimeWindow) * time.Second
	} else {
		eventWindowDuration = 10 * time.Minute // default
	}

	eventSummary, err := CollectEvents(
		ctx, b.k8sClient, b.namespace, incidentTime, eventWindowDuration, b.config.MaxEvents, b.podName)
	if err != nil {
		// Continue even if events collection fails, but record the failure
		metrics.RecordEvidenceCollectionFailure()
	} else {
		evidence.EventSummary = eventSummary
	}

	// 3. Collect logs (required for AI, optional for deterministic RCA)
	// Logs are collected with redaction and size caps
	// Only collect logs if clientset is available
	if b.clientset != nil {
		logSummary, err := CollectLogs(
			ctx,
			b.clientset,
			b.namespace,
			b.podName,
			b.containerName,
			podSnapshot,
			b.config.LogCollectionConfig,
		)
		if err != nil {
			// Logs may not be available (pod already deleted, etc.)
			// Continue without logs - this is acceptable for deterministic classification
			// But record the failure for metrics
			metrics.RecordEvidenceCollectionFailure()
		} else {
			evidence.LogSummary = logSummary
		}
	}

	return evidence, nil
}
