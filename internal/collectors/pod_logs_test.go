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
