package ai

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestMapError_Timeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Nanosecond)
	defer cancel()

	// Wait for timeout
	time.Sleep(10 * time.Millisecond)

	err := ctx.Err()
	mappedErr := MapError("test-provider", err)

	if mappedErr.Type != ErrorTypeTimeout {
		t.Errorf("expected ErrorTypeTimeout, got %v", mappedErr.Type)
	}
	if !mappedErr.Retryable {
		t.Error("timeout errors should be retryable")
	}
	if mappedErr.Provider != "test-provider" {
		t.Errorf("expected provider 'test-provider', got %s", mappedErr.Provider)
	}
}

func TestMapError_ValidationError(t *testing.T) {
	validationErr := &ValidationError{
		OriginalError:   errors.New("JSON parse error"),
		RawResponse:     "invalid json",
		RepairAttempted: false,
	}

	mappedErr := MapError("test-provider", validationErr)

	if mappedErr.Type != ErrorTypeValidation {
		t.Errorf("expected ErrorTypeValidation, got %v", mappedErr.Type)
	}
	if mappedErr.Retryable {
		t.Error("validation errors should not be retryable")
	}
}

func TestMapError_RateLimit(t *testing.T) {
	testCases := []struct {
		name      string
		err       error
		retryable bool
	}{
		{"rate limit", errors.New("rate limit exceeded"), true},
		{"rate_limit", errors.New("rate_limit error"), true},
		{"429", errors.New("HTTP 429"), true},
		{"too many requests", errors.New("too many requests"), true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mappedErr := MapError("test-provider", tc.err)
			if mappedErr.Type != ErrorTypeRateLimit {
				t.Errorf("expected ErrorTypeRateLimit, got %v", mappedErr.Type)
			}
			if mappedErr.Retryable != tc.retryable {
				t.Errorf("expected retryable=%v, got %v", tc.retryable, mappedErr.Retryable)
			}
		})
	}
}

func TestMapError_Authentication(t *testing.T) {
	testCases := []struct {
		name string
		err  error
	}{
		{"unauthorized", errors.New("unauthorized")},
		{"401", errors.New("HTTP 401")},
		{"authentication", errors.New("authentication failed")},
		{"invalid api key", errors.New("invalid api key")},
		{"permission denied", errors.New("permission denied")},
		{"403", errors.New("HTTP 403")},
		{"forbidden", errors.New("forbidden")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mappedErr := MapError("test-provider", tc.err)
			if mappedErr.Type != ErrorTypeAuthentication {
				t.Errorf("expected ErrorTypeAuthentication, got %v", mappedErr.Type)
			}
			if mappedErr.Retryable {
				t.Error("authentication errors should not be retryable")
			}
		})
	}
}

func TestMapError_Quota(t *testing.T) {
	testCases := []struct {
		name string
		err  error
	}{
		{"quota", errors.New("quota exceeded")},
		{"quota exceeded", errors.New("quota exceeded")},
		{"insufficient quota", errors.New("insufficient quota")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mappedErr := MapError("test-provider", tc.err)
			if mappedErr.Type != ErrorTypeQuota {
				t.Errorf("expected ErrorTypeQuota, got %v", mappedErr.Type)
			}
			if mappedErr.Retryable {
				t.Error("quota errors should not be retryable")
			}
		})
	}
}

func TestMapError_Network(t *testing.T) {
	testCases := []struct {
		name string
		err  error
	}{
		{"network", errors.New("network error")},
		{"connection", errors.New("connection failed")},
		{"timeout", errors.New("connection timeout")},
		{"dial", errors.New("dial tcp failed")},
		{"no such host", errors.New("no such host")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mappedErr := MapError("test-provider", tc.err)
			if mappedErr.Type != ErrorTypeNetwork {
				t.Errorf("expected ErrorTypeNetwork, got %v", mappedErr.Type)
			}
			if !mappedErr.Retryable {
				t.Error("network errors should be retryable")
			}
		})
	}
}

func TestMapError_Server(t *testing.T) {
	testCases := []struct {
		name string
		err  error
	}{
		{"500", errors.New("HTTP 500")},
		{"502", errors.New("HTTP 502")},
		{"503", errors.New("HTTP 503")},
		{"504", errors.New("HTTP 504")},
		{"internal server error", errors.New("internal server error")},
		{"bad gateway", errors.New("bad gateway")},
		{"service unavailable", errors.New("service unavailable")},
		{"gateway timeout", errors.New("gateway timeout")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mappedErr := MapError("test-provider", tc.err)
			if mappedErr.Type != ErrorTypeServer {
				t.Errorf("expected ErrorTypeServer, got %v", mappedErr.Type)
			}
			if !mappedErr.Retryable {
				t.Error("server errors should be retryable")
			}
		})
	}
}

