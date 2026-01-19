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
	// OriginalError is the underlying error (if available)
	OriginalError error
	// Type categorizes the error for handling decisions
	Type ErrorType
	// Message is a human-readable error message
	Message string
	// Provider is the provider that generated the error
	Provider string
	// Retryable indicates if the error is retryable
	Retryable bool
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
		return newProviderError(ErrorTypeTimeout, "request timeout or cancellation", provider, true, err)
	}

	// Check for ValidationError (from JSON validation)
	var validationErr *ValidationError
	if errors.As(err, &validationErr) {
		return newProviderError(ErrorTypeValidation, "response validation failed", provider, false, err)
	}

	// Map HTTP errors (if available)
	// Note: Provider SDKs may wrap HTTP errors differently
	errStr := strings.ToLower(err.Error())

	// Check error types in priority order
	if isRateLimitError(errStr) {
		return newProviderError(ErrorTypeRateLimit, "rate limit exceeded", provider, true, err)
	}
	if isAuthenticationError(errStr) {
		return newProviderError(ErrorTypeAuthentication, "authentication or authorization failed", provider, false, err)
	}
	if isQuotaError(errStr) {
		return newProviderError(ErrorTypeQuota, "quota exceeded", provider, false, err)
	}
	if isServerError(errStr) {
		return newProviderError(ErrorTypeServer, "server error", provider, true, err)
	}
	if isNetworkError(errStr) {
		return newProviderError(ErrorTypeNetwork, "network or connectivity error", provider, true, err)
	}
	if isClientError(errStr) {
		return newProviderError(ErrorTypeClient, "client error", provider, false, err)
	}

	// Default to unknown
	return newProviderError(ErrorTypeUnknown, "unknown error", provider, false, err)
}

// newProviderError creates a new ProviderError with the given parameters.
func newProviderError(errType ErrorType, message, provider string, retryable bool, originalErr error) *ProviderError {
	return &ProviderError{
		Type:          errType,
		Message:       message,
		Provider:      provider,
		Retryable:     retryable,
		OriginalError: originalErr,
	}
}

// isRateLimitError checks if the error string indicates a rate limit error.
func isRateLimitError(errStr string) bool {
	return strings.Contains(errStr, "rate limit") ||
		strings.Contains(errStr, "rate_limit") ||
		strings.Contains(errStr, "429") ||
		strings.Contains(errStr, "too many requests")
}

// isAuthenticationError checks if the error string indicates an authentication error.
func isAuthenticationError(errStr string) bool {
	return strings.Contains(errStr, "unauthorized") ||
		strings.Contains(errStr, "401") ||
		strings.Contains(errStr, "authentication") ||
		strings.Contains(errStr, "invalid api key") ||
		strings.Contains(errStr, "api key") ||
		strings.Contains(errStr, "permission denied") ||
		strings.Contains(errStr, "403") ||
		strings.Contains(errStr, "forbidden")
}

// isQuotaError checks if the error string indicates a quota error.
func isQuotaError(errStr string) bool {
	return strings.Contains(errStr, "quota") ||
		strings.Contains(errStr, "quota exceeded") ||
		strings.Contains(errStr, "insufficient quota")
}

// isServerError checks if the error string indicates a server error (5xx).
func isServerError(errStr string) bool {
	return strings.Contains(errStr, "500") ||
		strings.Contains(errStr, "502") ||
		strings.Contains(errStr, "503") ||
		strings.Contains(errStr, "504") ||
		strings.Contains(errStr, "internal server error") ||
		strings.Contains(errStr, "bad gateway") ||
		strings.Contains(errStr, "service unavailable") ||
		strings.Contains(errStr, "gateway timeout")
}

// isNetworkError checks if the error string indicates a network error.
func isNetworkError(errStr string) bool {
	return strings.Contains(errStr, "network") ||
		strings.Contains(errStr, "connection") ||
		strings.Contains(errStr, "timeout") ||
		strings.Contains(errStr, "dial") ||
		strings.Contains(errStr, "no such host")
}

// isClientError checks if the error string indicates a client error (4xx, excluding auth).
func isClientError(errStr string) bool {
	return strings.Contains(errStr, "400") ||
		strings.Contains(errStr, "404") ||
		strings.Contains(errStr, "bad request") ||
		strings.Contains(errStr, "not found")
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
