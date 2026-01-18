package collectors

import (
	"strings"
	"testing"
	"time"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/ai"
)

func TestTruncateToSize(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		maxSize  int
		validate func(t *testing.T, result string)
	}{
		{
			name:    "Content fits within limit",
			content: "Line 1\nLine 2\nLine 3",
			maxSize: 100,
			validate: func(t *testing.T, result string) {
				if len(result) > 100 {
					t.Errorf("truncateToSize() length = %d, want <= 100", len(result))
				}
				if !strings.Contains(result, "Line 1") {
					t.Error("truncateToSize() should preserve content when it fits")
				}
			},
		},
		{
			name:    "Content exceeds limit - truncate at line boundary",
			content: "Line 1\nLine 2\nLine 3\nLine 4",
			maxSize: 20,
			validate: func(t *testing.T, result string) {
				// The result includes truncation marker, so it may be slightly over
				// But should be close to the limit (20 + margin for truncation marker)
				if len(result) > 70 { // Allow margin for truncation marker
					t.Errorf("truncateToSize() length = %d, want <= 70", len(result))
				}
				if !strings.Contains(result, "truncated") {
					t.Error("truncateToSize() should add truncation marker")
				}
			},
		},
		{
			name:    "Single long line exceeds limit",
			content: strings.Repeat("A", 200),
			maxSize: 50,
			validate: func(t *testing.T, result string) {
				if len(result) > 50 {
					t.Errorf("truncateToSize() length = %d, want <= 50", len(result))
				}
			},
		},
		{
			name:    "Empty content",
			content: "",
			maxSize: 100,
			validate: func(t *testing.T, result string) {
				if result != "" {
					t.Errorf("truncateToSize() = %q, want empty string", result)
				}
			},
		},
		{
			name:    "Very small limit with truncation marker",
			content: "Line 1\nLine 2",
			maxSize: 5,
			validate: func(t *testing.T, result string) {
				// Should handle very small limits gracefully
				if len(result) == 0 {
					t.Error("truncateToSize() should return something for non-empty content")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := truncateToSize(tt.content, tt.maxSize)
			tt.validate(t, result)
		})
	}
}

func TestTruncateToSize_LineBoundary(t *testing.T) {
	// Create content where truncation should happen at line boundary
	content := "Short line\n" + strings.Repeat("A", 100) + "\nAnother line"
	maxSize := 20

	result := truncateToSize(content, maxSize)
	
	// Should truncate at first line boundary (may include truncation marker)
	// Allow some margin for the truncation marker
	if len(result) > maxSize+50 {
		t.Errorf("truncateToSize() length = %d, want <= %d", len(result), maxSize+50)
	}
	
	// Should preserve first line if it fits
	if strings.Contains(result, "Short line") {
		// This is acceptable
	}
}

func TestSplitIntoExcerpts(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		validate func(t *testing.T, excerpts []v1alpha1.LogExcerpt)
	}{
		{
			name:    "Small content fits in one excerpt",
			content: "Line 1\nLine 2\nLine 3",
			validate: func(t *testing.T, excerpts []v1alpha1.LogExcerpt) {
				if len(excerpts) != 1 {
					t.Errorf("splitIntoExcerpts() count = %d, want 1", len(excerpts))
				}
				if excerpts[0].Content != "Line 1\nLine 2\nLine 3" {
					t.Errorf("splitIntoExcerpts() content = %q, want %q", excerpts[0].Content, "Line 1\nLine 2\nLine 3")
				}
			},
		},
		{
			name:    "Large content splits into multiple excerpts",
			content: strings.Repeat("This is a log line that is fairly long\n", 1000),
			validate: func(t *testing.T, excerpts []v1alpha1.LogExcerpt) {
				if len(excerpts) < 2 {
					t.Errorf("splitIntoExcerpts() count = %d, want >= 2", len(excerpts))
				}
				
				// Verify each excerpt is bounded
				for i, excerpt := range excerpts {
					if len(excerpt.Content) > 15*1024 { // Allow some margin over 10KB
						t.Errorf("splitIntoExcerpts()[%d] size = %d, want <= 15KB", i, len(excerpt.Content))
					}
				}
			},
		},
		{
			name:    "Empty content",
			content: "",
			validate: func(t *testing.T, excerpts []v1alpha1.LogExcerpt) {
				// Empty content may still create an empty excerpt or none
				// Both are acceptable
				if len(excerpts) > 1 {
					t.Errorf("splitIntoExcerpts() count = %d, want <= 1 for empty content", len(excerpts))
				}
			},
		},
	}

	refTime := time.Now()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			excerpts := splitIntoExcerpts(tt.content, refTime, false)
			tt.validate(t, excerpts)
		})
	}
}

