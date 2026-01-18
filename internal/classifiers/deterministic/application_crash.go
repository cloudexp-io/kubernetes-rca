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
		exitCode := *podSnapshot.ExitCode
		// Exit code 137 is OOMKilled (handled separately)
		// Exit code 0 is normal termination
		// Other non-zero exit codes indicate application crash
		if exitCode != 0 && exitCode != 137 {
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
		}
	}

	// Check logs for explicit crash indicators (stack traces, panics, fatal errors)
	if logSummary != nil {
		// Check key lines first (they contain errors/panics)
		for _, keyLine := range logSummary.KeyLines {
			if containsCrashKeywords(keyLine) {
				lineLower := toLower(keyLine)

				// High confidence: explicit crash indicators
				if contains(lineLower, "panic") || contains(lineLower, "fatal") {
					if confidence < 0.95 {
						confidence = 0.95
					}
					evidence = append(evidence, "logSummary.keyLines:"+keyLine)
				} else if contains(lineLower, "stack trace") || contains(lineLower, "traceback") || contains(lineLower, "backtrace") {
					if confidence < 0.9 {
						confidence = 0.9
					}
					evidence = append(evidence, "logSummary.keyLines:"+keyLine)
				} else if contains(lineLower, "exception") && contains(lineLower, "unhandled") {
					if confidence < 0.9 {
						confidence = 0.9
					}
					evidence = append(evidence, "logSummary.keyLines:"+keyLine)
				} else if contains(lineLower, "crash") || contains(lineLower, "crashed") {
					if confidence < 0.85 {
						confidence = 0.85
					}
					evidence = append(evidence, "logSummary.keyLines:"+keyLine)
				}
			}
		}

		// Check log excerpts for crash patterns
		for i, excerpt := range logSummary.Excerpts {
			if containsCrashKeywords(excerpt.Content) {
				contentLower := toLower(excerpt.Content)

				if contains(contentLower, "panic") || contains(contentLower, "fatal") || contains(contentLower, "stack trace") {
					if confidence < 0.85 {
						confidence = 0.85
					}
					evidence = append(evidence, "logSummary.excerpts["+fmt.Sprintf("%d", i)+"]:content")
				}
			}
		}
	}

	// Medium confidence: if we have exit code but no explicit crash in logs
	// This indicates app crashed but logs might be missing or truncated
	if confidence >= 0.7 && confidence < 0.9 {
		// Already have exit code evidence, but no explicit crash logs
		// This is still reasonable evidence
	}

	// High confidence: exit code + crash logs
	if confidence >= 0.9 {
		// Excellent evidence combination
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
