package alertmanager

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/notify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestAlertmanagerNotifier_Notify(t *testing.T) {
	tests := []struct {
		name             string
		incident         *v1alpha1.Incident
		webhookURL       string
		handlerFunc      func(http.ResponseWriter, *http.Request)
		wantSuccess      bool
		wantError        string
		checkFingerprint bool
		checkPayload     func(*testing.T, *alertmanagerWebhookPayload)
	}{
		{
			name:             "successful notification with firing alert",
			incident:         createTestIncident("test-key-123", "Deployment", "test-deployment", "default", "test-container", v1alpha1.IncidentStateAnalyzed, "OOMKilled", "Critical", 0.95),
			webhookURL:       "http://alertmanager:9093/api/v1/alerts",
			handlerFunc:      createFiringAlertHandler(),
			wantSuccess:      true,
			checkFingerprint: true,
			checkPayload: func(t *testing.T, payload *alertmanagerWebhookPayload) {
				assert.Equal(t, "4", payload.Version)
				assert.Equal(t, "firing", payload.Status)
				assert.Len(t, payload.Alerts, 1)
			},
		},
		{
			name:        "resolved incident sends resolved alert",
			incident:    createTestIncident("test-key-123", "Deployment", "test-deployment", "default", "test-container", v1alpha1.IncidentStateResolved, "OOMKilled", "Critical", 0.95),
			webhookURL:  "http://alertmanager:9093/api/v1/alerts",
			handlerFunc: createResolvedAlertHandler(),
			wantSuccess: true,
		},
		{
			name:             "fingerprint includes incidentKey, category, and severity",
			incident:         createTestIncident("my-incident-key", "Deployment", "test-deployment", "default", "test-container", v1alpha1.IncidentStateAnalyzed, "ProbeFailure", "Warning", 0.85),
			webhookURL:       "http://alertmanager:9093/api/v1/alerts",
			handlerFunc:      createFingerprintAlertHandler(),
			wantSuccess:      true,
			checkFingerprint: true,
		},
		{
			name:        "payload includes all required fields",
			incident:    createTestIncidentWithDetails("test-key-123", "StatefulSet", "test-statefulset", "production", "app"),
			webhookURL:  "http://alertmanager:9093/api/v1/alerts",
			handlerFunc: createFullPayloadHandler(),
			wantSuccess: true,
		},
		{
			name:        "webhook error returns failure",
			incident:    createTestIncident("test-key-123", "Deployment", "test-deployment", "default", "test-container", v1alpha1.IncidentStateAnalyzed, "OOMKilled", "Critical", 0.95),
			webhookURL:  "http://alertmanager:9093/api/v1/alerts",
			handlerFunc: createErrorHandler(),
			wantSuccess: false,
			wantError:   "failed to send webhook",
		},
		{
			name:        "empty webhook URL returns error",
			incident:    createTestIncident("test-key-123", "Deployment", "test-deployment", "default", "test-container", v1alpha1.IncidentStateAnalyzed, "OOMKilled", "Critical", 0.95),
			webhookURL:  "",
			wantSuccess: false,
			wantError:   "webhook URL not configured",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			webhookURL := setupTestServer(t, tt.webhookURL, tt.handlerFunc)
			notifier := NewAlertmanagerNotifier(webhookURL)
			deliveryContext := &notify.DeliveryContext{Target: "test-receiver"}
			result, err := notifier.Notify(context.Background(), tt.incident, deliveryContext)
			verifyNotificationResult(t, notifier, tt.incident, result, err, tt.wantSuccess, tt.wantError, tt.checkFingerprint)
		})
	}
}

// setupTestServer creates a test HTTP server if webhookURL is provided.
func setupTestServer(t *testing.T, webhookURL string, handlerFunc func(http.ResponseWriter, *http.Request)) string {
	t.Helper()
	if webhookURL == "" {
		return ""
	}
	server := httptest.NewServer(http.HandlerFunc(handlerFunc))
	t.Cleanup(server.Close)
	return server.URL
}

