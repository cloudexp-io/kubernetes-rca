// Package config provides configuration management for the controller.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	providerVertex = "vertex"
)

// Config holds the controller configuration.
type Config struct {
	// TargetNamespaces is a comma-separated list of namespaces to monitor for incidents.
	// If empty, all namespaces are monitored. If specified, only these namespaces are processed.
	// Default: "" (all namespaces)
	TargetNamespaces []string

	// Notifiers is a comma-separated list of notifier types to enable.
	// Default: "" (no notifiers enabled)
	// Valid values: "slack", "pagerduty", "alertmanager"
	Notifiers []string

	// AIProvider specifies which AI provider to use: "vertex", "openai", or "anthropic"
	// Default: "vertex"
	// Valid values: "vertex", "openai", "anthropic"
	AIProvider string

	// AIAPIKeySecretName is the name of the Kubernetes Secret containing the API key.
	// Required for OpenAI and Anthropic providers.
	AIAPIKeySecretName string

	// AIAPIKeySecretNamespace is the namespace containing the API key Secret.
	// Defaults to the operator namespace if not specified.
	AIAPIKeySecretNamespace string

	// AIAPIKeySecretKey is the key within the Secret containing the API key.
	// Default: "api-key"
	AIAPIKeySecretKey string

	// GCPProjectID is the GCP project ID for Vertex AI (required for vertex provider).
	GCPProjectID string

	// GCPRegion is the GCP region for Vertex AI.
	// Default: "us-central1"
	GCPRegion string

	// AIModel is the model identifier (provider-specific).
	// Default: "claude-3-5-sonnet@20241022" for vertex, provider-specific for others
	AIModel string

	// SeverityThreshold is the default minimum severity required to send notifications.
	// Default: "Warning"
	// Valid values: "Info", "Warning", "Critical"
	SeverityThreshold string

	// EvidenceCaps configures evidence collection limits.
	EvidenceCaps EvidenceCaps

	// DefaultDedupeWindowSeconds is the default deduplication window in seconds.
	// If an incident with the same key occurs within this window, it updates the existing incident.
	// Default: 3600 (1 hour)
	// Minimum: 0
	DefaultDedupeWindowSeconds int64

	// MaxIncidentAgeSeconds is the maximum age (in seconds) for existing "Pending" incidents
	// to be processed on worker startup. Incidents older than this will be skipped.
	// Default: 86400 (24 hours)
	// Minimum: 0
	MaxIncidentAgeSeconds int64

	// AIConfidenceThreshold is the minimum confidence threshold for deterministic classification.
	// If deterministic classification confidence is below this threshold, AI will be called.
	// Default: 0.8
	// Range: 0.0 to 1.0
	AIConfidenceThreshold float64

	// MaxConcurrentReconciles is the maximum number of concurrent reconciles for the worker.
	// Higher values increase throughput but may increase resource usage and API load.
	// Default: 5
	// Minimum: 1
	MaxConcurrentReconciles int

	// AIEnabled controls whether AI-assisted analysis is enabled.
	// Default: false
	AIEnabled bool

	// SlackWebhookSecretName is the name of the Kubernetes Secret containing the Slack webhook URL.
	SlackWebhookSecretName string

	// SlackWebhookSecretNamespace is the namespace containing the Slack webhook Secret.
	// Defaults to the operator namespace if not specified.
	SlackWebhookSecretNamespace string

	// SlackWebhookSecretKey is the key within the Secret containing the webhook URL.
	// Default: "webhook-url"
	SlackWebhookSecretKey string
}

// EvidenceCaps configures evidence collection limits.
type EvidenceCaps struct {
	// EventTimeWindowSeconds is the time window around the incident to collect events.
	// Default: 600 (10 minutes)
	// Minimum: 0
	EventTimeWindowSeconds int64

	// LogPreCrashWindowSeconds is the time window before termination to collect logs.
	// Default: 300 (5 minutes)
	// Minimum: 0
	LogPreCrashWindowSeconds int64

	// LogPostStartWindowSeconds is the time window after restart to collect logs.
	// Default: 60 (1 minute)
	// Minimum: 0
	LogPostStartWindowSeconds int64

	// MaxEvents is the maximum number of events to collect.
	// Default: 30
	// Minimum: 1
	MaxEvents int

	// LogPreCrashMaxLines is the maximum number of lines to collect before termination.
	// Default: 500
	// Minimum: 1
	LogPreCrashMaxLines int

	// LogPostStartMaxLines is the maximum number of lines to collect after restart.
	// Default: 100
	// Minimum: 1
	LogPostStartMaxLines int

	// LogMaxTotalSizeBytes is the maximum total size in bytes for all log excerpts.
	// Default: 131072 (128KB)
	// Minimum: 1024 (1KB)
	LogMaxTotalSizeBytes int
}

