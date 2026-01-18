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
			name: "successful notification with firing alert",
			incident: &v1alpha1.Incident{
				ObjectMeta: metav1.ObjectMeta{
					Name:              "test-incident",
					Namespace:         "default",
					CreationTimestamp: metav1.NewTime(time.Now().Add(-1 * time.Hour)),
				},
				Spec: v1alpha1.IncidentSpec{
					IncidentKey: "test-key-123",
					WorkloadRef: v1alpha1.WorkloadReference{
						Kind: "Deployment",
						Name: "test-deployment",
					},
					Scope: v1alpha1.IncidentScope{
						Namespace:     "default",
						ContainerName: "test-container",
					},
				},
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
			webhookURL: "http://alertmanager:9093/api/v1/alerts",
			handlerFunc: func(w http.ResponseWriter, r *http.Request) {
				// Verify request
				assert.Equal(t, "POST", r.Method)
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

				// Decode payload
				var payload alertmanagerWebhookPayload
				err := json.NewDecoder(r.Body).Decode(&payload)
				require.NoError(t, err)

				// Verify payload structure
				assert.Equal(t, "4", payload.Version)
				assert.Equal(t, "firing", payload.Status)
				assert.NotEmpty(t, payload.GroupKey)
				assert.Len(t, payload.Alerts, 1)

				alert := payload.Alerts[0]
				assert.Equal(t, "firing", alert.Status)
				assert.NotEmpty(t, alert.Fingerprint)
				assert.NotEmpty(t, alert.Labels)
				assert.NotEmpty(t, alert.Annotations)
				assert.Equal(t, "KubernetesRCAIncident", alert.Labels["alertname"])
				assert.Equal(t, "OOMKilled", alert.Labels["category"])
				assert.Equal(t, "critical", alert.Labels["severity"])

				// Send response
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
			},
			wantSuccess:      true,
			checkFingerprint: true,
			checkPayload: func(t *testing.T, payload *alertmanagerWebhookPayload) {
				assert.Equal(t, "4", payload.Version)
				assert.Equal(t, "firing", payload.Status)
				assert.Len(t, payload.Alerts, 1)
			},
		},
		{
			name: "resolved incident sends resolved alert",
			incident: &v1alpha1.Incident{
				ObjectMeta: metav1.ObjectMeta{
					Name:              "test-incident",
					Namespace:         "default",
					CreationTimestamp: metav1.NewTime(time.Now().Add(-1 * time.Hour)),
				},
				Spec: v1alpha1.IncidentSpec{
					IncidentKey: "test-key-123",
					WorkloadRef: v1alpha1.WorkloadReference{
						Kind: "Deployment",
						Name: "test-deployment",
					},
					Scope: v1alpha1.IncidentScope{
						Namespace:     "default",
						ContainerName: "test-container",
					},
				},
				Status: v1alpha1.IncidentStatus{
					Summary: v1alpha1.IncidentSummary{
						State: v1alpha1.IncidentStateResolved,
					},
					Classification: &v1alpha1.IncidentClassification{
						Category:   "OOMKilled",
						Severity:   "Critical",
						Confidence: 0.95,
					},
				},
			},
			webhookURL: "http://alertmanager:9093/api/v1/alerts",
			handlerFunc: func(w http.ResponseWriter, r *http.Request) {
				var payload alertmanagerWebhookPayload
				err := json.NewDecoder(r.Body).Decode(&payload)
				require.NoError(t, err)

				assert.Equal(t, "resolved", payload.Status)
				assert.Equal(t, "resolved", payload.Alerts[0].Status)
				assert.NotEmpty(t, payload.Alerts[0].EndsAt)

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
			},
			wantSuccess: true,
		},
		{
			name: "fingerprint includes incidentKey, category, and severity",
			incident: &v1alpha1.Incident{
				ObjectMeta: metav1.ObjectMeta{
					Name:              "test-incident",
					Namespace:         "default",
					CreationTimestamp: metav1.NewTime(time.Now().Add(-1 * time.Hour)),
				},
				Spec: v1alpha1.IncidentSpec{
					IncidentKey: "my-incident-key",
					WorkloadRef: v1alpha1.WorkloadReference{
						Kind: "Deployment",
						Name: "test-deployment",
					},
					Scope: v1alpha1.IncidentScope{
						Namespace:     "default",
						ContainerName: "test-container",
					},
				},
				Status: v1alpha1.IncidentStatus{
					Summary: v1alpha1.IncidentSummary{
						State: v1alpha1.IncidentStateAnalyzed,
					},
					Classification: &v1alpha1.IncidentClassification{
						Category:   "ProbeFailure",
						Severity:   "Warning",
						Confidence: 0.85,
					},
				},
			},
			webhookURL: "http://alertmanager:9093/api/v1/alerts",
			handlerFunc: func(w http.ResponseWriter, r *http.Request) {
				var payload alertmanagerWebhookPayload
				err := json.NewDecoder(r.Body).Decode(&payload)
				require.NoError(t, err)

				// Verify fingerprint is present
				fingerprint := payload.Alerts[0].Fingerprint
				assert.NotEmpty(t, fingerprint)
				assert.Len(t, fingerprint, 16) // SHA256 first 16 hex chars

				// Verify fingerprint is in labels
				assert.Equal(t, fingerprint, payload.Alerts[0].Labels["fingerprint"])

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
			},
			wantSuccess:      true,
			checkFingerprint: true,
		},
		{
			name: "payload includes all required fields",
			incident: &v1alpha1.Incident{
				ObjectMeta: metav1.ObjectMeta{
					Name:              "test-incident",
					Namespace:         "default",
					CreationTimestamp: metav1.NewTime(time.Now().Add(-1 * time.Hour)),
				},
				Spec: v1alpha1.IncidentSpec{
					IncidentKey: "test-key-123",
					WorkloadRef: v1alpha1.WorkloadReference{
						Kind: "StatefulSet",
						Name: "test-statefulset",
					},
					Scope: v1alpha1.IncidentScope{
						Namespace:     "production",
						ContainerName: "app",
					},
				},
				Status: v1alpha1.IncidentStatus{
					Summary: v1alpha1.IncidentSummary{
						State:             v1alpha1.IncidentStateAnalyzed,
						RestartCountDelta: func() *int32 { v := int32(5); return &v }(),
						AffectedPods:      []string{"pod-1", "pod-2"},
					},
					Classification: &v1alpha1.IncidentClassification{
						Category:        "ImagePullError",
						Severity:        "Warning",
						Confidence:      0.90,
						PrimaryEvidence: []string{"evidence-1", "evidence-2"},
					},
				},
			},
			webhookURL: "http://alertmanager:9093/api/v1/alerts",
			handlerFunc: func(w http.ResponseWriter, r *http.Request) {
				var payload alertmanagerWebhookPayload
				err := json.NewDecoder(r.Body).Decode(&payload)
				require.NoError(t, err)

				alert := payload.Alerts[0]

				// Check labels
				assert.Equal(t, "test-key-123", alert.Labels["incident_key"])
				assert.Equal(t, "test-incident", alert.Labels["incident_name"])
				assert.Equal(t, "production", alert.Labels["namespace"])
				assert.Equal(t, "StatefulSet", alert.Labels["workload_kind"])
				assert.Equal(t, "test-statefulset", alert.Labels["workload_name"])
				assert.Equal(t, "app", alert.Labels["container"])

				// Check annotations
				assert.NotEmpty(t, alert.Annotations["summary"])
				assert.NotEmpty(t, alert.Annotations["description"])

				// Check timestamps
				assert.NotEmpty(t, alert.StartsAt)

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
			},
			wantSuccess: true,
		},
		{
			name: "webhook error returns failure",
			incident: &v1alpha1.Incident{
				ObjectMeta: metav1.ObjectMeta{
					Name:              "test-incident",
					Namespace:         "default",
					CreationTimestamp: metav1.NewTime(time.Now().Add(-1 * time.Hour)),
				},
				Spec: v1alpha1.IncidentSpec{
					IncidentKey: "test-key-123",
					WorkloadRef: v1alpha1.WorkloadReference{
						Kind: "Deployment",
						Name: "test-deployment",
					},
					Scope: v1alpha1.IncidentScope{
						Namespace:     "default",
						ContainerName: "test-container",
					},
				},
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
			webhookURL: "http://alertmanager:9093/api/v1/alerts",
			handlerFunc: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
				//nolint:errcheck // Test helper - Write errors can be ignored in test handlers
				w.Write([]byte("Internal Server Error"))
			},
			wantSuccess: false,
			wantError:   "failed to send webhook",
		},
		{
			name: "empty webhook URL returns error",
			incident: &v1alpha1.Incident{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-incident",
				},
				Spec: v1alpha1.IncidentSpec{
					IncidentKey: "test-key-123",
					WorkloadRef: v1alpha1.WorkloadReference{
						Kind: "Deployment",
						Name: "test-deployment",
					},
					Scope: v1alpha1.IncidentScope{
						Namespace:     "default",
						ContainerName: "test-container",
					},
				},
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
			webhookURL:  "",
			wantSuccess: false,
			wantError:   "webhook URL not configured",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var server *httptest.Server
			var webhookURL string

			if tt.webhookURL != "" {
				// Create fake HTTP server
				server = httptest.NewServer(http.HandlerFunc(tt.handlerFunc))
				defer server.Close()
				webhookURL = server.URL
			} else {
				webhookURL = tt.webhookURL
			}

			// Create notifier
			notifier := NewAlertmanagerNotifier(webhookURL)

			// Send notification
			deliveryContext := &notify.DeliveryContext{
				Target: "test-receiver",
			}
			result, err := notifier.Notify(context.Background(), tt.incident, deliveryContext)

			// Verify results
			if tt.wantSuccess {
				require.NoError(t, err)
				require.NotNil(t, result)
				assert.True(t, result.Success)
				assert.NotEmpty(t, result.ExternalID)

				if tt.checkFingerprint {
					// Verify fingerprint is computed correctly
					expectedFingerprint := notifier.computeDedupeFingerprint(tt.incident)
					assert.Equal(t, expectedFingerprint, result.ExternalID)
				}
			} else {
				if err != nil {
					assert.Contains(t, err.Error(), tt.wantError)
				}
				if result != nil {
					assert.False(t, result.Success)
					if tt.wantError != "" {
						assert.Contains(t, result.Error, tt.wantError)
					}
				}
			}
		})
	}
}