// verifyNotificationResult verifies the notification result matches expectations.
func verifyNotificationResult(t *testing.T, notifier *AlertmanagerNotifier, incident *v1alpha1.Incident, result *notify.NotificationResult, err error, wantSuccess bool, wantError string, checkFingerprint bool) {
	t.Helper()
	if wantSuccess {
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.True(t, result.Success)
		assert.NotEmpty(t, result.ExternalID)
		if checkFingerprint {
			expectedFingerprint := notifier.computeDedupeFingerprint(incident)
			assert.Equal(t, expectedFingerprint, result.ExternalID)
		}
	} else {
		if err != nil {
			assert.Contains(t, err.Error(), wantError)
		}
		if result != nil {
			assert.False(t, result.Success)
			if wantError != "" {
				assert.Contains(t, result.Error, wantError)
			}
		}
	}
}

func TestAlertmanagerNotifier_computeDedupeFingerprint(t *testing.T) {
	notifier := NewAlertmanagerNotifier("http://test")
	baseIncident := createTestIncidentForFingerprint("test-key-123", "OOMKilled", "Critical")

	tests := []struct {
		name           string
		incident       *v1alpha1.Incident
		wantSame       bool
		changeIncident func(*v1alpha1.Incident)
	}{
		{name: "fingerprint includes all components", incident: baseIncident, wantSame: true},
		{name: "different incident key produces different fingerprint", incident: baseIncident, wantSame: false, changeIncident: func(inc *v1alpha1.Incident) { inc.Spec.IncidentKey = "different-key" }},
		{name: "different category produces different fingerprint", incident: baseIncident, wantSame: false, changeIncident: func(inc *v1alpha1.Incident) { inc.Status.Classification.Category = "ProbeFailure" }},
		{name: "different severity produces different fingerprint", incident: baseIncident, wantSame: false, changeIncident: func(inc *v1alpha1.Incident) { inc.Status.Classification.Severity = "Warning" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fp1 := notifier.computeDedupeFingerprint(tt.incident)
			assert.Len(t, fp1, 16) // SHA256 first 16 hex chars

			if tt.wantSame {
				fp2 := notifier.computeDedupeFingerprint(tt.incident)
				assert.Equal(t, fp1, fp2)
			} else if tt.changeIncident != nil {
				tt.changeIncident(tt.incident)
				fp3 := notifier.computeDedupeFingerprint(tt.incident)
				assert.NotEqual(t, fp1, fp3)
			}
		})
	}
}

// createTestIncident creates a test incident with the given parameters.
func createTestIncident(key, kind, name, namespace, container string, state v1alpha1.IncidentState, category, severity string, confidence float64) *v1alpha1.Incident {
	return &v1alpha1.Incident{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "test-incident",
			Namespace:         namespace,
			CreationTimestamp: metav1.NewTime(time.Now().Add(-1 * time.Hour)),
		},
		Spec: v1alpha1.IncidentSpec{
			IncidentKey: key,
			WorkloadRef: v1alpha1.WorkloadReference{Kind: kind, Name: name},
			Scope:       v1alpha1.IncidentScope{Namespace: namespace, ContainerName: container},
		},
		Status: v1alpha1.IncidentStatus{
			Summary: v1alpha1.IncidentSummary{State: state},
			Classification: &v1alpha1.IncidentClassification{
				Category: category, Severity: severity, Confidence: confidence,
			},
		},
	}
}

// createTestIncidentWithDetails creates a test incident with additional details.
func createTestIncidentWithDetails(key, kind, name, namespace, container string) *v1alpha1.Incident {
	restartCount := int32(5)
	return &v1alpha1.Incident{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "test-incident",
			Namespace:         namespace,
			CreationTimestamp: metav1.NewTime(time.Now().Add(-1 * time.Hour)),
		},
		Spec: v1alpha1.IncidentSpec{
			IncidentKey: key,
			WorkloadRef: v1alpha1.WorkloadReference{Kind: kind, Name: name},
			Scope:       v1alpha1.IncidentScope{Namespace: namespace, ContainerName: container},
		},
		Status: v1alpha1.IncidentStatus{
			Summary: v1alpha1.IncidentSummary{
				State:             v1alpha1.IncidentStateAnalyzed,
				RestartCountDelta: &restartCount,
				AffectedPods:      []string{"pod-1", "pod-2"},
			},
			Classification: &v1alpha1.IncidentClassification{
				Category:        "ImagePullError",
				Severity:        "Warning",
				Confidence:      0.90,
				PrimaryEvidence: []string{"evidence-1", "evidence-2"},
			},
		},
	}
}

