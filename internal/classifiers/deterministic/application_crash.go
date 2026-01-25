// Package deterministic provides deterministic incident classification based on patterns and heuristics.
package deterministic

import (
	"fmt"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

const (
	severityWarning  = "Warning"
	severityCritical = "Critical"
)

// ClassifyApplicationCrash determines if an incident is due to an application crash.
// Returns classification if detected, nil otherwise.
// Based on FAILURE_PLAYBOOKS.md: non-zero exit codes, stack traces, panics, no Kubernetes-level kill reason.
func ClassifyApplicationCrash(
	podSnapshot *v1alpha1.PodSnapshot,
	eventSummary *v1alpha1.EventSummary,
	logSummary *v1alpha1.LogSummary,
) *v1alpha1.IncidentClassification {
	evidence := []string{}
	confidence := 0.0

	// Check for non-zero exit codes (excluding 137 which is OOMKilled)
	if podSnapshot != nil && podSnapshot.ExitCode != nil {
		confidence, evidence = checkExitCode(podSnapshot, confidence, evidence)
	}

	// Check logs for explicit crash indicators (stack traces, panics, fatal errors)
	if logSummary != nil {
		confidence, evidence = checkCrashLogKeyLines(logSummary.KeyLines, confidence, evidence)
		confidence, evidence = checkCrashLogExcerpts(logSummary.Excerpts, confidence, evidence)
	}

	// Return classification if we have sufficient evidence
	if confidence >= 0.7 {
		severity := severityWarning
		if confidence >= 0.9 {
			severity = severityCritical
		}

		// Limit evidence to top 10 items
		if len(evidence) > 10 {
			evidence = evidence[:10]
		}

		return &v1alpha1.IncidentClassification{
			Category:        "ApplicationCrash",
			Severity:        severity,
			Confidence:      confidence,
			PrimaryEvidence: evidence,
		}
	}

	return nil
}

// checkExitCode checks for non-zero exit codes indicating application crash.
func checkExitCode(
	podSnapshot *v1alpha1.PodSnapshot,
	confidence float64,
	evidence []string,
) (newConfidence float64, newEvidence []string) {
	newConfidence = confidence
	newEvidence = evidence
	exitCode := *podSnapshot.ExitCode
	// Exit code 137 is OOMKilled (handled separately)
	// Exit code 0 is normal termination
	// Other non-zero exit codes indicate application crash
	if exitCode == 0 || exitCode == 137 {
		return
	}

	// Check termination reason - if it's not a Kubernetes kill, it's likely an app crash
	if podSnapshot.TerminationReason == "" || podSnapshot.TerminationReason == "Error" {
		newConfidence = 0.9
		newEvidence = append(newEvidence, fmt.Sprintf("podSnapshot.exitCode=%d", exitCode))
		if podSnapshot.TerminationReason != "" {
			newEvidence = append(newEvidence, "podSnapshot.terminationReason="+podSnapshot.TerminationReason)
		}
	} else {
		// If termination reason exists but exit code is non-zero, medium confidence
		newConfidence = 0.7
		newEvidence = append(newEvidence,
			fmt.Sprintf("podSnapshot.exitCode=%d", exitCode),
			"podSnapshot.terminationReason="+podSnapshot.TerminationReason)
	}
	return
}

// checkCrashLogKeyLines checks key lines for crash indicators.
func checkCrashLogKeyLines(
	keyLines []string,
	confidence float64,
	evidence []string,
) (newConfidence float64, newEvidence []string) {
	newConfidence = confidence
	newEvidence = evidence
	for _, keyLine := range keyLines {
		if !containsCrashKeywords(keyLine) {
			continue
		}

		lineLower := toLower(keyLine)
		updatedConfidence, ev := checkCrashKeyLinePatterns(keyLine, lineLower, newConfidence)
		if updatedConfidence > newConfidence {
			newConfidence = updatedConfidence
			newEvidence = append(newEvidence, ev)
		}
	}
	return
}

// checkCrashKeyLinePatterns checks a key line for crash patterns.
func checkCrashKeyLinePatterns(
	keyLine, lineLower string,
	currentConfidence float64,
) (confidence float64, evidence string) {
	confidence = currentConfidence
	evidence = ""
	// High confidence: explicit crash indicators
	if contains(lineLower, "panic") || contains(lineLower, "fatal") {
		confidence = maxConfidence(currentConfidence, 0.95)
		evidence = "logSummary.keyLines:" + keyLine
		return
	}
	if contains(lineLower, "stack trace") || contains(lineLower, "traceback") || contains(lineLower, "backtrace") {
		confidence = maxConfidence(currentConfidence, 0.9)
		evidence = "logSummary.keyLines:" + keyLine
		return
	}
	if contains(lineLower, "exception") && contains(lineLower, "unhandled") {
		confidence = maxConfidence(currentConfidence, 0.9)
		evidence = "logSummary.keyLines:" + keyLine
		return
	}
	if contains(lineLower, "crash") || contains(lineLower, "crashed") {
		confidence = maxConfidence(currentConfidence, 0.85)
		evidence = "logSummary.keyLines:" + keyLine
		return
	}
	return
}

// checkCrashLogExcerpts checks log excerpts for crash patterns.
func checkCrashLogExcerpts(
	excerpts []v1alpha1.LogExcerpt,
	confidence float64,
	evidence []string,
) (newConfidence float64, newEvidence []string) {
	newConfidence = confidence
	newEvidence = evidence
	for i, excerpt := range excerpts {
		if !containsCrashKeywords(excerpt.Content) {
			continue
		}

		contentLower := toLower(excerpt.Content)
		if contains(contentLower, "panic") || contains(contentLower, "fatal") || contains(contentLower, "stack trace") {
			if newConfidence < 0.85 {
				newConfidence = 0.85
			}
			newEvidence = append(newEvidence, fmt.Sprintf("logSummary.excerpts[%d]:content", i))
		}
	}
	return
}

// containsCrashKeywords checks if a string contains crash-related keywords.
func containsCrashKeywords(s string) bool {
	keywords := []string{
		"panic",
		"Panic",
		"fatal",
		"Fatal",
		"FATAL",
		"stack trace",
		"Stack trace",
		"StackTrace",
		"traceback",
		"Traceback",
		"backtrace",
		"Backtrace",
		"exception",
		"Exception",
		"unhandled exception",
		"crash",
		"Crash",
		"crashed",
		"Crashed",
		"runtime error",
		"RuntimeError",
	}
	sLower := toLower(s)
	for _, keyword := range keywords {
		if contains(sLower, toLower(keyword)) {
			return true
		}
	}
	return false
}
