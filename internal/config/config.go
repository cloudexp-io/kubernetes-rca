package config

import (
	"os"
	"strconv"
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
}

// Load reads configuration from environment variables.
func Load() *Config {
	cfg := &Config{
		DefaultDedupeWindowSeconds: 3600, // Default: 1 hour
		AIEnabled:                  false, // Default: disabled
		AIConfidenceThreshold:      0.8,   // Default: 0.8 per AI_GUIDELINES.md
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

	return cfg
}

// DedupeWindow returns the deduplication window duration.
func (c *Config) DedupeWindow() time.Duration {
	return time.Duration(c.DefaultDedupeWindowSeconds) * time.Second
}
