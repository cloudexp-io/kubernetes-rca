package pagerduty

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/metrics"
	"github.com/aimarjs/kubernetes-rca/internal/notify"
)

const (
	// pagerDutyEventsAPIURL is the PagerDuty Events API v2 endpoint.
	pagerDutyEventsAPIURL = "https://events.pagerduty.com/v2/enqueue"

	// maxSummaryLength is the maximum length for the summary field (1024 chars per PagerDuty).
	maxSummaryLength = 1000

	// maxDetailsLength is a conservative limit for details JSON.
	maxDetailsLength = 8000

	severityWarning = "warning"

	// defaultSecretKey is the default key name in the Secret for the service key.
	defaultSecretKey = "service-key"
)

// PagerDutyNotifier implements the notify.Notifier interface for PagerDuty.
// It uses PagerDuty Events API v2 to create and update incidents.
type PagerDutyNotifier struct {
	// k8sClient is the Kubernetes client for accessing Secrets.
	k8sClient client.Client

	// secretName is the name of the Secret containing the PagerDuty service key.
	secretName string

	// secretNamespace is the namespace of the Secret containing the PagerDuty service key.
	secretNamespace string

	// secretKey is the key name in the Secret (defaults to "service-key").
	secretKey string

	// routingKey is the cached service key (loaded from Secret).
	// This is loaded on-demand and cached for performance.
	routingKey string

	// apiURL is the PagerDuty Events API URL (configurable for testing).
	apiURL string

	httpClient *http.Client
}

