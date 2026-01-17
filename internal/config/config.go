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
}

// Load reads configuration from environment variables.
func Load() *Config {
	cfg := &Config{
		DefaultDedupeWindowSeconds: 3600, // Default: 1 hour
	}

	if val := os.Getenv("DEDUPE_WINDOW_SECONDS"); val != "" {
		if seconds, err := strconv.ParseInt(val, 10, 64); err == nil && seconds >= 0 {
			cfg.DefaultDedupeWindowSeconds = seconds
		}
	}

	return cfg
}

// DedupeWindow returns the deduplication window duration.
func (c *Config) DedupeWindow() time.Duration {
	return time.Duration(c.DefaultDedupeWindowSeconds) * time.Second
}
