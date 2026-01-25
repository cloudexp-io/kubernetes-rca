package deterministic

import (
	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// ClassifyProbeFailure determines if an incident is due to probe failures.
// Returns classification if detected, nil otherwise.
func ClassifyProbeFailure(
	podSnapshot *v1alpha1.PodSnapshot,
	eventSummary *v1alpha1.EventSummary,
) *v1alpha1.IncidentClassification {
	if eventSummary == nil {
		return nil
	}

	// Check for Unhealthy events (from probes)
	unhealthyEvents := 0
	hasProbeConfig := false

	if podSnapshot != nil {
		hasProbeConfig = (podSnapshot.LivenessProbe != nil) || (podSnapshot.ReadinessProbe != nil)
	}

	for _, event := range eventSummary.Events {
		if event.Reason == "Unhealthy" {
			unhealthyEvents++
		}
	}

	// High confidence if we see Unhealthy events and have probe configuration
	if unhealthyEvents > 0 && hasProbeConfig {
		return &v1alpha1.IncidentClassification{
			Category:   "ProbeFailure",
			Severity:   "Warning",
			Confidence: 0.95,
			PrimaryEvidence: []string{
				"eventSummary.events:reason=Unhealthy",
				"podSnapshot.probeConfig",
			},
		}
	}

	// Medium confidence if we see Unhealthy events without explicit probe config
	if unhealthyEvents > 0 {
		return &v1alpha1.IncidentClassification{
			Category:   "ProbeFailure",
			Severity:   "Warning",
			Confidence: 0.7,
			PrimaryEvidence: []string{
				"eventSummary.events:reason=Unhealthy",
			},
		}
	}

	return nil
}
