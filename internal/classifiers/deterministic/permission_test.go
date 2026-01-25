package deterministic

import (
	"testing"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

func TestClassifyPermissionDenied(t *testing.T) {
	tests := []struct {
		name           string
		podSnapshot    *v1alpha1.PodSnapshot
		eventSummary   *v1alpha1.EventSummary
		logSummary     *v1alpha1.LogSummary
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
			name: "Forbidden event - high confidence",
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "Failed",
						Message: "Forbidden: cannot access resource",
					},
				},
			},
			wantCategory:   "PermissionDenied",
			wantConfidence: 1.0,
			wantSeverity:   "Critical",
			wantEvidence:   []string{"eventSummary.events:reason=Failed:message=Forbidden: cannot access resource"},
		},
		{
			name: "403 in key lines",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"ERROR: HTTP 403 Forbidden",
				},
			},
			wantCategory:   "PermissionDenied",
			wantConfidence: 0.85,
			wantSeverity:   "Warning", // 0.85 < 0.9 so Warning
			wantEvidence:   []string{"logSummary.keyLines:ERROR: HTTP 403 Forbidden"},
		},
		{
			name: "unauthorized in logs",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"ERROR: unauthorized access attempted",
				},
			},
			wantCategory:   "PermissionDenied",
			wantConfidence: 0.8,
			wantSeverity:   "Warning",
			wantEvidence:   []string{"logSummary.keyLines:ERROR: unauthorized access attempted"},
		},
		{
			name: "ServiceAccount error",
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "Failed",
						Message: "ServiceAccount not found: default",
					},
				},
			},
			wantCategory:   "PermissionDenied",
			wantConfidence: 0.9,
			wantSeverity:   "Critical",
			wantEvidence:   []string{"eventSummary.events:reason=Failed:message=ServiceAccount not found: default"},
		},
		{
			name: "CreateContainerConfigError with permission signals",
			podSnapshot: &v1alpha1.PodSnapshot{
				TerminationReason: "CreateContainerConfigError",
			},
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"ERROR: permission denied",
				},
			},
			wantCategory:   "PermissionDenied",
			wantConfidence: 0.9,
			wantSeverity:   "Critical",
		},
		{
			name: "multiple evidence sources",
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "Warning",
						Message: "Forbidden access",
					},
				},
			},
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"ERROR: 403 Forbidden",
				},
			},
			wantCategory:   "PermissionDenied",
			wantConfidence: 1.0,
			wantSeverity:   "Critical",
		},
		{
			name: "insufficient evidence - permission keyword only",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"INFO: checking permissions",
				},
			},
			wantCategory: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifyPermissionDenied(tt.podSnapshot, tt.eventSummary, tt.logSummary)

			if tt.wantCategory == "" {
				if got != nil {
					t.Errorf("ClassifyPermissionDenied() = %v, want nil", got)
				}
				return
			}

			if got == nil {
				t.Fatalf("ClassifyPermissionDenied() = nil, want category %q", tt.wantCategory)
			}

			if got.Category != tt.wantCategory {
				t.Errorf("ClassifyPermissionDenied() category = %q, want %q", got.Category, tt.wantCategory)
			}

			if got.Confidence != tt.wantConfidence {
				t.Errorf("ClassifyPermissionDenied() confidence = %v, want %v", got.Confidence, tt.wantConfidence)
			}

			if got.Severity != tt.wantSeverity {
				t.Errorf("ClassifyPermissionDenied() severity = %q, want %q", got.Severity, tt.wantSeverity)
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
					if !found && len(tt.wantEvidence) == 1 {
						// If we only want one evidence, check if it's in the result
						for _, gotEv := range got.PrimaryEvidence {
							if contains(gotEv, wantEv) || contains(wantEv, gotEv) {
								found = true
								break
							}
						}
					}
					if !found {
						t.Errorf("ClassifyPermissionDenied() missing expected evidence: %q, got: %v", wantEv, got.PrimaryEvidence)
					}
				}
			}

			if len(got.PrimaryEvidence) == 0 {
				t.Error("ClassifyPermissionDenied() should have at least one evidence item")
			}

			if len(got.PrimaryEvidence) > 10 {
				t.Errorf("ClassifyPermissionDenied() evidence count = %d, want <= 10", len(got.PrimaryEvidence))
			}
		})
	}
}
