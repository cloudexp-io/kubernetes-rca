package collectors

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/ai"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// LogCollectionConfig configures log collection behavior.
type LogCollectionConfig struct {
	// PreCrashWindow is the time window before termination to collect logs.
	// Default: 5 minutes
	PreCrashWindow time.Duration
	// PreCrashMaxLines is the maximum number of lines to collect before termination.
	// Default: 500
	PreCrashMaxLines int
	// PostStartWindow is the time window after restart to collect logs.
	// Default: 60 seconds
	PostStartWindow time.Duration
	// PostStartMaxLines is the maximum number of lines to collect after restart.
	// Default: 100
	PostStartMaxLines int
	// MaxTotalSize is the maximum total size in bytes for all log excerpts.
	// Default: 128KB (131072 bytes)
	MaxTotalSize int
	// RedactOptions configures redaction behavior.
	RedactOptions *ai.RedactOptions
}

// DefaultLogCollectionConfig returns default log collection configuration.
func DefaultLogCollectionConfig() *LogCollectionConfig {
	return &LogCollectionConfig{
		PreCrashWindow:    5 * time.Minute,
		PreCrashMaxLines:  500,
		PostStartWindow:   60 * time.Second,
		PostStartMaxLines: 100,
		MaxTotalSize:      131072, // 128KB
		RedactOptions:     ai.DefaultRedactOptions(),
	}
}

// CollectLogs collects bounded log excerpts (pre-crash and post-start) for a pod container.
// It enforces size caps and applies redaction before returning logs.
func CollectLogs(
	ctx context.Context,
	clientset kubernetes.Interface,
	namespace, podName, containerName string,
	podSnapshot *v1alpha1.PodSnapshot,
	config *LogCollectionConfig,
) (*v1alpha1.LogSummary, error) {
	if config == nil {
		config = DefaultLogCollectionConfig()
	}

	summary := &v1alpha1.LogSummary{
		Excerpts: []v1alpha1.LogExcerpt{},
		KeyLines: []string{},
	}

	var totalSize int
	var allLogContent strings.Builder

	// Collect pre-crash logs (if termination info is available)
	if podSnapshot != nil && podSnapshot.FinishedAt != nil {
		preCrashLogs, err := collectPreCrashLogs(
			ctx, clientset, namespace, podName, containerName,
			podSnapshot.FinishedAt.Time, config, &totalSize, &allLogContent,
		)
		if err != nil {
			// Log error but continue - pre-crash logs are optional if pod is already gone
			// We'll still try to collect post-start logs
		} else {
			summary.Excerpts = append(summary.Excerpts, preCrashLogs...)
		}
	}

	// Collect post-start logs (if pod is currently running)
	if podSnapshot != nil && podSnapshot.StartTime != nil {
		postStartLogs, err := collectPostStartLogs(
			ctx, clientset, namespace, podName, containerName,
			podSnapshot.StartTime.Time, config, &totalSize, &allLogContent,
		)
		if err != nil {
			// Log error but continue - post-start logs are optional
		} else {
			summary.Excerpts = append(summary.Excerpts, postStartLogs...)
		}
	}

	// Extract key lines from all collected logs
	if allLogContent.Len() > 0 {
		keyLines := ai.ExtractKeyLines(allLogContent.String(), 50)
		summary.KeyLines = keyLines
	}

	return summary, nil
}

