package alertmanager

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

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/metrics"
	"github.com/aimarjs/kubernetes-rca/internal/notify"
)

const (
	// alertmanagerWebhookVersion is the version of the Alertmanager webhook payload format.
	alertmanagerWebhookVersion = "4"

	// alertmanagerWebhookTimeout is the timeout for HTTP requests to Alertmanager.
	alertmanagerWebhookTimeout = 10 * time.Second
)

// AlertmanagerNotifier implements the notify.Notifier interface for Alertmanager.
// It sends alerts to Alertmanager via webhook using the standard Alertmanager webhook payload format.
type AlertmanagerNotifier struct {
	webhookURL string
	httpClient *http.Client
}

// NewAlertmanagerNotifier creates a new Alertmanager notifier.
// webhookURL should be the Alertmanager webhook receiver URL (e.g., http://alertmanager:9093/api/v1/alerts).
func NewAlertmanagerNotifier(webhookURL string) *AlertmanagerNotifier {
	return &AlertmanagerNotifier{
		webhookURL: webhookURL,
		httpClient: &http.Client{
			Timeout: alertmanagerWebhookTimeout,
		},
	}
}

// Notify sends a notification to Alertmanager via webhook.
// It implements deduplication by using a fingerprint (incidentKey + category + severity) as the fingerprint.
func (n *AlertmanagerNotifier) Notify(ctx context.Context, incident *v1alpha1.Incident, deliveryContext *notify.DeliveryContext) (*notify.NotificationResult, error) {
	if n.webhookURL == "" {
		metrics.RecordNotificationFailed("alertmanager")
		return &notify.NotificationResult{
			Success: false,
			Error:   "Alertmanager webhook URL not configured",
		}, fmt.Errorf("alertmanager webhook URL not configured")
	}

	// Compute dedupe fingerprint: incidentKey + category + severity
	dedupeFingerprint := n.computeDedupeFingerprint(incident)

	// Build the webhook payload
	payload, err := n.buildWebhookPayload(incident, dedupeFingerprint, deliveryContext)
	if err != nil {
		metrics.RecordNotificationFailed("alertmanager")
		return &notify.NotificationResult{
			Success: false,
			Error:   fmt.Sprintf("failed to build webhook payload: %v", err),
		}, fmt.Errorf("failed to build webhook payload: %w", err)
	}

	// Send the webhook
	err = n.sendWebhook(ctx, payload)
	if err != nil {
		metrics.RecordNotificationFailed("alertmanager")
		return &notify.NotificationResult{
			Success: false,
			Error:   fmt.Sprintf("failed to send webhook: %v", err),
		}, fmt.Errorf("failed to send webhook: %w", err)
	}

	result := &notify.NotificationResult{
		Success:    true,
		ExternalID: dedupeFingerprint,
	}
	metrics.RecordNotificationSent("alertmanager")
	return result, nil
}

