// Package ai provides AI provider implementations for incident analysis.
package ai

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// AnthropicProvider implements the Provider interface using Anthropic's Claude API.
type AnthropicProvider struct {
	client     anthropic.Client
	model      string
	timeout    time.Duration
	retryDelay time.Duration
	maxRetries int
}

// AnthropicProviderConfig configures an AnthropicProvider.
type AnthropicProviderConfig struct {
	APIKey     string
	Model      string
	Timeout    time.Duration
	MaxRetries int
	RetryDelay time.Duration
}

// DefaultAnthropicProviderConfig returns default configuration for AnthropicProvider.
func DefaultAnthropicProviderConfig() *AnthropicProviderConfig {
	return &AnthropicProviderConfig{
		APIKey:     "",
		Model:      "claude-3-5-sonnet-20241022",
		Timeout:    60 * time.Second,
		MaxRetries: 3,
		RetryDelay: 1 * time.Second,
	}
}

// NewAnthropicProvider creates a new AnthropicProvider instance.
func NewAnthropicProvider(config *AnthropicProviderConfig) (*AnthropicProvider, error) {
	if config == nil {
		config = DefaultAnthropicProviderConfig()
	}

	if config.APIKey == "" {
		return nil, fmt.Errorf("API key is required for Anthropic provider")
	}

	if config.Model == "" {
		config.Model = "claude-3-5-sonnet-20241022"
	}

	if config.Timeout <= 0 {
		config.Timeout = 60 * time.Second
	}

	if config.MaxRetries < 0 {
		config.MaxRetries = 3
	}

	if config.RetryDelay <= 0 {
		config.RetryDelay = 1 * time.Second
	}

	client := anthropic.NewClient(option.WithAPIKey(config.APIKey))

	return &AnthropicProvider{
		client:     client,
		model:      config.Model,
		timeout:    config.Timeout,
		maxRetries: config.MaxRetries,
		retryDelay: config.RetryDelay,
	}, nil
}

// Analyze performs AI-assisted root cause analysis.
// It implements retry logic with exponential backoff and JSON repair.
func (p *AnthropicProvider) Analyze(ctx context.Context, evidence *v1alpha1.EvidenceSnapshot) (*RCAResult, error) {
	// Create context with timeout
	timeoutCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	// Build prompts from templates
	systemPrompt, userPrompt, err := p.buildPrompts(evidence)
	if err != nil {
		return nil, fmt.Errorf("failed to build prompts: %w", err)
	}

	// Retry loop with exponential backoff
	var lastErr error
	for attempt := 0; attempt <= p.maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff with jitter
			delay := p.retryDelay * time.Duration(math.Pow(2, float64(attempt-1)))
			//nolint:gosec // G404: jitter for retry delays doesn't need cryptographic randomness
			jitter := time.Duration(rand.Intn(500)) * time.Millisecond
			select {
			case <-timeoutCtx.Done():
				return nil, fmt.Errorf("timeout waiting for retry: %w", timeoutCtx.Err())
			case <-time.After(delay + jitter):
			}
		}

		// Make API call
		rawResponse, err := p.callAnthropicAPI(timeoutCtx, systemPrompt, userPrompt)
		if err != nil {
			lastErr = err
			continue
		}

		// Validate and repair JSON response (single repair attempt per AI_GUIDELINES.md)
		result, validationErr := ValidateAndRepairAIResponse(rawResponse)
		if validationErr == nil {
			return result, nil
		}

		// If validation failed (even after repair attempt), don't retry validation
		// Retry is only for API call failures, not validation failures
		// Per AI_GUIDELINES.md: invalid JSON should mark NeedsReview
		lastErr = validationErr
	}

	return nil, fmt.Errorf("failed after %d attempts: %w", p.maxRetries+1, lastErr)
}

// buildPrompts constructs the system and user prompts from templates.
// This delegates to the shared prompt builder to ensure all prompts come from PROMPT_TEMPLATES.md.
func (p *AnthropicProvider) buildPrompts(
	evidence *v1alpha1.EvidenceSnapshot,
) (systemPrompt, userPrompt string, err error) {
	return buildPromptsFromTemplates(evidence)
}

// callAnthropicAPI makes the actual API call to Anthropic's Claude API.
func (p *AnthropicProvider) callAnthropicAPI(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	// Build messages - Anthropic supports system messages
	messages := []anthropic.MessageParam{
		anthropic.NewUserMessage(anthropic.NewTextBlock(userPrompt)),
	}

	// Create message parameters
	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(p.model),
		MaxTokens: 4096, // Sufficient for JSON response
		Messages:  messages,
	}

	// Add system message if provided
	if systemPrompt != "" {
		// System is a slice of TextBlockParam
		// Create TextBlockParam directly
		params.System = []anthropic.TextBlockParam{
			{
				Text: systemPrompt,
				Type: "text", // constant.Text type
			},
		}
	}

	// Make API call
	resp, err := p.client.Messages.New(ctx, params)
	if err != nil {
		// Map provider-specific errors to standardized errors
		mappedErr := MapError("anthropic", err)
		return "", mappedErr
	}

	// Extract text from response
	// Anthropic returns content as a slice of ContentBlockUnion
	var textParts []string
	for i := range resp.Content {
		block := &resp.Content[i]
		// Check if it's a text block (type == "text")
		if block.Type == "text" && block.Text != "" {
			textParts = append(textParts, block.Text)
		}
	}

	if len(textParts) == 0 {
		return "", fmt.Errorf("empty response from Anthropic API")
	}

	return strings.Join(textParts, ""), nil
}