// collectPreCrashLogs collects logs from before container termination.
func collectPreCrashLogs(
	ctx context.Context,
	clientset kubernetes.Interface,
	namespace, podName, containerName string,
	finishedAt time.Time,
	config *LogCollectionConfig,
	totalSize *int,
	allLogContent *strings.Builder,
) ([]v1alpha1.LogExcerpt, error) {
	// Calculate time window: from (finishedAt - PreCrashWindow) to finishedAt
	startTime := finishedAt.Add(-config.PreCrashWindow)
	if startTime.Before(finishedAt.Add(-10 * time.Minute)) {
		// Cap at 10 minutes to avoid fetching too much
		startTime = finishedAt.Add(-10 * time.Minute)
	}

	// Request logs with sinceTime
	opts := &corev1.PodLogOptions{
		Container:  containerName,
		SinceTime:  &metav1.Time{Time: startTime},
		Timestamps: true,
		TailLines:  int64Ptr(int64(config.PreCrashMaxLines)),
		// Pre-crash logs are usually from the previous container instance.
		Previous: true,
	}

	req := clientset.CoreV1().Pods(namespace).GetLogs(podName, opts)
	stream, err := req.Stream(ctx)
	if err != nil {
		// Fallback: if "previous" is not available (e.g. no restart yet), try current logs.
		opts.Previous = false
		req = clientset.CoreV1().Pods(namespace).GetLogs(podName, opts)
		stream, err = req.Stream(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to stream pre-crash logs: %w", err)
		}
	}
	defer stream.Close()

	logBytes, err := io.ReadAll(stream)
	if err != nil {
		return nil, fmt.Errorf("failed to read pre-crash logs: %w", err)
	}

	logContent := string(logBytes)
	if logContent == "" {
		return []v1alpha1.LogExcerpt{}, nil
	}

	// Process logs with enhanced selection: deduplication, error prioritization, byte cap
	remainingSize := config.MaxTotalSize - *totalSize
	if remainingSize <= 0 {
		// Already at or over the cap
		return []v1alpha1.LogExcerpt{}, nil
	}

	processedContent, parsedLines, err := processLogsWithSelection(logContent, remainingSize, config.RedactOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to process logs: %w", err)
	}

	if processedContent == "" {
		return []v1alpha1.LogExcerpt{}, nil
	}

	// Check that we didn't exceed the cap (shouldn't happen, but verify)
	contentSize := len(processedContent)
	if contentSize > remainingSize {
		// Enforce hard cap: truncate further if needed
		processedContent = truncateToSize(processedContent, remainingSize)
		contentSize = len(processedContent)
	}

	*totalSize += contentSize
	allLogContent.WriteString(processedContent)
	allLogContent.WriteString("\n")

	// Split into excerpts with preserved timestamps
	excerpts := splitIntoExcerptsWithTimestamps(processedContent, parsedLines)

	return excerpts, nil
}

// collectPostStartLogs collects logs from after container start.
func collectPostStartLogs(
	ctx context.Context,
	clientset kubernetes.Interface,
	namespace, podName, containerName string,
	startTime time.Time,
	config *LogCollectionConfig,
	totalSize *int,
	allLogContent *strings.Builder,
) ([]v1alpha1.LogExcerpt, error) {
	// Calculate end time: startTime + PostStartWindow
	endTime := startTime.Add(config.PostStartWindow)
	now := time.Now()
	if endTime.After(now) {
		endTime = now
	}

	// Request logs with sinceTime and limit
	opts := &corev1.PodLogOptions{
		Container:  containerName,
		SinceTime:  &metav1.Time{Time: startTime},
		Timestamps: true,
		TailLines:  int64Ptr(int64(config.PostStartMaxLines)),
	}

	req := clientset.CoreV1().Pods(namespace).GetLogs(podName, opts)
	stream, err := req.Stream(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to stream post-start logs: %w", err)
	}
	defer stream.Close()

	logBytes, err := io.ReadAll(stream)
	if err != nil {
		return nil, fmt.Errorf("failed to read post-start logs: %w", err)
	}

	logContent := string(logBytes)
	if logContent == "" {
		return []v1alpha1.LogExcerpt{}, nil
	}

	// Process logs with enhanced selection: deduplication, error prioritization, byte cap
	remainingSize := config.MaxTotalSize - *totalSize
	if remainingSize <= 0 {
		// Already at or over the cap
		return []v1alpha1.LogExcerpt{}, nil
	}

	processedContent, parsedLines, err := processLogsWithSelection(logContent, remainingSize, config.RedactOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to process logs: %w", err)
	}

	if processedContent == "" {
		return []v1alpha1.LogExcerpt{}, nil
	}

	// Check that we didn't exceed the cap (shouldn't happen, but verify)
	contentSize := len(processedContent)
	if contentSize > remainingSize {
		// Enforce hard cap: truncate further if needed
		processedContent = truncateToSize(processedContent, remainingSize)
		contentSize = len(processedContent)
	}

	*totalSize += contentSize
	allLogContent.WriteString(processedContent)
	allLogContent.WriteString("\n")

	// Split into excerpts with preserved timestamps
	excerpts := splitIntoExcerptsWithTimestamps(processedContent, parsedLines)

	return excerpts, nil
}

