package deterministic

import (
	"testing"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

func TestDetectMissingEvidence(t *testing.T) {
	tests := []struct {
		name           string
		evidence       *v1alpha1.EvidenceSnapshot
		wantMissing    MissingEvidenceSummary
		checkLimits    bool
		minLimitations int
	}{
		{name: "nil evidence", evidence: nil, wantMissing: MissingEvidenceSummary{MissingPodInfo: true, MissingEvents: true, MissingLogs: true, MissingMetrics: true}, checkLimits: true, minLimitations: 1},
		{name: "missing pod snapshot", evidence: createEvidenceWithEvents(), wantMissing: MissingEvidenceSummary{MissingPodInfo: true, MissingLogs: true, MissingMetrics: true}, checkLimits: true, minLimitations: 1},
		{name: "missing events", evidence: createEvidenceWithPod(), wantMissing: MissingEvidenceSummary{MissingEvents: true, MissingLogs: true, MissingMetrics: true}, checkLimits: true, minLimitations: 1},
		{name: "empty events", evidence: createEvidenceWithPodAndEmptyEvents(), wantMissing: MissingEvidenceSummary{MissingEvents: true, MissingLogs: true, MissingMetrics: true}, checkLimits: true, minLimitations: 1},
		{name: "missing logs", evidence: createEvidenceWithPodAndEvents(), wantMissing: MissingEvidenceSummary{MissingLogs: true, MissingMetrics: true}, checkLimits: true, minLimitations: 1},
		{name: "empty logs", evidence: createEvidenceWithPodEventsAndEmptyLogs(), wantMissing: MissingEvidenceSummary{MissingLogs: true, MissingMetrics: true}, checkLimits: true, minLimitations: 1},
		{name: "missing metrics only", evidence: createEvidenceWithPodEventsAndLogs(), wantMissing: MissingEvidenceSummary{MissingMetrics: true}, checkLimits: true, minLimitations: 1},
		{name: "pod snapshot without termination info", evidence: createEvidenceWithPodNoTermination(), wantMissing: MissingEvidenceSummary{MissingLogs: true, MissingMetrics: true}, checkLimits: true, minLimitations: 1},
		{name: "complete evidence", evidence: createCompleteEvidence(), wantMissing: MissingEvidenceSummary{}, checkLimits: false, minLimitations: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DetectMissingEvidence(tt.evidence)
			verifyMissingEvidence(t, got, tt.wantMissing, tt.checkLimits, tt.minLimitations)
		})
	}
}

// Helper functions to create test evidence

func createEvidenceWithEvents() *v1alpha1.EvidenceSnapshot {
	return &v1alpha1.EvidenceSnapshot{
		EventSummary: &v1alpha1.EventSummary{Events: []v1alpha1.EventEntry{{Reason: "Warning", Message: "test"}}},
	}
}

func createEvidenceWithPod() *v1alpha1.EvidenceSnapshot {
	return &v1alpha1.EvidenceSnapshot{
		PodSnapshot: &v1alpha1.PodSnapshot{TerminationReason: "Error"},
	}
}

func createEvidenceWithPodAndEmptyEvents() *v1alpha1.EvidenceSnapshot {
	return &v1alpha1.EvidenceSnapshot{
		PodSnapshot:  &v1alpha1.PodSnapshot{TerminationReason: "Error"},
		EventSummary: &v1alpha1.EventSummary{Events: []v1alpha1.EventEntry{}},
	}
}

func createEvidenceWithPodAndEvents() *v1alpha1.EvidenceSnapshot {
	return &v1alpha1.EvidenceSnapshot{
		PodSnapshot:  &v1alpha1.PodSnapshot{TerminationReason: "Error"},
		EventSummary: &v1alpha1.EventSummary{Events: []v1alpha1.EventEntry{{Reason: "Warning", Message: "test"}}},
	}
}

func createEvidenceWithPodEventsAndEmptyLogs() *v1alpha1.EvidenceSnapshot {
	return &v1alpha1.EvidenceSnapshot{
		PodSnapshot:  &v1alpha1.PodSnapshot{TerminationReason: "Error"},
		EventSummary: &v1alpha1.EventSummary{Events: []v1alpha1.EventEntry{{Reason: "Warning", Message: "test"}}},
		LogSummary:   &v1alpha1.LogSummary{Excerpts: []v1alpha1.LogExcerpt{}, KeyLines: []string{}},
	}
}

func createEvidenceWithPodEventsAndLogs() *v1alpha1.EvidenceSnapshot {
	return &v1alpha1.EvidenceSnapshot{
		PodSnapshot:  &v1alpha1.PodSnapshot{TerminationReason: "Error"},
		EventSummary: &v1alpha1.EventSummary{Events: []v1alpha1.EventEntry{{Reason: "Warning", Message: "test"}}},
		LogSummary:   &v1alpha1.LogSummary{KeyLines: []string{"ERROR: something went wrong"}},
	}
}