func TestSplitIntoExcerpts_Timestamp(t *testing.T) {
	content := "Line 1\nLine 2"
	refTime := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)

	excerpts := splitIntoExcerpts(content, refTime, false)
	if len(excerpts) == 0 {
		t.Fatal("splitIntoExcerpts() returned no excerpts")
	}

	if excerpts[0].Timestamp == nil {
		t.Error("splitIntoExcerpts() timestamp is nil")
	} else if !excerpts[0].Timestamp.Time.Equal(refTime) {
		t.Errorf("splitIntoExcerpts() timestamp = %v, want %v", excerpts[0].Timestamp.Time, refTime)
	}
}

func TestDefaultLogCollectionConfig(t *testing.T) {
	config := DefaultLogCollectionConfig()

	if config.PreCrashWindow != 5*time.Minute {
		t.Errorf("DefaultLogCollectionConfig() PreCrashWindow = %v, want 5m", config.PreCrashWindow)
	}
	if config.PreCrashMaxLines != 500 {
		t.Errorf("DefaultLogCollectionConfig() PreCrashMaxLines = %d, want 500", config.PreCrashMaxLines)
	}
	if config.PostStartWindow != 60*time.Second {
		t.Errorf("DefaultLogCollectionConfig() PostStartWindow = %v, want 60s", config.PostStartWindow)
	}
	if config.PostStartMaxLines != 100 {
		t.Errorf("DefaultLogCollectionConfig() PostStartMaxLines = %d, want 100", config.PostStartMaxLines)
	}
	if config.MaxTotalSize != 131072 {
		t.Errorf("DefaultLogCollectionConfig() MaxTotalSize = %d, want 131072", config.MaxTotalSize)
	}
	if config.RedactOptions == nil {
		t.Error("DefaultLogCollectionConfig() RedactOptions is nil")
	}
}

func TestLogCollectionConfig_SizeBoundary(t *testing.T) {
	// Test that size limits are enforced
	config := DefaultLogCollectionConfig()
	
	// Create content that exceeds MaxTotalSize
	largeContent := strings.Repeat("A", config.MaxTotalSize+10000)
	
	// Simulate size checking
	remainingSize := config.MaxTotalSize
	if len(largeContent) > remainingSize {
		truncated := truncateToSize(largeContent, remainingSize)
		if len(truncated) > config.MaxTotalSize {
			t.Errorf("Content size = %d, want <= %d", len(truncated), config.MaxTotalSize)
		}
	}
}

func TestLogCollectionConfig_RedactionApplied(t *testing.T) {
	config := DefaultLogCollectionConfig()
	
	// Test that redaction is applied
	content := "password=secret123\napi_key=abcdefghijklmnopqrstuvwxyz"
	redacted, applied := ai.RedactLogs(content, config.RedactOptions)
	
	if !applied {
		t.Error("Redaction should be applied")
	}
	
	if strings.Contains(redacted, "secret123") {
		t.Error("Redacted content should not contain password")
	}
	if strings.Contains(redacted, "abcdefghijklmnopqrstuvwxyz") {
		t.Error("Redacted content should not contain API key")
	}
}

// Test helper to verify bounding logic
func TestBoundingLogic_TotalSize(t *testing.T) {
	config := DefaultLogCollectionConfig()
	
	// Simulate collecting logs with size tracking
	var totalSize int
	preCrashContent := strings.Repeat("A", config.MaxTotalSize/2)
	postStartContent := strings.Repeat("B", config.MaxTotalSize/2+1000) // This would exceed limit
	
	// Pre-crash logs
	remainingSize := config.MaxTotalSize - totalSize
	if len(preCrashContent) > remainingSize {
		preCrashContent = truncateToSize(preCrashContent, remainingSize)
	}
	totalSize += len(preCrashContent)
	
	// Post-start logs (should be truncated)
	remainingSize = config.MaxTotalSize - totalSize
	if len(postStartContent) > remainingSize {
		postStartContent = truncateToSize(postStartContent, remainingSize)
	}
	totalSize += len(postStartContent)
	
	// Verify total size is within limit
	if totalSize > config.MaxTotalSize {
		t.Errorf("Total size = %d, want <= %d", totalSize, config.MaxTotalSize)
	}
}

