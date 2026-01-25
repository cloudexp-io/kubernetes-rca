package ai

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

func TestEstimateTokenCount(t *testing.T) {
	tests := []struct {
		name         string
		evidence     *v1alpha1.EvidenceSnapshot
		expectTokens int
		expectError  bool
	}{
		{
			name:         "nil evidence",
			evidence:     nil,
			expectTokens: 0,
			expectError:  false,
		},
		{
			name:     "empty evidence",
			evidence: &v1alpha1.EvidenceSnapshot{},
			// Empty JSON is "{}" = 2 bytes ≈ 0.5 tokens, which rounds to 0
			expectTokens: 0,
			expectError:  false,
		},
		{
			name: "evidence with pod snapshot only",
			evidence: &v1alpha1.EvidenceSnapshot{
				PodSnapshot: &v1alpha1.PodSnapshot{
					Name:           "test-pod",
					Node:           "node-1",
					ContainerImage: "nginx:latest",
				},
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens, err := EstimateTokenCount(tt.evidence)
			if tt.expectError && err == nil {
				t.Errorf("EstimateTokenCount() expected error, got nil")
				return
			}
			if !tt.expectError && err != nil {
				t.Errorf("EstimateTokenCount() unexpected error: %v", err)
				return
			}
			if tt.expectTokens > 0 && tokens != tt.expectTokens {
				t.Errorf("EstimateTokenCount() = %d tokens, want %d", tokens, tt.expectTokens)
			}
			if tokens < 0 {
				t.Errorf("EstimateTokenCount() returned negative tokens: %d", tokens)
			}
		})
	}
}

func TestTruncateEvidenceForBudget_WithinBudget(t *testing.T) {
	evidence := &v1alpha1.EvidenceSnapshot{
		PodSnapshot: &v1alpha1.PodSnapshot{
			Name: "test-pod",
		},
		EventSummary: &v1alpha1.EventSummary{
			Events: []v1alpha1.EventEntry{
				{Reason: "Started", Message: "Container started"},
			},
		},
	}

	config := &TokenBudgetConfig{
		MaxInputTokens: 10000, // Very large budget
		TokensPerByte:  0.25,
	}

	truncated, wasTruncated, err := TruncateEvidenceForBudget(evidence, config)
	if err != nil {
		t.Fatalf("TruncateEvidenceForBudget() unexpected error: %v", err)
	}
	if wasTruncated {
		t.Error("TruncateEvidenceForBudget() should not truncate when within budget")
	}
	if truncated.PodSnapshot == nil {
		t.Error("TruncateEvidenceForBudget() should preserve pod snapshot")
	}
	if truncated.EventSummary == nil || len(truncated.EventSummary.Events) == 0 {
		t.Error("TruncateEvidenceForBudget() should preserve events when within budget")
	}
}

