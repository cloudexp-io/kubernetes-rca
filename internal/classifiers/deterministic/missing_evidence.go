package deterministic

import (
	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// MissingEvidenceSummary summarizes what evidence is missing from an evidence snapshot.
type MissingEvidenceSummary struct {
	Limitations    []string
	MissingLogs    bool
	MissingEvents  bool
	MissingPodInfo bool
	MissingMetrics bool
}

// DetectMissingEvidence analyzes an evidence snapshot and identifies missing critical evidence.
// Returns a summary of missing evidence and limitations.
func DetectMissingEvidence(evidence *v1alpha1.EvidenceSnapshot) MissingEvidenceSummary {
	summary := MissingEvidenceSummary{
		Limitations: []string{},
	}

	if evidence == nil {
		summary.MissingPodInfo = true
		summary.MissingEvents = true
		summary.MissingLogs = true
		summary.MissingMetrics = true
		summary.Limitations = append(summary.Limitations, "no evidence snapshot available")
		return summary
	}

	// Check for missing pod snapshot
	if evidence.PodSnapshot == nil {
		summary.MissingPodInfo = true
		summary.Limitations = append(summary.Limitations,
			"pod snapshot not available - cannot determine termination reason or exit code")
	} else if evidence.PodSnapshot.TerminationReason == "" && evidence.PodSnapshot.ExitCode == nil {
		// Check if pod snapshot has minimal information
		summary.Limitations = append(summary.Limitations,
			"pod snapshot missing termination reason and exit code")
	}

	// Check for missing events
	if evidence.EventSummary == nil {
		summary.MissingEvents = true
		summary.Limitations = append(summary.Limitations,
			"Kubernetes events not available - cannot detect cluster-level actions or probe failures")
	} else if len(evidence.EventSummary.Events) == 0 {
		summary.MissingEvents = true
		summary.Limitations = append(summary.Limitations,
			"no Kubernetes events found - may indicate rapid failure or event retention issues")
	}

	// Check for missing logs
	if evidence.LogSummary == nil {
		summary.MissingLogs = true
		summary.Limitations = append(summary.Limitations,
			"application logs not available - cannot detect application-level failures or error messages")
	} else {
		hasLogContent := false
		if len(evidence.LogSummary.Excerpts) > 0 {
			for _, excerpt := range evidence.LogSummary.Excerpts {
				if excerpt.Content != "" {
					hasLogContent = true
					break
				}
			}
		}
		if !hasLogContent && len(evidence.LogSummary.KeyLines) == 0 {
			summary.MissingLogs = true
			summary.Limitations = append(summary.Limitations,
				"logs collected but contain no content - may indicate log retention or collection timing issues")
		}
	}

	// Check for missing metrics (resource snapshot)
	if evidence.ResourceSnapshot == nil {
		summary.MissingMetrics = true
		summary.Limitations = append(summary.Limitations,
			"resource usage metrics not available - cannot correlate failures with resource pressure")
	}

	return summary
}

// ClassifyUnknownWithLimitations creates an Unknown classification with explicit limitations
// based on missing evidence. Returns lower confidence when critical evidence is missing.
func ClassifyUnknownWithLimitations(evidence *v1alpha1.EvidenceSnapshot) *v1alpha1.IncidentClassification {
	missing := DetectMissingEvidence(evidence)

	// Base confidence starts lower when evidence is missing
	confidence := 0.5
	evidenceList := []string{}

	// Lower confidence further based on what's missing
	if missing.MissingPodInfo {
		confidence = 0.3 // Very low - can't determine basic failure reason
	} else if missing.MissingEvents && missing.MissingLogs {
		confidence = 0.35 // Very low - missing both events and logs
	} else if missing.MissingEvents {
		confidence = 0.4 // Low - missing events reduces ability to detect cluster-level issues
	} else if missing.MissingLogs {
		confidence = 0.4 // Low - missing logs reduces ability to detect application-level issues
	}

	// Add limitations to evidence list
	if len(missing.Limitations) > 0 {
		for _, limitation := range missing.Limitations {
			evidenceList = append(evidenceList, "limitation: "+limitation)
		}
	} else {
		evidenceList = append(evidenceList, "insufficient evidence for deterministic classification")
	}

	// Add summary of missing evidence
	if missing.MissingPodInfo {
		evidenceList = append(evidenceList, "missing: pod snapshot")
	}
	if missing.MissingEvents {
		evidenceList = append(evidenceList, "missing: Kubernetes events")
	}
	if missing.MissingLogs {
		evidenceList = append(evidenceList, "missing: application logs")
	}
	if missing.MissingMetrics {
		evidenceList = append(evidenceList, "missing: resource metrics")
	}

	// Limit evidence to top 10 items
	if len(evidenceList) > 10 {
		evidenceList = evidenceList[:10]
	}

	return &v1alpha1.IncidentClassification{
		Category:        "Unknown",
		Severity:        "Warning",
		Confidence:      confidence,
		PrimaryEvidence: evidenceList,
	}
}
