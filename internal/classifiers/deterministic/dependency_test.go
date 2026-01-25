package deterministic

import (
	"testing"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

func TestClassifyDependencyUnavailable(t *testing.T) {
	tests := []struct {
		name           string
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
			name: "connection refused in key lines",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"ERROR: connection refused to database service",
				},
			},
			wantCategory:   "DependencyUnavailable",
			wantConfidence: 0.85,
			wantSeverity:   "Critical",
			wantEvidence:   []string{"logSummary.keyLines:ERROR: connection refused to database service"},
		},
		{
			name: "connection reset in key lines",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"ERROR: connection reset by peer",
				},
			},
			wantCategory:   "DependencyUnavailable",
			wantConfidence: 0.85,
			wantSeverity:   "Critical",
		},
		{
			name: "DNS failure in key lines",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"ERROR: DNS resolution failed for service.example.com",
				},
			},
			wantCategory:   "DependencyUnavailable",
			wantConfidence: 0.85,
			wantSeverity:   "Critical",
		},
		{
			name: "no such host error",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"ERROR: no such host: database.example.com",
				},
			},
			wantCategory:   "DependencyUnavailable",
			wantConfidence: 0.85,
			wantSeverity:   "Critical",
		},
		{
			name: "timeout to service",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"ERROR: timeout connecting to service:8080",
				},
			},
			wantCategory:   "DependencyUnavailable",
			wantConfidence: 0.8,
			wantSeverity:   "Warning",
		},
		{
			name: "service unavailable (503)",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"ERROR: HTTP 503 Service Unavailable",
				},
			},
			wantCategory:   "DependencyUnavailable",
			wantConfidence: 0.75,
			wantSeverity:   "Warning",
		},
		{
			name: "connection error in log excerpts",
			logSummary: &v1alpha1.LogSummary{
				Excerpts: []v1alpha1.LogExcerpt{
					{
						Content: "ERROR: connection refused to upstream service",
					},
				},
			},
			wantCategory:   "DependencyUnavailable",
			wantConfidence: 0.8,
			wantSeverity:   "Warning",
		},
		{
			name: "network-related event",
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "Failed",
						Message: "Failed to connect to service",
					},
				},
			},
			wantCategory:   "DependencyUnavailable",
			wantConfidence: 0.75,
			wantSeverity:   "Warning",
		},
		{
			name: "unreachable in event message",
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "Warning",
						Message: "Service is unreachable",
					},
				},
			},
			wantCategory:   "DependencyUnavailable",
			wantConfidence: 0.7,
			wantSeverity:   "Warning",
		},
		{
			name: "multiple evidence sources",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"ERROR: connection refused",
				},
			},
			eventSummary: &v1alpha1.EventSummary{
				Events: []v1alpha1.EventEntry{
					{
						Reason:  "Failed",
						Message: "Network connection failed",
					},
				},
			},
			wantCategory:   "DependencyUnavailable",
			wantConfidence: 0.85,
			wantSeverity:   "Critical",
		},
		{
			name: "insufficient evidence",
			logSummary: &v1alpha1.LogSummary{
				KeyLines: []string{
					"INFO: connection established",
				},
			},
			wantCategory: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifyDependencyUnavailable(tt.eventSummary, tt.logSummary)

			if tt.wantCategory == "" {
				if got != nil {
					t.Errorf("ClassifyDependencyUnavailable() = %v, want nil", got)
				}
				return
			}

			if got == nil {
				t.Fatalf("ClassifyDependencyUnavailable() = nil, want category %q", tt.wantCategory)
			}

			if got.Category != tt.wantCategory {
				t.Errorf("ClassifyDependencyUnavailable() category = %q, want %q", got.Category, tt.wantCategory)
			}

			if got.Confidence != tt.wantConfidence {
				t.Errorf("ClassifyDependencyUnavailable() confidence = %v, want %v", got.Confidence, tt.wantConfidence)
			}

			if got.Severity != tt.wantSeverity {
				t.Errorf("ClassifyDependencyUnavailable() severity = %q, want %q", got.Severity, tt.wantSeverity)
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
						t.Errorf("ClassifyDependencyUnavailable() missing expected evidence: %q, got: %v", wantEv, got.PrimaryEvidence)
					}
				}
			}

			if len(got.PrimaryEvidence) == 0 {
				t.Error("ClassifyDependencyUnavailable() should have at least one evidence item")
			}
		})
	}
}
