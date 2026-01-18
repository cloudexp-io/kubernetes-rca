package worker

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"
)

func TestRetrySchedule(t *testing.T) {
	config := DefaultRetryConfig()

	tests := []struct {
		name     string
		attempt  int
		config   RetryConfig
		minDelay time.Duration // Minimum expected delay (with jitter)
		maxDelay time.Duration // Maximum expected delay (with jitter)
	}{
		{
			name:     "first attempt (attempt 0)",
			attempt:  0,
			config:   config,
			minDelay: config.BaseDelay - time.Duration(float64(config.BaseDelay)*JitterFraction),
			maxDelay: config.BaseDelay + time.Duration(float64(config.BaseDelay)*JitterFraction),
		},
		{
			name:     "second attempt (attempt 1)",
			attempt:  1,
			config:   config,
			minDelay: 2*config.BaseDelay - time.Duration(2*float64(config.BaseDelay)*JitterFraction),
			maxDelay: 2*config.BaseDelay + time.Duration(2*float64(config.BaseDelay)*JitterFraction),
		},
		{
			name:     "third attempt (attempt 2)",
			attempt:  2,
			config:   config,
			minDelay: 4*config.BaseDelay - time.Duration(4*float64(config.BaseDelay)*JitterFraction),
			maxDelay: 4*config.BaseDelay + time.Duration(4*float64(config.BaseDelay)*JitterFraction),
		},
		{
			name:     "fourth attempt (attempt 3)",
			attempt:  3,
			config:   config,
			minDelay: 8*config.BaseDelay - time.Duration(8*float64(config.BaseDelay)*JitterFraction),
			maxDelay: 8*config.BaseDelay + time.Duration(8*float64(config.BaseDelay)*JitterFraction),
		},
		{
			name:     "capped at maxDelay",
			attempt:  10, // Should exceed maxDelay
			config:   config,
			minDelay: config.MaxDelay - time.Duration(float64(config.MaxDelay)*JitterFraction),
			maxDelay: config.MaxDelay, // Should be capped
		},
		{
			name:     "negative attempt treated as 0",
			attempt:  -1,
			config:   config,
			minDelay: config.BaseDelay - time.Duration(float64(config.BaseDelay)*JitterFraction),
			maxDelay: config.BaseDelay + time.Duration(float64(config.BaseDelay)*JitterFraction),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Run multiple times to account for jitter randomness
			for i := 0; i < 100; i++ {
				delay := RetrySchedule(tt.attempt, tt.config)

				// Check that delay is within expected range (with small tolerance for floating point)
				if delay < tt.minDelay-time.Millisecond*10 {
					t.Errorf("attempt %d: delay %v is less than minimum expected %v", tt.attempt, delay, tt.minDelay)
				}
				if delay > tt.maxDelay+time.Millisecond*10 {
					t.Errorf("attempt %d: delay %v exceeds maximum expected %v", tt.attempt, delay, tt.maxDelay)
				}

				// Ensure delay never exceeds maxDelay
				if delay > tt.config.MaxDelay {
					t.Errorf("attempt %d: delay %v exceeds maxDelay %v", tt.attempt, delay, tt.config.MaxDelay)
				}

				// Ensure delay is never less than baseDelay
				if delay < tt.config.BaseDelay {
					t.Errorf("attempt %d: delay %v is less than baseDelay %v", tt.attempt, delay, tt.config.BaseDelay)
				}
			}
		})
	}
}

func TestRetryScheduleExponentialGrowth(t *testing.T) {
	config := DefaultRetryConfig()

	// Test that delays roughly double with each attempt (allowing for jitter)
	prevDelays := make([]time.Duration, 0, 10)

	for attempt := 0; attempt < 10; attempt++ {
		var sumDelay time.Duration
		iterations := 100

		// Average over multiple runs to account for jitter
		for i := 0; i < iterations; i++ {
			sumDelay += RetrySchedule(attempt, config)
		}
		avgDelay := sumDelay / time.Duration(iterations)

		prevDelays = append(prevDelays, avgDelay)

		if attempt > 0 {
			// Check exponential growth (should roughly double, allowing 30% tolerance for jitter)
			expectedRatio := 2.0
			actualRatio := float64(avgDelay) / float64(prevDelays[attempt-1])

			// For attempts that don't hit maxDelay, check exponential growth
			if avgDelay < config.MaxDelay*9/10 { // Not near maxDelay cap
				if actualRatio < expectedRatio*0.7 || actualRatio > expectedRatio*1.3 {
					t.Errorf("attempt %d: exponential growth not observed. prev=%v, current=%v, ratio=%f (expected ~2.0)",
						attempt, prevDelays[attempt-1], avgDelay, actualRatio)
				}
			}
		}
	}
}