// splitIntoExcerpts splits log content into LogExcerpt entries.
// Each excerpt should be bounded (max ~131KB per the API definition, but we'll use smaller chunks).
func splitIntoExcerpts(content string, referenceTime time.Time, redactionApplied bool) []v1alpha1.LogExcerpt {
	// Split by lines
	lines := strings.Split(content, "\n")
	if len(lines) == 0 {
		return []v1alpha1.LogExcerpt{}
	}

	// Group lines into excerpts (max ~10KB per excerpt for better granularity)
	const maxExcerptSize = 10 * 1024 // 10KB per excerpt
	excerpts := []v1alpha1.LogExcerpt{}
	currentExcerpt := strings.Builder{}
	currentSize := 0

	for _, line := range lines {
		lineSize := len(line) + 1 // +1 for newline
		if currentSize+lineSize > maxExcerptSize && currentSize > 0 {
			// Finalize current excerpt
			excerpts = append(excerpts, v1alpha1.LogExcerpt{
				Timestamp: &metav1.Time{Time: referenceTime},
				Content:   currentExcerpt.String(),
			})
			currentExcerpt.Reset()
			currentSize = 0
		}
		currentExcerpt.WriteString(line)
		currentExcerpt.WriteString("\n")
		currentSize += lineSize
	}

	// Add final excerpt if there's content
	if currentSize > 0 {
		excerpts = append(excerpts, v1alpha1.LogExcerpt{
			Timestamp: &metav1.Time{Time: referenceTime},
			Content:   strings.TrimSuffix(currentExcerpt.String(), "\n"),
		})
	}

	return excerpts
}

// splitIntoExcerptsWithTimestamps splits log content into LogExcerpt entries with preserved timestamps.
// It uses the parsed lines to set accurate timestamps per excerpt.
func splitIntoExcerptsWithTimestamps(content string, parsedLines []logLineWithTimestamp) []v1alpha1.LogExcerpt {
	lines := strings.Split(content, "\n")
	if len(lines) == 0 {
		return []v1alpha1.LogExcerpt{}
	}

	// Build a map of content to timestamp for quick lookup
	contentToTimestamp := buildContentToTimestampMap(parsedLines)

	// Group lines into excerpts (max ~10KB per excerpt)
	return buildExcerptsFromLines(lines, contentToTimestamp)
}

// buildContentToTimestampMap builds a map of content to timestamp for quick lookup.
func buildContentToTimestampMap(parsedLines []logLineWithTimestamp) map[string]time.Time {
	contentToTimestamp := make(map[string]time.Time)
	for _, parsed := range parsedLines {
		contentKey := strings.TrimSpace(parsed.content)
		if contentKey != "" {
			// If multiple timestamps for same content, use the earliest
			if existing, ok := contentToTimestamp[contentKey]; !ok || parsed.timestamp.Before(existing) {
				contentToTimestamp[contentKey] = parsed.timestamp
			}
		}
	}
	return contentToTimestamp
}