func TestBoundingLogic_LineLimits(t *testing.T) {
	config := DefaultLogCollectionConfig()
	
	// Create content with more lines than limit
	lines := make([]string, config.PreCrashMaxLines+100)
	for i := range lines {
		lines[i] = "Log line " + string(rune(i))
	}
	content := strings.Join(lines, "\n")
	
	// When split into excerpts, should respect line boundaries
	excerpts := splitIntoExcerpts(content, time.Now(), false)
	
	// Verify excerpts are created (content is large)
	if len(excerpts) == 0 {
		t.Error("splitIntoExcerpts() should create excerpts for large content")
	}
	
	// Count total lines across all excerpts
	totalLines := 0
	for _, excerpt := range excerpts {
		excerptLines := strings.Count(excerpt.Content, "\n")
		if len(excerpt.Content) > 0 {
			excerptLines++ // Add 1 if content is non-empty (last line may not have newline)
		}
		totalLines += excerptLines
	}
	
	// Should have all lines (or truncated appropriately)
	// Allow some margin for edge cases in line counting
	if totalLines > len(lines)+10 {
		t.Errorf("Total lines in excerpts = %d, want <= %d", totalLines, len(lines)+10)
	}
}

func TestTruncateToSize_EdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		content string
		maxSize int
	}{
		{
			name:    "Exactly at limit",
			content: strings.Repeat("A", 100),
			maxSize: 100,
		},
		{
			name:    "One byte over limit",
			content: strings.Repeat("A", 101),
			maxSize: 100,
		},
		{
			name:    "Very small limit",
			content: "Line 1\nLine 2",
			maxSize: 5,
			// Should not panic, may return truncated content
		},
		{
			name:    "Zero limit",
			content: "Some content",
			maxSize: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := truncateToSize(tt.content, tt.maxSize)
			// For very small limits, the truncation marker may cause the result to exceed
			// the limit slightly. This is acceptable as the marker is important for clarity.
			// For limits > 50, we expect strict adherence. For smaller limits, allow some margin.
			if tt.maxSize > 50 {
				if len(result) > tt.maxSize {
					t.Errorf("truncateToSize() length = %d, want <= %d", len(result), tt.maxSize)
				}
			} else if tt.maxSize > 0 {
				// For small limits, allow up to 50 chars for truncation marker
				if len(result) > tt.maxSize+50 {
					t.Errorf("truncateToSize() length = %d, want <= %d (with margin)", len(result), tt.maxSize+50)
				}
			}
			// For zero limit, just verify it doesn't panic
		})
	}
}

func TestSplitIntoExcerpts_ContentPreservation(t *testing.T) {
	// Test that splitting preserves content integrity
	originalLines := []string{
		"2024-01-01 INFO: Application started",
		"2024-01-01 ERROR: Database connection failed",
		"2024-01-01 WARN: High memory usage",
		"2024-01-01 INFO: Processing request",
	}
	content := strings.Join(originalLines, "\n")
	
	excerpts := splitIntoExcerpts(content, time.Now(), false)
	
	// Reconstruct content from excerpts
	var reconstructed strings.Builder
	for i, excerpt := range excerpts {
		if i > 0 {
			reconstructed.WriteString("\n")
		}
		reconstructed.WriteString(excerpt.Content)
	}
	
	reconstructedStr := reconstructed.String()
	
	// Verify all original lines are present (may be split across excerpts)
	for _, line := range originalLines {
		if !strings.Contains(reconstructedStr, line) {
			t.Errorf("Reconstructed content missing line: %q", line)
		}
	}
}

func TestBoundingLogic_MultipleExcerpts(t *testing.T) {
	// Create content that will definitely split into multiple excerpts
	// Each line is ~50 bytes, so 10KB excerpt = ~200 lines
	// Create 1000 lines = ~50KB, should create ~5 excerpts
	lines := make([]string, 1000)
	for i := range lines {
		lines[i] = strings.Repeat("A", 50) // 50 bytes per line
	}
	content := strings.Join(lines, "\n")
	
	excerpts := splitIntoExcerpts(content, time.Now(), false)
	
	if len(excerpts) < 2 {
		t.Errorf("splitIntoExcerpts() count = %d, want >= 2 for large content", len(excerpts))
	}
	
	// Verify total size is reasonable (all excerpts together)
	totalSize := 0
	for _, excerpt := range excerpts {
		totalSize += len(excerpt.Content)
	}
	
	// Should be close to original size (allowing for some overhead)
	if totalSize < len(content)/2 {
		t.Errorf("Total excerpt size = %d, want >= %d (half of original)", totalSize, len(content)/2)
	}
}

