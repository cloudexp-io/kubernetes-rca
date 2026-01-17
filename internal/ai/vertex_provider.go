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
	"cloud.google.com/go/vertexai/genai"
	"google.golang.org/api/option"
)

// VertexClaudeProvider implements the Provider interface using Google Cloud Vertex AI with Claude.
type VertexClaudeProvider struct {
	projectID  string
	region     string
	model      string
	timeout    time.Duration
	maxRetries int
	retryDelay time.Duration
	client     *genai.Client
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
		region:      config.Region,
		model:       config.Model,
		timeout:     config.Timeout,
		maxRetries:  config.MaxRetries,
		retryDelay:  config.RetryDelay,
		client:      nil, // Initialize lazily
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
func (p *VertexClaudeProvider) buildPrompts(evidence *v1alpha1.EvidenceSnapshot) (string, string, error) {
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
		return "", fmt.Errorf("failed to generate content: %w", err)
	}

	// Check for prompt feedback (content filtering, etc.)
	if resp.PromptFeedback != nil {
		// Log or handle prompt feedback if needed
		// This can indicate content was blocked
	}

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

// parseAndValidateJSON parses the raw response and validates it against the schema.
func (p *VertexClaudeProvider) parseAndValidateJSON(rawResponse string) (*RCAResult, error) {
	var result RCAResult
	if err := json.Unmarshal([]byte(rawResponse), &result); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}

	// Validate schema
	if err := p.validateSchema(&result); err != nil {
		return nil, fmt.Errorf("schema validation failed: %w", err)
	}

	return &result, nil
}

// validateSchema performs strict validation of the RCAResult against the schema.
func (p *VertexClaudeProvider) validateSchema(result *RCAResult) error {
	// Validate primary_category enum
	validCategories := map[string]bool{
		"OOMKilled":              true,
		"ProbeFailure":           true,
		"ConfigError":            true,
		"ImagePullError":         true,
		"DependencyUnavailable":  true,
		"StorageMountError":      true,
		"PermissionDenied":       true,
		"NodePressure":           true,
		"ApplicationCrash":       true,
		"Unknown":                true,
	}
	if !validCategories[result.PrimaryCategory] {
		return fmt.Errorf("invalid primary_category: %s", result.PrimaryCategory)
	}

	// Validate severity enum
	validSeverities := map[string]bool{
		"Info":     true,
		"Warning":  true,
		"Critical": true,
	}
	if !validSeverities[result.Severity] {
		return fmt.Errorf("invalid severity: %s", result.Severity)
	}

	// Validate confidence range
	if result.Confidence < 0.0 || result.Confidence > 1.0 {
		return fmt.Errorf("confidence must be between 0.0 and 1.0, got %f", result.Confidence)
	}

	// Validate top_evidence limits (max 6)
	if len(result.TopEvidence) > 6 {
		return fmt.Errorf("top_evidence exceeds maximum of 6 items, got %d", len(result.TopEvidence))
	}

	// Validate hypotheses limits (max 3)
	if len(result.Hypotheses) > 3 {
		return fmt.Errorf("hypotheses exceeds maximum of 3 items, got %d", len(result.Hypotheses))
	}

	// Validate each hypothesis
	for i, hyp := range result.Hypotheses {
		if hyp.Confidence < 0.0 || hyp.Confidence > 1.0 {
			return fmt.Errorf("hypothesis[%d].confidence must be between 0.0 and 1.0, got %f", i, hyp.Confidence)
		}
		if len(hyp.VerificationSteps) > 6 {
			return fmt.Errorf("hypothesis[%d].verification_steps exceeds maximum of 6 items, got %d", i, len(hyp.VerificationSteps))
		}
		if len(hyp.SuggestedFixes) > 6 {
			return fmt.Errorf("hypothesis[%d].suggested_fixes exceeds maximum of 6 items, got %d", i, len(hyp.SuggestedFixes))
		}
	}

	// Validate limitations (max 5)
	if len(result.Limitations) > 5 {
		return fmt.Errorf("limitations exceeds maximum of 5 items, got %d", len(result.Limitations))
	}

	// Validate follow_up_questions (max 3)
	if len(result.FollowUpQuestions) > 3 {
		return fmt.Errorf("follow_up_questions exceeds maximum of 3 items, got %d", len(result.FollowUpQuestions))
	}

	return nil
}

// repairJSON attempts to repair invalid JSON by extracting JSON from markdown or fixing common issues.
// This implements the "one optional repair pass" as specified in AI_GUIDELINES.md.
func (p *VertexClaudeProvider) repairJSON(rawResponse string) string {
	return extractJSONFromResponse(rawResponse)
}
