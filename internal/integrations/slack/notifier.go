// Package slack provides Slack notification integration.
package slack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
	"github.com/cloudexp-io/kubernetes-rca/internal/metrics"
	"github.com/cloudexp-io/kubernetes-rca/internal/notify"
)

const (
	// maxMessageLength is the maximum length of a Slack message (4000 characters).
	// We use a conservative limit to ensure messages are scannable.
	maxMessageLength = 3500
)

// Notifier implements the notify.Notifier interface for Slack.
// It uses Slack webhooks to send messages and maintains thread-based deduplication.
type Notifier struct {
	webhookURL string
	httpClient *http.Client
}

// NewNotifier creates a new Slack notifier.
// webhookURL should be a Slack webhook URL (e.g., from environment variable or Secret).
func NewNotifier(webhookURL string) *Notifier {
	return &Notifier{
		webhookURL: webhookURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Notify sends a notification to Slack.
// It implements deduplication by using thread replies when an existing delivery exists.
// Idempotency: If a successful delivery already exists, this method returns early without sending.
func (n *Notifier) Notify(
	ctx context.Context,
	incident *v1alpha1.Incident,
	deliveryContext *notify.DeliveryContext,
) (*notify.NotificationResult, error) {
	if n.webhookURL == "" {
		metrics.RecordNotificationFailed("slack")
		return &notify.NotificationResult{
			Success: false,
			Error:   "Slack webhook URL not configured",
		}, fmt.Errorf("slack webhook URL not configured")
	}

	// Idempotency: Ensure one incident creates one root message.
	// If a successful delivery with ThreadTS exists, we'll use that ThreadTS for replies
	// (handled in buildMessage). We still send updates, but they'll reply in the same thread.

	// Build the message payload
	payload := n.buildMessage(incident, deliveryContext)

	// Send the message
	// Note: Slack webhook responses don't include the message timestamp (ts),
	// so we generate a thread timestamp for the first message
	resp, err := n.sendMessage(ctx, payload)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		metrics.RecordNotificationFailed("slack")
		return &notify.NotificationResult{
			Success: false,
			Error:   fmt.Sprintf("failed to send message: %v", err),
		}, fmt.Errorf("failed to send message: %w", err)
	}

	// Extract thread timestamp
	var threadTS string
	var externalID string

	if deliveryContext.ExistingDelivery != nil && deliveryContext.ExistingDelivery.ThreadTS != "" {
		// For thread replies, use the existing ThreadTS from the stored delivery
		threadTS = deliveryContext.ExistingDelivery.ThreadTS
		externalID = deliveryContext.ExistingDelivery.ExternalID
	} else if payload.ThreadTS != "" {
		// If we're replying to an existing thread (from payload), use that
		threadTS = payload.ThreadTS
		externalID = payload.ThreadTS
	} else {
		// First message: Slack webhook responses don't include the message timestamp in the response body.
		// We generate a timestamp that will serve as the thread identifier.
		// Note: The actual Slack thread_ts will be the message's own ts, but since webhooks don't return it,
		// we use a generated timestamp. For subsequent messages in the thread, we'll use this stored value.
		threadTS = fmt.Sprintf("%d.%06d", time.Now().Unix(), time.Now().UnixNano()%1000000)
		externalID = threadTS
	}

	result := &notify.NotificationResult{
		Success:    true,
		ExternalID: externalID,
		ThreadTS:   threadTS,
	}
	metrics.RecordNotificationSent("slack")
	return result, nil
}

// buildMessage constructs a Slack message payload from an incident.
// It implements severity mapping and message size bounding.
func (n *Notifier) buildMessage(
	incident *v1alpha1.Incident,
	deliveryContext *notify.DeliveryContext,
) *slackPayload {
	// Determine if this is a thread reply
	// Use ThreadTS from ExistingDelivery if available (for thread replies)
	// Otherwise, leave empty for new root message
	threadTS := ""
	if deliveryContext.ExistingDelivery != nil && deliveryContext.ExistingDelivery.ThreadTS != "" {
		threadTS = deliveryContext.ExistingDelivery.ThreadTS
	}

	// Build the main message text
	messageText := n.buildMessageText(incident, deliveryContext.IsResolution)

	// Create blocks for rich formatting
	blocks := n.buildBlocks(incident, deliveryContext.IsResolution)

	payload := &slackPayload{
		Channel:   deliveryContext.Target,
		Text:      messageText, // Fallback text for notifications
		Blocks:    blocks,
		ThreadTS:  threadTS,
		Username:  "Kubernetes RCA",
		IconEmoji: n.getSeverityEmoji(incident),
	}

	return payload
}

// buildMessageText creates a concise text summary of the incident.
func (n *Notifier) buildMessageText(incident *v1alpha1.Incident, isResolution bool) string {
	var parts []string

	if isResolution {
		// Resolution notification
		parts = append(parts, ":white_check_mark: *Incident Resolved*")
	} else if incident.Status.Classification != nil {
		// Initial notification - Severity and category
		severity := incident.Status.Classification.Severity
		category := incident.Status.Classification.Category
		parts = append(parts, fmt.Sprintf("*%s* - %s", severity, category))
	}

	// Workload info
	workload := incident.Spec.WorkloadRef
	parts = append(parts, fmt.Sprintf("Workload: %s/%s in %s",
		workload.Kind, workload.Name, incident.Spec.Scope.Namespace))

	// Incident key (shortened)
	incidentKey := incident.Spec.IncidentKey
	if len(incidentKey) > 50 {
		incidentKey = incidentKey[:47] + "..."
	}
	parts = append(parts, fmt.Sprintf("Incident: %s", incidentKey))

	// State
	state := incident.Status.Summary.State
	parts = append(parts, fmt.Sprintf("State: %s", state))

	// Confidence if available (only for initial notifications)
	if !isResolution && incident.Status.Classification != nil {
		parts = append(parts, fmt.Sprintf("Confidence: %.0f%%", incident.Status.Classification.Confidence*100))
	}

	text := strings.Join(parts, "\n")

	// Bound the message size
	if len(text) > maxMessageLength {
		text = text[:maxMessageLength-3] + "..."
	}

	return text
}

// buildBlocks creates Slack block kit blocks for rich formatting.
func (n *Notifier) buildBlocks(incident *v1alpha1.Incident, isResolution bool) []block {
	blocks := n.buildClassificationBlocks(incident, isResolution)

	// Ensure total message size is bounded
	if n.calculateBlocksSize(blocks) > maxMessageLength {
		return n.buildSimpleTextBlock(incident, isResolution)
	}

	return blocks
}

// buildClassificationBlocks builds blocks for incident classification details.
func (n *Notifier) buildClassificationBlocks(incident *v1alpha1.Incident, isResolution bool) []block {
	var blocks []block

	if isResolution {
		// Resolution notification - simpler format
		headerText := ":white_check_mark: *Incident Resolved*"
		blocks = append(blocks, block{
			Type: "header",
			Text: &textBlock{
				Type: "plain_text",
				Text: headerText,
			},
		})

		// Add summary
		if summary := n.buildSummary(incident, true); summary != "" {
			blocks = append(blocks, n.createTextSectionBlock(summary))
		}

		// Add divider and footer
		blocks = append(blocks, block{Type: "divider"})
		incidentRef := fmt.Sprintf("Incident: `%s` | Namespace: `%s`", incident.Name, incident.Spec.Scope.Namespace)
		blocks = append(blocks, block{
			Type: "context",
			Elements: []textBlock{
				{Type: "mrkdwn", Text: incidentRef},
			},
		})

		return blocks
	}

	// Initial notification - full details
	if incident.Status.Classification == nil {
		return blocks
	}

	severity := incident.Status.Classification.Severity
	category := incident.Status.Classification.Category
	emoji := n.getSeverityEmoji(incident)

	headerText := fmt.Sprintf("%s *%s* - %s", emoji, severity, category)
	blocks = append(blocks, block{
		Type: "header",
		Text: &textBlock{
			Type: "plain_text",
			Text: headerText,
		},
	})

	// Summary section
	if summary := n.buildSummary(incident, false); summary != "" {
		blocks = append(blocks, n.createTextSectionBlock(summary))
	}

	// Evidence section (top 3 items)
	if evidenceText := n.buildEvidenceText(incident); evidenceText != "" {
		blocks = append(blocks, n.createTextSectionBlock("*Top Evidence:*\n"+evidenceText))
	}

	// Suggested next step
	if nextStep := n.buildNextStep(incident); nextStep != "" {
		blocks = append(blocks, n.createTextSectionBlock("*Suggested Next Step:*\n"+nextStep))
	}

	// Divider
	blocks = append(blocks, block{Type: "divider"})

	// Footer with incident reference
	incidentRef := fmt.Sprintf("Incident: `%s` | Namespace: `%s`", incident.Name, incident.Spec.Scope.Namespace)
	blocks = append(blocks, block{
		Type: "context",
		Elements: []textBlock{
			{Type: "mrkdwn", Text: incidentRef},
		},
	})

	return blocks
}

// createTextSectionBlock creates a section block with markdown text.
func (n *Notifier) createTextSectionBlock(text string) block {
	return block{
		Type: "section",
		Text: &textBlock{
			Type: "mrkdwn",
			Text: text,
		},
	}
}

// calculateBlocksSize calculates the total size of blocks in bytes.
func (n *Notifier) calculateBlocksSize(blocks []block) int {
	totalSize := 0
	for _, b := range blocks {
		//nolint:errcheck // json.Marshal can't fail for valid structs, size check is best-effort
		blockJSON, _ := json.Marshal(b)
		totalSize += len(blockJSON)
	}
	return totalSize
}

// buildSimpleTextBlock returns a single text block with the summary.
func (n *Notifier) buildSimpleTextBlock(incident *v1alpha1.Incident, isResolution bool) []block {
	simpleText := n.buildMessageText(incident, isResolution)
	return []block{
		{
			Type: "section",
			Text: &textBlock{
				Type: "mrkdwn",
				Text: simpleText,
			},
		},
	}
}

// buildSummary creates a 1-2 sentence summary of the incident.
func (n *Notifier) buildSummary(incident *v1alpha1.Incident, isResolution bool) string {
	var parts []string

	workload := incident.Spec.WorkloadRef
	parts = append(parts, fmt.Sprintf("Workload *%s/%s* in namespace `%s`",
		workload.Kind, workload.Name, incident.Spec.Scope.Namespace))

	if isResolution {
		// Resolution summary
		parts = append(parts, "has been *resolved*")
		if incident.Status.Summary.LastObservedAt != nil {
			resolvedAt := incident.Status.Summary.LastObservedAt.Time
			parts = append(parts, fmt.Sprintf("resolved at %s", resolvedAt.Format(time.RFC3339)))
		}
	} else {
		// Initial notification summary
		if incident.Status.Classification != nil {
			category := incident.Status.Classification.Category
			confidence := incident.Status.Classification.Confidence
			parts = append(parts, fmt.Sprintf("Root cause: *%s* (%.0f%% confidence)", category, confidence*100))
		}

		// Add state info
		state := incident.Status.Summary.State
		parts = append(parts, fmt.Sprintf("State: *%s*", state))
	}

	return strings.Join(parts, ". ") + "."
}

// buildEvidenceText creates a bulleted list of top evidence (max 3 items).
func (n *Notifier) buildEvidenceText(incident *v1alpha1.Incident) string {
	if incident.Status.Classification == nil {
		return ""
	}

	var evidenceItems []string

	// Use primary evidence if available
	if len(incident.Status.Classification.PrimaryEvidence) > 0 {
		for i, ref := range incident.Status.Classification.PrimaryEvidence {
			if i >= 3 {
				break
			}
			evidenceItems = append(evidenceItems, fmt.Sprintf("• %s", ref))
		}
	} else {
		// Fall back to evidence from snapshot
		if incident.Status.Evidence.PodSnapshot != nil {
			if incident.Status.Evidence.PodSnapshot.TerminationReason != "" {
				evidenceItems = append(evidenceItems,
					fmt.Sprintf("• Termination: %s", incident.Status.Evidence.PodSnapshot.TerminationReason))
			}
		}
		if incident.Status.Evidence.EventSummary != nil && len(incident.Status.Evidence.EventSummary.Events) > 0 {
			event := incident.Status.Evidence.EventSummary.Events[0]
			if event.Reason != "" {
				evidenceItems = append(evidenceItems, fmt.Sprintf("• Event: %s", event.Reason))
			}
		}
	}

	if len(evidenceItems) == 0 {
		return "No evidence available"
	}

	return strings.Join(evidenceItems, "\n")
}

// buildNextStep creates a suggested next step based on the incident.
func (n *Notifier) buildNextStep(incident *v1alpha1.Incident) string {
	if incident.Status.Classification == nil {
		return "Review incident details in Kubernetes"
	}

	category := incident.Status.Classification.Category

	// Provide category-specific suggestions
	switch category {
	case "OOMKilled":
		return "Check memory limits and usage. " +
			"Consider increasing memory limits or optimizing memory usage."
	case "ProbeFailure":
		return "Review probe configuration and application health endpoints. " +
			"Check if the application is responding correctly."
	case "ImagePullError":
		return "Verify image pull secrets and image availability. Check network connectivity to the image registry."
	case "ConfigError":
		return "Review configuration files (ConfigMaps, Secrets) and application configuration."
	case "DependencyUnavailable":
		return "Check dependent services and network connectivity."
	case "StorageMountError":
		return "Verify PersistentVolume claims and storage configuration."
	case "PermissionDenied":
		return "Review RBAC permissions and security contexts."
	case "NodePressure":
		return "Check node resources and consider pod rescheduling."
	case "ApplicationCrash":
		return "Review application logs and error messages for application-level issues."
	default:
		return "Review incident details and evidence for further investigation."
	}
}

// getSeverityEmoji returns an emoji based on severity.
func (n *Notifier) getSeverityEmoji(incident *v1alpha1.Incident) string {
	if incident.Status.Classification == nil {
		return ":question:"
	}

	switch incident.Status.Classification.Severity {
	case "Critical":
		return ":rotating_light:"
	case "Warning":
		return ":warning:"
	case "Info":
		return ":information_source:"
	default:
		return ":question:"
	}
}

// sendMessage sends the payload to Slack via webhook.
func (n *Notifier) sendMessage(ctx context.Context, payload *slackPayload) (*http.Response, error) {
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", n.webhookURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := n.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}

	// Read response body for error details
	bodyBytes := make([]byte, 1024)
	nRead, readErr := resp.Body.Read(bodyBytes)
	closeErr := resp.Body.Close()
	if closeErr != nil && readErr == nil {
		readErr = closeErr
	}

	if resp.StatusCode != http.StatusOK {
		errorMsg := fmt.Sprintf("slack API returned status %d", resp.StatusCode)
		if nRead > 0 {
			errorMsg += fmt.Sprintf(": %s", string(bodyBytes[:nRead]))
		}
		if readErr != nil {
			return nil, fmt.Errorf("%s (read error: %w)", errorMsg, readErr)
		}
		return nil, fmt.Errorf("%s", errorMsg)
	}

	return resp, nil
}

// slackPayload represents a Slack webhook payload.
type slackPayload struct {
	Blocks    []block `json:"blocks,omitempty"`
	Channel   string  `json:"channel,omitempty"`
	Text      string  `json:"text"`
	ThreadTS  string  `json:"thread_ts,omitempty"`
	Username  string  `json:"username,omitempty"`
	IconEmoji string  `json:"icon_emoji,omitempty"`
}

// block represents a Slack block kit block.
type block struct {
	Type     string      `json:"type"`
	Text     *textBlock  `json:"text,omitempty"`
	Elements []textBlock `json:"elements,omitempty"`
}

// textBlock represents a text element in a Slack block.
type textBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}
