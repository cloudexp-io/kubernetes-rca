package worker

import (
	"testing"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

func TestNotificationFingerprint(t *testing.T) {
	baseIncident := createTestIncidentForFingerprint(v1alpha1.IncidentStateAnalyzed, "OOMKilled", "Critical", 0.95)
	baseFingerprint := NotificationFingerprint(baseIncident)

	// Verify base fingerprint is stable
	if fp2 := NotificationFingerprint(baseIncident); baseFingerprint != fp2 {
		t.Errorf("NotificationFingerprint is not deterministic: got %s, want %s", fp2, baseFingerprint)
	}

	tests := []struct {
		name     string
		incident *v1alpha1.Incident
		wantSame bool
	}{
		{name: "same state and classification produce same fingerprint", incident: baseIncident, wantSame: true},
		{name: "different state produces different fingerprint", incident: createTestIncidentForFingerprint(v1alpha1.IncidentStatePending, "OOMKilled", "Critical", 0.95), wantSame: false},
		{name: "different category produces different fingerprint", incident: createTestIncidentForFingerprint(v1alpha1.IncidentStateAnalyzed, "ProbeFailure", "Critical", 0.95), wantSame: false},
		{name: "different severity produces different fingerprint", incident: createTestIncidentForFingerprint(v1alpha1.IncidentStateAnalyzed, "OOMKilled", "Warning", 0.95), wantSame: false},
		{name: "nil classification produces fingerprint", incident: &v1alpha1.Incident{Status: v1alpha1.IncidentStatus{Summary: v1alpha1.IncidentSummary{State: v1alpha1.IncidentStateAnalyzed}, Classification: nil}}, wantSame: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fingerprint := NotificationFingerprint(tt.incident)
			if fingerprint == "" {
				t.Error("NotificationFingerprint returned empty string")
			}
			verifyFingerprintMatch(t, fingerprint, baseFingerprint, tt.wantSame)
		})
	}
}

// createTestIncidentForFingerprint creates a test incident for fingerprint testing.
func createTestIncidentForFingerprint(state v1alpha1.IncidentState, category, severity string, confidence float64) *v1alpha1.Incident {
	return &v1alpha1.Incident{
		Status: v1alpha1.IncidentStatus{
			Summary: v1alpha1.IncidentSummary{State: state},
			Classification: &v1alpha1.IncidentClassification{
				Category: category, Severity: severity, Confidence: confidence,
			},
		},
	}
}

// verifyFingerprintMatch verifies that fingerprint matches or differs from base.
func verifyFingerprintMatch(t *testing.T, fingerprint, baseFingerprint string, wantSame bool) {
	t.Helper()
	if wantSame {
		if fingerprint != baseFingerprint {
			t.Errorf("NotificationFingerprint() = %s, want %s (same as base)", fingerprint, baseFingerprint)
		}
	} else {
		if fingerprint == baseFingerprint {
			t.Errorf("NotificationFingerprint() = %s, should differ from base %s", fingerprint, baseFingerprint)
		}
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
		{name: "notification found with matching fingerprint", incident: createTestIncidentWithNotification("slack", "#alerts", fingerprint, v1alpha1.NotificationStatusSuccess), notifier: "slack", target: "#alerts", fp: fingerprint, wantFound: true},
		{name: "notification found with fingerprint in combined ExternalID", incident: createTestIncidentWithNotification("slack", "#alerts", "thread-ts:123456|fp:"+fingerprint, v1alpha1.NotificationStatusSuccess), notifier: "slack", target: "#alerts", fp: fingerprint, wantFound: true},
		{name: "notification not found - wrong notifier", incident: createTestIncidentWithNotification("pagerduty", "#alerts", fingerprint, v1alpha1.NotificationStatusSuccess), notifier: "slack", target: "#alerts", fp: fingerprint, wantFound: false},
		{name: "notification not found - wrong target", incident: createTestIncidentWithNotification("slack", "#other", fingerprint, v1alpha1.NotificationStatusSuccess), notifier: "slack", target: "#alerts", fp: fingerprint, wantFound: false},
		{name: "notification not found - failed status", incident: createTestIncidentWithNotification("slack", "#alerts", fingerprint, v1alpha1.NotificationStatusFailure), notifier: "slack", target: "#alerts", fp: fingerprint, wantFound: false},
		{name: "notification not found - different fingerprint", incident: createTestIncidentWithNotification("slack", "#alerts", "different-fingerprint", v1alpha1.NotificationStatusSuccess), notifier: "slack", target: "#alerts", fp: fingerprint, wantFound: false},
		{name: "notification not found - empty notifications", incident: &v1alpha1.Incident{Status: v1alpha1.IncidentStatus{Notifications: nil}}, notifier: "slack", target: "#alerts", fp: fingerprint, wantFound: false},
		{name: "notification not found - empty fingerprint", incident: createTestIncidentWithNotification("slack", "#alerts", fingerprint, v1alpha1.NotificationStatusSuccess), notifier: "slack", target: "#alerts", fp: "", wantFound: false},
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

// createTestIncidentWithNotification creates a test incident with a notification.
func createTestIncidentWithNotification(notifier, target, externalID string, status v1alpha1.NotificationDeliveryStatus) *v1alpha1.Incident {
	return &v1alpha1.Incident{
		Status: v1alpha1.IncidentStatus{
			Notifications: []v1alpha1.NotificationDelivery{
				{NotifierType: notifier, Target: target, ExternalID: externalID, Status: status},
			},
		},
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
			wantKey:  "rca.cloudexp.io/notification-fp-slack-#alerts",
		},
		{
			name:     "pagerduty notifier",
			notifier: "pagerduty",
			target:   "service-123",
			wantKey:  "rca.cloudexp.io/notification-fp-pagerduty-service-123",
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
