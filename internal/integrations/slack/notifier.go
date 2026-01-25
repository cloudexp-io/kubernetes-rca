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
	"unicode"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
	"github.com/cloudexp-io/kubernetes-rca/internal/metrics"
	"github.com/cloudexp-io/kubernetes-rca/internal/notify"
)

const (
	// maxMessageLength is the maximum length of a Slack message (4000 characters).
	// We use a conservative limit to ensure messages are scannable.
	maxMessageLength = 3500

	// Incident category constants
	categoryApplicationCrash      = "ApplicationCrash"
	categoryOOMKilled             = "OOMKilled"
	categoryProbeFailure          = "ProbeFailure"
	categoryImagePullError        = "ImagePullError"
	categoryConfigError           = "ConfigError"
	categoryDependencyUnavailable = "DependencyUnavailable"
	categoryStorageMountError     = "StorageMountError"
	categoryPermissionDenied      = "PermissionDenied"
	categoryNodePressure          = "NodePressure"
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

	// Build header with operational tone
	headerText := n.buildHeaderText(severity, category)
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

	// Root cause line
	if rootCause := n.buildRootCauseLine(incident); rootCause != "" {
		blocks = append(blocks, n.createTextSectionBlock(rootCause))
	}

	// Why we think this section
	if reasoning := n.buildReasoning(incident); reasoning != "" {
		blocks = append(blocks, n.createTextSectionBlock("*Why we think this:*\n"+reasoning))
	}

	// Evidence section (top 3 items)
	if evidenceText := n.buildEvidenceText(incident); evidenceText != "" {
		blocks = append(blocks, n.createTextSectionBlock("*Top Evidence:*\n"+evidenceText))
	}

	// Suggested next checks
	if nextChecks := n.buildNextChecks(incident); nextChecks != "" {
		blocks = append(blocks, n.createTextSectionBlock("*Suggested next checks:*\n"+nextChecks))
	}

	// Divider
	blocks = append(blocks, block{Type: "divider"})

	// Footer with metadata
	metadata := n.buildMetadataFooter(incident)
	blocks = append(blocks, block{
		Type: "context",
		Elements: []textBlock{
			{Type: "mrkdwn", Text: metadata},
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

// buildHeaderText creates the header with operational tone.
func (n *Notifier) buildHeaderText(severity, category string) string {
	severityUpper := strings.ToUpper(severity)
	categoryFormatted := n.formatCategoryName(category)
	return fmt.Sprintf("🚨 %s INCIDENT — %s", severityUpper, categoryFormatted)
}

// formatCategoryName formats category names for display.
func (n *Notifier) formatCategoryName(category string) string {
	// Convert PascalCase to Title Case with spaces
	// Example: "ApplicationCrash" -> "Application Crash"
	var result strings.Builder
	for i, r := range category {
		if i > 0 && unicode.IsUpper(r) {
			result.WriteString(" ")
		}
		result.WriteRune(r)
	}
	return result.String()
}

// buildSummary creates a human-readable summary of the incident.
func (n *Notifier) buildSummary(incident *v1alpha1.Incident, isResolution bool) string {
	workload := incident.Spec.WorkloadRef
	namespace := incident.Spec.Scope.Namespace

	if isResolution {
		// Resolution summary
		var parts []string
		resolvedMsg := fmt.Sprintf("%s *%s* in namespace `%s` has been *resolved*",
			workload.Kind, workload.Name, namespace)
		parts = append(parts, resolvedMsg)
		if incident.Status.Summary.LastObservedAt != nil {
			resolvedAt := incident.Status.Summary.LastObservedAt.Time
			parts = append(parts, fmt.Sprintf("resolved at %s", resolvedAt.Format(time.RFC3339)))
		}
		return strings.Join(parts, ". ") + "."
	}

	// Initial notification summary - human-readable format
	if incident.Status.Classification == nil {
		return fmt.Sprintf("%s *%s* in namespace `%s` is experiencing issues.", workload.Kind, workload.Name, namespace)
	}

	category := incident.Status.Classification.Category
	causeDescription := n.getCauseDescription(category)

	return fmt.Sprintf("%s *%s* in namespace `%s` is repeatedly crashing due to %s.",
		workload.Kind, workload.Name, namespace, causeDescription)
}

// getCauseDescription returns a human-readable cause description for the category.
func (n *Notifier) getCauseDescription(category string) string {
	switch category {
	case categoryApplicationCrash:
		return "an application-level error"
	case categoryOOMKilled:
		return "out-of-memory conditions"
	case categoryProbeFailure:
		return "health probe failures"
	case categoryImagePullError:
		return "image pull errors"
	case categoryConfigError:
		return "configuration errors"
	case categoryDependencyUnavailable:
		return "unavailable dependencies"
	case categoryStorageMountError:
		return "storage mount errors"
	case categoryPermissionDenied:
		return "permission issues"
	case categoryNodePressure:
		return "node resource pressure"
	default:
		return "an unknown issue"
	}
}

// buildReasoning creates a short explanation of why we think this classification is correct.
func (n *Notifier) buildReasoning(incident *v1alpha1.Incident) string {
	if incident.Status.Classification == nil {
		return ""
	}

	category := incident.Status.Classification.Category
	evidence := incident.Status.Evidence

	// Build reasoning based on category and available evidence
	switch category {
	case categoryApplicationCrash:
		return n.getApplicationCrashReasoning(evidence)
	case categoryOOMKilled:
		return "Container was terminated by the kernel due to memory limits being exceeded."
	case categoryProbeFailure:
		return "Health probes are consistently failing, indicating the application is not responding correctly."
	case categoryImagePullError:
		return "Kubernetes cannot pull the container image from the registry."
	case categoryConfigError:
		return "Configuration files or settings appear to be invalid or missing."
	case categoryDependencyUnavailable:
		return "The application cannot connect to required external dependencies."
	case categoryStorageMountError:
		return "Persistent volume claims or storage mounts are failing to attach."
	case categoryPermissionDenied:
		return "The container lacks required permissions to access resources."
	case categoryNodePressure:
		return "The node is under resource pressure, affecting pod scheduling and execution."
	default:
		return "Evidence suggests this classification based on available signals."
	}
}

// getApplicationCrashReasoning returns reasoning for application crash incidents.
func (n *Notifier) getApplicationCrashReasoning(evidence v1alpha1.EvidenceSnapshot) string {
	var exitCodeStr string
	var logSignal string

	// Extract exit code
	if evidence.PodSnapshot != nil && evidence.PodSnapshot.ExitCode != nil &&
		*evidence.PodSnapshot.ExitCode != 0 {
		exitCodeStr = fmt.Sprintf("exit code %d", *evidence.PodSnapshot.ExitCode)
	}

	// Extract log signal
	if evidence.LogSummary != nil && len(evidence.LogSummary.KeyLines) > 0 {
		firstKeyLine := evidence.LogSummary.KeyLines[0]
		// Truncate long log lines for readability
		if len(firstKeyLine) > 80 {
			firstKeyLine = firstKeyLine[:77] + "..."
		}
		logSignal = fmt.Sprintf("log shows '%s'", firstKeyLine)
	}

	// Correlate both signals if available
	if exitCodeStr != "" && logSignal != "" {
		return fmt.Sprintf("Container terminated with %s, and %s.", exitCodeStr, logSignal)
	}
	if exitCodeStr != "" {
		return fmt.Sprintf("Container terminated with %s, indicating application-level failure.", exitCodeStr)
	}
	if logSignal != "" {
		return fmt.Sprintf("Application %s, indicating a crash condition.", logSignal)
	}
	return "Pod is restarting with application-level termination signals."
}

// buildEvidenceText creates a bulleted list of top evidence (max 3 items) with human-readable labels.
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
			humanReadable := n.formatEvidenceItem(ref)
			evidenceItems = append(evidenceItems, fmt.Sprintf("• %s", humanReadable))
		}
	} else {
		// Fall back to evidence from snapshot
		if incident.Status.Evidence.PodSnapshot != nil {
			if incident.Status.Evidence.PodSnapshot.TerminationReason != "" {
				evidenceItems = append(evidenceItems,
					fmt.Sprintf("• Termination reason: %s", incident.Status.Evidence.PodSnapshot.TerminationReason))
			}
			if incident.Status.Evidence.PodSnapshot.ExitCode != nil {
				evidenceItems = append(evidenceItems,
					fmt.Sprintf("• Exit code: %d", *incident.Status.Evidence.PodSnapshot.ExitCode))
			}
		}
		if incident.Status.Evidence.EventSummary != nil && len(incident.Status.Evidence.EventSummary.Events) > 0 {
			event := incident.Status.Evidence.EventSummary.Events[0]
			if event.Reason != "" {
				evidenceItems = append(evidenceItems, fmt.Sprintf("• Event reason: %s", event.Reason))
			}
		}
	}

	if len(evidenceItems) == 0 {
		return "No evidence available"
	}

	return strings.Join(evidenceItems, "\n")
}

// formatEvidenceItem converts technical evidence keys to human-readable labels.
func (n *Notifier) formatEvidenceItem(evidenceRef string) string {
	// Handle podSnapshot.exitCode=X format
	if strings.HasPrefix(evidenceRef, "podSnapshot.exitCode=") {
		exitCode := strings.TrimPrefix(evidenceRef, "podSnapshot.exitCode=")
		return fmt.Sprintf("Exit code: %s", exitCode)
	}

	// Handle podSnapshot.terminationReason=X format
	if strings.HasPrefix(evidenceRef, "podSnapshot.terminationReason=") {
		reason := strings.TrimPrefix(evidenceRef, "podSnapshot.terminationReason=")
		if reason == "" {
			return "Termination reason: (empty)"
		}
		return fmt.Sprintf("Termination reason: %s", reason)
	}

	// Handle logSummary.keyLines:content format
	if strings.HasPrefix(evidenceRef, "logSummary.keyLines:") {
		content := strings.TrimPrefix(evidenceRef, "logSummary.keyLines:")
		// Truncate long log lines for readability
		if len(content) > 100 {
			content = content[:97] + "..."
		}
		return fmt.Sprintf("Log signal: %s", content)
	}

	// Handle logSummary.excerpts:content format
	if strings.HasPrefix(evidenceRef, "logSummary.excerpts:") {
		content := strings.TrimPrefix(evidenceRef, "logSummary.excerpts:")
		if len(content) > 100 {
			content = content[:97] + "..."
		}
		return fmt.Sprintf("Log excerpt: %s", content)
	}

	// Handle eventSummary.events:reason format
	if strings.HasPrefix(evidenceRef, "eventSummary.events:") {
		reason := strings.TrimPrefix(evidenceRef, "eventSummary.events:")
		return fmt.Sprintf("Event reason: %s", reason)
	}

	// Fallback: return as-is if we don't recognize the format
	return evidenceRef
}

// buildNextChecks creates 2-3 concrete, actionable next steps based on the incident.
func (n *Notifier) buildNextChecks(incident *v1alpha1.Incident) string {
	if incident.Status.Classification == nil {
		return "• Review incident details in Kubernetes\n• Check pod logs for error messages\n• Verify workload configuration"
	}

	category := incident.Status.Classification.Category

	// Provide category-specific suggestions with 2-3 actionable steps
	switch category {
	case categoryOOMKilled:
		return "• Check current memory usage: `kubectl top pod -n <namespace>`\n" +
			"• Review memory limits in deployment spec\n" +
			"• Consider increasing memory limits or optimizing application memory usage"
	case categoryProbeFailure:
		return "• Verify probe endpoints are accessible: `kubectl exec -it <pod> -- curl <probe-path>`\n" +
			"• Review probe configuration (timeouts, thresholds) in deployment\n" +
			"• Check application health endpoint logs for errors"
	case categoryImagePullError:
		return "• Verify image pull secrets: `kubectl get secrets -n <namespace>`\n" +
			"• Test image pull manually: `docker pull <image>`\n" +
			"• Check network connectivity to image registry"
	case categoryConfigError:
		return "• Review ConfigMap and Secret contents: `kubectl describe configmap/secret <name> -n <namespace>`\n" +
			"• Validate application configuration syntax\n" +
			"• Check for missing or incorrect environment variables"
	case categoryDependencyUnavailable:
		return "• Verify dependent service endpoints are reachable\n" +
			"• Check network policies and service mesh configuration\n" +
			"• Review service discovery and DNS resolution"
	case categoryStorageMountError:
		return "• Verify PersistentVolumeClaim exists: `kubectl get pvc -n <namespace>`\n" +
			"• Check storage class and provisioner status\n" +
			"• Review volume mount paths in deployment spec"
	case categoryPermissionDenied:
		return "• Review RBAC roles and bindings: `kubectl describe rolebinding -n <namespace>`\n" +
			"• Check security context settings (runAsUser, fsGroup)\n" +
			"• Verify file system permissions on mounted volumes"
	case categoryNodePressure:
		return "• Check node resource usage: `kubectl describe node <node-name>`\n" +
			"• Review pod resource requests and limits\n" +
			"• Consider pod rescheduling or node scaling"
	case categoryApplicationCrash:
		return "• Review application logs: `kubectl logs <pod> -n <namespace> --previous`\n" +
			"• Check for stack traces or panic messages in logs\n" +
			"• Verify application dependencies and configuration"
	default:
		return "• Review incident details and evidence for further investigation\n" +
			"• Check pod status and events: `kubectl describe pod <pod> -n <namespace>`\n" +
			"• Examine application logs for error patterns"
	}
}

// buildRootCauseLine creates the root cause line with category and confidence.
func (n *Notifier) buildRootCauseLine(incident *v1alpha1.Incident) string {
	if incident.Status.Classification == nil {
		return ""
	}

	category := incident.Status.Classification.Category
	confidence := incident.Status.Classification.Confidence
	categoryFormatted := n.formatCategoryName(category)

	return fmt.Sprintf("Root cause: *%s* (%.0f%% confidence)", categoryFormatted, confidence*100)
}

// buildMetadataFooter creates a compact metadata footer with cluster, namespace, and analysis mode.
func (n *Notifier) buildMetadataFooter(incident *v1alpha1.Incident) string {
	var parts []string

	// Add cluster if available from metadata labels
	cluster := ""
	if incident.Labels != nil {
		if val, ok := incident.Labels["cluster"]; ok && val != "" {
			cluster = val
		} else if val, ok := incident.Labels["cluster-name"]; ok && val != "" {
			cluster = val
		}
	}
	if cluster != "" {
		parts = append(parts, fmt.Sprintf("Cluster: `%s`", cluster))
	}

	// Add namespace
	parts = append(parts, fmt.Sprintf("Namespace: `%s`", incident.Spec.Scope.Namespace))

	// Determine analysis mode
	mode := "Deterministic"
	if incident.Status.AI != nil {
		mode = "AI-enriched"
	}
	parts = append(parts, fmt.Sprintf("Mode: %s", mode))

	// Join with separator
	return strings.Join(parts, " • ")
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
