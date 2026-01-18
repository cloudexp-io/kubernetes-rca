package deterministic

import (
	"fmt"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
)

// ClassifyDependencyUnavailable determines if an incident is due to unavailable dependencies.
// Returns classification if detected, nil otherwise.
// Basic implementation based on FAILURE_PLAYBOOKS.md: connection errors, DNS failures, timeouts.
func ClassifyDependencyUnavailable(eventSummary *v1alpha1.EventSummary, logSummary *v1alpha1.LogSummary) *v1alpha1.IncidentClassification {
	evidence := []string{}
	confidence := 0.0

	// Check logs for dependency-related errors (primary evidence)
	if logSummary != nil {
		// Check key lines first (they contain errors)
		for _, keyLine := range logSummary.KeyLines {
			if containsDependencyKeywords(keyLine) {
				lineLower := toLower(keyLine)

				// High confidence signals
				if contains(lineLower, "connection refused") || contains(lineLower, "connection reset") {
					if confidence < 0.85 {
						confidence = 0.85
					}
					evidence = append(evidence, "logSummary.keyLines:"+keyLine)
				} else if contains(lineLower, "dns") && (contains(lineLower, "fail") || contains(lineLower, "error") || contains(lineLower, "timeout")) {
					if confidence < 0.85 {
						confidence = 0.85
					}
					evidence = append(evidence, "logSummary.keyLines:"+keyLine)
				} else if contains(lineLower, "timeout") && (contains(lineLower, "connection") || contains(lineLower, "dial") || contains(lineLower, "service")) {
					if confidence < 0.8 {
						confidence = 0.8
					}
					evidence = append(evidence, "logSummary.keyLines:"+keyLine)
				} else if contains(lineLower, "no such host") || contains(lineLower, "name resolution") {
					if confidence < 0.85 {
						confidence = 0.85
					}
					evidence = append(evidence, "logSummary.keyLines:"+keyLine)
				} else if contains(lineLower, "unavailable") || contains(lineLower, "service unavailable") || contains(lineLower, "503") {
					if confidence < 0.75 {
						confidence = 0.75
					}
					evidence = append(evidence, "logSummary.keyLines:"+keyLine)
				}
			}
		}

		// Check log excerpts for additional signals
		for i, excerpt := range logSummary.Excerpts {
			if containsDependencyKeywords(excerpt.Content) {
				contentLower := toLower(excerpt.Content)

				if contains(contentLower, "connection refused") || contains(contentLower, "connection reset") {
					if confidence < 0.8 {
						confidence = 0.8
					}
					evidence = append(evidence, "logSummary.excerpts["+fmt.Sprintf("%d", i)+"]:content")
				} else if contains(contentLower, "dns") && (contains(contentLower, "fail") || contains(contentLower, "error")) {
					if confidence < 0.8 {
						confidence = 0.8
					}
					evidence = append(evidence, "logSummary.excerpts["+fmt.Sprintf("%d", i)+"]:content")
				}
			}
		}
	}

	// Check events for network-related issues
	if eventSummary != nil {
		for _, event := range eventSummary.Events {
			msg := event.Message
			reason := event.Reason
			msgLower := toLower(msg)

			// Check for network-related event reasons
			if reason == "Failed" && (contains(msgLower, "connection") || contains(msgLower, "network") || contains(msgLower, "service")) {
				if confidence < 0.75 {
					confidence = 0.75
				}
				evidence = append(evidence, "eventSummary.events:reason="+reason+":message="+msg)
			}

			// Check message content for dependency signals
			if contains(msgLower, "unreachable") || contains(msgLower, "unavailable") {
				if confidence < 0.7 {
					confidence = 0.7
				}
				evidence = append(evidence, "eventSummary.events:reason="+reason+":message="+msg)
			}
		}
	}

	// Return classification if we have sufficient evidence
	// Lower threshold for dependency issues as they often need correlation
	if confidence >= 0.7 {
		severity := severityWarning
		if confidence >= 0.85 {
			severity = severityCritical
		}

		// Limit evidence to top 10 items
		if len(evidence) > 10 {
			evidence = evidence[:10]
		}

		return &v1alpha1.IncidentClassification{
			Category:        "DependencyUnavailable",
			Severity:        severity,
			Confidence:      confidence,
			PrimaryEvidence: evidence,
		}
	}

	return nil
}

// containsDependencyKeywords checks if a string contains dependency-related keywords.
func containsDependencyKeywords(s string) bool {
	keywords := []string{
		"connection refused",
		"connection reset",
		"connection timeout",
		"timeout",
		"dial",
		"unreachable",
		"unavailable",
		"no such host",
		"name resolution",
		"dns",
		"DNS",
		"service unavailable",
		"503",
		"502",
		"504",
		"network",
	}
	sLower := toLower(s)
	for _, keyword := range keywords {
		if contains(sLower, toLower(keyword)) {
			return true
		}
	}
	return false
}
