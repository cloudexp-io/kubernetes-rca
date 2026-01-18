package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds the controller configuration.
type Config struct {
	// DefaultDedupeWindowSeconds is the default deduplication window in seconds.
	// If an incident with the same key occurs within this window, it updates the existing incident.
	// Default: 3600 (1 hour)
	DefaultDedupeWindowSeconds int64

	// AIEnabled controls whether AI-assisted analysis is enabled.
	// Default: false
	AIEnabled bool

	// AIConfidenceThreshold is the minimum confidence threshold for deterministic classification.
	// If deterministic classification confidence is below this threshold, AI will be called.
	// Default: 0.8
	AIConfidenceThreshold float64

	// AIProvider specifies which AI provider to use: "vertex", "openai", or "anthropic"
	// Default: "vertex"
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

	// MaxIncidentAgeSeconds is the maximum age (in seconds) for existing "Pending" incidents
	// to be processed on worker startup. Incidents older than this will be skipped.
	// Default: 86400 (24 hours)
	MaxIncidentAgeSeconds int64

	// TargetNamespaces is a comma-separated list of namespaces to monitor for incidents.
	// If empty, all namespaces are monitored. If specified, only these namespaces are processed.
	// Default: "" (all namespaces)
	TargetNamespaces []string

	// MaxConcurrentReconciles is the maximum number of concurrent reconciles for the worker.
	// Higher values increase throughput but may increase resource usage and API load.
	// Default: 5
	MaxConcurrentReconciles int
}

	// Load reads configuration from environment variables.
func Load() *Config {
	cfg := &Config{
		DefaultDedupeWindowSeconds: 3600,  // Default: 1 hour
		AIEnabled:                  false,  // Default: disabled
		AIConfidenceThreshold:      0.8,    // Default: 0.8 per AI_GUIDELINES.md
		MaxIncidentAgeSeconds:      86400,  // Default: 24 hours
		MaxConcurrentReconciles:    5,      // Default: 5 concurrent reconciles
	}

	if val := os.Getenv("DEDUPE_WINDOW_SECONDS"); val != "" {
		if seconds, err := strconv.ParseInt(val, 10, 64); err == nil && seconds >= 0 {
			cfg.DefaultDedupeWindowSeconds = seconds
		}
	}

	if val := os.Getenv("AI_ENABLED"); val != "" {
		cfg.AIEnabled = val == "true" || val == "1"
	}

	if val := os.Getenv("AI_CONFIDENCE_THRESHOLD"); val != "" {
		if threshold, err := strconv.ParseFloat(val, 64); err == nil && threshold >= 0.0 && threshold <= 1.0 {
			cfg.AIConfidenceThreshold = threshold
		}
	}

	// AI Provider configuration
	if val := os.Getenv("AI_PROVIDER"); val != "" {
		cfg.AIProvider = val
	} else {
		cfg.AIProvider = "vertex" // Default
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
		// Default model per provider
		switch cfg.AIProvider {
		case "vertex":
			cfg.AIModel = "claude-3-5-sonnet@20241022"
		case "openai":
			cfg.AIModel = "gpt-4"
		case "anthropic":
			cfg.AIModel = "claude-3-5-sonnet-20241022"
		default:
			cfg.AIModel = "claude-3-5-sonnet@20241022"
		}
	}

	// Worker configuration
	if val := os.Getenv("WORKER_MAX_INCIDENT_AGE_SECONDS"); val != "" {
		if seconds, err := strconv.ParseInt(val, 10, 64); err == nil && seconds >= 0 {
			cfg.MaxIncidentAgeSeconds = seconds
		}
	}

	// Target namespaces configuration (comma-separated list)
	if val := os.Getenv("TARGET_NAMESPACES"); val != "" {
		namespaces := strings.Split(val, ",")
		// Trim whitespace from each namespace
		for i, ns := range namespaces {
			namespaces[i] = strings.TrimSpace(ns)
		}
		// Filter out empty strings
		cfg.TargetNamespaces = make([]string, 0, len(namespaces))
		for _, ns := range namespaces {
			if ns != "" {
				cfg.TargetNamespaces = append(cfg.TargetNamespaces, ns)
			}
		}
	}

	// Worker concurrency configuration
	if val := os.Getenv("WORKER_MAX_CONCURRENT_RECONCILES"); val != "" {
		if reconciles, err := strconv.Atoi(val); err == nil && reconciles > 0 {
			cfg.MaxConcurrentReconciles = reconciles
		}
	}

	return cfg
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
