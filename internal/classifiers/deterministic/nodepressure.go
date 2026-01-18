package deterministic

import (
	"fmt"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
)

// ClassifyNodePressure determines if an incident is due to node resource pressure.
// Returns classification if detected, nil otherwise.
// Based on FAILURE_PLAYBOOKS.md: Node pressure events, multiple pod failures on same node.
func ClassifyNodePressure(eventSummary *v1alpha1.EventSummary, podSnapshot *v1alpha1.PodSnapshot) *v1alpha1.IncidentClassification {
	if eventSummary == nil {
		return nil
	}

	evidence := []string{}
	confidence := 0.0

	// Check for explicit node pressure events
	for _, event := range eventSummary.Events {
		reason := event.Reason
		msg := event.Message

		// High confidence: explicit node pressure events
		if reason == "NodeHasMemoryPressure" || reason == "NodeHasDiskPressure" || reason == "NodeHasPIDPressure" {
			confidence = 1.0
			evidence = append(evidence, "eventSummary.events:reason="+reason)
		}

		// Check for eviction events related to node pressure
		if reason == "Evicted" {
			if contains(msg, "memory") || contains(msg, "Memory") || contains(msg, "disk") || contains(msg, "Disk") {
				if confidence < 0.95 {
					confidence = 0.95
				}
				evidence = append(evidence, "eventSummary.events:reason="+reason+":message="+msg)
			} else if confidence < 0.85 {
				confidence = 0.85
				evidence = append(evidence, "eventSummary.events:reason="+reason)
			}
		}

		// Check for node not ready or scheduling issues
		if reason == "FailedScheduling" {
			if contains(msg, "Insufficient") || contains(msg, "insufficient") {
				if confidence < 0.9 {
					confidence = 0.9
				}
				evidence = append(evidence, "eventSummary.events:reason="+reason+":message="+msg)
			}
		}

		// Check for node-related warnings
		if contains(msg, "node pressure") || contains(msg, "NodePressure") || contains(msg, "node resource") {
			if confidence < 0.8 {
				confidence = 0.8
			}
			evidence = append(evidence, "eventSummary.events:reason="+reason+":message="+msg)
		}
	}

	// Medium confidence: if we see multiple pod failures that might indicate node issues
	// This is weaker evidence, so we only use it if we already have some confidence
	if confidence >= 0.8 && len(eventSummary.Events) > 3 {
		// Multiple events could indicate broader node issues
		evidence = append(evidence, fmt.Sprintf("eventSummary.events:count=%d", len(eventSummary.Events)))
	}

	// Return classification if we have sufficient evidence
	if confidence >= 0.8 {
		severity := "Warning"
		if confidence >= 0.9 {
			severity = "Critical"
		}

		// Limit evidence to top 10 items
		if len(evidence) > 10 {
			evidence = evidence[:10]
		}

		return &v1alpha1.IncidentClassification{
			Category:        "NodePressure",
			Severity:        severity,
			Confidence:      confidence,
			PrimaryEvidence: evidence,
		}
	}

	return nil
}
