package pagerduty

import (
	"bytes"
	"context"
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
	// pagerDutyEventsAPIURL is the PagerDuty Events API v2 endpoint.
	pagerDutyEventsAPIURL = "https://events.pagerduty.com/v2/enqueue"

	// maxSummaryLength is the maximum length for the summary field (1024 chars per PagerDuty).
	maxSummaryLength = 1000

	// maxDetailsLength is a conservative limit for details JSON.
	maxDetailsLength = 8000
)

// PagerDutyNotifier implements the notify.Notifier interface for PagerDuty.
// It uses PagerDuty Events API v2 to create and update incidents.
type PagerDutyNotifier struct {
	routingKey string
	httpClient *http.Client
}

// NewPagerDutyNotifier creates a new PagerDuty notifier.
// routingKey should be a PagerDuty integration key (e.g., from environment variable or Secret).
func NewPagerDutyNotifier(routingKey string) *PagerDutyNotifier {
	return &PagerDutyNotifier{
		routingKey: routingKey,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Notify sends a notification to PagerDuty.
// It implements deduplication by using the incident key as the dedup_key.
// If an existing delivery exists, it updates the incident; otherwise, it creates a new one.
func (n *PagerDutyNotifier) Notify(ctx context.Context, incident *v1alpha1.Incident, deliveryContext *notify.DeliveryContext) (*notify.NotificationResult, error) {
	if n.routingKey == "" {
		metrics.RecordNotificationFailed("pagerduty")
		return &notify.NotificationResult{
			Success: false,
			Error:   "PagerDuty routing key not configured",
		}, fmt.Errorf("pagerduty routing key not configured")
	}

	// Determine event action: trigger for new/updates, resolve for resolved incidents
	eventAction := "trigger"
	if incident.Status.Summary.State == v1alpha1.IncidentStateResolved {
		eventAction = "resolve"
	}

	// Build the event payload
	payload, err := n.buildEventPayload(incident, eventAction)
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
	externalID := incident.Spec.IncidentKey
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

// buildEventPayload constructs a PagerDuty Events API v2 payload from an incident.
// It implements severity mapping and message size bounding.
func (n *PagerDutyNotifier) buildEventPayload(incident *v1alpha1.Incident, eventAction string) (*pagerDutyEvent, error) {
	// Use incident key as dedup key for deduplication
	dedupKey := incident.Spec.IncidentKey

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
		detailsJSON, _ = json.Marshal(details)
	}

	// Map severity to PagerDuty severity
	severity := n.mapSeverity(incident)

	// Build source identifier
	source := n.buildSource(incident)

	event := &pagerDutyEvent{
		RoutingKey:  n.routingKey,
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

// sendEvent sends the event to PagerDuty Events API v2.
func (n *PagerDutyNotifier) sendEvent(ctx context.Context, event *pagerDutyEvent) (*pagerDutyResponse, error) {
	jsonData, err := json.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal event: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", pagerDutyEventsAPIURL, bytes.NewBuffer(jsonData))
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
	RoutingKey  string           `json:"routing_key"`
	EventAction string           `json:"event_action"` // "trigger", "acknowledge", "resolve"
	DedupKey    string           `json:"dedup_key,omitempty"`
	Payload     pagerDutyPayload `json:"payload"`
}

// pagerDutyPayload represents the payload of a PagerDuty event.
type pagerDutyPayload struct {
	Summary   string                 `json:"summary"`
	Source    string                 `json:"source"`
	Severity  string                 `json:"severity"` // "critical", "error", "warning", "info"
	Timestamp string                 `json:"timestamp"`
	Details   map[string]interface{} `json:"details,omitempty"`
}

// pagerDutyResponse represents a response from PagerDuty Events API v2.
type pagerDutyResponse struct {
	Status   string   `json:"status"`
	Message  string   `json:"message"`
	DedupKey string   `json:"dedup_key"`
	Errors   []string `json:"errors,omitempty"`
}
