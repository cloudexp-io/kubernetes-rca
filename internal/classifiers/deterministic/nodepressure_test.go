package deterministic

import (
	"testing"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

func TestClassifyNodePressure(t *testing.T) {
	tests := []struct {
		name           string
		eventSummary   *v1alpha1.EventSummary
		podSnapshot    *v1alpha1.PodSnapshot
		wantCategory   string
		wantConfidence float64
		wantSeverity   string
		wantEvidence   []string
	}{
		{
			name:         "nil inputs",
			wantCategory: "",
		},
		{
			name: "NodeHasMemoryPressure - high confidence",
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "NodeHasMemoryPressure",
						Message: "Node has memory pressure",
					},
				},
			},
			wantCategory:   "NodePressure",
			wantConfidence: 1.0,
			wantSeverity:   "Critical",
			wantEvidence:   []string{"eventSummary.events:reason=NodeHasMemoryPressure"},
		},
		{
			name: "NodeHasDiskPressure - high confidence",
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "NodeHasDiskPressure",
						Message: "Node has disk pressure",
					},
				},
			},
			wantCategory:   "NodePressure",
			wantConfidence: 1.0,
			wantSeverity:   "Critical",
			wantEvidence:   []string{"eventSummary.events:reason=NodeHasDiskPressure"},
		},
		{
			name: "NodeHasPIDPressure - high confidence",
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "NodeHasPIDPressure",
						Message: "Node has PID pressure",
					},
				},
			},
			wantCategory:   "NodePressure",
			wantConfidence: 1.0,
			wantSeverity:   "Critical",
			wantEvidence:   []string{"eventSummary.events:reason=NodeHasPIDPressure"},
		},
		{
			name: "Evicted with memory message",
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "Evicted",
						Message: "Pod was evicted due to memory pressure",
					},
				},
			},
			wantCategory:   "NodePressure",
			wantConfidence: 0.95,
			wantSeverity:   "Critical",
		},
		{
			name: "Evicted without specific message",
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "Evicted",
						Message: "Pod was evicted",
					},
				},
			},
			wantCategory:   "NodePressure",
			wantConfidence: 0.85,
			wantSeverity:   "Warning", // 0.85 < 0.9 so Warning
		},
		{
			name: "FailedScheduling with insufficient resources",
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "FailedScheduling",
						Message: "0/3 nodes are available: 1 Insufficient memory",
					},
				},
			},
			wantCategory:   "NodePressure",
			wantConfidence: 0.9,
			wantSeverity:   "Critical",
		},
		{
			name: "node pressure in message",
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "Warning",
						Message: "Node is experiencing node resource pressure",
					},
				},
			},
			wantCategory:   "NodePressure",
			wantConfidence: 0.8,
			wantSeverity:   "Warning",
		},
		{
			name: "insufficient evidence",
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "Normal",
						Message: "Pod started successfully",
					},
				},
			},
			wantCategory: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifyNodePressure(tt.eventSummary, tt.podSnapshot)

			if tt.wantCategory == "" {
				if got != nil {
					t.Errorf("ClassifyNodePressure() = %v, want nil", got)
				}
				return
			}

			if got == nil {
				t.Fatalf("ClassifyNodePressure() = nil, want category %q", tt.wantCategory)
			}

			if got.Category != tt.wantCategory {
				t.Errorf("ClassifyNodePressure() category = %q, want %q", got.Category, tt.wantCategory)
			}

			if got.Confidence != tt.wantConfidence {
				t.Errorf("ClassifyNodePressure() confidence = %v, want %v", got.Confidence, tt.wantConfidence)
			}

			if got.Severity != tt.wantSeverity {
				t.Errorf("ClassifyNodePressure() severity = %q, want %q", got.Severity, tt.wantSeverity)
			}

			if len(tt.wantEvidence) > 0 {
				found := false
				for _, wantEv := range tt.wantEvidence {
					for _, gotEv := range got.PrimaryEvidence {
						if gotEv == wantEv {
							found = true
							break
						}
					}
					if !found {
						// Try partial match
						for _, gotEv := range got.PrimaryEvidence {
							if contains(gotEv, wantEv) {
								found = true
								break
							}
						}
					}
					if !found {
						t.Errorf("ClassifyNodePressure() missing expected evidence: %q, got: %v", wantEv, got.PrimaryEvidence)
					}
				}
			}

			if len(got.PrimaryEvidence) == 0 {
				t.Error("ClassifyNodePressure() should have at least one evidence item")
			}
		})
	}
}
