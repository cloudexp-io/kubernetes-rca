package deterministic

import (
	"fmt"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// ClassifyDependencyUnavailable determines if an incident is due to unavailable dependencies.
// Returns classification if detected, nil otherwise.
// Basic implementation based on FAILURE_PLAYBOOKS.md: connection errors, DNS failures, timeouts.
func ClassifyDependencyUnavailable(
	eventSummary *v1alpha1.EventSummary,
	logSummary *v1alpha1.LogSummary,
) *v1alpha1.IncidentClassification {
	evidence := []string{}
	confidence := 0.0

	// Check logs for dependency-related errors (primary evidence)
	if logSummary != nil {
		confidence, evidence = checkLogKeyLines(logSummary.KeyLines, confidence, evidence)
		confidence, evidence = checkLogExcerpts(logSummary.Excerpts, confidence, evidence)
	}

	// Check events for network-related issues
	if eventSummary != nil {
		confidence, evidence = checkEvents(eventSummary.Events, confidence, evidence)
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

// checkLogKeyLines checks key lines for dependency-related errors.
func checkLogKeyLines(
	keyLines []string,
	confidence float64,
	evidence []string,
) (newConfidence float64, newEvidence []string) {
	for _, keyLine := range keyLines {
		if !containsDependencyKeywords(keyLine) {
			continue
		}

		lineLower := toLower(keyLine)
		newConfidence, ev := checkKeyLinePatterns(keyLine, lineLower, confidence)
		if newConfidence > confidence {
			confidence = newConfidence
			evidence = append(evidence, ev)
		}
	}
	return confidence, evidence
}

// checkKeyLinePatterns checks a key line for various dependency error patterns.
func checkKeyLinePatterns(keyLine, lineLower string, currentConfidence float64) (confidence float64, evidence string) {
	confidence = currentConfidence
	evidence = ""
	evidenceBase := "logSummary.keyLines:" + keyLine

	// High confidence signals (0.85)
	if isConnectionRefusedOrReset(lineLower) {
		confidence = maxConfidence(currentConfidence, 0.85)
		evidence = evidenceBase
		return confidence, evidence
	}
	if isDNSFailure(lineLower) {
		confidence = maxConfidence(currentConfidence, 0.85)
		evidence = evidenceBase
		return confidence, evidence
	}
	if isHostResolutionError(lineLower) {
		confidence = maxConfidence(currentConfidence, 0.85)
		evidence = evidenceBase
		return confidence, evidence
	}

	// Medium-high confidence (0.8)
	if isConnectionTimeout(lineLower) {
		confidence = maxConfidence(currentConfidence, 0.8)
		evidence = evidenceBase
		return confidence, evidence
	}

	// Medium confidence (0.75)
	if isServiceUnavailable(lineLower) {
		confidence = maxConfidence(currentConfidence, 0.75)
		evidence = evidenceBase
		return confidence, evidence
	}

	return confidence, evidence
}

// isConnectionRefusedOrReset checks if the line indicates connection refused or reset.
func isConnectionRefusedOrReset(lineLower string) bool {
	return contains(lineLower, "connection refused") || contains(lineLower, "connection reset")
}

// isDNSFailure checks if the line indicates a DNS failure.
func isDNSFailure(lineLower string) bool {
	return contains(lineLower, "dns") &&
		(contains(lineLower, "fail") || contains(lineLower, "error") || contains(lineLower, "timeout"))
}

// isHostResolutionError checks if the line indicates a host resolution error.
func isHostResolutionError(lineLower string) bool {
	return contains(lineLower, "no such host") || contains(lineLower, "name resolution")
}

// isConnectionTimeout checks if the line indicates a connection timeout.
func isConnectionTimeout(lineLower string) bool {
	return contains(lineLower, "timeout") &&
		(contains(lineLower, "connection") || contains(lineLower, "dial") || contains(lineLower, "service"))
}

// isServiceUnavailable checks if the line indicates service unavailable.
func isServiceUnavailable(lineLower string) bool {
	return contains(lineLower, "unavailable") || contains(lineLower, "service unavailable") || contains(lineLower, "503")
}

// checkLogExcerpts checks log excerpts for dependency-related errors.
func checkLogExcerpts(
	excerpts []v1alpha1.LogExcerpt,
	confidence float64,
	evidence []string,
) (newConfidence float64, newEvidence []string) {
	newConfidence = confidence
	newEvidence = evidence
	for i, excerpt := range excerpts {
		if !containsDependencyKeywords(excerpt.Content) {
			continue
		}

		contentLower := toLower(excerpt.Content)
		updatedConfidence, ev := checkExcerptPatterns(i, contentLower, newConfidence)
		if updatedConfidence > newConfidence {
			newConfidence = updatedConfidence
			newEvidence = append(newEvidence, ev)
		}
	}
	return
}

// checkExcerptPatterns checks an excerpt for dependency error patterns.
func checkExcerptPatterns(
	index int,
	contentLower string,
	currentConfidence float64,
) (confidence float64, evidence string) {
	confidence = currentConfidence
	evidence = ""
	evidenceBase := fmt.Sprintf("logSummary.excerpts[%d]:content", index)

	if contains(contentLower, "connection refused") || contains(contentLower, "connection reset") {
		confidence = maxConfidence(currentConfidence, 0.8)
		evidence = evidenceBase
		return
	}
	if contains(contentLower, "dns") && (contains(contentLower, "fail") || contains(contentLower, "error")) {
		confidence = maxConfidence(currentConfidence, 0.8)
		evidence = evidenceBase
		return
	}
	return
}

// checkEvents checks events for network-related issues.
func checkEvents(
	events []v1alpha1.EventEntry,
	confidence float64,
	evidence []string,
) (newConfidence float64, newEvidence []string) {
	for _, event := range events {
		msg := event.Message
		reason := event.Reason
		msgLower := toLower(msg)

		// Check for network-related event reasons
		if reason == "Failed" &&
			(contains(msgLower, "connection") || contains(msgLower, "network") || contains(msgLower, "service")) {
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
	return confidence, evidence
}

// maxConfidence returns the maximum of two confidence values.
func maxConfidence(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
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