// NewPagerDutyNotifier creates a new PagerDuty notifier with service key from Secret.
// If secretName is empty, it falls back to using routingKey directly (legacy mode).
func NewPagerDutyNotifier(
	k8sClient client.Client,
	secretName, secretNamespace, secretKey, routingKey string,
) *PagerDutyNotifier {
	if secretKey == "" {
		secretKey = defaultSecretKey
	}

	return &PagerDutyNotifier{
		k8sClient:       k8sClient,
		secretName:      secretName,
		secretNamespace: secretNamespace,
		secretKey:       secretKey,
		routingKey:      routingKey,            // Fallback if secret is not configured
		apiURL:          pagerDutyEventsAPIURL, // Default to production URL
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// setAPIURL sets the API URL (for testing only).
func (n *PagerDutyNotifier) setAPIURL(url string) {
	n.apiURL = url
}

// Notify sends a notification to PagerDuty.
// It implements deduplication by using a fingerprint (incidentKey + category + severity) as the dedup_key.
// If an existing delivery exists, it updates the incident; otherwise, it creates a new one.
func (n *PagerDutyNotifier) Notify(
	ctx context.Context,
	incident *v1alpha1.Incident,
	deliveryContext *notify.DeliveryContext,
) (*notify.NotificationResult, error) {
	// Load routing key from Secret if configured
	routingKey, err := n.getRoutingKey(ctx)
	if err != nil {
		metrics.RecordNotificationFailed("pagerduty")
		return &notify.NotificationResult{
			Success: false,
			Error:   fmt.Sprintf("failed to load PagerDuty service key: %v", err),
		}, fmt.Errorf("failed to load pagerduty service key: %w", err)
	}

	if routingKey == "" {
		metrics.RecordNotificationFailed("pagerduty")
		return &notify.NotificationResult{
			Success: false,
			Error:   "PagerDuty routing key not configured",
		}, fmt.Errorf("pagerduty routing key not configured")
	}

	// Compute dedupe fingerprint: incidentKey + category + severity
	dedupeFingerprint := n.computeDedupeFingerprint(incident)

	// Determine event action: trigger for new/updates, resolve for resolved incidents
	eventAction := "trigger"
	if incident.Status.Summary.State == v1alpha1.IncidentStateResolved {
		eventAction = "resolve"
	}

	// Build the event payload with dedupe fingerprint
	payload, err := n.buildEventPayload(incident, eventAction, routingKey, dedupeFingerprint)
	if err != nil {
		metrics.RecordNotificationFailed("pagerduty")
		return &notify.NotificationResult{
			Success: false,
			Error:   fmt.Sprintf("failed to build event payload: %v", err),
		}, fmt.Errorf("failed to build event payload: %w", err)
	}

	// Send the event
	resp, err := n.sendEvent(ctx, payload)
	if err != nil {
		metrics.RecordNotificationFailed("pagerduty")
		return &notify.NotificationResult{
			Success: false,
			Error:   fmt.Sprintf("failed to send event: %v", err),
		}, fmt.Errorf("failed to send event: %w", err)
	}

	// Extract dedup key from response (or use the one we sent)
	externalID := dedupeFingerprint
	if resp != nil && resp.DedupKey != "" {
		externalID = resp.DedupKey
	}

	result := &notify.NotificationResult{
		Success:    true,
		ExternalID: externalID,
	}
	metrics.RecordNotificationSent("pagerduty")
	return result, nil
}

// getRoutingKey loads the PagerDuty service key from Secret or returns the cached value.
func (n *PagerDutyNotifier) getRoutingKey(ctx context.Context) (string, error) {
	// If we have a cached routing key and no secret is configured, use it (legacy mode)
	if n.routingKey != "" && n.secretName == "" {
		return n.routingKey, nil
	}

	// If no secret is configured, return error
	if n.secretName == "" || n.secretNamespace == "" {
		return "", fmt.Errorf("secret name and namespace are required")
	}

	// Load from Secret
	secret := &corev1.Secret{}
	namespacedName := types.NamespacedName{
		Name:      n.secretName,
		Namespace: n.secretNamespace,
	}

	if err := n.k8sClient.Get(ctx, namespacedName, secret); err != nil {
		return "", fmt.Errorf("failed to get secret %s/%s: %w", n.secretNamespace, n.secretName, err)
	}

	serviceKeyBytes, ok := secret.Data[n.secretKey]
	if !ok {
		return "", fmt.Errorf("secret %s/%s does not contain key %s", n.secretNamespace, n.secretName, n.secretKey)
	}

	serviceKey := string(serviceKeyBytes)
	if serviceKey == "" {
		return "", fmt.Errorf("service key in secret %s/%s key %s is empty", n.secretNamespace, n.secretName, n.secretKey)
	}

	// Cache the key
	n.routingKey = serviceKey

	return serviceKey, nil
}

// computeDedupeFingerprint generates a stable fingerprint for deduplication.
// The fingerprint is based on: incidentKey + category + severity
func (n *PagerDutyNotifier) computeDedupeFingerprint(incident *v1alpha1.Incident) string {
	incidentKey := incident.Spec.IncidentKey
	var category, severity string

	if incident.Status.Classification != nil {
		category = incident.Status.Classification.Category
		severity = incident.Status.Classification.Severity
	}

	// Create fingerprint: "incidentKey:category:severity"
	fingerprintInput := fmt.Sprintf("%s:%s:%s", incidentKey, category, severity)

	// Generate SHA256 hash and take first 16 hex chars for brevity
	hash := sha256.Sum256([]byte(fingerprintInput))
	hashStr := hex.EncodeToString(hash[:])[:16]

	return hashStr
}

// buildEventPayload constructs a PagerDuty Events API v2 payload from an incident.
// It implements severity mapping and message size bounding.
func (n *PagerDutyNotifier) buildEventPayload(
	incident *v1alpha1.Incident,
	eventAction, routingKey, dedupKey string,
) (*pagerDutyEvent, error) {

	// Build summary (bounded)
	summary := n.buildSummary(incident)
	if len(summary) > maxSummaryLength {
		summary = summary[:maxSummaryLength-3] + "..."
	}

	// Build details (bounded)
	details := n.buildDetails(incident)
	detailsJSON, err := json.Marshal(details)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal details: %w", err)
	}
	if len(detailsJSON) > maxDetailsLength {
		// Truncate details if too large
		details = map[string]interface{}{
			"message": "Details truncated due to size limits",
			"incident": map[string]string{
				"name":      incident.Name,
				"namespace": incident.Spec.Scope.Namespace,
			},
		}
		// Re-marshal truncated details to verify size (but we use details map, not JSON)
		_, err = json.Marshal(details)
		if err != nil {
			// If marshal fails, use empty details (fallback)
			details = map[string]interface{}{}
		}
	}

	// Map severity to PagerDuty severity
	severity := n.mapSeverity(incident)

	// Build source identifier
	source := n.buildSource(incident)

	event := &pagerDutyEvent{
		RoutingKey:  routingKey,
		EventAction: eventAction,
		DedupKey:    dedupKey,
		Payload: pagerDutyPayload{
			Summary:   summary,
			Source:    source,
			Severity:  severity,
			Timestamp: time.Now().Format(time.RFC3339),
			Details:   details,
		},
	}

	return event, nil
}

// buildSummary creates a concise summary of the incident.
func (n *PagerDutyNotifier) buildSummary(incident *v1alpha1.Incident) string {
	var parts []string

	workload := incident.Spec.WorkloadRef
	parts = append(parts, fmt.Sprintf("%s/%s", workload.Kind, workload.Name))

	if incident.Status.Classification != nil {
		category := incident.Status.Classification.Category
		severity := incident.Status.Classification.Severity
		parts = append(parts, fmt.Sprintf("%s (%s)", category, severity))
	} else {
		parts = append(parts, "Incident detected")
	}

	parts = append(parts, fmt.Sprintf("Namespace: %s", incident.Spec.Scope.Namespace))

	return strings.Join(parts, " - ")
}

// buildDetails creates a detailed payload with incident information.
func (n *PagerDutyNotifier) buildDetails(incident *v1alpha1.Incident) map[string]interface{} {
	details := make(map[string]interface{})

	// Basic incident info
	details["incident_key"] = incident.Spec.IncidentKey
	details["incident_name"] = incident.Name
	details["state"] = string(incident.Status.Summary.State)

	// Workload info
	workload := incident.Spec.WorkloadRef
	details["workload"] = map[string]string{
		"kind":      workload.Kind,
		"name":      workload.Name,
		"namespace": incident.Spec.Scope.Namespace,
		"container": incident.Spec.Scope.ContainerName,
	}

	// Classification info
	if incident.Status.Classification != nil {
		details["classification"] = map[string]interface{}{
			"category":   incident.Status.Classification.Category,
			"severity":   incident.Status.Classification.Severity,
			"confidence": incident.Status.Classification.Confidence,
		}
	}

	// Summary info
	summary := incident.Status.Summary
	if summary.RestartCountDelta != nil {
		details["restart_count"] = *summary.RestartCountDelta
	}
	if len(summary.AffectedPods) > 0 {
		details["affected_pods"] = summary.AffectedPods
	}

	// Top evidence (bounded)
	if incident.Status.Classification != nil && len(incident.Status.Classification.PrimaryEvidence) > 0 {
		evidence := incident.Status.Classification.PrimaryEvidence
		if len(evidence) > 5 {
			evidence = evidence[:5]
		}
		details["primary_evidence"] = evidence
	}

	// Suggested next step
	if len(incident.Status.Hypotheses) > 0 {
		hyp := incident.Status.Hypotheses[0]
		if len(hyp.SuggestedFixes) > 0 {
			details["suggested_fix"] = hyp.SuggestedFixes[0]
		}
	}

	return details
}

// buildSource creates a source identifier for the incident.
func (n *PagerDutyNotifier) buildSource(incident *v1alpha1.Incident) string {
	workload := incident.Spec.WorkloadRef
	return fmt.Sprintf("%s/%s/%s", incident.Spec.Scope.Namespace, workload.Kind, workload.Name)
}

// mapSeverity maps incident severity to PagerDuty severity.
// PagerDuty severity values: "critical", "error", "warning", "info"
func (n *PagerDutyNotifier) mapSeverity(incident *v1alpha1.Incident) string {
	if incident.Status.Classification == nil {
		return severityWarning // Default
	}

	switch incident.Status.Classification.Severity {
	case "Critical":
		return "critical"
	case "Warning":
		return "warning"
	case "Info":
		return "info"
	default:
		return "warning" // Default fallback
	}
}

// sendEvent sends the event to PagerDuty Events API v2.
func (n *PagerDutyNotifier) sendEvent(ctx context.Context, event *pagerDutyEvent) (*pagerDutyResponse, error) {
	jsonData, err := json.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal event: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", n.apiURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := n.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	// Parse response
	var pdResp pagerDutyResponse
	if err := json.NewDecoder(resp.Body).Decode(&pdResp); err != nil {
		// If response body parsing fails, still check status code
		if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("pagerduty API returned status %d", resp.StatusCode)
		}
		// Return partial response if decode fails but status is OK
		return &pdResp, nil
	}

	// Check for errors in response
	if len(pdResp.Errors) > 0 {
		return nil, fmt.Errorf("pagerduty API errors: %v", pdResp.Errors)
	}

	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("pagerduty API returned status %d: %s", resp.StatusCode, pdResp.Message)
	}

	return &pdResp, nil
}

// pagerDutyEvent represents a PagerDuty Events API v2 event.
type pagerDutyEvent struct {
	Payload     pagerDutyPayload `json:"payload"`
	RoutingKey  string           `json:"routing_key"`
	EventAction string           `json:"event_action"` // "trigger", "acknowledge", "resolve"
	DedupKey    string           `json:"dedup_key,omitempty"`
}

// pagerDutyPayload represents the payload of a PagerDuty event.
type pagerDutyPayload struct {
	Details   map[string]interface{} `json:"details,omitempty"`
	Summary   string                 `json:"summary"`
	Source    string                 `json:"source"`
	Severity  string                 `json:"severity"` // "critical", "error", "warning", "info"
	Timestamp string                 `json:"timestamp"`
}

// pagerDutyResponse represents a response from PagerDuty Events API v2.
type pagerDutyResponse struct {
	Status   string   `json:"status"`
	Message  string   `json:"message"`
	DedupKey string   `json:"dedup_key"`
	Errors   []string `json:"errors,omitempty"`
}