func createEvidenceWithPodNoTermination() *v1alpha1.EvidenceSnapshot {
	return &v1alpha1.EvidenceSnapshot{
		PodSnapshot:  &v1alpha1.PodSnapshot{},
		EventSummary: &v1alpha1.EventSummary{Events: []v1alpha1.EventEntry{{Reason: "Warning", Message: "test"}}},
	}
}

func createCompleteEvidence() *v1alpha1.EvidenceSnapshot {
	exitCode := int32(1)
	return &v1alpha1.EvidenceSnapshot{
		PodSnapshot:      &v1alpha1.PodSnapshot{TerminationReason: "Error", ExitCode: &exitCode},
		EventSummary:     &v1alpha1.EventSummary{Events: []v1alpha1.EventEntry{{Reason: "Warning", Message: "test"}}},
		LogSummary:       &v1alpha1.LogSummary{KeyLines: []string{"ERROR: something went wrong"}},
		ResourceSnapshot: &v1alpha1.ResourceSnapshot{},
	}
}

// verifyMissingEvidence verifies that missing evidence matches expectations.
func verifyMissingEvidence(t *testing.T, got, want MissingEvidenceSummary, checkLimits bool, minLimitations int) {
	t.Helper()
	if got.MissingPodInfo != want.MissingPodInfo {
		t.Errorf("DetectMissingEvidence() MissingPodInfo = %v, want %v", got.MissingPodInfo, want.MissingPodInfo)
	}
	if got.MissingEvents != want.MissingEvents {
		t.Errorf("DetectMissingEvidence() MissingEvents = %v, want %v", got.MissingEvents, want.MissingEvents)
	}
	if got.MissingLogs != want.MissingLogs {
		t.Errorf("DetectMissingEvidence() MissingLogs = %v, want %v", got.MissingLogs, want.MissingLogs)
	}
	if got.MissingMetrics != want.MissingMetrics {
		t.Errorf("DetectMissingEvidence() MissingMetrics = %v, want %v", got.MissingMetrics, want.MissingMetrics)
	}
	if checkLimits && len(got.Limitations) < minLimitations {
		t.Errorf("DetectMissingEvidence() Limitations count = %d, want >= %d", len(got.Limitations), minLimitations)
	}
}