// Load reads configuration from environment variables and validates it.
// Returns an error if validation fails (fail-fast behavior).
func Load() (*Config, error) {
	cfg := &Config{
		DefaultDedupeWindowSeconds: 3600,      // Default: 1 hour
		AIEnabled:                  false,     // Default: disabled
		AIConfidenceThreshold:      0.8,       // Default: 0.8 per AI_GUIDELINES.md
		MaxIncidentAgeSeconds:      86400,     // Default: 24 hours
		MaxConcurrentReconciles:    5,         // Default: 5 concurrent reconciles
		SeverityThreshold:          "Warning", // Default: Warning
		EvidenceCaps: EvidenceCaps{
			EventTimeWindowSeconds:    600,    // Default: 10 minutes
			MaxEvents:                 30,     // Default: 30 events
			LogPreCrashWindowSeconds:  300,    // Default: 5 minutes
			LogPreCrashMaxLines:       500,    // Default: 500 lines
			LogPostStartWindowSeconds: 60,     // Default: 1 minute
			LogPostStartMaxLines:      100,    // Default: 100 lines
			LogMaxTotalSizeBytes:      131072, // Default: 128KB
		},
	}

	if err := loadBasicConfig(cfg); err != nil {
		return nil, err
	}

	loadAIConfig(cfg)

	if err := loadWorkerConfig(cfg); err != nil {
		return nil, err
	}

	if err := loadEvidenceCaps(cfg); err != nil {
		return nil, err
	}

	loadNotifierConfig(cfg)

	// Validate the configuration
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("configuration validation failed: %w", err)
	}

	return cfg, nil
}

// loadBasicConfig loads basic configuration values.
func loadBasicConfig(cfg *Config) error {
	// Parse dedupe window
	if val := os.Getenv("DEDUPE_WINDOW_SECONDS"); val != "" {
		seconds, err := parseInt64FromEnv("DEDUPE_WINDOW_SECONDS", val)
		if err != nil {
			return err
		}
		cfg.DefaultDedupeWindowSeconds = seconds
	}

	// Parse AI enabled
	if val := os.Getenv("AI_ENABLED"); val != "" {
		cfg.AIEnabled = val == "true" || val == "1"
	}

	// Parse AI confidence threshold
	if val := os.Getenv("AI_CONFIDENCE_THRESHOLD"); val != "" {
		threshold, err := parseFloat64FromEnv("AI_CONFIDENCE_THRESHOLD", val, 0.0, 1.0)
		if err != nil {
			return err
		}
		cfg.AIConfidenceThreshold = threshold
	}

	// Severity threshold configuration
	if val := os.Getenv("SEVERITY_THRESHOLD"); val != "" {
		cfg.SeverityThreshold = val
	}

	return nil
}

// loadAIConfig loads AI-related configuration.
func loadAIConfig(cfg *Config) {
	// AI Provider configuration
	if val := os.Getenv("AI_PROVIDER"); val != "" {
		cfg.AIProvider = val
	} else {
		cfg.AIProvider = providerVertex // Default
	}

	cfg.AIAPIKeySecretName = os.Getenv("AI_API_KEY_SECRET_NAME")
	cfg.AIAPIKeySecretNamespace = os.Getenv("AI_API_KEY_SECRET_NAMESPACE")
	if val := os.Getenv("AI_API_KEY_SECRET_KEY"); val != "" {
		cfg.AIAPIKeySecretKey = val
	} else {
		cfg.AIAPIKeySecretKey = "api-key" // Default
	}

	cfg.GCPProjectID = os.Getenv("GCP_PROJECT_ID")
	if val := os.Getenv("GCP_REGION"); val != "" {
		cfg.GCPRegion = val
	} else {
		cfg.GCPRegion = "us-central1" // Default
	}

	if val := os.Getenv("AI_MODEL"); val != "" {
		cfg.AIModel = val
	} else {
		cfg.AIModel = getDefaultModel(cfg.AIProvider)
	}
}

