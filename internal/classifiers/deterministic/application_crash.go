package deterministic

import (
	"fmt"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
)

const (
	severityWarning = "Warning"
	severityCritical = "Critical"
)

// ClassifyApplicationCrash determines if an incident is due to an application crash.
// Returns classification if detected, nil otherwise.
// Based on FAILURE_PLAYBOOKS.md: non-zero exit codes, stack traces, panics, no Kubernetes-level kill reason.
func ClassifyApplicationCrash(podSnapshot *v1alpha1.PodSnapshot, eventSummary *v1alpha1.EventSummary, logSummary *v1alpha1.LogSummary) *v1alpha1.IncidentClassification {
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
func checkExitCode(podSnapshot *v1alpha1.PodSnapshot, confidence float64, evidence []string) (float64, []string) {
	exitCode := *podSnapshot.ExitCode
	// Exit code 137 is OOMKilled (handled separately)
	// Exit code 0 is normal termination
	// Other non-zero exit codes indicate application crash
	if exitCode == 0 || exitCode == 137 {
		return confidence, evidence
	}

	// Check termination reason - if it's not a Kubernetes kill, it's likely an app crash
	if podSnapshot.TerminationReason == "" || podSnapshot.TerminationReason == "Error" {
		confidence = 0.9
		evidence = append(evidence, fmt.Sprintf("podSnapshot.exitCode=%d", exitCode))
		if podSnapshot.TerminationReason != "" {
			evidence = append(evidence, "podSnapshot.terminationReason="+podSnapshot.TerminationReason)
		}
	} else {
		// If termination reason exists but exit code is non-zero, medium confidence
		confidence = 0.7
		evidence = append(evidence,
			fmt.Sprintf("podSnapshot.exitCode=%d", exitCode),
			"podSnapshot.terminationReason="+podSnapshot.TerminationReason)
	}
	return confidence, evidence
}

// checkCrashLogKeyLines checks key lines for crash indicators.
func checkCrashLogKeyLines(keyLines []string, confidence float64, evidence []string) (float64, []string) {
	for _, keyLine := range keyLines {
		if !containsCrashKeywords(keyLine) {
			continue
		}

		lineLower := toLower(keyLine)
		newConfidence, ev := checkCrashKeyLinePatterns(keyLine, lineLower, confidence)
		if newConfidence > confidence {
			confidence = newConfidence
			evidence = append(evidence, ev)
		}
	}
	return confidence, evidence
}

// checkCrashKeyLinePatterns checks a key line for crash patterns.
func checkCrashKeyLinePatterns(keyLine, lineLower string, currentConfidence float64) (float64, string) {
	// High confidence: explicit crash indicators
	if contains(lineLower, "panic") || contains(lineLower, "fatal") {
		return maxConfidence(currentConfidence, 0.95), "logSummary.keyLines:" + keyLine
	}
	if contains(lineLower, "stack trace") || contains(lineLower, "traceback") || contains(lineLower, "backtrace") {
		return maxConfidence(currentConfidence, 0.9), "logSummary.keyLines:" + keyLine
	}
	if contains(lineLower, "exception") && contains(lineLower, "unhandled") {
		return maxConfidence(currentConfidence, 0.9), "logSummary.keyLines:" + keyLine
	}
	if contains(lineLower, "crash") || contains(lineLower, "crashed") {
		return maxConfidence(currentConfidence, 0.85), "logSummary.keyLines:" + keyLine
	}
	return currentConfidence, ""
}

// checkCrashLogExcerpts checks log excerpts for crash patterns.
func checkCrashLogExcerpts(excerpts []v1alpha1.LogExcerpt, confidence float64, evidence []string) (float64, []string) {
	for i, excerpt := range excerpts {
		if !containsCrashKeywords(excerpt.Content) {
			continue
		}

		contentLower := toLower(excerpt.Content)
		if contains(contentLower, "panic") || contains(contentLower, "fatal") || contains(contentLower, "stack trace") {
			if confidence < 0.85 {
				confidence = 0.85
			}
			evidence = append(evidence, fmt.Sprintf("logSummary.excerpts[%d]:content", i))
		}
	}
	return confidence, evidence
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
