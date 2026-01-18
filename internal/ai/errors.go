package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// ProviderError represents a standardized error from an AI provider.
// All provider-specific errors are mapped to this type for consistent handling.
type ProviderError struct {
	// Type categorizes the error for handling decisions
	Type ErrorType
	// Message is a human-readable error message
	Message string
	// Provider is the provider that generated the error
	Provider string
	// Retryable indicates if the error is retryable
	Retryable bool
	// OriginalError is the underlying error (if available)
	OriginalError error
}

// ErrorType categorizes provider errors for consistent handling.
type ErrorType string

const (
	// ErrorTypeTimeout indicates a timeout error
	ErrorTypeTimeout ErrorType = "timeout"
	// ErrorTypeRateLimit indicates a rate limit error
	ErrorTypeRateLimit ErrorType = "rate_limit"
	// ErrorTypeAuthentication indicates an authentication/authorization error
	ErrorTypeAuthentication ErrorType = "authentication"
	// ErrorTypeValidation indicates a validation error (e.g., invalid JSON)
	ErrorTypeValidation ErrorType = "validation"
	// ErrorTypeQuota indicates a quota/quota exceeded error
	ErrorTypeQuota ErrorType = "quota"
	// ErrorTypeNetwork indicates a network/connectivity error
	ErrorTypeNetwork ErrorType = "network"
	// ErrorTypeServer indicates a server-side error (5xx)
	ErrorTypeServer ErrorType = "server"
	// ErrorTypeClient indicates a client-side error (4xx, excluding auth)
	ErrorTypeClient ErrorType = "client"
	// ErrorTypeUnknown indicates an unknown/unmapped error
	ErrorTypeUnknown ErrorType = "unknown"
)

func (e *ProviderError) Error() string {
	var parts []string
	parts = append(parts, fmt.Sprintf("[%s] %s", e.Type, e.Message))
	if e.Provider != "" {
		parts = append(parts, fmt.Sprintf("(provider: %s)", e.Provider))
	}
	if e.OriginalError != nil {
		parts = append(parts, fmt.Sprintf(": %v", e.OriginalError))
	}
	return strings.Join(parts, " ")
}

func (e *ProviderError) Unwrap() error {
	return e.OriginalError
}

// IsRetryable returns true if the error is retryable.
func (e *ProviderError) IsRetryable() bool {
	return e.Retryable
}

// MapError maps provider-specific errors to standardized ProviderError.
// This ensures consistent error handling across all providers.
func MapError(provider string, err error) *ProviderError {
	if err == nil {
		return nil
	}

	// Check for context timeout/cancellation
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return &ProviderError{
			Type:          ErrorTypeTimeout,
			Message:       "request timeout or cancellation",
			Provider:      provider,
			Retryable:     true,
			OriginalError: err,
		}
	}

	// Check for ValidationError (from JSON validation)
	var validationErr *ValidationError
	if errors.As(err, &validationErr) {
		return &ProviderError{
			Type:          ErrorTypeValidation,
			Message:       "response validation failed",
			Provider:      provider,
			Retryable:     false, // Validation errors are not retryable
			OriginalError: err,
		}
	}

	// Map HTTP errors (if available)
	// Note: Provider SDKs may wrap HTTP errors differently
	errStr := strings.ToLower(err.Error())

	// Rate limit errors
	if strings.Contains(errStr, "rate limit") ||
		strings.Contains(errStr, "rate_limit") ||
		strings.Contains(errStr, "429") ||
		strings.Contains(errStr, "too many requests") {
		return &ProviderError{
			Type:          ErrorTypeRateLimit,
			Message:       "rate limit exceeded",
			Provider:      provider,
			Retryable:     true,
			OriginalError: err,
		}
	}

	// Authentication errors
	if strings.Contains(errStr, "unauthorized") ||
		strings.Contains(errStr, "401") ||
		strings.Contains(errStr, "authentication") ||
		strings.Contains(errStr, "invalid api key") ||
		strings.Contains(errStr, "api key") ||
		strings.Contains(errStr, "permission denied") ||
		strings.Contains(errStr, "403") ||
		strings.Contains(errStr, "forbidden") {
		return &ProviderError{
			Type:          ErrorTypeAuthentication,
			Message:       "authentication or authorization failed",
			Provider:      provider,
			Retryable:     false,
			OriginalError: err,
		}
	}

	// Quota errors
	if strings.Contains(errStr, "quota") ||
		strings.Contains(errStr, "quota exceeded") ||
		strings.Contains(errStr, "insufficient quota") {
		return &ProviderError{
			Type:          ErrorTypeQuota,
			Message:       "quota exceeded",
			Provider:      provider,
			Retryable:     false,
			OriginalError: err,
		}
	}

	// Server errors (5xx) - check before network errors to catch "gateway timeout"
	if strings.Contains(errStr, "500") ||
		strings.Contains(errStr, "502") ||
		strings.Contains(errStr, "503") ||
		strings.Contains(errStr, "504") ||
		strings.Contains(errStr, "internal server error") ||
		strings.Contains(errStr, "bad gateway") ||
		strings.Contains(errStr, "service unavailable") ||
		strings.Contains(errStr, "gateway timeout") {
		return &ProviderError{
			Type:          ErrorTypeServer,
			Message:       "server error",
			Provider:      provider,
			Retryable:     true,
			OriginalError: err,
		}
	}

	// Network errors (check after server errors to avoid false matches)
	if strings.Contains(errStr, "network") ||
		strings.Contains(errStr, "connection") ||
		strings.Contains(errStr, "timeout") ||
		strings.Contains(errStr, "dial") ||
		strings.Contains(errStr, "no such host") {
		return &ProviderError{
			Type:          ErrorTypeNetwork,
			Message:       "network or connectivity error",
			Provider:      provider,
			Retryable:     true,
			OriginalError: err,
		}
	}

	// Client errors (4xx, excluding auth which is handled above)
	if strings.Contains(errStr, "400") ||
		strings.Contains(errStr, "404") ||
		strings.Contains(errStr, "bad request") ||
		strings.Contains(errStr, "not found") {
		return &ProviderError{
			Type:          ErrorTypeClient,
			Message:       "client error",
			Provider:      provider,
			Retryable:     false,
			OriginalError: err,
		}
	}

	// Default to unknown
	return &ProviderError{
		Type:          ErrorTypeUnknown,
		Message:       "unknown error",
		Provider:      provider,
		Retryable:     false, // Conservative: don't retry unknown errors
		OriginalError: err,
	}
}