// getDefaultModel returns the default model for a given provider.
func getDefaultModel(provider string) string {
	switch provider {
	case providerVertex:
		return "claude-3-5-sonnet@20241022"
	case "openai":
		return "gpt-4"
	case "anthropic":
		return "claude-3-5-sonnet-20241022"
	default:
		return "claude-3-5-sonnet@20241022"
	}
}

// loadWorkerConfig loads worker-related configuration.
func loadWorkerConfig(cfg *Config) error {
	// Worker configuration
	if val := os.Getenv("WORKER_MAX_INCIDENT_AGE_SECONDS"); val != "" {
		seconds, err := parseInt64FromEnv("WORKER_MAX_INCIDENT_AGE_SECONDS", val)
		if err != nil {
			return err
		}
		cfg.MaxIncidentAgeSeconds = seconds
	}

	// Target namespaces configuration (comma-separated list)
	if val := os.Getenv("TARGET_NAMESPACES"); val != "" {
		cfg.TargetNamespaces = parseCommaSeparatedList(val)
	}

	// Worker concurrency configuration
	if val := os.Getenv("WORKER_MAX_CONCURRENT_RECONCILES"); val != "" {
		reconciles, err := parseIntFromEnv("WORKER_MAX_CONCURRENT_RECONCILES", val, 1)
		if err != nil {
			return err
		}
		cfg.MaxConcurrentReconciles = reconciles
	}

	return nil
}

// loadEvidenceCaps loads evidence caps configuration.
func loadEvidenceCaps(cfg *Config) error {
	if val := os.Getenv("EVIDENCE_EVENT_TIME_WINDOW_SECONDS"); val != "" {
		seconds, err := parseInt64FromEnv("EVIDENCE_EVENT_TIME_WINDOW_SECONDS", val)
		if err != nil {
			return err
		}
		cfg.EvidenceCaps.EventTimeWindowSeconds = seconds
	}

	if val := os.Getenv("EVIDENCE_MAX_EVENTS"); val != "" {
		maxEvents, err := parseIntFromEnv("EVIDENCE_MAX_EVENTS", val, 1)
		if err != nil {
			return err
		}
		cfg.EvidenceCaps.MaxEvents = maxEvents
	}

	if val := os.Getenv("EVIDENCE_LOG_PRE_CRASH_WINDOW_SECONDS"); val != "" {
		seconds, err := parseInt64FromEnv("EVIDENCE_LOG_PRE_CRASH_WINDOW_SECONDS", val)
		if err != nil {
			return err
		}
		cfg.EvidenceCaps.LogPreCrashWindowSeconds = seconds
	}

	if val := os.Getenv("EVIDENCE_LOG_PRE_CRASH_MAX_LINES"); val != "" {
		maxLines, err := parseIntFromEnv("EVIDENCE_LOG_PRE_CRASH_MAX_LINES", val, 1)
		if err != nil {
			return err
		}
		cfg.EvidenceCaps.LogPreCrashMaxLines = maxLines
	}

	if val := os.Getenv("EVIDENCE_LOG_POST_START_WINDOW_SECONDS"); val != "" {
		seconds, err := parseInt64FromEnv("EVIDENCE_LOG_POST_START_WINDOW_SECONDS", val)
		if err != nil {
			return err
		}
		cfg.EvidenceCaps.LogPostStartWindowSeconds = seconds
	}

	if val := os.Getenv("EVIDENCE_LOG_POST_START_MAX_LINES"); val != "" {
		maxLines, err := parseIntFromEnv("EVIDENCE_LOG_POST_START_MAX_LINES", val, 1)
		if err != nil {
			return err
		}
		cfg.EvidenceCaps.LogPostStartMaxLines = maxLines
	}

	if val := os.Getenv("EVIDENCE_LOG_MAX_TOTAL_SIZE_BYTES"); val != "" {
		maxBytes, err := parseIntFromEnv("EVIDENCE_LOG_MAX_TOTAL_SIZE_BYTES", val, 1024)
		if err != nil {
			return err
		}
		cfg.EvidenceCaps.LogMaxTotalSizeBytes = maxBytes
	}

	return nil
}

