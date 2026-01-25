package worker

import (
	"testing"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
	"github.com/cloudexp-io/kubernetes-rca/internal/classifiers/deterministic"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TestMissingEvidenceClassification tests that missing evidence results in
// Unknown category with low confidence and explicit limitations.
func TestMissingEvidenceClassification(t *testing.T) {
	tests := []struct {
		name           string
		evidence       *v1alpha1.EvidenceSnapshot
		wantCategory   string
		wantConfidence float64
		wantLimits     bool
		checkLimits    []string
	}{
		{
			name:           "missing all evidence",
			evidence:       nil,
			wantCategory:   "Unknown",
			wantConfidence: 0.3,
			wantLimits:     true,
			checkLimits:    []string{"missing: pod snapshot", "missing: Kubernetes events", "missing: application logs"},
		},
		{
			name: "missing pod snapshot",
			evidence: &v1alpha1.EvidenceSnapshot{
				EventSummary: &v1alpha1.EventSummary{
					Events: []v1alpha1.EventEntry{
						{Reason: "Warning", Message: "test"},
					},
				},
			},
			wantCategory:   "Unknown",
			wantConfidence: 0.3,
			wantLimits:     true,
			checkLimits:    []string{"missing: pod snapshot"},
		},
		{
			name: "missing events and logs",
			evidence: &v1alpha1.EvidenceSnapshot{
				PodSnapshot: &v1alpha1.PodSnapshot{
					TerminationReason: "Error",
				},
			},
			wantCategory:   "Unknown",
			wantConfidence: 0.35,
			wantLimits:     true,
			checkLimits:    []string{"missing: Kubernetes events", "missing: application logs"},
		},
		{
			name: "missing events only",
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
			wantLimits:     true,
			checkLimits:    []string{"missing: Kubernetes events"},
		},
		{
			name: "missing logs only",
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
			wantLimits:     true,
			checkLimits:    []string{"missing: application logs"},
		},
		{
			name: "deterministic signal overrides missing evidence",
			evidence: &v1alpha1.EvidenceSnapshot{
				PodSnapshot: &v1alpha1.PodSnapshot{
					TerminationReason: "OOMKilled",
				},
				// Missing logs and events intentionally
			},
			wantCategory:   "OOMKilled", // Should be detected despite missing evidence
			wantConfidence: 1.0,
			wantLimits:     false, // Deterministic classification shouldn't include limitations
		},
		{
			name: "exit code 137 without logs - still detectable",
			evidence: &v1alpha1.EvidenceSnapshot{
				PodSnapshot: &v1alpha1.PodSnapshot{
					ExitCode: func() *int32 { v := int32(137); return &v }(),
				},
				// Missing logs intentionally
			},
			wantCategory:   "OOMKilled", // Should be detected despite missing logs
			wantConfidence: 0.9,
			wantLimits:     false,
		},
		{
			name: "ImagePullBackOff without logs - still detectable",
			evidence: &v1alpha1.EvidenceSnapshot{
				PodSnapshot: &v1alpha1.PodSnapshot{
					TerminationReason: "Error",
				},
				EventSummary: &v1alpha1.EventSummary{
					Events: []v1alpha1.EventEntry{
						{Reason: "ImagePullBackOff", Message: "Failed to pull image"},
					},
				},
				// Missing logs intentionally
			},
			wantCategory:   "ImagePullError", // Should be detected despite missing logs
			wantConfidence: 1.0,
			wantLimits:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Simulate the classification logic from analyzer
			var podSnapshot *v1alpha1.PodSnapshot
			var eventSummary *v1alpha1.EventSummary
			var logSummary *v1alpha1.LogSummary

			if tt.evidence != nil {
				podSnapshot = tt.evidence.PodSnapshot
				eventSummary = tt.evidence.EventSummary
				logSummary = tt.evidence.LogSummary
			}

			var classification *v1alpha1.IncidentClassification

			// Run deterministic classification in order (matching analyzer logic)
			classification = deterministic.ClassifyOOMKilled(podSnapshot, eventSummary)

			if classification == nil {
				classification = deterministic.ClassifyImagePullError(eventSummary)
			}

			if classification == nil {
				classification = deterministic.ClassifyMountError(eventSummary)
			}

			if classification == nil {
				classification = deterministic.ClassifyProbeFailure(podSnapshot, eventSummary)
			}

			if classification == nil {
				classification = deterministic.ClassifyPermissionDenied(podSnapshot, eventSummary, logSummary)
			}

			if classification == nil {
				classification = deterministic.ClassifyNodePressure(eventSummary, podSnapshot)
			}

			if classification == nil {
				classification = deterministic.ClassifyApplicationCrash(podSnapshot, eventSummary, logSummary)
			}

			if classification == nil {
				classification = deterministic.ClassifyDependencyUnavailable(eventSummary, logSummary)
			}

			// If no deterministic classification, use Unknown with limitations
			if classification == nil {
				classification = deterministic.ClassifyUnknownWithLimitations(tt.evidence)
			}

			if classification == nil {
				t.Fatalf("Classification should not be nil")
			}

			classification.Timestamp = metav1.Now()

			if classification.Category != tt.wantCategory {
				t.Errorf("Classification category = %q, want %q", classification.Category, tt.wantCategory)
			}

			if classification.Confidence != tt.wantConfidence {
				t.Errorf("Classification confidence = %v, want %v", classification.Confidence, tt.wantConfidence)
			}

			if tt.wantLimits {
				// Check that limitations are included
				hasLimits := false
				for _, ev := range classification.PrimaryEvidence {
					if contains(ev, "limitation:") {
						hasLimits = true
						break
					}
				}
				if !hasLimits {
					t.Error("Classification should include limitations when evidence is missing")
				}

				// Check for specific missing evidence indicators
				for _, wantLimit := range tt.checkLimits {
					found := false
					for _, ev := range classification.PrimaryEvidence {
						if contains(ev, wantLimit) {
							found = true
							break
						}
					}
					if !found {
						t.Errorf("Classification missing expected limitation: %q, got: %v", wantLimit, classification.PrimaryEvidence)
					}
				}
			} else {
				// When deterministic signals exist, shouldn't have limitations about missing evidence
				for _, ev := range classification.PrimaryEvidence {
					if contains(ev, "limitation:") || contains(ev, "missing:") {
						t.Errorf("Deterministic classification should not include missing evidence limitations, got: %v", classification.PrimaryEvidence)
						break
					}
				}
			}

			// Verify confidence is appropriate
			if classification.Category == "Unknown" && classification.Confidence >= 0.6 {
				t.Errorf("Unknown classification with missing evidence should have low confidence (< 0.6), got %v", classification.Confidence)
			}
		})
	}
}

// Helper function to check if string contains substring (similar to deterministic package)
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