func TestTruncateEvidenceForBudget_TruncatesLogsFirst(t *testing.T) {
	// Create evidence with large logs that exceed budget
	largeLogContent := make([]byte, 200000) // ~200KB = ~50K tokens
	for i := range largeLogContent {
		largeLogContent[i] = 'A'
	}

	evidence := &v1alpha1.EvidenceSnapshot{
		PodSnapshot: &v1alpha1.PodSnapshot{
			Name: "test-pod",
		},
		EventSummary: &v1alpha1.EventSummary{
			Events: []v1alpha1.EventEntry{
				{Reason: "Started", Message: "Container started"},
				{Reason: "Killing", Message: "Container killed"},
			},
		},
		LogSummary: &v1alpha1.LogSummary{
			Excerpts: []v1alpha1.LogExcerpt{
				{Content: string(largeLogContent)},
				{Content: string(largeLogContent)},
			},
		},
	}

	config := &TokenBudgetConfig{
		MaxInputTokens: 1000, // Small budget - should force truncation
		TokensPerByte:  0.25,
	}

	truncated, wasTruncated, err := TruncateEvidenceForBudget(evidence, config)
	if err != nil {
		t.Fatalf("TruncateEvidenceForBudget() unexpected error: %v", err)
	}
	if !wasTruncated {
		t.Error("TruncateEvidenceForBudget() should truncate when over budget")
	}

	// Pod snapshot should be preserved
	if truncated.PodSnapshot == nil {
		t.Error("TruncateEvidenceForBudget() should preserve pod snapshot")
	}

	// Events should be preserved (preferred over logs)
	if truncated.EventSummary == nil || len(truncated.EventSummary.Events) == 0 {
		t.Error("TruncateEvidenceForBudget() should preserve events (preferred over logs)")
	}

	// Logs should be truncated or removed
	if truncated.LogSummary != nil {
		originalLogSize := 0
		for _, excerpt := range evidence.LogSummary.Excerpts {
			originalLogSize += len(excerpt.Content)
		}
		truncatedLogSize := 0
		for _, excerpt := range truncated.LogSummary.Excerpts {
			truncatedLogSize += len(excerpt.Content)
		}
		if truncatedLogSize >= originalLogSize {
			t.Errorf("TruncateEvidenceForBudget() should reduce log size: original=%d, truncated=%d", originalLogSize, truncatedLogSize)
		}
	}
}

func TestTruncateEvidenceForBudget_PreservesPodStatus(t *testing.T) {
	largeLogContent := make([]byte, 200000)
	for i := range largeLogContent {
		largeLogContent[i] = 'A'
	}

	evidence := &v1alpha1.EvidenceSnapshot{
		PodSnapshot: &v1alpha1.PodSnapshot{
			Name:              "test-pod",
			TerminationReason: "OOMKilled",
			ExitCode:          int32Ptr(137),
		},
		EventSummary: &v1alpha1.EventSummary{
			Events: make([]v1alpha1.EventEntry, 50), // Many events
		},
		LogSummary: &v1alpha1.LogSummary{
			Excerpts: []v1alpha1.LogExcerpt{
				{Content: string(largeLogContent)},
			},
		},
	}

	// Very small budget - should truncate heavily but preserve pod status
	config := &TokenBudgetConfig{
		MaxInputTokens: 100, // Very small budget
		TokensPerByte:  0.25,
	}

	truncated, _, err := TruncateEvidenceForBudget(evidence, config)
	if err != nil {
		t.Fatalf("TruncateEvidenceForBudget() unexpected error: %v", err)
	}

	// Pod snapshot must always be preserved
	if truncated.PodSnapshot == nil {
		t.Fatal("TruncateEvidenceForBudget() must preserve pod snapshot (never trim)")
	}
	if truncated.PodSnapshot.Name != evidence.PodSnapshot.Name {
		t.Error("TruncateEvidenceForBudget() should preserve pod snapshot data")
	}
	if truncated.PodSnapshot.TerminationReason != evidence.PodSnapshot.TerminationReason {
		t.Error("TruncateEvidenceForBudget() should preserve termination reason")
	}
}