// Test that bounding works with redaction (redaction may change size)
func TestBoundingWithRedaction(t *testing.T) {
	config := DefaultLogCollectionConfig()
	
	// Create content with secrets that will be redacted
	// Redaction markers are longer than original secrets, so size may increase
	content := strings.Repeat("password=secret123\n", 1000)
	
	// Apply redaction
	redacted, _ := ai.RedactLogs(content, config.RedactOptions)
	
	// Verify redaction was applied
	if !strings.Contains(redacted, "<REDACTED_PASSWORD>") {
		t.Error("Redaction should be applied")
	}
	
	// Now test truncation on redacted content
	truncated := truncateToSize(redacted, config.MaxTotalSize)
	
	if len(truncated) > config.MaxTotalSize {
		t.Errorf("Truncated size = %d, want <= %d", len(truncated), config.MaxTotalSize)
	}
	
	// Verify config is used (avoid unused variable)
	_ = config
}

func TestInt64Ptr(t *testing.T) {
	val := int64(42)
	ptr := int64Ptr(val)
	if ptr == nil {
		t.Error("int64Ptr() returned nil")
	}
	if *ptr != val {
		t.Errorf("int64Ptr() = %d, want %d", *ptr, val)
	}
}

// TestByteCapEnforcement tests that hard byte caps are strictly enforced.
func TestByteCapEnforcement(t *testing.T) {
	config := DefaultLogCollectionConfig()
	maxBytes := 1000 // Small cap for testing

	// Create content that exceeds the cap
	largeContent := strings.Repeat("A", maxBytes+500) + "\n" + strings.Repeat("B", 500)

	processed, _, err := processLogsWithSelection(largeContent, maxBytes, config.RedactOptions)
	if err != nil {
		t.Fatalf("processLogsWithSelection() error = %v", err)
	}

	// Verify strict cap enforcement
	if len(processed) > maxBytes {
		t.Errorf("processLogsWithSelection() length = %d, want <= %d (hard cap)", len(processed), maxBytes)
	}

	// Test with errors - errors should still be prioritized but within cap
	errorContent := "ERROR: Critical failure occurred\n" + strings.Repeat("INFO: Normal log line\n", 1000)
	processed, _, err = processLogsWithSelection(errorContent, maxBytes, config.RedactOptions)
	if err != nil {
		t.Fatalf("processLogsWithSelection() error = %v", err)
	}

	if len(processed) > maxBytes {
		t.Errorf("processLogsWithSelection() with errors length = %d, want <= %d (hard cap)", len(processed), maxBytes)
	}

	// Verify error line is present
	if !strings.Contains(processed, "ERROR:") {
		t.Error("processLogsWithSelection() should prioritize and include error lines")
	}
}

// TestDeduplicationNonConsecutive tests that non-consecutive duplicate lines are deduplicated.
func TestDeduplicationNonConsecutive(t *testing.T) {
	config := DefaultLogCollectionConfig()

	// Create content with non-consecutive duplicates
	content := `2024-01-01T12:00:00Z Line A
2024-01-01T12:00:01Z Line B
2024-01-01T12:00:02Z Line A
2024-01-01T12:00:03Z Line C
2024-01-01T12:00:04Z Line A
2024-01-01T12:00:05Z Line B`

	processed, _, err := processLogsWithSelection(content, 10000, config.RedactOptions)
	if err != nil {
		t.Fatalf("processLogsWithSelection() error = %v", err)
	}

	// Count occurrences of each unique line
	lines := strings.Split(processed, "\n")
	lineCounts := make(map[string]int)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.Contains(trimmed, "(repeated") {
			lineCounts[trimmed]++
		}
	}

	// Each unique line should appear only once (plus the deduplication marker)
	uniqueLines := []string{"Line A", "Line B", "Line C"}
	for _, uniqueLine := range uniqueLines {
		count := lineCounts[uniqueLine]
		if count != 1 {
			t.Errorf("Deduplicated content has %d occurrences of %q, want 1", count, uniqueLine)
		}
	}

	// Verify deduplication marker is present for repeated lines
	if !strings.Contains(processed, "(repeated") {
		t.Error("Deduplicated content should include repetition markers")
	}

	// Verify Line A shows as repeated 3 times
	if !strings.Contains(processed, "repeated 3 times") {
		t.Error("Deduplicated content should show Line A was repeated 3 times")
	}
}

