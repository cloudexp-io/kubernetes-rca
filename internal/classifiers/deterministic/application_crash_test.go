package deterministic

import (
	"testing"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

func TestClassifyApplicationCrash(t *testing.T) {
	exitCode1 := int32(1)
	exitCode2 := int32(2)
	exitCode137 := int32(137) // OOMKilled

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
			name: "exit code 1 with no termination reason",
			podSnapshot: &v1alpha1.PodSnapshot{
				ExitCode:          &exitCode1,
				TerminationReason: "",
			},
			wantCategory:   "ApplicationCrash",
			wantConfidence: 0.9,
			wantSeverity:   "Critical",
			wantEvidence:   []string{"podSnapshot.exitCode=1"},
		},
		{
			name: "exit code 1 with Error termination reason",
			podSnapshot: &v1alpha1.PodSnapshot{
				ExitCode:          &exitCode1,
				TerminationReason: "Error",
			},
			wantCategory:   "ApplicationCrash",
			wantConfidence: 0.9,
			wantSeverity:   "Critical",
			wantEvidence:   []string{"podSnapshot.exitCode=1"},
		},
		{
			name: "exit code 2 with other termination reason",
			podSnapshot: &v1alpha1.PodSnapshot{
				ExitCode:          &exitCode2,
				TerminationReason: "Completed",
			},
			wantCategory:   "ApplicationCrash",
			wantConfidence: 0.7,
			wantSeverity:   "Warning",
		},
		{
			name: "panic in key lines",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"panic: runtime error: index out of range",
				},
			},
			wantCategory:   "ApplicationCrash",
			wantConfidence: 0.95,
			wantSeverity:   "Critical",
			wantEvidence:   []string{"logSummary.keyLines:panic: runtime error: index out of range"},
		},
		{
			name: "fatal error in key lines",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"FATAL: application error occurred",
				},
			},
			wantCategory:   "ApplicationCrash",
			wantConfidence: 0.95,
			wantSeverity:   "Critical",
		},
		{
			name: "stack trace in key lines",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"Stack trace: at main.main()",
				},
			},
			wantCategory:   "ApplicationCrash",
			wantConfidence: 0.9,
			wantSeverity:   "Critical",
		},
		{
			name: "unhandled exception",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"ERROR: unhandled exception: NullPointerException",
				},
			},
			wantCategory:   "ApplicationCrash",
			wantConfidence: 0.9,
			wantSeverity:   "Critical",
		},
		{
			name: "crash keyword in key lines",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"ERROR: application crashed",
				},
			},
			wantCategory:   "ApplicationCrash",
			wantConfidence: 0.85,
			wantSeverity:   "Warning", // 0.85 < 0.9 so Warning
		},
		{
			name: "exit code + panic in logs",
			podSnapshot: &v1alpha1.PodSnapshot{
				ExitCode:          &exitCode1,
				TerminationReason: "",
			},
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"panic: runtime error",
				},
			},
			wantCategory:   "ApplicationCrash",
			wantConfidence: 0.95,
			wantSeverity:   "Critical",
		},
		{
			name: "panic in log excerpts",
			logSummary: &v1alpha1.LogSummary{
				Excerpts: []v1alpha1.LogExcerpt{
					{
						Content: "panic: fatal error occurred",
					},
				},
			},
			wantCategory:   "ApplicationCrash",
			wantConfidence: 0.85,
			wantSeverity:   "Warning", // 0.85 < 0.9 so Warning
		},
		{
			name: "OOMKilled excluded (exit code 137)",
			podSnapshot: &v1alpha1.PodSnapshot{
				ExitCode:          &exitCode137,
				TerminationReason: "",
			},
			wantCategory: "",
		},
		{
			name: "normal termination (exit code 0) excluded",
			podSnapshot: &v1alpha1.PodSnapshot{
				ExitCode: func() *int32 { v := int32(0); return &v }(),
			},
			wantCategory: "",
		},
		{
			name: "exit code without crash logs",
			podSnapshot: &v1alpha1.PodSnapshot{
				ExitCode:          &exitCode1,
				TerminationReason: "",
			},
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"INFO: normal operation",
				},
			},
			wantCategory:   "ApplicationCrash",
			wantConfidence: 0.9,
			wantSeverity:   "Critical",
		},
		{
			name: "insufficient evidence - no exit code or crash logs",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"INFO: application started",
				},
			},
			wantCategory: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifyApplicationCrash(tt.podSnapshot, tt.eventSummary, tt.logSummary)

			if tt.wantCategory == "" {
				if got != nil {
					t.Errorf("ClassifyApplicationCrash() = %v, want nil", got)
				}
				return
			}

			if got == nil {
				t.Fatalf("ClassifyApplicationCrash() = nil, want category %q", tt.wantCategory)
			}

			if got.Category != tt.wantCategory {
				t.Errorf("ClassifyApplicationCrash() category = %q, want %q", got.Category, tt.wantCategory)
			}

			if got.Confidence != tt.wantConfidence {
				t.Errorf("ClassifyApplicationCrash() confidence = %v, want %v", got.Confidence, tt.wantConfidence)
			}

			if got.Severity != tt.wantSeverity {
				t.Errorf("ClassifyApplicationCrash() severity = %q, want %q", got.Severity, tt.wantSeverity)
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
						t.Errorf("ClassifyApplicationCrash() missing expected evidence: %q, got: %v", wantEv, got.PrimaryEvidence)
					}
				}
			}

			if len(got.PrimaryEvidence) == 0 {
				t.Error("ClassifyApplicationCrash() should have at least one evidence item")
			}
		})
	}
}