func TestAlertmanagerNotifier_computeDedupeFingerprint(t *testing.T) {
	notifier := NewAlertmanagerNotifier("http://test")

	tests := []struct {
		name           string
		incident       *v1alpha1.Incident
		wantSame       bool
		changeIncident func(*v1alpha1.Incident)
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
			wantSame: true,
		},
		{
			name: "different incident key produces different fingerprint",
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
			wantSame: false,
			changeIncident: func(inc *v1alpha1.Incident) {
				inc.Spec.IncidentKey = "different-key"
			},
		},
		{
			name: "different category produces different fingerprint",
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
			wantSame: false,
			changeIncident: func(inc *v1alpha1.Incident) {
				inc.Status.Classification.Category = "ProbeFailure"
			},
		},
		{
			name: "different severity produces different fingerprint",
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
			wantSame: false,
			changeIncident: func(inc *v1alpha1.Incident) {
				inc.Status.Classification.Severity = "Warning"
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fp1 := notifier.computeDedupeFingerprint(tt.incident)
			assert.Len(t, fp1, 16) // SHA256 first 16 hex chars

			if tt.wantSame {
				// Same input should produce same fingerprint
				fp2 := notifier.computeDedupeFingerprint(tt.incident)
				assert.Equal(t, fp1, fp2)
			} else if tt.changeIncident != nil {
				// Change incident and verify fingerprint changes
				tt.changeIncident(tt.incident)
				fp3 := notifier.computeDedupeFingerprint(tt.incident)
				assert.NotEqual(t, fp1, fp3)
			}
		})
	}
}
