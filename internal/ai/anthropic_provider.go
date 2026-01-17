package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// AnthropicProvider implements the Provider interface using Anthropic's Claude API.
type AnthropicProvider struct {
	client     anthropic.Client
	model      string
	timeout    time.Duration
	maxRetries int
	retryDelay time.Duration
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

		// Try to parse JSON
		result, parseErr := p.parseAndValidateJSON(rawResponse)
		if parseErr == nil {
			return result, nil
		}

		// If parsing failed, try one repair pass
		if attempt < p.maxRetries {
			repairedJSON := p.repairJSON(rawResponse)
			result, repairErr := p.parseAndValidateJSON(repairedJSON)
			if repairErr == nil {
				return result, nil
			}
		}

		lastErr = parseErr
	}

	return nil, fmt.Errorf("failed after %d attempts: %w", p.maxRetries+1, lastErr)
}

// buildPrompts constructs the system and user prompts from templates.
// This delegates to the shared prompt builder to ensure all prompts come from PROMPT_TEMPLATES.md.
func (p *AnthropicProvider) buildPrompts(evidence *v1alpha1.EvidenceSnapshot) (string, string, error) {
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
		return "", fmt.Errorf("failed to call Anthropic API: %w", err)
	}

	// Extract text from response
	// Anthropic returns content as a slice of ContentBlockUnion
	var textParts []string
	for _, block := range resp.Content {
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

// parseAndValidateJSON parses the raw response and validates it against the schema.
func (p *AnthropicProvider) parseAndValidateJSON(rawResponse string) (*RCAResult, error) {
	var result RCAResult
	if err := json.Unmarshal([]byte(rawResponse), &result); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}

	// Validate schema using shared validation
	if err := validateRCAResult(&result); err != nil {
		return nil, fmt.Errorf("schema validation failed: %w", err)
	}

	return &result, nil
}

// repairJSON attempts to repair invalid JSON by extracting JSON from markdown or fixing common issues.
func (p *AnthropicProvider) repairJSON(rawResponse string) string {
	return extractJSONFromResponse(rawResponse)
}