// computeDedupeFingerprint generates a stable fingerprint for deduplication.
// The fingerprint is based on: incidentKey + category + severity
func (n *AlertmanagerNotifier) computeDedupeFingerprint(incident *v1alpha1.Incident) string {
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

// buildWebhookPayload constructs an Alertmanager webhook payload from an incident.
// The payload follows the Alertmanager webhook format (version 4).
func (n *AlertmanagerNotifier) buildWebhookPayload(incident *v1alpha1.Incident, fingerprint string, deliveryContext *notify.DeliveryContext) (*alertmanagerWebhookPayload, error) {
	// Determine alert status
	alertStatus := "firing"
	if incident.Status.Summary.State == v1alpha1.IncidentStateResolved {
		alertStatus = "resolved"
	}

	// Build labels
	labels := n.buildLabels(incident, fingerprint)

	// Build annotations
	annotations := n.buildAnnotations(incident)

	// Determine startsAt and endsAt
	startsAt := incident.CreationTimestamp.Time
	if incident.Status.Summary.LastObservedAt != nil {
		startsAt = incident.Status.Summary.LastObservedAt.Time
	}

	endsAt := time.Time{} // Zero time for firing alerts
	if alertStatus == "resolved" {
		endsAt = time.Now()
	}

	// Build alert
	alert := alertmanagerAlert{
		Status:      alertStatus,
		Labels:      labels,
		Annotations: annotations,
		StartsAt:    startsAt.Format(time.RFC3339),
		EndsAt:      endsAt.Format(time.RFC3339),
		Fingerprint: fingerprint,
	}

	// Build group labels (common labels across all alerts in group)
	groupLabels := make(map[string]string)
	if incident.Status.Classification != nil {
		groupLabels["category"] = incident.Status.Classification.Category
		groupLabels["severity"] = n.mapSeverityToAlertmanager(incident)
	}
	groupLabels["namespace"] = incident.Spec.Scope.Namespace

	// Build payload
	payload := &alertmanagerWebhookPayload{
		Version:            alertmanagerWebhookVersion,
		GroupKey:           n.buildGroupKey(incident),
		TruncatedAlerts:    0,
		Status:             alertStatus,
		Receiver:           deliveryContext.Target,
		GroupLabels:        groupLabels,
		CommonLabels:       labels,
		CommonAnnotations:  annotations,
		ExternalURL:        "", // Can be configured if needed
		Alerts:             []alertmanagerAlert{alert},
	}

	return payload, nil
}

// buildLabels builds Alertmanager labels from an incident.
func (n *AlertmanagerNotifier) buildLabels(incident *v1alpha1.Incident, fingerprint string) map[string]string {
	labels := make(map[string]string)

	// Standard Alertmanager labels
	labels["alertname"] = "KubernetesRCAIncident"
	labels["fingerprint"] = fingerprint

	// Incident-specific labels
	labels["incident_key"] = incident.Spec.IncidentKey
	labels["incident_name"] = incident.Name
	labels["namespace"] = incident.Spec.Scope.Namespace
	labels["workload_kind"] = incident.Spec.WorkloadRef.Kind
	labels["workload_name"] = incident.Spec.WorkloadRef.Name
	labels["container"] = incident.Spec.Scope.ContainerName

	// Classification labels
	if incident.Status.Classification != nil {
		labels["category"] = incident.Status.Classification.Category
		labels["severity"] = n.mapSeverityToAlertmanager(incident)
		labels["confidence"] = fmt.Sprintf("%.2f", incident.Status.Classification.Confidence)
	}

	// State label
	labels["state"] = string(incident.Status.Summary.State)

	return labels
}

// buildAnnotations builds Alertmanager annotations from an incident.
func (n *AlertmanagerNotifier) buildAnnotations(incident *v1alpha1.Incident) map[string]string {
	annotations := make(map[string]string)

	// Summary annotation
	summary := n.buildSummary(incident)
	annotations["summary"] = summary

	// Description annotation
	description := n.buildDescription(incident)
	annotations["description"] = description

	// Additional metadata
	if incident.Status.Classification != nil {
		if len(incident.Status.Classification.PrimaryEvidence) > 0 {
			// Include top evidence items
			evidence := incident.Status.Classification.PrimaryEvidence
			if len(evidence) > 3 {
				evidence = evidence[:3]
			}
			for i, ev := range evidence {
				annotations[fmt.Sprintf("evidence_%d", i+1)] = ev
			}
		}
	}

	return annotations
}

// buildSummary creates a concise summary for the alert.
func (n *AlertmanagerNotifier) buildSummary(incident *v1alpha1.Incident) string {
	workload := incident.Spec.WorkloadRef
	var parts []string

	if incident.Status.Classification != nil {
		parts = append(parts, fmt.Sprintf("%s - %s",
			incident.Status.Classification.Severity,
			incident.Status.Classification.Category))
	} else {
		parts = append(parts, "Incident detected")
	}

	parts = append(parts, fmt.Sprintf("%s/%s in %s",
		workload.Kind, workload.Name, incident.Spec.Scope.Namespace))

	return fmt.Sprintf("%s", parts[0])
}

// buildDescription creates a detailed description for the alert.
func (n *AlertmanagerNotifier) buildDescription(incident *v1alpha1.Incident) string {
	var parts []string

	workload := incident.Spec.WorkloadRef
	parts = append(parts, fmt.Sprintf("Workload: %s/%s", workload.Kind, workload.Name))
	parts = append(parts, fmt.Sprintf("Namespace: %s", incident.Spec.Scope.Namespace))
	parts = append(parts, fmt.Sprintf("Container: %s", incident.Spec.Scope.ContainerName))
	parts = append(parts, fmt.Sprintf("State: %s", incident.Status.Summary.State))

	if incident.Status.Classification != nil {
		parts = append(parts, fmt.Sprintf("Category: %s", incident.Status.Classification.Category))
		parts = append(parts, fmt.Sprintf("Severity: %s", incident.Status.Classification.Severity))
		parts = append(parts, fmt.Sprintf("Confidence: %.0f%%", incident.Status.Classification.Confidence*100))
	}

	if incident.Status.Summary.RestartCountDelta != nil {
		parts = append(parts, fmt.Sprintf("Restarts: %d", *incident.Status.Summary.RestartCountDelta))
	}

	if len(incident.Status.Summary.AffectedPods) > 0 {
		pods := incident.Status.Summary.AffectedPods
		if len(pods) > 5 {
			pods = pods[:5]
		}
		parts = append(parts, fmt.Sprintf("Affected Pods: %v", pods))
	}

	// Join all parts with newlines
	return strings.Join(parts, "\n")
}

// mapSeverityToAlertmanager maps incident severity to Alertmanager severity.
// Alertmanager uses lowercase severity values: "critical", "warning", "info"
func (n *AlertmanagerNotifier) mapSeverityToAlertmanager(incident *v1alpha1.Incident) string {
	if incident.Status.Classification == nil {
		return "warning" // Default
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

// buildGroupKey creates a group key for alert grouping.
func (n *AlertmanagerNotifier) buildGroupKey(incident *v1alpha1.Incident) string {
	var category, severity string

	if incident.Status.Classification != nil {
		category = incident.Status.Classification.Category
		severity = incident.Status.Classification.Severity
	}

	// Group by category and severity
	return fmt.Sprintf("{}:{category=\"%s\",severity=\"%s\"}", category, severity)
}

// sendWebhook sends the payload to Alertmanager via HTTP POST.
func (n *AlertmanagerNotifier) sendWebhook(ctx context.Context, payload *alertmanagerWebhookPayload) error {
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", n.webhookURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := n.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("alertmanager webhook returned status %d", resp.StatusCode)
	}

	return nil
}

// alertmanagerWebhookPayload represents an Alertmanager webhook payload (version 4).
type alertmanagerWebhookPayload struct {
	Version           string                   `json:"version"`
	GroupKey          string                   `json:"groupKey"`
	TruncatedAlerts   int                      `json:"truncatedAlerts"`
	Status            string                   `json:"status"` // "firing" or "resolved"
	Receiver          string                   `json:"receiver"`
	GroupLabels       map[string]string        `json:"groupLabels"`
	CommonLabels      map[string]string        `json:"commonLabels"`
	CommonAnnotations map[string]string        `json:"commonAnnotations"`
	ExternalURL       string                   `json:"externalURL"`
	Alerts            []alertmanagerAlert      `json:"alerts"`
}

// alertmanagerAlert represents a single alert in the webhook payload.
type alertmanagerAlert struct {
	Status      string            `json:"status"`      // "firing" or "resolved"
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	StartsAt    string            `json:"startsAt"`    // RFC3339 timestamp
	EndsAt      string            `json:"endsAt"`      // RFC3339 timestamp (zero time for firing alerts)
	Fingerprint string            `json:"fingerprint"` // Unique identifier for deduplication
}