// buildExcerptsFromLines builds excerpts from lines using content-to-timestamp mapping.
func buildExcerptsFromLines(lines []string, contentToTimestamp map[string]time.Time) []v1alpha1.LogExcerpt {
	const maxExcerptSize = 10 * 1024 // 10KB per excerpt
	excerpts := []v1alpha1.LogExcerpt{}
	currentExcerpt := strings.Builder{}
	currentSize := 0
	excerptStartTime := time.Time{}

	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue // Skip empty lines
		}

		lineSize := len(line) + 1 // +1 for newline
		if currentSize+lineSize > maxExcerptSize && currentSize > 0 {
			// Finalize current excerpt
			excerptTime := getExcerptTime(excerptStartTime)
			excerpts = append(excerpts, v1alpha1.LogExcerpt{
				Timestamp: &metav1.Time{Time: excerptTime},
				Content:   strings.TrimSuffix(currentExcerpt.String(), "\n"),
			})
			currentExcerpt.Reset()
			currentSize = 0
			excerptStartTime = time.Time{}
		}

		// Track timestamp for this excerpt
		contentKey := strings.TrimSpace(line)
		if timestamp, ok := contentToTimestamp[contentKey]; ok {
			if excerptStartTime.IsZero() || timestamp.Before(excerptStartTime) {
				excerptStartTime = timestamp
			}
		} else if excerptStartTime.IsZero() {
			excerptStartTime = time.Now() // Fallback
		}

		currentExcerpt.WriteString(line)
		currentExcerpt.WriteString("\n")
		currentSize += lineSize
	}

	// Add final excerpt if there's content
	if currentSize > 0 {
		excerptTime := getExcerptTime(excerptStartTime)
		excerpts = append(excerpts, v1alpha1.LogExcerpt{
			Timestamp: &metav1.Time{Time: excerptTime},
			Content:   strings.TrimSuffix(currentExcerpt.String(), "\n"),
		})
	}

	return excerpts
}

// getExcerptTime returns the excerpt time or a fallback if zero.
func getExcerptTime(excerptStartTime time.Time) time.Time {
	if excerptStartTime.IsZero() {
		return time.Now() // Fallback
	}
	return excerptStartTime
}

// truncateToSize truncates content to fit within the specified size limit.
// It tries to truncate at line boundaries to maintain readability.
func truncateToSize(content string, maxSize int) string {
	if len(content) <= maxSize {
		return content
	}

	// Try to truncate at a line boundary
	lines := strings.Split(content, "\n")
	truncated := strings.Builder{}
	currentSize := 0

	for _, line := range lines {
		lineSize := len(line) + 1 // +1 for newline
		if currentSize+lineSize > maxSize {
			break
		}
		truncated.WriteString(line)
		truncated.WriteString("\n")
		currentSize += lineSize
	}

	// If we couldn't fit even one line, truncate the first line
	if currentSize == 0 && len(lines) > 0 {
		firstLine := lines[0]
		truncateLen := maxSize - 10
		if truncateLen < 0 {
			truncateLen = maxSize
		}
		if len(firstLine) > truncateLen && truncateLen > 0 {
			firstLine = firstLine[:truncateLen] + "..."
		} else if len(firstLine) > maxSize && maxSize > 0 {
			firstLine = firstLine[:maxSize]
		}
		return firstLine
	}

	result := truncated.String()
	if len(result) > maxSize {
		result = result[:maxSize]
	}

	return result + "\n... (truncated due to size limit)"
}

// int64Ptr returns a pointer to an int64 value.
func int64Ptr(i int64) *int64 {
	return &i
}

// logLineWithTimestamp represents a log line with its parsed timestamp.
type logLineWithTimestamp struct {
	timestamp time.Time
	content   string
	isError   bool
	original  string // Original line with timestamp prefix for deduplication
}

