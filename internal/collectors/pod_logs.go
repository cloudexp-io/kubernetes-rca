package collectors

import (
	"context"
	"fmt"
	"io"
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
	if len(logContent) == 0 {
		return []v1alpha1.LogExcerpt{}, nil
	}

	// Apply deduplication
	logContent = ai.DeduplicateLines(logContent)

	// Apply redaction
	redactedContent, redactionApplied := ai.RedactLogs(logContent, config.RedactOptions)

	// Check size limit
	contentSize := len(redactedContent)
	remainingSize := config.MaxTotalSize - *totalSize
	if contentSize > remainingSize {
		// Truncate to fit within remaining budget
		redactedContent = truncateToSize(redactedContent, remainingSize)
		contentSize = len(redactedContent)
	}

	*totalSize += contentSize
	allLogContent.WriteString(redactedContent)
	allLogContent.WriteString("\n")

	// Split into excerpts (each excerpt can be up to ~1.3KB per the API definition)
	excerpts := splitIntoExcerpts(redactedContent, finishedAt, redactionApplied)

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
	if len(logContent) == 0 {
		return []v1alpha1.LogExcerpt{}, nil
	}

	// Apply deduplication
	logContent = ai.DeduplicateLines(logContent)

	// Apply redaction
	redactedContent, redactionApplied := ai.RedactLogs(logContent, config.RedactOptions)

	// Check size limit
	contentSize := len(redactedContent)
	remainingSize := config.MaxTotalSize - *totalSize
	if contentSize > remainingSize {
		// Truncate to fit within remaining budget
		redactedContent = truncateToSize(redactedContent, remainingSize)
		contentSize = len(redactedContent)
	}

	*totalSize += contentSize
	allLogContent.WriteString(redactedContent)
	allLogContent.WriteString("\n")

	// Split into excerpts
	excerpts := splitIntoExcerpts(redactedContent, startTime, redactionApplied)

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