// MapHTTPError maps HTTP response errors to ProviderError.
// This is a helper for providers that expose HTTP errors directly.
func MapHTTPError(provider string, statusCode int, err error) *ProviderError {
	switch {
	case statusCode == http.StatusTooManyRequests || statusCode == 429:
		return &ProviderError{
			Type:          ErrorTypeRateLimit,
			Message:       fmt.Sprintf("rate limit exceeded (HTTP %d)", statusCode),
			Provider:      provider,
			Retryable:     true,
			OriginalError: err,
		}
	case statusCode == http.StatusUnauthorized || statusCode == 401:
		return &ProviderError{
			Type:          ErrorTypeAuthentication,
			Message:       fmt.Sprintf("authentication failed (HTTP %d)", statusCode),
			Provider:      provider,
			Retryable:     false,
			OriginalError: err,
		}
	case statusCode == http.StatusForbidden || statusCode == 403:
		return &ProviderError{
			Type:          ErrorTypeAuthentication,
			Message:       fmt.Sprintf("authorization failed (HTTP %d)", statusCode),
			Provider:      provider,
			Retryable:     false,
			OriginalError: err,
		}
	case statusCode >= 500:
		return &ProviderError{
			Type:          ErrorTypeServer,
			Message:       fmt.Sprintf("server error (HTTP %d)", statusCode),
			Provider:      provider,
			Retryable:     true,
			OriginalError: err,
		}
	case statusCode >= 400:
		return &ProviderError{
			Type:          ErrorTypeClient,
			Message:       fmt.Sprintf("client error (HTTP %d)", statusCode),
			Provider:      provider,
			Retryable:     false,
			OriginalError: err,
		}
	default:
		return MapError(provider, err)
	}
}

// IsTimeoutError checks if an error is a timeout error.
func IsTimeoutError(err error) bool {
	var providerErr *ProviderError
	if errors.As(err, &providerErr) {
		return providerErr.Type == ErrorTypeTimeout
	}
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

// IsRetryableError checks if an error is retryable.
func IsRetryableError(err error) bool {
	var providerErr *ProviderError
	if errors.As(err, &providerErr) {
		return providerErr.IsRetryable()
	}
	// Default: timeout and network errors are retryable
	return IsTimeoutError(err) || strings.Contains(strings.ToLower(err.Error()), "network") ||
		strings.Contains(strings.ToLower(err.Error()), "connection")
}
