package ai

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"cloud.google.com/go/vertexai/genai"
	"google.golang.org/api/option"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// VertexClaudeProvider implements the Provider interface using Google Cloud Vertex AI with Claude.
type VertexClaudeProvider struct {
	client     *genai.Client
	projectID  string
	region     string
	model      string
	timeout    time.Duration
	retryDelay time.Duration
	maxRetries int
}

// VertexProviderConfig configures a VertexClaudeProvider.
type VertexProviderConfig struct {
	ProjectID  string
	Region     string
	Model      string
	Timeout    time.Duration
	MaxRetries int
	RetryDelay time.Duration
}

// DefaultVertexProviderConfig returns default configuration for VertexClaudeProvider.
func DefaultVertexProviderConfig() *VertexProviderConfig {
	return &VertexProviderConfig{
		ProjectID:  "",
		Region:     "us-central1",
		Model:      "claude-3-5-sonnet@20241022",
		Timeout:    60 * time.Second,
		MaxRetries: 3,
		RetryDelay: 1 * time.Second,
	}
}

// NewVertexClaudeProvider creates a new VertexClaudeProvider instance.
// The client is initialized lazily on first use to support Workload Identity and other credential sources.
func NewVertexClaudeProvider(config *VertexProviderConfig) (*VertexClaudeProvider, error) {
	if config == nil {
		config = DefaultVertexProviderConfig()
	}

	if config.ProjectID == "" {
		return nil, fmt.Errorf("project ID is required")
	}

	if config.Model == "" {
		config.Model = "claude-3-5-sonnet@20241022"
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

	return &VertexClaudeProvider{
		projectID:  config.ProjectID,
		region:     config.Region,
		model:      config.Model,
		timeout:    config.Timeout,
		maxRetries: config.MaxRetries,
		retryDelay: config.RetryDelay,
		client:     nil, // Initialize lazily
	}, nil
}

// ensureClient initializes the Vertex AI client if not already initialized.
// This supports lazy initialization for Workload Identity and other credential sources.
func (p *VertexClaudeProvider) ensureClient(ctx context.Context) error {
	if p.client != nil {
		return nil
	}

	// Initialize client with default credentials (supports Workload Identity, ADC, etc.)
	client, err := genai.NewClient(ctx, p.projectID, p.region, option.WithUserAgent("kubernetes-rca/1.0"))
	if err != nil {
		return fmt.Errorf("failed to create Vertex AI client: %w", err)
	}

	p.client = client
	return nil
}

// Close closes the Vertex AI client if it was initialized.
// Call this when the provider is no longer needed.
func (p *VertexClaudeProvider) Close() error {
	if p.client != nil {
		return p.client.Close()
	}
	return nil
}

// Analyze performs AI-assisted root cause analysis.
// It implements retry logic with exponential backoff and JSON repair.
func (p *VertexClaudeProvider) Analyze(ctx context.Context, evidence *v1alpha1.EvidenceSnapshot) (*RCAResult, error) {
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
		rawResponse, err := p.callVertexAI(timeoutCtx, systemPrompt, userPrompt)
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
func (p *VertexClaudeProvider) buildPrompts(
	evidence *v1alpha1.EvidenceSnapshot,
) (systemPrompt, userPrompt string, err error) {
	return buildPromptsFromTemplates(evidence)
}

// callVertexAI makes the actual API call to Vertex AI.
// This uses the Vertex AI API to call Claude models.
func (p *VertexClaudeProvider) callVertexAI(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	// Ensure client is initialized
	if err := p.ensureClient(ctx); err != nil {
		return "", err
	}

	// Create the generative model
	model := p.client.GenerativeModel(p.model)

	// Set system instruction if provided
	// The SystemInstruction field on GenerativeModel allows us to set system-level instructions
	if systemPrompt != "" {
		model.SystemInstruction = &genai.Content{
			Parts: []genai.Part{genai.Text(systemPrompt)},
		}
	}

	// Create user content with the user prompt
	// GenerateContent accepts varargs of Part, so we can pass the text directly
	userContent := genai.Text(userPrompt)

	// Generate content
	resp, err := model.GenerateContent(ctx, userContent)
	if err != nil {
		// Map provider-specific errors to standardized errors
		mappedErr := MapError("vertex", err)
		return "", mappedErr
	}

	// Check for prompt feedback (content filtering, etc.)
	// Note: PromptFeedback can indicate content was blocked, but we continue processing
	// as the response may still contain valid content. If needed, this can be logged or handled.
	_ = resp.PromptFeedback

	// Extract text from response
	if len(resp.Candidates) == 0 {
		return "", fmt.Errorf("empty response from Vertex AI: no candidates")
	}

	candidate := resp.Candidates[0]
	if candidate.Content == nil {
		return "", fmt.Errorf("empty response from Vertex AI: candidate has no content")
	}

	if len(candidate.Content.Parts) == 0 {
		return "", fmt.Errorf("empty response from Vertex AI: no parts in candidate")
	}

	// Extract text from all parts and concatenate
	// (though typically there's just one part for text responses)
	var textParts []string
	for _, part := range candidate.Content.Parts {
		textPart, ok := part.(genai.Text)
		if !ok {
			// Skip non-text parts (e.g., blobs, file data)
			continue
		}
		textParts = append(textParts, string(textPart))
	}

	if len(textParts) == 0 {
		return "", fmt.Errorf("no text parts found in response")
	}

	// Concatenate all text parts (usually just one)
	return strings.Join(textParts, ""), nil
}
