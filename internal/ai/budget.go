package ai

import (
	"encoding/json"
	"fmt"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// TokenBudgetConfig configures token/size budgeting for evidence packets.
type TokenBudgetConfig struct {
	// MaxInputTokens is the maximum number of input tokens allowed.
	// Default: 12000 (per EVIDENCE_PACKET.md)
	MaxInputTokens int

	// TokensPerByte is the approximate ratio of tokens to bytes.
	// Common approximation: 1 token ≈ 4 bytes (0.25 tokens per byte).
	// Default: 0.25
	TokensPerByte float64
}

// DefaultTokenBudgetConfig returns default token budget configuration.
// Per EVIDENCE_PACKET.md: total input ≤12K tokens
func DefaultTokenBudgetConfig() *TokenBudgetConfig {
	return &TokenBudgetConfig{
		MaxInputTokens: 12000, // 12K tokens per EVIDENCE_PACKET.md
		TokensPerByte:  0.25,  // 1 token ≈ 4 bytes
	}
}

// EstimateTokenCount estimates the approximate token count for an evidence snapshot.
// It serializes the evidence to JSON and estimates based on byte size.
func EstimateTokenCount(evidence *v1alpha1.EvidenceSnapshot) (int, error) {
	if evidence == nil {
		return 0, nil
	}

	// Serialize to JSON to get accurate size
	evidenceJSON, err := json.Marshal(evidence)
	if err != nil {
		return 0, fmt.Errorf("failed to marshal evidence for token estimation: %w", err)
	}

	// Estimate tokens based on byte size
	// Using 0.25 tokens per byte (4 bytes per token) as a conservative approximation
	byteCount := len(evidenceJSON)
	estimatedTokens := int(float64(byteCount) * 0.25)

	return estimatedTokens, nil
}

// TruncateEvidenceForBudget truncates an evidence snapshot to fit within the token budget.
// Truncation order (per requirements):
// 1. Keep pod status (never trim)
// 2. Keep events (prefer to keep)
// 3. Trim logs last (excerpts and key lines)
//
// Returns the truncated evidence and a boolean indicating if truncation occurred.
func TruncateEvidenceForBudget(
	evidence *v1alpha1.EvidenceSnapshot,
	config *TokenBudgetConfig,
) (*v1alpha1.EvidenceSnapshot, bool, error) {
	if config == nil {
		config = DefaultTokenBudgetConfig()
	}

	if evidence == nil {
		return nil, false, nil
	}

	// Make a deep copy to avoid modifying the original
	truncated := evidence.DeepCopy()

	// Estimate current token count
	currentTokens, err := EstimateTokenCount(truncated)
	if err != nil {
		return nil, false, err
	}

	// If within budget, no truncation needed
	if currentTokens <= config.MaxInputTokens {
		return truncated, false, nil
	}

	// Calculate target size in bytes
	// We need to reduce to MaxInputTokens, so target bytes = MaxInputTokens / TokensPerByte
	targetTokens := config.MaxInputTokens
	targetBytes := int(float64(targetTokens) / config.TokensPerByte)

	// Start truncating logs (lowest priority)
	truncated.LogSummary = truncateLogSummary(truncated.LogSummary, targetBytes, truncated)

	// If still over budget after truncating logs, truncate events (but keep at least some)
	// Check size again
	currentTokens, err = EstimateTokenCount(truncated)
	if err != nil {
		return nil, false, err
	}

	if currentTokens > config.MaxInputTokens {
		// Truncate events while keeping at least the most recent ones
		truncated.EventSummary = truncateEventSummary(truncated.EventSummary, targetBytes, truncated)
	}

	// Final check - pod status should always be small enough, but verify
	finalTokens, err := EstimateTokenCount(truncated)
	if err != nil {
		return nil, false, err
	}

	if finalTokens > config.MaxInputTokens {
		// Even after truncation, we're still over budget - apply aggressive truncation
		var truncErr error
		finalTokens, truncErr = applyAggressiveTruncation(truncated, config)
		if truncErr != nil {
			return nil, false, truncErr
		}
	}

	// Verify truncation occurred
	//nolint:errcheck // Error is acceptable here - truncation check is optional
	originalTokens, _ := EstimateTokenCount(evidence)
	truncationOccurred := originalTokens > finalTokens

	return truncated, truncationOccurred, nil
}

// applyAggressiveTruncation applies aggressive truncation when normal truncation isn't enough.
func applyAggressiveTruncation(truncated *v1alpha1.EvidenceSnapshot, config *TokenBudgetConfig) (int, error) {
	// Remove all logs and progressively reduce events until we fit
	truncated.LogSummary = nil

	// Start with progressively fewer events until we fit within budget
	maxEvents := 10
	for maxEvents > 0 {
		if truncated.EventSummary != nil {
			if len(truncated.EventSummary.Events) > maxEvents {
				// Keep only the most recent N events
				startIdx := len(truncated.EventSummary.Events) - maxEvents
				truncated.EventSummary.Events = truncated.EventSummary.Events[startIdx:]
			}
		}

		finalTokens, err := EstimateTokenCount(truncated)
		if err != nil {
			return 0, err
		}

		if finalTokens <= config.MaxInputTokens {
			return finalTokens, nil
		}

		maxEvents--
	}

	// If still over budget, remove all events except normalized reasons
	if truncated.EventSummary != nil {
		normalizedReasons := truncated.EventSummary.NormalizedReasons
		truncated.EventSummary = &v1alpha1.EventSummary{
			Events:            []v1alpha1.EventEntry{},
			NormalizedReasons: normalizedReasons,
		}
	}

	finalTokens, err := EstimateTokenCount(truncated)
	if err != nil {
		return 0, err
	}

	// Final safety check - even with just pod status, verify we're within budget
	if finalTokens > config.MaxInputTokens {
		// Last resort: try to truncate event messages and pod status fields
		// This should almost never happen, but we handle it gracefully
		if truncated.EventSummary != nil {
			truncated.EventSummary.NormalizedReasons = nil
		}

		finalTokens, err = EstimateTokenCount(truncated)
		if err != nil {
			return 0, err
		}

		// If we still can't fit, the budget is unrealistically small
		if finalTokens > config.MaxInputTokens {
			return 0, fmt.Errorf(
				"evidence packet still exceeds budget after aggressive truncation: "+
					"%d tokens > %d tokens (budget may be too small for minimal pod status)",
				finalTokens, config.MaxInputTokens)
		}
	}

	return finalTokens, nil
}

// truncateLogSummary truncates log excerpts and key lines to fit within the budget.
func truncateLogSummary(
	logSummary *v1alpha1.LogSummary,
	targetBytes int,
	evidence *v1alpha1.EvidenceSnapshot,
) *v1alpha1.LogSummary {
	if logSummary == nil {
		return nil
	}

	// Make a copy
	truncated := &v1alpha1.LogSummary{
		Excerpts: make([]v1alpha1.LogExcerpt, 0, len(logSummary.Excerpts)),
		KeyLines: make([]string, 0, len(logSummary.KeyLines)),
	}

	// First, estimate size without logs
	evidenceWithoutLogs := evidence.DeepCopy()
	evidenceWithoutLogs.LogSummary = nil
	sizeWithoutLogs, err := estimateSizeBytes(evidenceWithoutLogs)
	if err != nil {
		// Fallback: return nil to remove all logs
		return nil
	}

	// Available bytes for logs
	availableBytes := targetBytes - sizeWithoutLogs
	if availableBytes <= 0 {
		return nil // No space for logs
	}

	// Truncate excerpts first (they're typically larger)
	availableForLogs := availableBytes
	for _, excerpt := range logSummary.Excerpts {
		//nolint:errcheck // json.Marshal can't fail for valid structs, size estimation is best-effort
		excerptJSON, _ := json.Marshal(excerpt)
		excerptSize := len(excerptJSON)

		if availableForLogs-excerptSize > 0 {
			truncated.Excerpts = append(truncated.Excerpts, excerpt)
			availableForLogs -= excerptSize
		} else {
			// Try to fit a partial excerpt
			if len(truncated.Excerpts) == 0 && excerptSize > 0 {
				// At least keep one excerpt, even if truncated
				partialExcerpt := truncateExcerptToFit(excerpt, availableForLogs)
				if partialExcerpt != nil {
					truncated.Excerpts = append(truncated.Excerpts, *partialExcerpt)
				}
			}
			break
		}
	}

	// Recalculate available bytes after excerpts
	evidenceWithExcerpts := evidence.DeepCopy()
	evidenceWithExcerpts.LogSummary = &v1alpha1.LogSummary{
		Excerpts: truncated.Excerpts,
		KeyLines: []string{},
	}
	//nolint:errcheck // Error is acceptable here - we have fallback logic
	sizeWithExcerpts, _ := estimateSizeBytes(evidenceWithExcerpts)
	availableForKeyLines := targetBytes - sizeWithExcerpts

	// Add key lines if space available
	if availableForKeyLines > 100 { // Minimum threshold for key lines
		for _, keyLine := range logSummary.KeyLines {
			// Estimate size: each key line adds roughly its length + JSON overhead
			keyLineSize := len(keyLine) + 20 // JSON overhead estimate

			if availableForKeyLines-keyLineSize > 0 {
				truncated.KeyLines = append(truncated.KeyLines, keyLine)
				availableForKeyLines -= keyLineSize
			} else {
				break
			}
		}
	}

	// If we have nothing left, return nil
	if len(truncated.Excerpts) == 0 && len(truncated.KeyLines) == 0 {
		return nil
	}

	return truncated
}

// truncateExcerptToFit truncates a single log excerpt to fit within available bytes.
func truncateExcerptToFit(excerpt v1alpha1.LogExcerpt, maxBytes int) *v1alpha1.LogExcerpt {
	// Estimate base size (metadata fields)
	baseSize := 100 // JSON overhead + metadata fields estimate

	if excerpt.Content == "" {
		return nil
	}

	// Calculate how much content we can fit
	availableForContent := maxBytes - baseSize
	if availableForContent <= 0 {
		return nil
	}

	// Create a copy - use DeepCopy method if available
	truncated := excerpt.DeepCopy()

	if len(excerpt.Content) > availableForContent {
		// Truncate at a reasonable boundary (try to preserve line breaks)
		content := excerpt.Content
		if availableForContent < len(content) {
			// Find last newline before the limit
			truncatePoint := availableForContent
			if truncatePoint > 50 {
				lastNewline := 0
				for i := truncatePoint - 50; i < truncatePoint && i < len(content); i++ {
					if content[i] == '\n' {
						lastNewline = i + 1
					}
				}
				if lastNewline > 0 {
					truncatePoint = lastNewline
				}
			}
			content = content[:truncatePoint] + "\n... (truncated due to token budget)"
		}
		truncated.Content = content
	}

	return truncated
}

// truncateEventSummary truncates events to fit within the budget while keeping the most recent ones.
func truncateEventSummary(
	eventSummary *v1alpha1.EventSummary,
	targetBytes int,
	evidence *v1alpha1.EvidenceSnapshot,
) *v1alpha1.EventSummary {
	if eventSummary == nil || len(eventSummary.Events) == 0 {
		return eventSummary
	}

	// Estimate size without events
	evidenceWithoutEvents := evidence.DeepCopy()
	evidenceWithoutEvents.EventSummary = &v1alpha1.EventSummary{
		Events:            []v1alpha1.EventEntry{},
		NormalizedReasons: eventSummary.NormalizedReasons, // Keep normalized reasons
	}
	sizeWithoutEvents, err := estimateSizeBytes(evidenceWithoutEvents)
	if err != nil {
		// Fallback: keep only the 5 most recent events
		truncated := eventSummary.DeepCopy()
		if len(truncated.Events) > 5 {
			truncated.Events = truncated.Events[:5]
		}
		return truncated
	}

	availableBytes := targetBytes - sizeWithoutEvents
	if availableBytes <= 0 {
		// No space for events - keep only normalized reasons
		return &v1alpha1.EventSummary{
			NormalizedReasons: eventSummary.NormalizedReasons,
		}
	}

	// Try to keep as many events as possible, starting from the most recent
	// (Events are typically already sorted by time, most recent last)
	truncated := &v1alpha1.EventSummary{
		Events:            make([]v1alpha1.EventEntry, 0),
		NormalizedReasons: eventSummary.NormalizedReasons,
	}

	// Process events from end (most recent) to beginning
	for i := len(eventSummary.Events) - 1; i >= 0; i-- {
		event := eventSummary.Events[i]

		// Check if adding this event would exceed budget
		testSummary := &v1alpha1.EventSummary{
			Events:            append([]v1alpha1.EventEntry{event}, truncated.Events...),
			NormalizedReasons: truncated.NormalizedReasons,
		}
		testEvidence := evidence.DeepCopy()
		testEvidence.EventSummary = testSummary
		testSize, err := estimateSizeBytes(testEvidence)
		if err != nil {
			// If we can't estimate size, skip this event
			continue
		}

		if testSize <= targetBytes {
			// Prepend to keep most recent first
			truncated.Events = append([]v1alpha1.EventEntry{event}, truncated.Events...)
		} else {
			break
		}
	}

	// Ensure we keep at least 1 event if any existed
	ensureAtLeastOneEvent(truncated, eventSummary, availableBytes)

	return truncated
}

// ensureAtLeastOneEvent ensures at least one event is kept if any existed.
// If no events fit, it tries to truncate the most recent event's message to fit.
func ensureAtLeastOneEvent(truncated, eventSummary *v1alpha1.EventSummary, availableBytes int) {
	if len(truncated.Events) == 0 && len(eventSummary.Events) > 0 {
		mostRecentEvent := eventSummary.Events[len(eventSummary.Events)-1]

		// Try to fit a truncated version of the most recent event
		if len(mostRecentEvent.Message) > 200 {
			// Truncate message to fit within available space
			truncatedEvent := mostRecentEvent.DeepCopy()
			maxMessageLen := availableBytes / 2 // Conservative estimate
			if maxMessageLen > 200 && maxMessageLen < len(truncatedEvent.Message) {
				truncatedEvent.Message = truncatedEvent.Message[:maxMessageLen] + "... (truncated)"
			} else if maxMessageLen < 200 && maxMessageLen > 50 {
				truncatedEvent.Message = truncatedEvent.Message[:maxMessageLen] + "..."
			} else if len(truncatedEvent.Message) > 100 {
				truncatedEvent.Message = truncatedEvent.Message[:100] + "..."
			}
			truncated.Events = []v1alpha1.EventEntry{*truncatedEvent}
		} else {
			// Message is small enough, just keep it
			truncated.Events = []v1alpha1.EventEntry{mostRecentEvent}
		}
	}
}

// estimateSizeBytes estimates the size of an evidence snapshot in bytes by serializing it.
func estimateSizeBytes(evidence *v1alpha1.EvidenceSnapshot) (int, error) {
	if evidence == nil {
		return 0, nil
	}

	evidenceJSON, err := json.Marshal(evidence)
	if err != nil {
		return 0, fmt.Errorf("failed to marshal evidence for size estimation: %w", err)
	}

	return len(evidenceJSON), nil
}
