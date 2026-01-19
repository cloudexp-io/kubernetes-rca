package worker

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"time"
)

const (
	// DefaultMaxRetries is the default maximum number of retry attempts
	DefaultMaxRetries = 5
	// DefaultBaseDelay is the base delay for exponential backoff (in seconds)
	DefaultBaseDelay = 1 * time.Second
	// DefaultMaxDelay is the maximum delay cap for exponential backoff
	DefaultMaxDelay = 60 * time.Second
	// JitterFraction controls the amount of jitter (0.0 to 1.0)
	// With 0.2 jitter, delay will be within ±20% of the calculated backoff
	JitterFraction = 0.2
)

// RetryConfig configures retry behavior
type RetryConfig struct {
	// MaxRetries is the maximum number of retry attempts (0 = no retries, negative = unlimited)
	MaxRetries int
	// BaseDelay is the base delay for exponential backoff
	BaseDelay time.Duration
	// MaxDelay is the maximum delay cap for exponential backoff
	MaxDelay time.Duration
}

// DefaultRetryConfig returns default retry configuration
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries: DefaultMaxRetries,
		BaseDelay:  DefaultBaseDelay,
		MaxDelay:   DefaultMaxDelay,
	}
}

// RetrySchedule calculates the backoff delay for a given attempt number
// Uses exponential backoff with jitter: delay = min(baseDelay * 2^attempt * (1 ± jitter), maxDelay)
// Jitter helps prevent thundering herd problems when multiple workers retry simultaneously
func RetrySchedule(attempt int, config RetryConfig) time.Duration {
	if attempt < 0 {
		attempt = 0
	}

	// Exponential backoff: baseDelay * 2^attempt
	exponentialDelay := float64(config.BaseDelay) * math.Pow(2, float64(attempt))

	// Apply jitter: random value between (1 - JitterFraction) and (1 + JitterFraction)
	//nolint:gosec // G404: jitter for retry delays doesn't need cryptographic randomness
	jitterMultiplier := 1.0 - JitterFraction + (rand.Float64() * 2 * JitterFraction)

	// Calculate delay with jitter
	delay := time.Duration(exponentialDelay * jitterMultiplier)

	// Cap at maxDelay
	if delay > config.MaxDelay {
		delay = config.MaxDelay
	}

	// Ensure minimum delay of baseDelay
	if delay < config.BaseDelay {
		delay = config.BaseDelay
	}

	return delay
}

// ShouldRetry determines if a retry should be attempted based on attempt count and config
func ShouldRetry(attempt int, config RetryConfig) bool {
	if config.MaxRetries < 0 {
		return true // Unlimited retries
	}
	return attempt < config.MaxRetries
}

// RetryWithBackoff executes a function with exponential backoff and jitter
// It returns the result of the function and whether a retry was attempted
func RetryWithBackoff(ctx context.Context, fn func() error, config RetryConfig) error {
	var lastErr error
	attempt := 0

	for {
		// Execute the function
		err := fn()
		if err == nil {
			return nil // Success
		}

		lastErr = err

		// Check if we should retry
		if !ShouldRetry(attempt, config) {
			return fmt.Errorf("max retries (%d) exceeded: %w", config.MaxRetries, err)
		}

		// Calculate backoff delay
		delay := RetrySchedule(attempt, config)

		// Wait with context cancellation support
		select {
		case <-ctx.Done():
			return fmt.Errorf("context cancelled: %w", lastErr)
		case <-time.After(delay):
		}

		attempt++
	}
}
