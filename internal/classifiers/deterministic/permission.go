package deterministic

import (
	"fmt"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// ClassifyPermissionDenied determines if an incident is due to permission/authorization errors.
// Returns classification if detected, nil otherwise.
// Based on FAILURE_PLAYBOOKS.md: Permission errors from events, logs, or config issues.
func ClassifyPermissionDenied(
	podSnapshot *v1alpha1.PodSnapshot,
	eventSummary *v1alpha1.EventSummary,
	logSummary *v1alpha1.LogSummary,
) *v1alpha1.IncidentClassification {
	evidence := []string{}
	confidence := 0.0

	// Check events for permission-related errors
	if eventSummary != nil {
		confidence, evidence = checkPermissionEvents(eventSummary.Events, confidence, evidence)
	}

	// Check logs for permission-related errors
	if logSummary != nil {
		confidence, evidence = checkPermissionLogKeyLines(logSummary.KeyLines, confidence, evidence)
		confidence, evidence = checkPermissionLogExcerpts(logSummary.Excerpts, confidence, evidence)
	}

	// Check pod snapshot for config errors that might indicate permission issues
	if podSnapshot != nil {
		confidence, evidence = checkPermissionPodSnapshot(podSnapshot, confidence, evidence)
	}

	// Return classification if we have sufficient evidence
	if confidence >= 0.75 {
		severity := "Warning"
		if confidence >= 0.9 {
			severity = "Critical"
		}

		// Limit evidence to top 10 items
		if len(evidence) > 10 {
			evidence = evidence[:10]
		}

		return &v1alpha1.IncidentClassification{
			Category:        "PermissionDenied",
			Severity:        severity,
			Confidence:      confidence,
			PrimaryEvidence: evidence,
		}
	}

	return nil
}

// checkPermissionEvents checks events for permission-related errors.
func checkPermissionEvents(
	events []v1alpha1.EventEntry,
	confidence float64,
	evidence []string,
) (newConfidence float64, newEvidence []string) {
	for _, event := range events {
		msg := event.Message
		reason := event.Reason

		// Check for explicit permission errors in events
		if containsPermissionKeywords(msg) || containsPermissionKeywords(reason) {
			if contains(msg, "Forbidden") || contains(msg, "forbidden") {
				confidence = 1.0
				evidence = append(evidence, "eventSummary.events:reason="+reason+":message="+msg)
			} else if contains(msg, "permission") ||
				contains(msg, "Permission") ||
				contains(msg, "unauthorized") ||
				contains(msg, "Unauthorized") {
				if confidence < 0.9 {
					confidence = 0.9
					evidence = append(evidence, "eventSummary.events:reason="+reason+":message="+msg)
				}
			}
		}

		// Check for RBAC or service account errors
		if contains(msg, "ServiceAccount") && (contains(msg, "not found") || contains(msg, "cannot")) {
			if confidence < 0.9 {
				confidence = 0.9
				evidence = append(evidence, "eventSummary.events:reason="+reason+":message="+msg)
			}
		}
	}
	return confidence, evidence
}

// checkPermissionLogKeyLines checks key lines for permission-related errors.
func checkPermissionLogKeyLines(
	keyLines []string,
	confidence float64,
	evidence []string,
) (newConfidence float64, newEvidence []string) {
	for _, keyLine := range keyLines {
		if !containsPermissionKeywords(keyLine) {
			continue
		}

		if contains(keyLine, "403") || contains(keyLine, "Forbidden") || contains(keyLine, "forbidden") {
			if confidence < 0.85 {
				confidence = 0.85
			}
			evidence = append(evidence, "logSummary.keyLines:"+keyLine)
		} else if contains(keyLine, "permission denied") ||
			contains(keyLine, "PermissionDenied") ||
			contains(keyLine, "unauthorized") {
			if confidence < 0.8 {
				confidence = 0.8
			}
			evidence = append(evidence, "logSummary.keyLines:"+keyLine)
		}
	}
	return confidence, evidence
}

// checkPermissionLogExcerpts checks log excerpts for permission-related errors.
func checkPermissionLogExcerpts(
	excerpts []v1alpha1.LogExcerpt,
	confidence float64,
	evidence []string,
) (newConfidence float64, newEvidence []string) {
	for i, excerpt := range excerpts {
		if !containsPermissionKeywords(excerpt.Content) {
			continue
		}

		if contains(excerpt.Content, "403") || contains(excerpt.Content, "Forbidden") {
			if confidence < 0.85 {
				confidence = 0.85
			}
			evidence = append(evidence, fmt.Sprintf("logSummary.excerpts[%d]:content", i))
		} else if contains(excerpt.Content, "permission denied") || contains(excerpt.Content, "unauthorized") {
			if confidence < 0.75 {
				confidence = 0.75
			}
			evidence = append(evidence, fmt.Sprintf("logSummary.excerpts[%d]:content", i))
		}
	}
	return confidence, evidence
}

// checkPermissionPodSnapshot checks pod snapshot for permission-related config errors.
func checkPermissionPodSnapshot(
	podSnapshot *v1alpha1.PodSnapshot,
	confidence float64,
	evidence []string,
) (newConfidence float64, newEvidence []string) {
	// If pod never reached running state and we have permission signals, increase confidence
	if len(evidence) > 0 && podSnapshot.TerminationReason == "CreateContainerConfigError" {
		if confidence < 0.9 {
			confidence = 0.9
			evidence = append(evidence, "podSnapshot.terminationReason=CreateContainerConfigError")
		}
	}
	return confidence, evidence
}

// containsPermissionKeywords checks if a string contains permission-related keywords.
func containsPermissionKeywords(s string) bool {
	keywords := []string{
		"permission",
		"Permission",
		"forbidden",
		"Forbidden",
		"403",
		"unauthorized",
		"Unauthorized",
		"access denied",
		"AccessDenied",
		"ServiceAccount",
		"RBAC",
		"rbac",
		"denied",
	}
	sLower := toLower(s)
	for _, keyword := range keywords {
		if contains(sLower, toLower(keyword)) {
			return true
		}
	}
	return false
}
