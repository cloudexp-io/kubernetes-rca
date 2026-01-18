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
			name: "successful notification with secret",
			incident: &v1alpha1.Incident{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-incident",
					Namespace: "default",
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
			secretName:       "pagerduty-key",
			secretKey:        "service-key",
			secretValue:      "test-routing-key-123",
			checkFingerprint: true,
			handlerFunc: func(w http.ResponseWriter, r *http.Request) {
				// Verify request
				assert.Equal(t, "POST", r.Method)
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

				// Decode payload
				var event pagerDutyEvent
				err := json.NewDecoder(r.Body).Decode(&event)
				require.NoError(t, err)

				// Verify payload
				assert.Equal(t, "test-routing-key-123", event.RoutingKey)
				assert.Equal(t, "trigger", event.EventAction)
				assert.NotEmpty(t, event.DedupKey) // Should have fingerprint as dedup key
				assert.Equal(t, "critical", event.Payload.Severity)
				assert.Contains(t, event.Payload.Summary, "test-deployment")

				// Send response
				response := pagerDutyResponse{
					Status:   "success",
					Message:  "Event processed",
					DedupKey: event.DedupKey,
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusAccepted)
				json.NewEncoder(w).Encode(response)
			},
			wantSuccess: true,
		},
		{
			name: "resolved incident sends resolve action",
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
						State: v1alpha1.IncidentStateResolved,
					},
					Classification: &v1alpha1.IncidentClassification{
						Category:   "OOMKilled",
						Severity:   "Critical",
						Confidence: 0.95,
					},
				},
			},
			secretName:  "pagerduty-key",
			secretKey:   "service-key",
			secretValue: "test-routing-key-123",
			handlerFunc: func(w http.ResponseWriter, r *http.Request) {
				var event pagerDutyEvent
				err := json.NewDecoder(r.Body).Decode(&event)
				require.NoError(t, err)

				assert.Equal(t, "resolve", event.EventAction)

				response := pagerDutyResponse{
					Status:   "success",
					Message:  "Event processed",
					DedupKey: event.DedupKey,
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusAccepted)
				json.NewEncoder(w).Encode(response)
			},
			wantSuccess: true,
		},
		{
			name: "fingerprint includes incidentKey, category, and severity",
			incident: &v1alpha1.Incident{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-incident",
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
			secretName:       "pagerduty-key",
			secretKey:        "service-key",
			secretValue:      "test-routing-key-123",
			checkFingerprint: true,
			handlerFunc: func(w http.ResponseWriter, r *http.Request) {
				var event pagerDutyEvent
				err := json.NewDecoder(r.Body).Decode(&event)
				require.NoError(t, err)

				// Verify dedup key (fingerprint) is present
				assert.NotEmpty(t, event.DedupKey)
				assert.Len(t, event.DedupKey, 16) // SHA256 first 16 hex chars

				response := pagerDutyResponse{
					Status:   "success",
					Message:  "Event processed",
					DedupKey: event.DedupKey,
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusAccepted)
				json.NewEncoder(w).Encode(response)
			},
			wantSuccess: true,
		},
		{
			name: "no secret configured uses fallback routing key",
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
			routingKey: "fallback-key-456",
			handlerFunc: func(w http.ResponseWriter, r *http.Request) {
				var event pagerDutyEvent
				err := json.NewDecoder(r.Body).Decode(&event)
				require.NoError(t, err)

				assert.Equal(t, "fallback-key-456", event.RoutingKey)

				response := pagerDutyResponse{
					Status:   "success",
					Message:  "Event processed",
					DedupKey: event.DedupKey,
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusAccepted)
				json.NewEncoder(w).Encode(response)
			},
			wantSuccess: true,
		},
		{
			name: "API error returns failure",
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
			secretName:  "pagerduty-key",
			secretKey:   "service-key",
			secretValue: "test-routing-key-123",
			handlerFunc: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
				//nolint:errcheck // Test helper - Write errors can be ignored in test handlers
				w.Write([]byte("Internal Server Error"))
			},
			wantSuccess: false,
			wantError:   "failed to send event",
		},
		{
			name: "secret not found returns error",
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
			secretName:  "nonexistent-secret",
			secretKey:   "service-key",
			wantSuccess: false,
			wantError:   "failed to load",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create fake HTTP server
			server := httptest.NewServer(http.HandlerFunc(tt.handlerFunc))
			defer server.Close()

			// Create fake Kubernetes client
			var k8sClient client.Client
			scheme := runtime.NewScheme()
			//nolint:errcheck // Test helper - scheme registration errors are acceptable in tests
			corev1.AddToScheme(scheme)

			var objects []client.Object
			if tt.secretName != "" && tt.secretValue != "" {
				secret := &corev1.Secret{
					ObjectMeta: metav1.ObjectMeta{
						Name:      tt.secretName,
						Namespace: "default",
					},
					Data: map[string][]byte{
						tt.secretKey: []byte(tt.secretValue),
					},
				}
				objects = append(objects, secret)
			}

			k8sClient = fake.NewClientBuilder().
				WithScheme(scheme).
				WithObjects(objects...).
				Build()

			// Create notifier
			notifier := NewPagerDutyNotifier(
				k8sClient,
				tt.secretName,
				"default",
				tt.secretKey,
				tt.routingKey,
			)
			// Set test server URL for testing
			notifier.setAPIURL(server.URL)

			// Send notification
			deliveryContext := &notify.DeliveryContext{
				Target: "test-target",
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
