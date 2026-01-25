package deterministic

import (
	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// ClassifyOOMKilled determines if an incident is due to OOMKilled.
// Returns classification if detected, nil otherwise.
func ClassifyOOMKilled(
	podSnapshot *v1alpha1.PodSnapshot,
	eventSummary *v1alpha1.EventSummary,
) *v1alpha1.IncidentClassification {
	if podSnapshot == nil {
		return nil
	}

	// Check for explicit OOMKilled termination reason
	if podSnapshot.TerminationReason == "OOMKilled" {
		return &v1alpha1.IncidentClassification{
			Category:   "OOMKilled",
			Severity:   "Critical",
			Confidence: 1.0,
			PrimaryEvidence: []string{
				"podSnapshot.terminationReason=OOMKilled",
			},
		}
	}

	// Check for exit code 137 (OOM kill signal)
	if podSnapshot.ExitCode != nil && *podSnapshot.ExitCode == 137 {
		confidence := 0.9
		if eventSummary != nil {
			// Check for Killing events with OOM message
			for _, event := range eventSummary.Events {
				if event.Reason == "Killing" && containsOOMKeywords(event.Message) {
					confidence = 1.0
					break
				}
			}
		}

		return &v1alpha1.IncidentClassification{
			Category:   "OOMKilled",
			Severity:   "Critical",
			Confidence: confidence,
			PrimaryEvidence: []string{
				"podSnapshot.exitCode=137",
			},
		}
	}

	return nil
}

// containsOOMKeywords checks if a message contains OOM-related keywords.
func containsOOMKeywords(msg string) bool {
	keywords := []string{"OOM", "out of memory", "memory limit"}
	msgLower := toLower(msg)
	for _, keyword := range keywords {
		if contains(msgLower, toLower(keyword)) {
			return true
		}
	}
	return false
}

// Helper functions for string matching (simple implementations)
func toLower(s string) string {
	// Simple ASCII-only lowercase conversion for this use case
	result := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			result[i] = c + 32
		} else {
			result[i] = c
		}
	}
	return string(result)
}

func contains(s, substr string) bool {
	if substr == "" {
		return true
	}
	if len(substr) > len(s) {
		return false
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