func TestClassifyUnknownWithLimitations(t *testing.T) {
	tests := []struct {
		name           string
		evidence       *v1alpha1.EvidenceSnapshot
		wantCategory   string
		wantConfidence float64
		wantSeverity   string
		minEvidence    int
		checkLimits    bool
	}{
		{
			name:           "nil evidence - very low confidence",
			evidence:       nil,
			wantCategory:   "Unknown",
			wantConfidence: 0.3,
			wantSeverity:   "Warning",
			minEvidence:    1,
			checkLimits:    true,
		},
		{
			name: "missing pod info - very low confidence",
			evidence: &v1alpha1.EvidenceSnapshot{
				EventSummary: &v1alpha1.EventSummary{
					Events: []v1alpha1.EventEntry{
						{Reason: "Warning", Message: "test"},
					},
				},
			},
			wantCategory:   "Unknown",
			wantConfidence: 0.3,
			wantSeverity:   "Warning",
			minEvidence:    1,
			checkLimits:    true,
		},
		{
			name: "missing events and logs - very low confidence",
			evidence: &v1alpha1.EvidenceSnapshot{
				PodSnapshot: &v1alpha1.PodSnapshot{
					TerminationReason: "Error",
				},
			},
			wantCategory:   "Unknown",
			wantConfidence: 0.35,
			wantSeverity:   "Warning",
			minEvidence:    1,
			checkLimits:    true,
		},
		{
			name: "missing events only - low confidence",
			evidence: &v1alpha1.EvidenceSnapshot{
				PodSnapshot: &v1alpha1.PodSnapshot{
					TerminationReason: "Error",
				},
				LogSummary: &v1alpha1.LogSummary{
					KeyLines: []string{"ERROR: something"},
				},
			},
			wantCategory:   "Unknown",
			wantConfidence: 0.4,
			wantSeverity:   "Warning",
			minEvidence:    1,
			checkLimits:    true,
		},
		{
			name: "missing logs only - low confidence",
			evidence: &v1alpha1.EvidenceSnapshot{
				PodSnapshot: &v1alpha1.PodSnapshot{
					TerminationReason: "Error",
				},
				EventSummary: &v1alpha1.EventSummary{
					Events: []v1alpha1.EventEntry{
						{Reason: "Warning", Message: "test"},
					},
				},
			},
			wantCategory:   "Unknown",
			wantConfidence: 0.4,
			wantSeverity:   "Warning",
			minEvidence:    1,
			checkLimits:    true,
		},
		{
			name: "missing metrics only - medium confidence",
			evidence: &v1alpha1.EvidenceSnapshot{
				PodSnapshot: &v1alpha1.PodSnapshot{
					TerminationReason: "Error",
				},
				EventSummary: &v1alpha1.EventSummary{
					Events: []v1alpha1.EventEntry{
						{Reason: "Warning", Message: "test"},
					},
				},
				LogSummary: &v1alpha1.LogSummary{
					KeyLines: []string{"ERROR: something"},
				},
			},
			wantCategory:   "Unknown",
			wantConfidence: 0.5,
			wantSeverity:   "Warning",
			minEvidence:    1,
			checkLimits:    true,
		},
		{
			name: "complete evidence - medium confidence",
			evidence: &v1alpha1.EvidenceSnapshot{
				PodSnapshot: &v1alpha1.PodSnapshot{
					TerminationReason: "Error",
				},
				EventSummary: &v1alpha1.EventSummary{
					Events: []v1alpha1.EventEntry{
						{Reason: "Warning", Message: "test"},
					},
				},
				LogSummary: &v1alpha1.LogSummary{
					KeyLines: []string{"ERROR: something"},
				},
				ResourceSnapshot: &v1alpha1.ResourceSnapshot{},
			},
			wantCategory:   "Unknown",
			wantConfidence: 0.5,
			wantSeverity:   "Warning",
			minEvidence:    1,
			checkLimits:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifyUnknownWithLimitations(tt.evidence)

			if got == nil {
				t.Fatalf("ClassifyUnknownWithLimitations() = nil, want category %q", tt.wantCategory)
			}

			if got.Category != tt.wantCategory {
				t.Errorf("ClassifyUnknownWithLimitations() category = %q, want %q", got.Category, tt.wantCategory)
			}

			if got.Confidence != tt.wantConfidence {
				t.Errorf("ClassifyUnknownWithLimitations() confidence = %v, want %v", got.Confidence, tt.wantConfidence)
			}

			if got.Severity != tt.wantSeverity {
				t.Errorf("ClassifyUnknownWithLimitations() severity = %q, want %q", got.Severity, tt.wantSeverity)
			}

			if len(got.PrimaryEvidence) < tt.minEvidence {
				t.Errorf("ClassifyUnknownWithLimitations() evidence count = %d, want >= %d", len(got.PrimaryEvidence), tt.minEvidence)
			}

			if tt.checkLimits {
				hasLimitation := false
				for _, ev := range got.PrimaryEvidence {
					if contains(ev, "limitation:") {
						hasLimitation = true
						break
					}
				}
				if !hasLimitation {
					t.Error("ClassifyUnknownWithLimitations() should include at least one limitation in evidence")
				}
			}

			// Check that evidence includes missing items summary
			hasMissingInfo := false
			for _, ev := range got.PrimaryEvidence {
				if contains(ev, "missing:") {
					hasMissingInfo = true
					break
				}
			}
			if tt.checkLimits && !hasMissingInfo {
				t.Error("ClassifyUnknownWithLimitations() should include missing evidence summary")
			}

			// Verify evidence list is bounded
			if len(got.PrimaryEvidence) > 10 {
				t.Errorf("ClassifyUnknownWithLimitations() evidence count = %d, want <= 10", len(got.PrimaryEvidence))
			}
		})
	}
}

// Test that deterministic signals override missing evidence limitations
func TestDeterministicClassificationOverridesMissingEvidence(t *testing.T) {
	// Test that even with missing logs, if we have deterministic signals (e.g., OOMKilled),
	// we get a high-confidence classification, not Unknown with low confidence
	evidence := &v1alpha1.EvidenceSnapshot{
		PodSnapshot: &v1alpha1.PodSnapshot{
			TerminationReason: "OOMKilled",
		},
		// Missing logs and events intentionally
	}

	// OOMKilled should be detected even without logs
	classification := ClassifyOOMKilled(evidence.PodSnapshot, evidence.EventSummary)

	if classification == nil {
		t.Fatal("ClassifyOOMKilled() should return classification even without events")
	}

	if classification.Category != "OOMKilled" {
		t.Errorf("ClassifyOOMKilled() category = %q, want OOMKilled", classification.Category)
	}

	if classification.Confidence < 0.9 {
		t.Errorf("ClassifyOOMKilled() confidence = %v, want >= 0.9", classification.Confidence)
	}

	// Unknown with limitations should only be used when no deterministic classification matches
	unknownClassification := ClassifyUnknownWithLimitations(evidence)
	if unknownClassification.Confidence > classification.Confidence {
		t.Errorf("Unknown classification confidence (%v) should not exceed deterministic classification confidence (%v)",
			unknownClassification.Confidence, classification.Confidence)
	}
}
