package ai

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
	openaiParam "github.com/openai/openai-go/packages/param"
	"github.com/openai/openai-go/shared"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
)

// OpenAIProvider implements the Provider interface using OpenAI's API.
type OpenAIProvider struct {
	client     openai.Client
	model      string
	timeout    time.Duration
	retryDelay time.Duration
	maxRetries int
}

// OpenAIProviderConfig configures an OpenAIProvider.
type OpenAIProviderConfig struct {
	APIKey     string
	Model      string
	Timeout    time.Duration
	MaxRetries int
	RetryDelay time.Duration
}

// DefaultOpenAIProviderConfig returns default configuration for OpenAIProvider.
func DefaultOpenAIProviderConfig() *OpenAIProviderConfig {
	return &OpenAIProviderConfig{
		APIKey:     "",
		Model:      "gpt-4",
		Timeout:    60 * time.Second,
		MaxRetries: 3,
		RetryDelay: 1 * time.Second,
	}
}

// NewOpenAIProvider creates a new OpenAIProvider instance.
func NewOpenAIProvider(config *OpenAIProviderConfig) (*OpenAIProvider, error) {
	if config == nil {
		config = DefaultOpenAIProviderConfig()
	}

	if config.APIKey == "" {
		return nil, fmt.Errorf("API key is required for OpenAI provider")
	}

	if config.Model == "" {
		config.Model = "gpt-4"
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

	client := openai.NewClient(option.WithAPIKey(config.APIKey))

	return &OpenAIProvider{
		client:     client,
		model:      config.Model,
		timeout:    config.Timeout,
		maxRetries: config.MaxRetries,
		retryDelay: config.RetryDelay,
	}, nil
}

// Analyze performs AI-assisted root cause analysis.
// It implements retry logic with exponential backoff and JSON repair.
func (p *OpenAIProvider) Analyze(ctx context.Context, evidence *v1alpha1.EvidenceSnapshot) (*RCAResult, error) {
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
		rawResponse, err := p.callOpenAIAPI(timeoutCtx, systemPrompt, userPrompt)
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
func (p *OpenAIProvider) buildPrompts(
	evidence *v1alpha1.EvidenceSnapshot,
) (systemPrompt, userPrompt string, err error) {
	return buildPromptsFromTemplates(evidence)
}

// callOpenAIAPI makes the actual API call to OpenAI's API.
func (p *OpenAIProvider) callOpenAIAPI(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	// Build messages - OpenAI supports system messages
	messages := []openai.ChatCompletionMessageParamUnion{}

	// Add system message if provided
	if systemPrompt != "" {
		messages = append(messages, openai.ChatCompletionMessageParamUnion{
			OfSystem: &openai.ChatCompletionSystemMessageParam{
				Content: openai.ChatCompletionSystemMessageParamContentUnion{
					OfString: openaiParam.Opt[string]{Value: systemPrompt},
				},
			},
		})
	}

	// Add user message
	messages = append(messages, openai.ChatCompletionMessageParamUnion{
		OfUser: &openai.ChatCompletionUserMessageParam{
			Content: openai.ChatCompletionUserMessageParamContentUnion{
				OfString: openaiParam.Opt[string]{Value: userPrompt},
			},
		},
	})

	// Create chat completion parameters
	params := openai.ChatCompletionNewParams{
		Model:    shared.ChatModel(p.model),
		Messages: messages,
		// Note: JSON response format can be set via ResponseFormat field
		// but we'll rely on the prompt to request JSON output for compatibility
	}

	// Make API call
	resp, err := p.client.Chat.Completions.New(ctx, params)
	if err != nil {
		// Map provider-specific errors to standardized errors
		mappedErr := MapError("openai", err)
		return "", mappedErr
	}

	// Extract text from response
	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("empty response from OpenAI API: no choices")
	}

	choice := resp.Choices[0]
	if choice.Message.Content == "" {
		return "", fmt.Errorf("empty response from OpenAI API: no message content")
	}

	return choice.Message.Content, nil
}