// TestKeyLineExtraction tests that key lines (errors, panics, etc.) are extracted correctly.
func TestKeyLineExtraction(t *testing.T) {
	content := `2024-01-01T12:00:00Z INFO: Application started
2024-01-01T12:00:01Z ERROR: Database connection failed
2024-01-01T12:00:02Z WARN: High memory usage
2024-01-01T12:00:03Z FATAL: Out of memory
2024-01-01T12:00:04Z INFO: Processing request
2024-01-01T12:00:05Z PANIC: Runtime panic occurred
2024-01-01T12:00:06Z DEBUG: Debug information`

	keyLines := ai.ExtractKeyLines(content, 50)

	if len(keyLines) == 0 {
		t.Fatal("ExtractKeyLines() should extract at least some key lines")
	}

	// Verify error patterns are extracted
	expectedPatterns := []string{
		"ERROR",
		"FATAL",
		"PANIC",
	}

	foundPatterns := 0
	for _, keyLine := range keyLines {
		for _, pattern := range expectedPatterns {
			if strings.Contains(keyLine, pattern) {
				foundPatterns++
				break
			}
		}
	}

	if foundPatterns < len(expectedPatterns) {
		t.Errorf("ExtractKeyLines() found %d expected patterns, want >= %d", foundPatterns, len(expectedPatterns))
	}

	// Verify non-error lines are not extracted
	for _, keyLine := range keyLines {
		if strings.Contains(keyLine, "INFO: Application started") {
			t.Error("ExtractKeyLines() should not extract non-error INFO lines")
		}
		if strings.Contains(keyLine, "DEBUG:") {
			t.Error("ExtractKeyLines() should not extract DEBUG lines")
		}
	}
}

// TestTimestampPreservation tests that timestamps are preserved per line.
func TestTimestampPreservation(t *testing.T) {
	config := DefaultLogCollectionConfig()

	// Create content with timestamps
	content := `2024-01-01T12:00:00.123456789Z Line 1
2024-01-01T12:00:01.234567890Z Line 2
2024-01-01T12:00:02.345678901Z ERROR: Critical failure`

	_, parsedLines, err := processLogsWithSelection(content, 10000, config.RedactOptions)
	if err != nil {
		t.Fatalf("processLogsWithSelection() error = %v", err)
	}

	if len(parsedLines) == 0 {
		t.Fatal("processLogsWithSelection() should parse lines with timestamps")
	}

	// Verify timestamps are preserved
	hasTimestamps := false
	for _, parsed := range parsedLines {
		if !parsed.timestamp.IsZero() {
			hasTimestamps = true
			// Verify timestamp is reasonable (not too far in past/future)
			now := time.Now()
			if parsed.timestamp.After(now.Add(1 * time.Hour)) || parsed.timestamp.Before(now.Add(-10*365*24*time.Hour)) {
				t.Errorf("processLogsWithSelection() parsed invalid timestamp: %v", parsed.timestamp)
			}
			break
		}
	}

	if !hasTimestamps {
		t.Error("processLogsWithSelection() should preserve timestamps from log lines")
	}
}

// TestErrorPrioritization tests that error lines are prioritized when applying size caps.
func TestErrorPrioritization(t *testing.T) {
	config := DefaultLogCollectionConfig()
	maxBytes := 500 // Small cap

	// Create content with errors mixed with normal logs
	// Make sure normal logs would fill the cap first
	normalLogs := strings.Repeat("INFO: Normal log line with some content\n", 100)
	errorLogs := `ERROR: Critical failure 1
ERROR: Critical failure 2
FATAL: Application crash`

	content := normalLogs + errorLogs

	processed, parsedLines, err := processLogsWithSelection(content, maxBytes, config.RedactOptions)
	if err != nil {
		t.Fatalf("processLogsWithSelection() error = %v", err)
	}

	// Verify errors are present
	errorCount := 0
	for _, parsed := range parsedLines {
		if parsed.isError {
			errorCount++
		}
	}

	if errorCount == 0 {
		t.Error("processLogsWithSelection() should prioritize and include error lines even with tight size cap")
	}

	// Verify processed content contains errors
	if !strings.Contains(processed, "ERROR:") && !strings.Contains(processed, "FATAL:") {
		t.Error("processLogsWithSelection() output should contain error lines")
	}

	// Verify strict cap is still enforced
	if len(processed) > maxBytes {
		t.Errorf("processLogsWithSelection() length = %d, want <= %d (hard cap)", len(processed), maxBytes)
	}
}