// parseLogLineWithTimestamp parses a Kubernetes log line with timestamp prefix.
// Kubernetes logs with Timestamps: true return lines in RFC3339Nano format:
// "2024-01-01T12:00:00.123456789Z line content"
func parseLogLineWithTimestamp(line string) (logLineWithTimestamp, error) {
	// Kubernetes timestamp format: RFC3339Nano
	// Try to parse timestamp at the beginning of the line
	// Common format: "2024-01-01T12:00:00.123456789Z" (30 chars) followed by space
	const minTimestampLength = 25 // Shortest valid RFC3339 timestamp

	if len(line) < minTimestampLength {
		// No timestamp prefix, return current time
		return logLineWithTimestamp{
			timestamp: time.Now(),
			content:   line,
			isError:   isErrorLine(line),
			original:  line,
		}, nil
	}

	// Try to find the timestamp prefix
	// Look for 'T' separator and 'Z' or timezone offset
	timeEnd := strings.IndexByte(line, ' ')
	if timeEnd < 10 || timeEnd > 40 {
		// No clear space separator or timestamp too long/short
		return logLineWithTimestamp{
			timestamp: time.Now(),
			content:   line,
			isError:   isErrorLine(line),
			original:  line,
		}, nil
	}

	timestampStr := line[:timeEnd]
	content := strings.TrimSpace(line[timeEnd:])

	// Try to parse as RFC3339Nano
	timestamp, err := time.Parse(time.RFC3339Nano, timestampStr)
	if err != nil {
		// Try RFC3339 as fallback
		timestamp, err = time.Parse(time.RFC3339, timestampStr)
		if err != nil {
			// Couldn't parse timestamp, use current time
			timestamp = time.Now()
			content = line // Use full line if timestamp parse failed
		}
	}

	return logLineWithTimestamp{
		timestamp: timestamp,
		content:   content,
		isError:   isErrorLine(content),
		original:  line,
	}, nil
}

// isErrorLine checks if a log line contains error patterns.
func isErrorLine(line string) bool {
	errorPatterns := []*regexp.Regexp{
		regexp.MustCompile(`(?i)(error|err|exception|fatal|panic|critical)`),
		regexp.MustCompile(`(?i)(stack\s+trace|traceback|backtrace)`),
		regexp.MustCompile(`(?i)(failed|failure|fail)`),
		regexp.MustCompile(`(?i)(timeout|deadline exceeded)`),
		regexp.MustCompile(`(?i)(connection refused|connection reset)`),
		regexp.MustCompile(`(?i)(out of memory|oom|memory limit)`),
	}

	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 10 {
		return false
	}

	for _, pattern := range errorPatterns {
		if pattern.MatchString(trimmed) {
			return true
		}
	}

	return false
}

// processLogsWithSelection processes log content with enhanced selection:
// - Deduplicates all repeated lines (not just consecutive)
// - Preserves timestamps per line
// - Prioritizes error lines when applying size caps
// - Enforces hard byte caps strictly
func processLogsWithSelection(content string, maxBytes int, redactOptions *ai.RedactOptions) (string, []logLineWithTimestamp, error) {
	if content == "" {
		return "", []logLineWithTimestamp{}, nil
	}

	parsedLines := parseLogLines(content)
	if len(parsedLines) == 0 {
		return "", []logLineWithTimestamp{}, nil
	}

	deduplicated, duplicateCounts := deduplicateLogLines(parsedLines)
	redactedLines := applyRedactionToLines(deduplicated, redactOptions)
	sortedLines := sortLogLinesByPriority(redactedLines)
	selectedLines := selectAndResortLogLines(sortedLines, maxBytes)
	output := buildLogOutput(selectedLines, duplicateCounts)

	return output, selectedLines, nil
}

// parseLogLines parses log content into lines with timestamps.
func parseLogLines(content string) []logLineWithTimestamp {
	lines := strings.Split(content, "\n")
	parsedLines := make([]logLineWithTimestamp, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue // Skip empty lines
		}
		parsed, err := parseLogLineWithTimestamp(line)
		if err == nil {
			parsedLines = append(parsedLines, parsed)
		}
	}
	return parsedLines
}

// deduplicateLogLines deduplicates log lines by content.
func deduplicateLogLines(parsedLines []logLineWithTimestamp) ([]logLineWithTimestamp, map[string]int) {
	seen := make(map[string]bool)
	deduplicated := make([]logLineWithTimestamp, 0, len(parsedLines))
	duplicateCounts := make(map[string]int)

	for _, line := range parsedLines {
		contentKey := strings.TrimSpace(line.content)
		if contentKey == "" {
			continue
		}

		duplicateCounts[contentKey]++
		if !seen[contentKey] {
			seen[contentKey] = true
			deduplicated = append(deduplicated, line)
		}
	}

	return deduplicated, duplicateCounts
}