func TestMapError_Client(t *testing.T) {
	testCases := []struct {
		name string
		err  error
	}{
		{"400", errors.New("HTTP 400")},
		{"404", errors.New("HTTP 404")},
		{"bad request", errors.New("bad request")},
		{"not found", errors.New("not found")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mappedErr := MapError("test-provider", tc.err)
			if mappedErr.Type != ErrorTypeClient {
				t.Errorf("expected ErrorTypeClient, got %v", mappedErr.Type)
			}
			if mappedErr.Retryable {
				t.Error("client errors should not be retryable")
			}
		})
	}
}

func TestMapError_Unknown(t *testing.T) {
	err := errors.New("some random error")
	mappedErr := MapError("test-provider", err)

	if mappedErr.Type != ErrorTypeUnknown {
		t.Errorf("expected ErrorTypeUnknown, got %v", mappedErr.Type)
	}
	if mappedErr.Retryable {
		t.Error("unknown errors should not be retryable by default")
	}
}

func TestMapHTTPError(t *testing.T) {
	testCases := []struct {
		name         string
		statusCode   int
		expectedType ErrorType
		retryable    bool
	}{
		{"429", http.StatusTooManyRequests, ErrorTypeRateLimit, true},
		{"401", http.StatusUnauthorized, ErrorTypeAuthentication, false},
		{"403", http.StatusForbidden, ErrorTypeAuthentication, false},
		{"500", http.StatusInternalServerError, ErrorTypeServer, true},
		{"502", http.StatusBadGateway, ErrorTypeServer, true},
		{"503", http.StatusServiceUnavailable, ErrorTypeServer, true},
		{"504", http.StatusGatewayTimeout, ErrorTypeServer, true},
		{"400", http.StatusBadRequest, ErrorTypeClient, false},
		{"404", http.StatusNotFound, ErrorTypeClient, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mappedErr := MapHTTPError("test-provider", tc.statusCode, nil)
			if mappedErr.Type != tc.expectedType {
				t.Errorf("expected %v, got %v", tc.expectedType, mappedErr.Type)
			}
			if mappedErr.Retryable != tc.retryable {
				t.Errorf("expected retryable=%v, got %v", tc.retryable, mappedErr.Retryable)
			}
		})
	}
}

func TestIsTimeoutError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Nanosecond)
	defer cancel()
	time.Sleep(10 * time.Millisecond)

	err := ctx.Err()
	if !IsTimeoutError(err) {
		t.Error("expected timeout error to be detected")
	}

	mappedErr := MapError("test", err)
	if !IsTimeoutError(mappedErr) {
		t.Error("expected mapped timeout error to be detected")
	}

	otherErr := errors.New("some other error")
	if IsTimeoutError(otherErr) {
		t.Error("expected non-timeout error to not be detected")
	}
}

func TestIsRetryableError(t *testing.T) {
	testCases := []struct {
		name      string
		err       error
		retryable bool
	}{
		{"timeout", context.DeadlineExceeded, true},
		{"rate limit", MapError("test", errors.New("rate limit")), true},
		{"network", MapError("test", errors.New("network error")), true},
		{"server", MapError("test", errors.New("HTTP 500")), true},
		{"validation", MapError("test", &ValidationError{}), false},
		{"authentication", MapError("test", errors.New("unauthorized")), false},
		{"quota", MapError("test", errors.New("quota exceeded")), false},
		{"client", MapError("test", errors.New("HTTP 400")), false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if IsRetryableError(tc.err) != tc.retryable {
				t.Errorf("expected retryable=%v, got %v", tc.retryable, IsRetryableError(tc.err))
			}
		})
	}
}

func TestProviderError_Error(t *testing.T) {
	err := &ProviderError{
		Type:          ErrorTypeTimeout,
		Message:       "request timeout",
		Provider:      "test-provider",
		Retryable:     true,
		OriginalError: context.DeadlineExceeded,
	}

	errStr := err.Error()
	if errStr == "" {
		t.Error("error string should not be empty")
	}
	if !contains(errStr, "timeout") {
		t.Errorf("error string should contain 'timeout', got: %s", errStr)
	}
	if !contains(errStr, "test-provider") {
		t.Errorf("error string should contain provider name, got: %s", errStr)
	}
}

func TestProviderError_Unwrap(t *testing.T) {
	originalErr := errors.New("original error")
	err := &ProviderError{
		Type:          ErrorTypeUnknown,
		Message:       "test",
		OriginalError: originalErr,
	}

	unwrapped := errors.Unwrap(err)
	if unwrapped != originalErr {
		t.Errorf("expected unwrapped error to be original, got %v", unwrapped)
	}
}
