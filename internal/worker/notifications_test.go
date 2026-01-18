package worker

import (
	"testing"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
)

func TestNotificationFingerprint(t *testing.T) {
	tests := []struct {
		name     string
		incident *v1alpha1.Incident
		wantSame bool // Whether fingerprints should be same
	}{
		{
			name: "same state and classification produce same fingerprint",
			incident: &v1alpha1.Incident{
				Status: v1alpha1.IncidentStatus{
					Summary: v1alpha1.IncidentSummary{
						State: v1alpha1.IncidentStateAnalyzed,
					},
					Classification: &v1alpha1.IncidentClassification{
						Category:   "OOMKilled",
						Severity:   "Critical",
						Confidence: 0.95,
					},
				},
			},
			wantSame: true,
		},
		{
			name: "different state produces different fingerprint",
			incident: &v1alpha1.Incident{
				Status: v1alpha1.IncidentStatus{
					Summary: v1alpha1.IncidentSummary{
						State: v1alpha1.IncidentStatePending,
					},
					Classification: &v1alpha1.IncidentClassification{
						Category:   "OOMKilled",
						Severity:   "Critical",
						Confidence: 0.95,
					},
				},
			},
			wantSame: false,
		},
		{
			name: "different category produces different fingerprint",
			incident: &v1alpha1.Incident{
				Status: v1alpha1.IncidentStatus{
					Summary: v1alpha1.IncidentSummary{
						State: v1alpha1.IncidentStateAnalyzed,
					},
					Classification: &v1alpha1.IncidentClassification{
						Category:   "ProbeFailure",
						Severity:   "Critical",
						Confidence: 0.95,
					},
				},
			},
			wantSame: false,
		},
		{
			name: "different severity produces different fingerprint",
			incident: &v1alpha1.Incident{
				Status: v1alpha1.IncidentStatus{
					Summary: v1alpha1.IncidentSummary{
						State: v1alpha1.IncidentStateAnalyzed,
					},
					Classification: &v1alpha1.IncidentClassification{
						Category:   "OOMKilled",
						Severity:   "Warning",
						Confidence: 0.95,
					},
				},
			},
			wantSame: false,
		},
		{
			name: "nil classification produces fingerprint",
			incident: &v1alpha1.Incident{
				Status: v1alpha1.IncidentStatus{
					Summary: v1alpha1.IncidentSummary{
						State: v1alpha1.IncidentStateAnalyzed,
					},
					Classification: nil,
				},
			},
			wantSame: false,
		},
	}

	// Test that same inputs produce same fingerprint
	baseIncident := &v1alpha1.Incident{
		Status: v1alpha1.IncidentStatus{
			Summary: v1alpha1.IncidentSummary{
				State: v1alpha1.IncidentStateAnalyzed,
			},
			Classification: &v1alpha1.IncidentClassification{
				Category:   "OOMKilled",
				Severity:   "Critical",
				Confidence: 0.95,
			},
		},
	}
	baseFingerprint := NotificationFingerprint(baseIncident)

	// Verify base fingerprint is stable
	fp2 := NotificationFingerprint(baseIncident)
	if baseFingerprint != fp2 {
		t.Errorf("NotificationFingerprint is not deterministic: got %s, want %s", fp2, baseFingerprint)
	}

	// Test each case
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fingerprint := NotificationFingerprint(tt.incident)
			if fingerprint == "" {
				t.Error("NotificationFingerprint returned empty string")
			}

			if tt.wantSame {
				if fingerprint != baseFingerprint {
					t.Errorf("NotificationFingerprint() = %s, want %s (same as base)", fingerprint, baseFingerprint)
				}
			} else {
				if fingerprint == baseFingerprint {
					t.Errorf("NotificationFingerprint() = %s, should differ from base %s", fingerprint, baseFingerprint)
				}
			}
		})
	}
}