// applyRedactionToLines applies redaction to log lines.
func applyRedactionToLines(lines []logLineWithTimestamp, redactOptions *ai.RedactOptions) []logLineWithTimestamp {
	redactedLines := make([]logLineWithTimestamp, len(lines))
	for i, line := range lines {
		redacted, _ := ai.RedactLogs(line.content, redactOptions)
		redactedLines[i] = logLineWithTimestamp{
			timestamp: line.timestamp,
			content:   redacted,
			isError:   line.isError,
			original:  line.original,
		}
	}
	return redactedLines
}

// sortLogLinesByPriority sorts log lines with errors first, then by timestamp.
func sortLogLinesByPriority(redactedLines []logLineWithTimestamp) []logLineWithTimestamp {
	sort.Slice(redactedLines, func(i, j int) bool {
		if redactedLines[i].isError != redactedLines[j].isError {
			return redactedLines[i].isError // Errors come first
		}
		return redactedLines[i].timestamp.Before(redactedLines[j].timestamp)
	})
	return redactedLines
}

// selectAndResortLogLines selects lines within byte cap and resorts by timestamp.
func selectAndResortLogLines(sortedLines []logLineWithTimestamp, maxBytes int) []logLineWithTimestamp {
	selectedLines, _ := selectLogLines(sortedLines, maxBytes)
	sort.Slice(selectedLines, func(i, j int) bool {
		return selectedLines[i].timestamp.Before(selectedLines[j].timestamp)
	})
	return selectedLines
}

// buildLogOutput builds the output string with deduplication markers.
func buildLogOutput(selectedLines []logLineWithTimestamp, duplicateCounts map[string]int) string {
	outputted := make(map[string]bool)
	var result strings.Builder
	for _, line := range selectedLines {
		contentKey := strings.TrimSpace(line.content)
		if contentKey == "" {
			continue
		}

		count := duplicateCounts[contentKey]
		if !outputted[contentKey] {
			result.WriteString(line.content)
			result.WriteString("\n")
			if count > 1 {
				result.WriteString("... (repeated ")
				result.WriteString(fmt.Sprintf("%d", count))
				result.WriteString(" times)\n")
			}
			outputted[contentKey] = true
		}
	}
	return result.String()
}

// selectLogLines selects log lines within byte cap, prioritizing errors.
func selectLogLines(redactedLines []logLineWithTimestamp, maxBytes int) ([]logLineWithTimestamp, int) {
	selectedLines := make([]logLineWithTimestamp, 0)
	currentSize := 0
	errorCount := 0

	// First pass: select all error lines (they're sorted first)
	for _, line := range redactedLines {
		if line.isError {
			lineSize := len(line.content) + 1 // +1 for newline
			if currentSize+lineSize <= maxBytes {
				selectedLines = append(selectedLines, line)
				currentSize += lineSize
				errorCount++
			} else {
				// Even if this would exceed the cap, try to keep at least one error
				if errorCount == 0 && len(line.content) <= maxBytes {
					// Truncate the single error line if needed
					if len(line.content) > maxBytes {
						line.content = line.content[:maxBytes-50] + "... (truncated)"
					}
					selectedLines = append(selectedLines, line)
					currentSize = len(line.content) + 1
					errorCount++
				}
				break
			}
		}
	}

	// Second pass: select non-error lines within remaining budget
	for _, line := range redactedLines {
		if line.isError {
			continue // Already processed
		}
		lineSize := len(line.content) + 1 // +1 for newline
		if currentSize+lineSize > maxBytes {
			break // Hard cap reached
		}
		selectedLines = append(selectedLines, line)
		currentSize += lineSize
	}

	return selectedLines, currentSize
}