// loadNotifierConfig loads notifier configuration.
func loadNotifierConfig(cfg *Config) {
	// Notifier selection configuration (comma-separated list)
	if val := os.Getenv("NOTIFIERS"); val != "" {
		cfg.Notifiers = parseCommaSeparatedList(val)
	}

	// Slack webhook configuration
	cfg.SlackWebhookSecretName = os.Getenv("NOTIFIER_SLACK_WEBHOOK_SECRET_NAME")
	cfg.SlackWebhookSecretNamespace = os.Getenv("NOTIFIER_SLACK_WEBHOOK_SECRET_NAMESPACE")
	if val := os.Getenv("NOTIFIER_SLACK_WEBHOOK_SECRET_KEY"); val != "" {
		cfg.SlackWebhookSecretKey = val
	} else {
		cfg.SlackWebhookSecretKey = "webhook-url" // Default
	}
}

// parseInt64FromEnv parses an int64 from an environment variable value with minimum validation.
func parseInt64FromEnv(envName, val string) (int64, error) {
	parsed, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", envName, val, err)
	}
	if parsed < 0 {
		return 0, fmt.Errorf("%s must be >= 0, got %d", envName, parsed)
	}
	return parsed, nil
}

// parseIntFromEnv parses an int from an environment variable value with minimum validation.
func parseIntFromEnv(envName, val string, minVal int) (int, error) {
	parsed, err := strconv.Atoi(val)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", envName, val, err)
	}
	if parsed < minVal {
		return 0, fmt.Errorf("%s must be >= %d, got %d", envName, minVal, parsed)
	}
	return parsed, nil
}

// parseFloat64FromEnv parses a float64 from an environment variable value with range validation.
func parseFloat64FromEnv(envName, val string, minVal, maxVal float64) (float64, error) {
	parsed, err := strconv.ParseFloat(val, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", envName, val, err)
	}
	if parsed < minVal || parsed > maxVal {
		return 0, fmt.Errorf("%s must be between %f and %f, got %f", envName, minVal, maxVal, parsed)
	}
	return parsed, nil
}

// parseCommaSeparatedList parses a comma-separated list from an environment variable value.
func parseCommaSeparatedList(val string) []string {
	items := strings.Split(val, ",")
	// Trim whitespace from each item
	for i, item := range items {
		items[i] = strings.TrimSpace(item)
	}
	// Filter out empty strings
	result := make([]string, 0, len(items))
	for _, item := range items {
		if item != "" {
			result = append(result, item)
		}
	}
	return result
}

// Validate validates the configuration and returns an error if invalid.
// This implements fail-fast validation to catch configuration errors early.
func (c *Config) Validate() error {
	if err := validateBasicConfig(c); err != nil {
		return err
	}

	if err := validateAIConfig(c); err != nil {
		return err
	}

	if err := validateWorkerConfig(c); err != nil {
		return err
	}

	if err := validateEvidenceCaps(c); err != nil {
		return err
	}

	if err := validateNotifierConfig(c); err != nil {
		return err
	}

	return nil
}

// validateBasicConfig validates basic configuration values.
func validateBasicConfig(c *Config) error {
	if c.DefaultDedupeWindowSeconds < 0 {
		return fmt.Errorf("DefaultDedupeWindowSeconds must be >= 0, got %d", c.DefaultDedupeWindowSeconds)
	}

	if c.AIConfidenceThreshold < 0.0 || c.AIConfidenceThreshold > 1.0 {
		return fmt.Errorf("AIConfidenceThreshold must be between 0.0 and 1.0, got %f", c.AIConfidenceThreshold)
	}

	validSeverities := map[string]bool{
		"Info":     true,
		"Warning":  true,
		"Critical": true,
	}
	if c.SeverityThreshold != "" && !validSeverities[c.SeverityThreshold] {
		return fmt.Errorf("SeverityThreshold must be one of [Info, Warning, Critical], got %q", c.SeverityThreshold)
	}

	return nil
}