func TestShouldRetry(t *testing.T) {
	tests := []struct {
		name        string
		attempt     int
		config      RetryConfig
		shouldRetry bool
	}{
		{
			name:        "first attempt within max",
			attempt:     0,
			config:      RetryConfig{MaxRetries: 5},
			shouldRetry: true,
		},
		{
			name:        "last attempt within max",
			attempt:     4,
			config:      RetryConfig{MaxRetries: 5},
			shouldRetry: true,
		},
		{
			name:        "exceeded max retries",
			attempt:     5,
			config:      RetryConfig{MaxRetries: 5},
			shouldRetry: false,
		},
		{
			name:        "unlimited retries (negative max)",
			attempt:     100,
			config:      RetryConfig{MaxRetries: -1},
			shouldRetry: true,
		},
		{
			name:        "zero max retries",
			attempt:     0,
			config:      RetryConfig{MaxRetries: 0},
			shouldRetry: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ShouldRetry(tt.attempt, tt.config)
			if result != tt.shouldRetry {
				t.Errorf("ShouldRetry(%d, %+v) = %v, want %v", tt.attempt, tt.config, result, tt.shouldRetry)
			}
		})
	}
}

func TestRetryWithBackoff(t *testing.T) {
	tests := []struct {
		name           string
		maxRetries     int
		failCount      int
		expectSuccess  bool
		expectAttempts int
	}{
		{
			name:           "success on first attempt",
			maxRetries:     5,
			failCount:      0,
			expectSuccess:  true,
			expectAttempts: 1,
		},
		{
			name:           "success after retries",
			maxRetries:     5,
			failCount:      2,
			expectSuccess:  true,
			expectAttempts: 3,
		},
		{
			name:           "failure after max retries",
			maxRetries:     3,
			failCount:      10,
			expectSuccess:  false,
			expectAttempts: 4, // Initial attempt + 3 retries
		},
		{
			name:           "zero max retries fails immediately",
			maxRetries:     0,
			failCount:      1,
			expectSuccess:  false,
			expectAttempts: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attempts := 0
			config := RetryConfig{
				MaxRetries: tt.maxRetries,
				BaseDelay:  10 * time.Millisecond, // Short delay for testing
				MaxDelay:   100 * time.Millisecond,
			}

			err := RetryWithBackoff(context.Background(), func() error {
				attempts++
				if attempts <= tt.failCount {
					return fmt.Errorf("attempt %d failed", attempts)
				}
				return nil
			}, config)

			if tt.expectSuccess && err != nil {
				t.Errorf("expected success but got error: %v", err)
			}
			if !tt.expectSuccess && err == nil {
				t.Errorf("expected failure but got success")
			}
			if attempts != tt.expectAttempts {
				t.Errorf("expected %d attempts, got %d", tt.expectAttempts, attempts)
			}
		})
	}
}

func TestRetryWithBackoffContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	config := DefaultRetryConfig()
	config.BaseDelay = 100 * time.Millisecond

	// Cancel context immediately
	cancel()

	attempts := 0
	err := RetryWithBackoff(ctx, func() error {
		attempts++
		return fmt.Errorf("attempt %d failed", attempts)
	}, config)

	if err == nil {
		t.Error("expected error from context cancellation")
	}
	if attempts != 1 {
		t.Errorf("expected 1 attempt before cancellation, got %d", attempts)
	}
}

func TestDefaultRetryConfig(t *testing.T) {
	config := DefaultRetryConfig()

	if config.MaxRetries != DefaultMaxRetries {
		t.Errorf("expected MaxRetries=%d, got %d", DefaultMaxRetries, config.MaxRetries)
	}
	if config.BaseDelay != DefaultBaseDelay {
		t.Errorf("expected BaseDelay=%v, got %v", DefaultBaseDelay, config.BaseDelay)
	}
	if config.MaxDelay != DefaultMaxDelay {
		t.Errorf("expected MaxDelay=%v, got %v", DefaultMaxDelay, config.MaxDelay)
	}
}

// TestRetryScheduleDeterministic checks that the schedule formula is correct
func TestRetryScheduleDeterministic(t *testing.T) {
	config := RetryConfig{
		BaseDelay: 1 * time.Second,
		MaxDelay:  60 * time.Second,
	}

	for attempt := 0; attempt < 10; attempt++ {
		// Calculate expected delay without jitter
		exponentialDelay := float64(config.BaseDelay) * math.Pow(2, float64(attempt))

		// Apply jitter bounds
		expectedMax := time.Duration(exponentialDelay * (1 + JitterFraction))
		expectedMin := time.Duration(exponentialDelay * (1 - JitterFraction))

		// Cap at maxDelay (important: cap both min and max)
		if expectedMax > config.MaxDelay {
			expectedMax = config.MaxDelay
		}
		// When the exponential delay exceeds maxDelay, the minimum should also be capped
		// because the implementation caps the delay before applying jitter
		if exponentialDelay > float64(config.MaxDelay) {
			// Once we hit maxDelay, jitter is applied to maxDelay itself
			expectedMin = time.Duration(float64(config.MaxDelay) * (1 - JitterFraction))
			expectedMax = config.MaxDelay
		}

		// Ensure min is not below baseDelay
		if expectedMin < config.BaseDelay {
			expectedMin = config.BaseDelay
		}

		// Sample multiple times and verify all are within range
		for i := 0; i < 50; i++ {
			delay := RetrySchedule(attempt, config)
			if delay < expectedMin-time.Millisecond*10 {
				t.Errorf("attempt %d, sample %d: delay %v below minimum %v", attempt, i, delay, expectedMin)
			}
			if delay > expectedMax+time.Millisecond*10 {
				t.Errorf("attempt %d, sample %d: delay %v above maximum %v", attempt, i, delay, expectedMax)
			}
		}
	}
}
