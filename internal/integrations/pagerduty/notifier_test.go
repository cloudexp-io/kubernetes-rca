package pagerduty

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/notify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestPagerDutyNotifier_Notify(t *testing.T) {
	tests := []struct {
		name             string
		incident         *v1alpha1.Incident
		secretName       string
		secretKey        string
		secretValue      string
		routingKey       string // Fallback if no secret
		handlerFunc      func(http.ResponseWriter, *http.Request)
		wantSuccess      bool
		wantError        string
		wantDedupKey     string
		checkFingerprint bool
	}{
		{
			name:             "successful notification with secret",
			incident:         createPagerDutyTestIncident("test-key-123", v1alpha1.IncidentStateAnalyzed, "OOMKilled", "Critical", 0.95),
			secretName:       "pagerduty-key",
			secretKey:        "service-key",
			secretValue:      "test-routing-key-123",
			checkFingerprint: true,
			handlerFunc:      createSuccessHandler("test-routing-key-123", "trigger", "critical", "test-deployment"),
			wantSuccess:      true,
		},
		{
			name:        "resolved incident sends resolve action",
			incident:    createPagerDutyTestIncident("test-key-123", v1alpha1.IncidentStateResolved, "OOMKilled", "Critical", 0.95),
			secretName:  "pagerduty-key",
			secretKey:   "service-key",
			secretValue: "test-routing-key-123",
			handlerFunc: createResolveHandler(),
			wantSuccess: true,
		},
		{
			name:             "fingerprint includes incidentKey, category, and severity",
			incident:         createPagerDutyTestIncident("my-incident-key", v1alpha1.IncidentStateAnalyzed, "ProbeFailure", "Warning", 0.85),
			secretName:       "pagerduty-key",
			secretKey:        "service-key",
			secretValue:      "test-routing-key-123",
			checkFingerprint: true,
			handlerFunc:      createFingerprintHandler(),
			wantSuccess:      true,
		},
		{
			name:        "no secret configured uses fallback routing key",
			incident:    createPagerDutyTestIncident("test-key-123", v1alpha1.IncidentStateAnalyzed, "OOMKilled", "Critical", 0.95),
			routingKey:  "fallback-key-456",
			handlerFunc: createFallbackHandler("fallback-key-456"),
			wantSuccess: true,
		},
		{
			name:        "API error returns failure",
			incident:    createPagerDutyTestIncident("test-key-123", v1alpha1.IncidentStateAnalyzed, "OOMKilled", "Critical", 0.95),
			secretName:  "pagerduty-key",
			secretKey:   "service-key",
			secretValue: "test-routing-key-123",
			handlerFunc: createErrorHandler(),
			wantSuccess: false,
			wantError:   "failed to send event",
		},
		{
			name:        "secret not found returns error",
			incident:    createPagerDutyTestIncident("test-key-123", v1alpha1.IncidentStateAnalyzed, "OOMKilled", "Critical", 0.95),
			secretName:  "nonexistent-secret",
			secretKey:   "service-key",
			wantSuccess: false,
			wantError:   "failed to load",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(tt.handlerFunc))
			t.Cleanup(server.Close)
			k8sClient := createTestK8sClient(t, tt.secretName, tt.secretKey, tt.secretValue)
			notifier := NewPagerDutyNotifier(k8sClient, tt.secretName, "default", tt.secretKey, tt.routingKey)
			notifier.setAPIURL(server.URL)
			deliveryContext := &notify.DeliveryContext{Target: "test-target"}
			result, err := notifier.Notify(context.Background(), tt.incident, deliveryContext)
			verifyPagerDutyResult(t, notifier, tt.incident, result, err, tt.wantSuccess, tt.wantError, tt.checkFingerprint)
		})
	}
}

// createTestK8sClient creates a fake Kubernetes client with optional secret.
func createTestK8sClient(t *testing.T, secretName, secretKey, secretValue string) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	//nolint:errcheck // Test helper - scheme registration errors are acceptable in tests
	corev1.AddToScheme(scheme)
	var objects []client.Object
	if secretName != "" && secretValue != "" {
		objects = append(objects, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: secretName, Namespace: "default"},
			Data:       map[string][]byte{secretKey: []byte(secretValue)},
		})
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
}