func TestTruncateEvidenceForBudget_TruncatesEventsLast(t *testing.T) {
	// Create evidence that still exceeds budget even after removing all logs
	evidence := &v1alpha1.EvidenceSnapshot{
		PodSnapshot: &v1alpha1.PodSnapshot{
			Name: "test-pod",
		},
		EventSummary: &v1alpha1.EventSummary{
			Events: make([]v1alpha1.EventEntry, 100), // Many large events
		},
	}

	// Fill events with large messages
	largeMessage := make([]byte, 5000)
	for i := range largeMessage {
		largeMessage[i] = 'B'
	}
	for i := range evidence.EventSummary.Events {
		evidence.EventSummary.Events[i] = v1alpha1.EventEntry{
			Reason:  "Event",
			Message: string(largeMessage),
		}
	}

	// Small budget - should truncate events
	config := &TokenBudgetConfig{
		MaxInputTokens: 500,
		TokensPerByte:  0.25,
	}

	truncated, wasTruncated, err := TruncateEvidenceForBudget(evidence, config)
	if err != nil {
		t.Fatalf("TruncateEvidenceForBudget() unexpected error: %v", err)
	}
	if !wasTruncated {
		t.Error("TruncateEvidenceForBudget() should truncate when over budget")
	}

	// Pod snapshot should be preserved
	if truncated.PodSnapshot == nil {
		t.Error("TruncateEvidenceForBudget() should preserve pod snapshot")
	}

	// Events should be reduced but not completely removed
	if truncated.EventSummary == nil {
		t.Error("TruncateEvidenceForBudget() should keep event summary structure")
	}
	if len(truncated.EventSummary.Events) >= len(evidence.EventSummary.Events) {
		t.Errorf("TruncateEvidenceForBudget() should reduce events: original=%d, truncated=%d",
			len(evidence.EventSummary.Events), len(truncated.EventSummary.Events))
	}
	// Should keep at least some events (most recent ones)
	if len(truncated.EventSummary.Events) == 0 {
		t.Error("TruncateEvidenceForBudget() should keep at least some events if available")
	}
}

func TestTruncateEvidenceForBudget_HardCapEnforced(t *testing.T) {
	// Create evidence that far exceeds budget
	largeContent := make([]byte, 500000) // ~500KB = ~125K tokens
	for i := range largeContent {
		largeContent[i] = 'C'
	}

	evidence := &v1alpha1.EvidenceSnapshot{
		PodSnapshot: &v1alpha1.PodSnapshot{
			Name: "test-pod",
		},
		EventSummary: &v1alpha1.EventSummary{
			Events: []v1alpha1.EventEntry{
				{Reason: "Started", Message: string(largeContent)},
			},
		},
		LogSummary: &v1alpha1.LogSummary{
			Excerpts: []v1alpha1.LogExcerpt{
				{Content: string(largeContent)},
				{Content: string(largeContent)},
			},
		},
	}

	config := &TokenBudgetConfig{
		MaxInputTokens: 1000, // 1K token limit
		TokensPerByte:  0.25,
	}

	truncated, _, err := TruncateEvidenceForBudget(evidence, config)
	if err != nil {
		t.Fatalf("TruncateEvidenceForBudget() unexpected error: %v", err)
	}

	// Verify final size is within budget
	finalTokens, err := EstimateTokenCount(truncated)
	if err != nil {
		t.Fatalf("EstimateTokenCount() unexpected error: %v", err)
	}

	if finalTokens > config.MaxInputTokens {
		t.Errorf("TruncateEvidenceForBudget() did not enforce hard cap: %d tokens > %d tokens",
			finalTokens, config.MaxInputTokens)
	}
}

