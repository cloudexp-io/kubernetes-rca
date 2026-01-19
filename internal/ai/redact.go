package ai

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
)

// RedactOptions configures redaction behavior.
type RedactOptions struct {
	// RedactEmails controls whether email addresses should be redacted.
	RedactEmails bool
	// RedactInternalURLs controls whether internal URLs should be redacted.
	RedactInternalURLs bool
}

// DefaultRedactOptions returns default redaction options.
func DefaultRedactOptions() *RedactOptions {
	return &RedactOptions{
		RedactEmails:       false, // Optional per EVIDENCE_PACKET.md
		RedactInternalURLs: false, // Optional per EVIDENCE_PACKET.md
	}
}

// RedactLogs redacts sensitive information from log content.
// It maintains line structure for readability and returns the redacted content
// along with a flag indicating whether redaction was applied.
func RedactLogs(content string, opts *RedactOptions) (redacted string, applied bool) {
	if opts == nil {
		opts = DefaultRedactOptions()
	}

	original := content
	redacted = content

	// Pattern-based redaction rules (order matters - more specific first)

	// JWT tokens (Bearer tokens, typically start with "eyJ")
	jwtPattern := regexp.MustCompile(`(?i)(bearer\s+)?eyJ[A-Za-z0-9_-]+\.eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)
	redacted = jwtPattern.ReplaceAllString(redacted, `<REDACTED_TOKEN>`)

	// OAuth tokens (common patterns, including Google OAuth format ya29.*)
	oauthPattern := regexp.MustCompile(
		`(?i)(oauth|access_token|refresh_token|token)[=:]\s*["']?(ya29\.[A-Za-z0-9_-]+|[A-Za-z0-9_-]{20,})["']?`)
	redacted = oauthPattern.ReplaceAllString(redacted, `$1=<REDACTED_TOKEN>`)

	// API keys (common patterns: key=..., apikey=..., api_key=...)
	apiKeyPattern := regexp.MustCompile(`(?i)(api[_-]?key|apikey)[=:]\s*["']?[A-Za-z0-9_-]{20,}["']?`)
	redacted = apiKeyPattern.ReplaceAllString(redacted, `$1=<REDACTED_TOKEN>`)

	// Bearer tokens (explicit bearer tokens)
	bearerPattern := regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9_-]{20,}`)
	redacted = bearerPattern.ReplaceAllString(redacted, `Bearer <REDACTED_TOKEN>`)

	// Private keys (PEM format) - handle multiline with dotall
	// Use a more permissive pattern that handles multiline better
	pemKeyPattern := regexp.MustCompile(
		`(?s)-----BEGIN\s+(RSA\s+)?PRIVATE\s+KEY-----.*?-----END\s+(RSA\s+)?PRIVATE\s+KEY-----`)
	redacted = pemKeyPattern.ReplaceAllString(redacted, `<REDACTED_PRIVATE_KEY>`)

	// Also catch "BEGIN PRIVATE KEY" as a simpler pattern
	pemKeySimplePattern := regexp.MustCompile(`(?i)(BEGIN\s+(RSA\s+)?PRIVATE\s+KEY|END\s+(RSA\s+)?PRIVATE\s+KEY)`)
	// If we see BEGIN/END markers but they weren't caught by the multiline pattern, redact them
	if pemKeySimplePattern.MatchString(redacted) && !strings.Contains(redacted, `<REDACTED_PRIVATE_KEY>`) {
		// Try a simpler approach: replace the entire block if we see the markers
		lines := strings.Split(redacted, "\n")
		var result strings.Builder
		inPrivateKey := false
		for _, line := range lines {
			upperLine := strings.ToUpper(line)
			if strings.Contains(upperLine, "BEGIN") &&
				strings.Contains(upperLine, "PRIVATE") &&
				strings.Contains(upperLine, "KEY") {
				result.WriteString(`<REDACTED_PRIVATE_KEY>`)
				result.WriteString("\n")
				inPrivateKey = true
			} else if inPrivateKey &&
				strings.Contains(upperLine, "END") &&
				strings.Contains(upperLine, "PRIVATE") &&
				strings.Contains(upperLine, "KEY") {
				result.WriteString(`<REDACTED_PRIVATE_KEY>`)
				result.WriteString("\n")
				inPrivateKey = false
			} else if !inPrivateKey {
				result.WriteString(line)
				result.WriteString("\n")
			}
		}
		redacted = strings.TrimSuffix(result.String(), "\n")
	}

	// Passwords (common patterns: password=..., pwd=..., passwd=...)
	passwordPattern := regexp.MustCompile(`(?i)(password|pwd|passwd|pass)[=:]\s*["']?[^\s"']+["']?`)
	redacted = passwordPattern.ReplaceAllString(redacted, `$1=<REDACTED_PASSWORD>`)

	// Secret keys (common patterns: secret=..., secret_key=...)
	secretPattern := regexp.MustCompile(`(?i)(secret[_-]?key|secret)[=:]\s*["']?[A-Za-z0-9_-]{16,}["']?`)
	redacted = secretPattern.ReplaceAllString(redacted, `$1=<REDACTED_SECRET>`)

	// AWS-style keys (AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, AWS_SESSION_TOKEN)
	// AWS access keys typically start with AKIA (20 chars) or ASIA (session tokens)
	awsAccessKeyPattern := regexp.MustCompile(
		`(?i)(AWS[_-]?ACCESS[_-]?KEY[_-]?ID|aws_access_key_id)[=:]\s*["']?(AKIA[0-9A-Z]{16}|ASIA[0-9A-Z]{16})["']?`)
	redacted = awsAccessKeyPattern.ReplaceAllString(redacted, `$1=<REDACTED_AWS_ACCESS_KEY>`)

	// AWS secret access keys (40-character base64-like strings)
	awsSecretKeyPattern := regexp.MustCompile(
		`(?i)(AWS[_-]?SECRET[_-]?ACCESS[_-]?KEY|aws_secret_access_key)[=:]\s*["']?[A-Za-z0-9/+=]{40,}["']?`)
	redacted = awsSecretKeyPattern.ReplaceAllString(redacted, `$1=<REDACTED_AWS_SECRET_KEY>`)

	// AWS session tokens (longer base64-like strings)
	awsSessionTokenPattern := regexp.MustCompile(
		`(?i)(AWS[_-]?SESSION[_-]?TOKEN|aws_session_token)[=:]\s*["']?[A-Za-z0-9/+=]{100,}["']?`)
	redacted = awsSessionTokenPattern.ReplaceAllString(redacted, `$1=<REDACTED_AWS_SESSION_TOKEN>`)

	// AWS temporary credentials (can appear together)
	awsCredentialsPattern := regexp.MustCompile(`(?i)(AWS[_-]?(CREDENTIALS|CREDS))[=:]\s*["']?[A-Za-z0-9/+=]{40,}["']?`)
	redacted = awsCredentialsPattern.ReplaceAllString(redacted, `$1=<REDACTED_AWS_CREDENTIALS>`)

	// Optional: Email addresses
	if opts.RedactEmails {
		emailPattern := regexp.MustCompile(`[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`)
		redacted = emailPattern.ReplaceAllString(redacted, `<REDACTED_EMAIL>`)
	}

	// Optional: Internal URLs (IP addresses and private domains)
	if opts.RedactInternalURLs {
		// Private IP ranges
		privateIPPattern := regexp.MustCompile(
			`\b(10\.\d{1,3}\.\d{1,3}\.\d{1,3}|172\.(1[6-9]|2[0-9]|3[01])\.\d{1,3}\.\d{1,3}|192\.168\.\d{1,3}\.\d{1,3})\b`)
		redacted = privateIPPattern.ReplaceAllString(redacted, `<REDACTED_IP>`)

		// Internal domain patterns (e.g., .local, .internal, .svc.cluster.local)
		internalDomainPattern := regexp.MustCompile(`(?i)\b[a-zA-Z0-9.-]+\.(local|internal|svc\.cluster\.local|svc)\b`)
		redacted = internalDomainPattern.ReplaceAllString(redacted, `<REDACTED_DOMAIN>`)
	}

	applied = redacted != original
	return redacted, applied
}

// RedactLogLines redacts sensitive information from a slice of log lines.
// Returns the redacted lines and whether any redaction was applied.
func RedactLogLines(lines []string, opts *RedactOptions) (redacted []string, applied bool) {
	if len(lines) == 0 {
		return lines, false
	}

	redacted = make([]string, len(lines))
	anyApplied := false

	for i, line := range lines {
		var applied bool
		redacted[i], applied = RedactLogs(line, opts)
		if applied {
			anyApplied = true
		}
	}

	return redacted, anyApplied
}

// ExtractKeyLines extracts key lines from log content that are likely to be errors, panics, or stack traces.
// It looks for common error patterns and returns a bounded list of key lines.
func ExtractKeyLines(content string, maxLines int) []string {
	if maxLines <= 0 {
		maxLines = 50 // Default from EVIDENCE_PACKET.md
	}

	lines := strings.Split(content, "\n")
	keyLines := make([]string, 0, maxLines)

	// Patterns that indicate important log lines
	errorPatterns := []*regexp.Regexp{
		regexp.MustCompile(`(?i)(error|err|exception|fatal|panic|critical)`),
		regexp.MustCompile(`(?i)(stack\s+trace|traceback|backtrace)`),
		regexp.MustCompile(`(?i)(failed|failure|fail)`),
		regexp.MustCompile(`(?i)(timeout|deadline exceeded)`),
		regexp.MustCompile(`(?i)(connection refused|connection reset)`),
		regexp.MustCompile(`(?i)(out of memory|oom|memory limit)`),
	}

	for _, line := range lines {
		if len(keyLines) >= maxLines {
			break
		}

		// Skip empty lines and very short lines
		trimmed := strings.TrimSpace(line)
		if len(trimmed) < 10 {
			continue
		}

		// Check if line matches any error pattern
		for _, pattern := range errorPatterns {
			if pattern.MatchString(trimmed) {
				// Truncate to max 500 chars per line (per EVIDENCE_PACKET.md)
				if len(trimmed) > 500 {
					trimmed = trimmed[:500] + "..."
				}
				keyLines = append(keyLines, trimmed)
				break
			}
		}
	}

	return keyLines
}

// DeduplicateLines removes consecutive identical lines from log content.
// This helps reduce log floods while maintaining structure.
func DeduplicateLines(content string) string {
	lines := strings.Split(content, "\n")
	if len(lines) == 0 {
		return content
	}

	var result bytes.Buffer
	prevLine := ""
	repeatCount := 0

	for _, line := range lines {
		if line == prevLine {
			repeatCount++
			continue
		}

		// If we had repeats, add a summary line
		if repeatCount > 1 {
			result.WriteString(prevLine)
			result.WriteString("\n")
			result.WriteString("... (repeated ")
			result.WriteString(strconv.Itoa(repeatCount))
			result.WriteString(" times)\n")
		} else if prevLine != "" {
			result.WriteString(prevLine)
			result.WriteString("\n")
		}

		prevLine = line
		repeatCount = 1
	}

	// Handle the last line
	if prevLine != "" {
		if repeatCount > 1 {
			result.WriteString(prevLine)
			result.WriteString("\n")
			result.WriteString("... (repeated ")
			result.WriteString(strconv.Itoa(repeatCount))
			result.WriteString(" times)\n")
		} else {
			result.WriteString(prevLine)
			result.WriteString("\n")
		}
	}

	return result.String()
}

// DeduplicateAllRepeatedLines removes all repeated lines (not just consecutive) from log content.
// It preserves the first occurrence of each unique line and aggregates repeat counts.
// This helps reduce log floods while maintaining structure and preserving timestamps.
func DeduplicateAllRepeatedLines(content string) string {
	lines := strings.Split(content, "\n")
	if len(lines) == 0 {
		return content
	}

	// Track line occurrences: map[line content] -> count
	lineCounts := make(map[string]int)
	// Track order of first occurrence
	firstOccurrence := make(map[string]bool)
	var uniqueLines []string

	for _, line := range lines {
		lineCounts[line]++
		if !firstOccurrence[line] {
			firstOccurrence[line] = true
			uniqueLines = append(uniqueLines, line)
		}
	}

	var result bytes.Buffer
	for _, line := range uniqueLines {
		count := lineCounts[line]
		if count > 1 {
			result.WriteString(line)
			result.WriteString("\n")
			result.WriteString("... (repeated ")
			result.WriteString(strconv.Itoa(count))
			result.WriteString(" times)\n")
		} else {
			result.WriteString(line)
			result.WriteString("\n")
		}
	}

	return result.String()
}

// RedactEvidenceSnapshot redacts sensitive information from an entire evidence snapshot.
// This ensures all text fields (logs, events, etc.) are redacted before storage or AI calls.
// Returns the redacted evidence and a flag indicating whether redaction was applied.
func RedactEvidenceSnapshot(
	evidence *v1alpha1.EvidenceSnapshot,
	opts *RedactOptions,
) (*v1alpha1.EvidenceSnapshot, bool) {
	if evidence == nil {
		return nil, false
	}

	if opts == nil {
		opts = DefaultRedactOptions()
	}

	redacted := evidence.DeepCopy()
	applied := false

	// Redact log excerpts and key lines
	if redacted.LogSummary != nil {
		if wasApplied := redactLogSummary(redacted.LogSummary, opts); wasApplied {
			applied = true
		}
	}

	// Redact event messages
	if redacted.EventSummary != nil && len(redacted.EventSummary.Events) > 0 {
		if wasApplied := redactEventSummary(redacted.EventSummary, opts); wasApplied {
			applied = true
		}
	}

	return redacted, applied
}

// redactLogSummary redacts log excerpts and key lines in a LogSummary.
func redactLogSummary(logSummary *v1alpha1.LogSummary, opts *RedactOptions) bool {
	applied := false

	// Redact log excerpts
	if len(logSummary.Excerpts) > 0 {
		for i := range logSummary.Excerpts {
			if logSummary.Excerpts[i].Content != "" {
				redactedContent, wasApplied := RedactLogs(logSummary.Excerpts[i].Content, opts)
				if wasApplied {
					applied = true
					logSummary.Excerpts[i].Content = redactedContent
				}
			}
		}
	}

	// Redact key lines
	if len(logSummary.KeyLines) > 0 {
		for i := range logSummary.KeyLines {
			if logSummary.KeyLines[i] != "" {
				redactedContent, wasApplied := RedactLogs(logSummary.KeyLines[i], opts)
				if wasApplied {
					applied = true
					logSummary.KeyLines[i] = redactedContent
				}
			}
		}
	}

	return applied
}

// redactEventSummary redacts event messages in an EventSummary.
func redactEventSummary(eventSummary *v1alpha1.EventSummary, opts *RedactOptions) bool {
	applied := false
	for i := range eventSummary.Events {
		if eventSummary.Events[i].Message != "" {
			redactedMessage, wasApplied := RedactLogs(eventSummary.Events[i].Message, opts)
			if wasApplied {
				applied = true
				eventSummary.Events[i].Message = redactedMessage
			}
		}
	}
	return applied
}