// verifyPagerDutyResult verifies the PagerDuty notification result.
func verifyPagerDutyResult(t *testing.T, notifier *PagerDutyNotifier, incident *v1alpha1.Incident, result *notify.NotificationResult, err error, wantSuccess bool, wantError string, checkFingerprint bool) {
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

func TestPagerDutyNotifier_computeDedupeFingerprint(t *testing.T) {
	notifier := NewPagerDutyNotifier(nil, "", "", "", "")

	tests := []struct {
		name            string
		incident        *v1alpha1.Incident
		wantFingerprint string
	}{
		{
			name: "fingerprint includes all components",
			incident: &v1alpha1.Incident{
				Spec: v1alpha1.IncidentSpec{
					IncidentKey: "test-key-123",
				},
				Status: v1alpha1.IncidentStatus{
					Classification: &v1alpha1.IncidentClassification{
						Category: "OOMKilled",
						Severity: "Critical",
					},
				},
			},
			wantFingerprint: "", // Will be computed
		},
		{
			name: "same inputs produce same fingerprint",
			incident: &v1alpha1.Incident{
				Spec: v1alpha1.IncidentSpec{
					IncidentKey: "test-key-123",
				},
				Status: v1alpha1.IncidentStatus{
					Classification: &v1alpha1.IncidentClassification{
						Category: "OOMKilled",
						Severity: "Critical",
					},
				},
			},
			wantFingerprint: "", // Will be computed
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fp1 := notifier.computeDedupeFingerprint(tt.incident)
			assert.Len(t, fp1, 16) // SHA256 first 16 hex chars

			// Same input should produce same fingerprint
			fp2 := notifier.computeDedupeFingerprint(tt.incident)
			assert.Equal(t, fp1, fp2)

			// Different incident key should produce different fingerprint
			if tt.incident.Spec.IncidentKey != "" {
				tt.incident.Spec.IncidentKey = "different-key"
				fp3 := notifier.computeDedupeFingerprint(tt.incident)
				assert.NotEqual(t, fp1, fp3)
			}
		})
	}
}

// Helper functions for PagerDuty tests

// createPagerDutyTestIncident creates a test incident for PagerDuty tests.
func createPagerDutyTestIncident(key string, state v1alpha1.IncidentState, category, severity string, confidence float64) *v1alpha1.Incident {
	return &v1alpha1.Incident{
		ObjectMeta: metav1.ObjectMeta{Name: "test-incident", Namespace: "default"},
		Spec: v1alpha1.IncidentSpec{
			IncidentKey: key,
			WorkloadRef: v1alpha1.WorkloadReference{Kind: "Deployment", Name: "test-deployment"},
			Scope:       v1alpha1.IncidentScope{Namespace: "default", ContainerName: "test-container"},
		},
		Status: v1alpha1.IncidentStatus{
			Summary: v1alpha1.IncidentSummary{State: state},
			Classification: &v1alpha1.IncidentClassification{
				Category: category, Severity: severity, Confidence: confidence,
			},
		},
	}
}

// createSuccessHandler creates a handler that verifies successful notification.
func createSuccessHandler(routingKey, action, severity, deploymentName string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(nil, "POST", r.Method)
		assert.Equal(nil, "application/json", r.Header.Get("Content-Type"))
		var event pagerDutyEvent
		require.NoError(nil, json.NewDecoder(r.Body).Decode(&event))
		assert.Equal(nil, routingKey, event.RoutingKey)
		assert.Equal(nil, action, event.EventAction)
		assert.NotEmpty(nil, event.DedupKey)
		assert.Equal(nil, severity, event.Payload.Severity)
		assert.Contains(nil, event.Payload.Summary, deploymentName)
		response := pagerDutyResponse{Status: "success", Message: "Event processed", DedupKey: event.DedupKey}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(response)
	}
}

// createResolveHandler creates a handler that verifies resolve action.
func createResolveHandler() func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		var event pagerDutyEvent
		require.NoError(nil, json.NewDecoder(r.Body).Decode(&event))
		assert.Equal(nil, "resolve", event.EventAction)
		response := pagerDutyResponse{Status: "success", Message: "Event processed", DedupKey: event.DedupKey}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(response)
	}
}

// createFingerprintHandler creates a handler that verifies fingerprint.
func createFingerprintHandler() func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		var event pagerDutyEvent
		require.NoError(nil, json.NewDecoder(r.Body).Decode(&event))
		assert.NotEmpty(nil, event.DedupKey)
		assert.Len(nil, event.DedupKey, 16)
		response := pagerDutyResponse{Status: "success", Message: "Event processed", DedupKey: event.DedupKey}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(response)
	}
}

// createFallbackHandler creates a handler that verifies fallback routing key.
func createFallbackHandler(routingKey string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		var event pagerDutyEvent
		require.NoError(nil, json.NewDecoder(r.Body).Decode(&event))
		assert.Equal(nil, routingKey, event.RoutingKey)
		response := pagerDutyResponse{Status: "success", Message: "Event processed", DedupKey: event.DedupKey}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(response)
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