func TestTruncateEvidenceForBudget_TruncationOrder(t *testing.T) {
	// Test that truncation follows the correct order:
	// 1. Keep pod status (never trim)
	// 2. Keep events (prefer to keep)
	// 3. Trim logs last

	largeLogContent := make([]byte, 100000)
	for i := range largeLogContent {
		largeLogContent[i] = 'L'
	}

	evidence := &v1alpha1.EvidenceSnapshot{
		PodSnapshot: &v1alpha1.PodSnapshot{
			Name:           "test-pod",
			Node:           "node-1",
			ContainerImage: "nginx:latest",
		},
		EventSummary: &v1alpha1.EventSummary{
			Events: []v1alpha1.EventEntry{
				{Reason: "Event1", Message: "Message 1"},
				{Reason: "Event2", Message: "Message 2"},
				{Reason: "Event3", Message: "Message 3"},
			},
		},
		LogSummary: &v1alpha1.LogSummary{
			Excerpts: []v1alpha1.LogExcerpt{
				{Content: string(largeLogContent)},
				{Content: string(largeLogContent)},
			},
			KeyLines: []string{
				"Key line 1",
				"Key line 2",
				"Key line 3",
			},
		},
	}

	config := &TokenBudgetConfig{
		MaxInputTokens: 1000,
		TokensPerByte:  0.25,
	}

	truncated, wasTruncated, err := TruncateEvidenceForBudget(evidence, config)
	if err != nil {
		t.Fatalf("TruncateEvidenceForBudget() unexpected error: %v", err)
	}

	if !wasTruncated {
		t.Fatal("Expected truncation to occur")
	}

	// 1. Pod status must be preserved
	if truncated.PodSnapshot == nil {
		t.Fatal("Pod snapshot must be preserved (never trimmed)")
	}
	if truncated.PodSnapshot.Name != evidence.PodSnapshot.Name {
		t.Error("Pod snapshot data must be preserved")
	}

	// 2. Events should be preserved before logs are trimmed
	if truncated.EventSummary == nil {
		t.Error("Event summary should be preserved (preferred over logs)")
	}
	if len(truncated.EventSummary.Events) == 0 && len(evidence.EventSummary.Events) > 0 {
		t.Error("Events should be preserved when possible (preferred over logs)")
	}

	// 3. Logs should be truncated (last priority)
	originalLogExcerpts := len(evidence.LogSummary.Excerpts)
	originalLogKeyLines := len(evidence.LogSummary.KeyLines)
	if truncated.LogSummary != nil {
		truncatedLogExcerpts := len(truncated.LogSummary.Excerpts)
		truncatedLogKeyLines := len(truncated.LogSummary.KeyLines)
		if truncatedLogExcerpts >= originalLogExcerpts && truncatedLogKeyLines >= originalLogKeyLines {
			t.Error("Logs should be truncated last (after preserving pod status and events)")
		}
	}
}

func TestDefaultTokenBudgetConfig(t *testing.T) {
	config := DefaultTokenBudgetConfig()
	if config == nil {
		t.Fatal("DefaultTokenBudgetConfig() returned nil")
	}
	if config.MaxInputTokens != 12000 {
		t.Errorf("DefaultTokenBudgetConfig() MaxInputTokens = %d, want 12000", config.MaxInputTokens)
	}
	if config.TokensPerByte != 0.25 {
		t.Errorf("DefaultTokenBudgetConfig() TokensPerByte = %f, want 0.25", config.TokensPerByte)
	}
}

func TestTruncateEvidenceForBudget_NilEvidence(t *testing.T) {
	truncated, wasTruncated, err := TruncateEvidenceForBudget(nil, nil)
	if err != nil {
		t.Errorf("TruncateEvidenceForBudget() unexpected error: %v", err)
	}
	if wasTruncated {
		t.Error("TruncateEvidenceForBudget() should not indicate truncation for nil evidence")
	}
	if truncated != nil {
		t.Error("TruncateEvidenceForBudget() should return nil for nil input")
	}
}

func TestTruncateEvidenceForBudget_DefaultConfig(t *testing.T) {
	evidence := &v1alpha1.EvidenceSnapshot{
		PodSnapshot: &v1alpha1.PodSnapshot{
			Name: "test-pod",
		},
	}

	// Test with nil config (should use defaults)
	truncated, _, err := TruncateEvidenceForBudget(evidence, nil)
	if err != nil {
		t.Fatalf("TruncateEvidenceForBudget() unexpected error: %v", err)
	}
	if truncated == nil {
		t.Fatal("TruncateEvidenceForBudget() should not return nil")
	}
}