// createTestIncidentForFingerprint creates a test incident for fingerprint testing.
func createTestIncidentForFingerprint(key, category, severity string) *v1alpha1.Incident {
	return &v1alpha1.Incident{
		Spec: v1alpha1.IncidentSpec{IncidentKey: key},
		Status: v1alpha1.IncidentStatus{
			Classification: &v1alpha1.IncidentClassification{Category: category, Severity: severity},
		},
	}
}

// Handler functions for Alertmanager tests

// createFiringAlertHandler creates a handler that verifies firing alert.
func createFiringAlertHandler() func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(nil, "POST", r.Method)
		assert.Equal(nil, "application/json", r.Header.Get("Content-Type"))
		var payload alertmanagerWebhookPayload
		require.NoError(nil, json.NewDecoder(r.Body).Decode(&payload))
		assert.Equal(nil, "4", payload.Version)
		assert.Equal(nil, "firing", payload.Status)
		assert.NotEmpty(nil, payload.GroupKey)
		assert.Len(nil, payload.Alerts, 1)
		alert := payload.Alerts[0]
		assert.Equal(nil, "firing", alert.Status)
		assert.NotEmpty(nil, alert.Fingerprint)
		assert.Equal(nil, "KubernetesRCAIncident", alert.Labels["alertname"])
		assert.Equal(nil, "OOMKilled", alert.Labels["category"])
		assert.Equal(nil, "critical", alert.Labels["severity"])
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
	}
}

// createResolvedAlertHandler creates a handler that verifies resolved alert.
func createResolvedAlertHandler() func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		var payload alertmanagerWebhookPayload
		require.NoError(nil, json.NewDecoder(r.Body).Decode(&payload))
		assert.Equal(nil, "resolved", payload.Status)
		assert.Equal(nil, "resolved", payload.Alerts[0].Status)
		assert.NotEmpty(nil, payload.Alerts[0].EndsAt)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
	}
}

// createFingerprintAlertHandler creates a handler that verifies fingerprint.
func createFingerprintAlertHandler() func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		var payload alertmanagerWebhookPayload
		require.NoError(nil, json.NewDecoder(r.Body).Decode(&payload))
		fingerprint := payload.Alerts[0].Fingerprint
		assert.NotEmpty(nil, fingerprint)
		assert.Len(nil, fingerprint, 16)
		assert.Equal(nil, fingerprint, payload.Alerts[0].Labels["fingerprint"])
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
	}
}

// createFullPayloadHandler creates a handler that verifies all payload fields.
func createFullPayloadHandler() func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		var payload alertmanagerWebhookPayload
		require.NoError(nil, json.NewDecoder(r.Body).Decode(&payload))
		alert := payload.Alerts[0]
		assert.Equal(nil, "test-key-123", alert.Labels["incident_key"])
		assert.Equal(nil, "test-incident", alert.Labels["incident_name"])
		assert.Equal(nil, "production", alert.Labels["namespace"])
		assert.Equal(nil, "StatefulSet", alert.Labels["workload_kind"])
		assert.Equal(nil, "test-statefulset", alert.Labels["workload_name"])
		assert.Equal(nil, "app", alert.Labels["container"])
		assert.NotEmpty(nil, alert.Annotations["summary"])
		assert.NotEmpty(nil, alert.Annotations["description"])
		assert.NotEmpty(nil, alert.StartsAt)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
	}
}

// createErrorHandler creates a handler that returns an error.
func createErrorHandler() func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		//nolint:errcheck // Test helper - Write errors can be ignored in test handlers
		w.Write([]byte("Internal Server Error"))
	}
}