func TestHasNotificationForFingerprint(t *testing.T) {
	fingerprint := "abc123def456"

	tests := []struct {
		name      string
		incident  *v1alpha1.Incident
		notifier  string
		target    string
		fp        string
		wantFound bool
	}{
		{
			name: "notification found with matching fingerprint",
			incident: &v1alpha1.Incident{
				Status: v1alpha1.IncidentStatus{
					Notifications: []v1alpha1.NotificationDelivery{
						{
							NotifierType: "slack",
							Target:       "#alerts",
							ExternalID:   fingerprint,
							Status:       v1alpha1.NotificationStatusSuccess,
						},
					},
				},
			},
			notifier:  "slack",
			target:    "#alerts",
			fp:        fingerprint,
			wantFound: true,
		},
		{
			name: "notification found with fingerprint in combined ExternalID",
			incident: &v1alpha1.Incident{
				Status: v1alpha1.IncidentStatus{
					Notifications: []v1alpha1.NotificationDelivery{
						{
							NotifierType: "slack",
							Target:       "#alerts",
							ExternalID:   "thread-ts:123456|fp:" + fingerprint,
							Status:       v1alpha1.NotificationStatusSuccess,
						},
					},
				},
			},
			notifier:  "slack",
			target:    "#alerts",
			fp:        fingerprint,
			wantFound: true,
		},
		{
			name: "notification not found - wrong notifier",
			incident: &v1alpha1.Incident{
				Status: v1alpha1.IncidentStatus{
					Notifications: []v1alpha1.NotificationDelivery{
						{
							NotifierType: "pagerduty",
							Target:       "#alerts",
							ExternalID:   fingerprint,
							Status:       v1alpha1.NotificationStatusSuccess,
						},
					},
				},
			},
			notifier:  "slack",
			target:    "#alerts",
			fp:        fingerprint,
			wantFound: false,
		},
		{
			name: "notification not found - wrong target",
			incident: &v1alpha1.Incident{
				Status: v1alpha1.IncidentStatus{
					Notifications: []v1alpha1.NotificationDelivery{
						{
							NotifierType: "slack",
							Target:       "#other",
							ExternalID:   fingerprint,
							Status:       v1alpha1.NotificationStatusSuccess,
						},
					},
				},
			},
			notifier:  "slack",
			target:    "#alerts",
			fp:        fingerprint,
			wantFound: false,
		},
		{
			name: "notification not found - failed status",
			incident: &v1alpha1.Incident{
				Status: v1alpha1.IncidentStatus{
					Notifications: []v1alpha1.NotificationDelivery{
						{
							NotifierType: "slack",
							Target:       "#alerts",
							ExternalID:   fingerprint,
							Status:       v1alpha1.NotificationStatusFailure,
						},
					},
				},
			},
			notifier:  "slack",
			target:    "#alerts",
			fp:        fingerprint,
			wantFound: false,
		},
		{
			name: "notification not found - different fingerprint",
			incident: &v1alpha1.Incident{
				Status: v1alpha1.IncidentStatus{
					Notifications: []v1alpha1.NotificationDelivery{
						{
							NotifierType: "slack",
							Target:       "#alerts",
							ExternalID:   "different-fingerprint",
							Status:       v1alpha1.NotificationStatusSuccess,
						},
					},
				},
			},
			notifier:  "slack",
			target:    "#alerts",
			fp:        fingerprint,
			wantFound: false,
		},
		{
			name: "notification not found - empty notifications",
			incident: &v1alpha1.Incident{
				Status: v1alpha1.IncidentStatus{
					Notifications: nil,
				},
			},
			notifier:  "slack",
			target:    "#alerts",
			fp:        fingerprint,
			wantFound: false,
		},
		{
			name: "notification not found - empty fingerprint",
			incident: &v1alpha1.Incident{
				Status: v1alpha1.IncidentStatus{
					Notifications: []v1alpha1.NotificationDelivery{
						{
							NotifierType: "slack",
							Target:       "#alerts",
							ExternalID:   fingerprint,
							Status:       v1alpha1.NotificationStatusSuccess,
						},
					},
				},
			},
			notifier:  "slack",
			target:    "#alerts",
			fp:        "",
			wantFound: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := HasNotificationForFingerprint(tt.incident, tt.notifier, tt.target, tt.fp)
			if got != tt.wantFound {
				t.Errorf("HasNotificationForFingerprint() = %v, want %v", got, tt.wantFound)
			}
		})
	}
}

func TestNotificationFingerprintIdempotency(t *testing.T) {
	// Test that fingerprint is truly stable across multiple calls
	incident := &v1alpha1.Incident{
		Status: v1alpha1.IncidentStatus{
			Summary: v1alpha1.IncidentSummary{
				State: v1alpha1.IncidentStateAnalyzed,
			},
			Classification: &v1alpha1.IncidentClassification{
				Category:   "OOMKilled",
				Severity:   "Critical",
				Confidence: 0.95,
			},
		},
	}

	// Generate fingerprint multiple times
	fp1 := NotificationFingerprint(incident)
	fp2 := NotificationFingerprint(incident)
	fp3 := NotificationFingerprint(incident)

	if fp1 != fp2 || fp2 != fp3 {
		t.Errorf("NotificationFingerprint is not idempotent: got %s, %s, %s", fp1, fp2, fp3)
	}

	// Verify fingerprint length is reasonable (should be 16 hex chars from SHA256)
	if len(fp1) != 16 {
		t.Errorf("NotificationFingerprint length = %d, want 16", len(fp1))
	}
}

func TestNotificationFingerprintKey(t *testing.T) {
	tests := []struct {
		name     string
		notifier string
		target   string
		wantKey  string
	}{
		{
			name:     "standard notifier and target",
			notifier: "slack",
			target:   "#alerts",
			wantKey:  "rca.aimarjs.io/notification-fp-slack-#alerts",
		},
		{
			name:     "pagerduty notifier",
			notifier: "pagerduty",
			target:   "service-123",
			wantKey:  "rca.aimarjs.io/notification-fp-pagerduty-service-123",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NotificationFingerprintKey(tt.notifier, tt.target)
			if got != tt.wantKey {
				t.Errorf("NotificationFingerprintKey(%q, %q) = %q, want %q", tt.notifier, tt.target, got, tt.wantKey)
			}
		})
	}
}