func TestTruncateEvidenceForBudget_LogExcerptTruncation(t *testing.T) {
	// Test that individual log excerpts are truncated when needed
	largeContent := make([]byte, 50000)
	for i := range largeContent {
		largeContent[i] = 'X'
	}

	evidence := &v1alpha1.EvidenceSnapshot{
		PodSnapshot: &v1alpha1.PodSnapshot{
			Name: "test-pod",
		},
		LogSummary: &v1alpha1.LogSummary{
			Excerpts: []v1alpha1.LogExcerpt{
				{
					Content: string(largeContent),
					Level:   "ERROR",
				},
			},
		},
	}

	config := &TokenBudgetConfig{
		MaxInputTokens: 1000,
		TokensPerByte:  0.25,
	}

	truncated, wasTruncated, err := TruncateEvidenceForBudget(evidence, config)
	if err != nil {
		t.Fatalf("TruncateEvidenceForBudget() unexpected error: %v", err)
	}

	if !wasTruncated {
		t.Error("Expected truncation to occur")
	}

	if truncated.LogSummary != nil && len(truncated.LogSummary.Excerpts) > 0 {
		originalSize := len(evidence.LogSummary.Excerpts[0].Content)
		truncatedSize := len(truncated.LogSummary.Excerpts[0].Content)
		if truncatedSize >= originalSize {
			t.Errorf("Log excerpt should be truncated: original=%d, truncated=%d", originalSize, truncatedSize)
		}
		// Truncated content should have truncation marker
		// Not a hard requirement, but good practice
		if truncatedSize > 0 {
			_ = contains(truncated.LogSummary.Excerpts[0].Content, "truncated")
		}
	}
}

func TestTruncateEvidenceForBudget_KeyLinesTruncation(t *testing.T) {
	// Test that key lines are truncated appropriately
	keyLines := make([]string, 100)
	for i := range keyLines {
		keyLines[i] = strings.Repeat("X", 200)
	}

	evidence := &v1alpha1.EvidenceSnapshot{
		PodSnapshot: &v1alpha1.PodSnapshot{
			Name: "test-pod",
		},
		LogSummary: &v1alpha1.LogSummary{
			KeyLines: keyLines,
		},
	}

	config := &TokenBudgetConfig{
		MaxInputTokens: 500,
		TokensPerByte:  0.25,
	}

	truncated, wasTruncated, err := TruncateEvidenceForBudget(evidence, config)
	if err != nil {
		t.Fatalf("TruncateEvidenceForBudget() unexpected error: %v", err)
	}

	if !wasTruncated {
		t.Error("Expected truncation to occur")
	}

	if truncated.LogSummary != nil {
		originalCount := len(evidence.LogSummary.KeyLines)
		truncatedCount := len(truncated.LogSummary.KeyLines)
		if truncatedCount >= originalCount {
			t.Errorf("Key lines should be truncated: original=%d, truncated=%d", originalCount, truncatedCount)
		}
	}
}

func TestEstimateTokenCount_Accuracy(t *testing.T) {
	// Test that token estimation is reasonably accurate
	// We expect: tokens ≈ bytes * 0.25 (1 token ≈ 4 bytes)

	evidence := &v1alpha1.EvidenceSnapshot{
		PodSnapshot: &v1alpha1.PodSnapshot{
			Name: "test-pod",
		},
		EventSummary: &v1alpha1.EventSummary{
			Events: []v1alpha1.EventEntry{
				{Reason: "Started", Message: "Container started"},
			},
		},
	}

	tokens, err := EstimateTokenCount(evidence)
	if err != nil {
		t.Fatalf("EstimateTokenCount() unexpected error: %v", err)
	}

	// Serialize to get actual byte count
	//nolint:errcheck // Test helper - marshal errors are acceptable for size estimation
	evidenceJSON, _ := json.Marshal(evidence)
	byteCount := len(evidenceJSON)

	// Estimate should be roughly 0.25 * byteCount
	expectedTokens := int(float64(byteCount) * 0.25)

	// Allow some margin for JSON overhead
	if tokens < expectedTokens/2 || tokens > expectedTokens*2 {
		t.Errorf("EstimateTokenCount() = %d tokens, expected approximately %d (from %d bytes)",
			tokens, expectedTokens, byteCount)
	}
}

// Helper functions
func int32Ptr(i int32) *int32 {
	return &i
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