// validateAIConfig validates AI-related configuration.
func validateAIConfig(c *Config) error {
	validProviders := map[string]bool{
		providerVertex: true,
		"openai":       true,
		"anthropic":    true,
	}
	if c.AIProvider != "" && !validProviders[c.AIProvider] {
		return fmt.Errorf("AIProvider must be one of [vertex, openai, anthropic], got %q", c.AIProvider)
	}

	// Validate AI provider requirements
	if c.AIEnabled {
		if c.AIProvider == providerVertex && c.GCPProjectID == "" {
			return fmt.Errorf("GCP_PROJECT_ID is required when AI_ENABLED=true and AI_PROVIDER=vertex")
		}
		if (c.AIProvider == "openai" || c.AIProvider == "anthropic") && c.AIAPIKeySecretName == "" {
			return fmt.Errorf("AI_API_KEY_SECRET_NAME is required when AI_ENABLED=true and AI_PROVIDER=%s", c.AIProvider)
		}
	}

	return nil
}

// validateWorkerConfig validates worker-related configuration.
func validateWorkerConfig(c *Config) error {
	if c.MaxIncidentAgeSeconds < 0 {
		return fmt.Errorf("MaxIncidentAgeSeconds must be >= 0, got %d", c.MaxIncidentAgeSeconds)
	}

	if c.MaxConcurrentReconciles < 1 {
		return fmt.Errorf("MaxConcurrentReconciles must be >= 1, got %d", c.MaxConcurrentReconciles)
	}

	return nil
}

// validateEvidenceCaps validates evidence caps configuration.
func validateEvidenceCaps(c *Config) error {
	if c.EvidenceCaps.EventTimeWindowSeconds < 0 {
		return fmt.Errorf("EvidenceCaps.EventTimeWindowSeconds must be >= 0, got %d", c.EvidenceCaps.EventTimeWindowSeconds)
	}
	if c.EvidenceCaps.MaxEvents < 1 {
		return fmt.Errorf("EvidenceCaps.MaxEvents must be >= 1, got %d", c.EvidenceCaps.MaxEvents)
	}
	if c.EvidenceCaps.LogPreCrashWindowSeconds < 0 {
		return fmt.Errorf("EvidenceCaps.LogPreCrashWindowSeconds must be >= 0, got %d",
			c.EvidenceCaps.LogPreCrashWindowSeconds)
	}
	if c.EvidenceCaps.LogPreCrashMaxLines < 1 {
		return fmt.Errorf("EvidenceCaps.LogPreCrashMaxLines must be >= 1, got %d", c.EvidenceCaps.LogPreCrashMaxLines)
	}
	if c.EvidenceCaps.LogPostStartWindowSeconds < 0 {
		return fmt.Errorf("EvidenceCaps.LogPostStartWindowSeconds must be >= 0, got %d",
			c.EvidenceCaps.LogPostStartWindowSeconds)
	}
	if c.EvidenceCaps.LogPostStartMaxLines < 1 {
		return fmt.Errorf("EvidenceCaps.LogPostStartMaxLines must be >= 1, got %d", c.EvidenceCaps.LogPostStartMaxLines)
	}
	if c.EvidenceCaps.LogMaxTotalSizeBytes < 1024 {
		return fmt.Errorf("EvidenceCaps.LogMaxTotalSizeBytes must be >= 1024, got %d", c.EvidenceCaps.LogMaxTotalSizeBytes)
	}
	return nil
}

// validateNotifierConfig validates notifier configuration.
func validateNotifierConfig(c *Config) error {
	validNotifiers := map[string]bool{
		"slack":        true,
		"pagerduty":    true,
		"alertmanager": true,
	}
	for _, notifier := range c.Notifiers {
		if !validNotifiers[notifier] {
			return fmt.Errorf("notifiers must be one or more of [slack, pagerduty, alertmanager], got %q", notifier)
		}
	}
	return nil
}

// DedupeWindow returns the deduplication window duration.
func (c *Config) DedupeWindow() time.Duration {
	return time.Duration(c.DefaultDedupeWindowSeconds) * time.Second
}

// MaxIncidentAge returns the maximum age for processing existing incidents on startup.
func (c *Config) MaxIncidentAge() time.Duration {
	return time.Duration(c.MaxIncidentAgeSeconds) * time.Second
}

// ShouldProcessNamespace checks if a namespace should be processed.
// Returns true if TargetNamespaces is empty (all namespaces) or if the namespace is in the list.
func (c *Config) ShouldProcessNamespace(namespace string) bool {
	if len(c.TargetNamespaces) == 0 {
		return true // No filter configured, process all namespaces
	}
	for _, targetNS := range c.TargetNamespaces {
		if targetNS == namespace {
			return true
		}
	}
	return false
}
