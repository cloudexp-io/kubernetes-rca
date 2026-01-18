package ai

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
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

	// OAuth tokens (common patterns)
	oauthPattern := regexp.MustCompile(`(?i)(oauth|access_token|refresh_token|token)[=:]\s*["']?[A-Za-z0-9_-]{20,}["']?`)
	redacted = oauthPattern.ReplaceAllString(redacted, `$1=<REDACTED_TOKEN>`)

	// API keys (common patterns: key=..., apikey=..., api_key=...)
	apiKeyPattern := regexp.MustCompile(`(?i)(api[_-]?key|apikey)[=:]\s*["']?[A-Za-z0-9_-]{20,}["']?`)
	redacted = apiKeyPattern.ReplaceAllString(redacted, `$1=<REDACTED_TOKEN>`)

	// Bearer tokens (explicit bearer tokens)
	bearerPattern := regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9_-]{20,}`)
	redacted = bearerPattern.ReplaceAllString(redacted, `Bearer <REDACTED_TOKEN>`)

	// Private keys (PEM format)
	pemKeyPattern := regexp.MustCompile(`(?m)^-----BEGIN\s+(RSA\s+)?PRIVATE\s+KEY-----.*?-----END\s+(RSA\s+)?PRIVATE\s+KEY-----$`)
	redacted = pemKeyPattern.ReplaceAllString(redacted, `<REDACTED_PRIVATE_KEY>`)

	// Passwords (common patterns: password=..., pwd=..., passwd=...)
	passwordPattern := regexp.MustCompile(`(?i)(password|pwd|passwd|pass)[=:]\s*["']?[^\s"']+["']?`)
	redacted = passwordPattern.ReplaceAllString(redacted, `$1=<REDACTED_PASSWORD>`)

	// Secret keys (common patterns: secret=..., secret_key=...)
	secretPattern := regexp.MustCompile(`(?i)(secret[_-]?key|secret)[=:]\s*["']?[A-Za-z0-9_-]{16,}["']?`)
	redacted = secretPattern.ReplaceAllString(redacted, `$1=<REDACTED_SECRET>`)

	// Optional: Email addresses
	if opts.RedactEmails {
		emailPattern := regexp.MustCompile(`[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`)
		redacted = emailPattern.ReplaceAllString(redacted, `<REDACTED_EMAIL>`)
	}

	// Optional: Internal URLs (IP addresses and private domains)
	if opts.RedactInternalURLs {
		// Private IP ranges
		privateIPPattern := regexp.MustCompile(`\b(10\.\d{1,3}\.\d{1,3}\.\d{1,3}|172\.(1[6-9]|2[0-9]|3[01])\.\d{1,3}\.\d{1,3}|192\.168\.\d{1,3}\.\d{1,3})\b`)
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
