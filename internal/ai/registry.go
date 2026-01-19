package ai

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Registry manages AI provider creation and configuration.
// It handles credential loading from Kubernetes Secrets and Workload Identity,
// enforces consistent timeouts, and provides unified error mapping.
type Registry struct {
	k8sClient  client.Client
	timeout    time.Duration
	maxRetries int
	retryDelay time.Duration
}

// RegistryConfig configures the provider registry.
type RegistryConfig struct {
	// Timeout is the maximum duration for a single AI analysis call.
	// Default: 60 seconds
	Timeout time.Duration
	// MaxRetries is the maximum number of retry attempts for failed API calls.
	// Default: 3
	MaxRetries int
	// RetryDelay is the base delay between retries (exponential backoff applied).
	// Default: 1 second
	RetryDelay time.Duration
}

// DefaultRegistryConfig returns default configuration for the registry.
func DefaultRegistryConfig() *RegistryConfig {
	return &RegistryConfig{
		Timeout:    60 * time.Second,
		MaxRetries: 3,
		RetryDelay: 1 * time.Second,
	}
}

// NewRegistry creates a new provider registry.
func NewRegistry(k8sClient client.Client, config *RegistryConfig) *Registry {
	if config == nil {
		config = DefaultRegistryConfig()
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

	return &Registry{
		k8sClient:  k8sClient,
		timeout:    config.Timeout,
		maxRetries: config.MaxRetries,
		retryDelay: config.RetryDelay,
	}
}

// ProviderRequest specifies the provider to create and its configuration.
type ProviderRequest struct {
	// Provider is the provider name: "vertex", "openai", or "anthropic"
	Provider string
	// Model is the model identifier (provider-specific)
	Model string

	// For API-key providers (OpenAI, Anthropic):
	// APIKeySecretName is the name of the Kubernetes Secret containing the API key
	APIKeySecretName string
	// APIKeySecretNamespace is the namespace containing the API key Secret
	APIKeySecretNamespace string
	// APIKeySecretKey is the key within the Secret containing the API key (default: "api-key")
	APIKeySecretKey string

	// For Vertex provider:
	// ProjectID is the GCP project ID (required for Vertex)
	ProjectID string
	// Region is the GCP region (default: "us-central1")
	Region string
}

// CreateProvider creates an AI provider based on the request.
// It handles credential loading from Kubernetes Secrets for API-key providers
// and uses Workload Identity for Vertex (no credentials needed).
func (r *Registry) CreateProvider(ctx context.Context, req *ProviderRequest) (Provider, error) {
	if req == nil {
		return nil, fmt.Errorf("provider request is required")
	}

	// Apply consistent timeout and retry configuration
	baseConfig := &ProviderConfig{
		Model:      req.Model,
		Timeout:    r.timeout,
		MaxRetries: r.maxRetries,
		RetryDelay: r.retryDelay,
	}

	switch req.Provider {
	case "vertex":
		return r.createVertexProvider(ctx, req, baseConfig)
	case "openai":
		return r.createOpenAIProvider(ctx, req, baseConfig)
	case "anthropic":
		return r.createAnthropicProvider(ctx, req, baseConfig)
	default:
		return nil, fmt.Errorf("unknown AI provider: %s (supported: vertex, openai, anthropic)", req.Provider)
	}
}

// createVertexProvider creates a Vertex AI provider using Workload Identity.
func (r *Registry) createVertexProvider(
	ctx context.Context,
	req *ProviderRequest,
	baseConfig *ProviderConfig,
) (Provider, error) {
	if req.ProjectID == "" {
		return nil, fmt.Errorf("project ID is required for vertex provider")
	}

	region := req.Region
	if region == "" {
		region = "us-central1"
	}

	model := req.Model
	if model == "" {
		model = "claude-3-5-sonnet@20241022"
	}

	vertexConfig := &VertexProviderConfig{
		ProjectID:  req.ProjectID,
		Region:     region,
		Model:      model,
		Timeout:    baseConfig.Timeout,
		MaxRetries: baseConfig.MaxRetries,
		RetryDelay: baseConfig.RetryDelay,
	}

	// Vertex uses Workload Identity - no credentials needed
	// The client will use Application Default Credentials (ADC) which supports:
	// - Workload Identity (in GKE)
	// - Service Account keys
	// - gcloud CLI credentials
	return NewVertexClaudeProvider(vertexConfig)
}

// createOpenAIProvider creates an OpenAI provider using API key from Kubernetes Secret.
func (r *Registry) createOpenAIProvider(
	ctx context.Context,
	req *ProviderRequest,
	baseConfig *ProviderConfig,
) (Provider, error) {
	apiKey, err := r.loadAPIKeyFromSecret(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to load API key for OpenAI: %w", err)
	}

	model := req.Model
	if model == "" {
		model = "gpt-4"
	}

	openaiConfig := &OpenAIProviderConfig{
		APIKey:     apiKey,
		Model:      model,
		Timeout:    baseConfig.Timeout,
		MaxRetries: baseConfig.MaxRetries,
		RetryDelay: baseConfig.RetryDelay,
	}

	return NewOpenAIProvider(openaiConfig)
}

// createAnthropicProvider creates an Anthropic provider using API key from Kubernetes Secret.
func (r *Registry) createAnthropicProvider(
	ctx context.Context,
	req *ProviderRequest,
	baseConfig *ProviderConfig,
) (Provider, error) {
	apiKey, err := r.loadAPIKeyFromSecret(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to load API key for Anthropic: %w", err)
	}

	model := req.Model
	if model == "" {
		model = "claude-3-5-sonnet-20241022"
	}

	anthropicConfig := &AnthropicProviderConfig{
		APIKey:     apiKey,
		Model:      model,
		Timeout:    baseConfig.Timeout,
		MaxRetries: baseConfig.MaxRetries,
		RetryDelay: baseConfig.RetryDelay,
	}

	return NewAnthropicProvider(anthropicConfig)
}

// loadAPIKeyFromSecret loads an API key from a Kubernetes Secret.
func (r *Registry) loadAPIKeyFromSecret(ctx context.Context, req *ProviderRequest) (string, error) {
	if req.APIKeySecretName == "" {
		return "", fmt.Errorf("API key secret name is required")
	}
	if req.APIKeySecretNamespace == "" {
		return "", fmt.Errorf("API key secret namespace is required")
	}

	secret := &corev1.Secret{}
	namespacedName := types.NamespacedName{
		Name:      req.APIKeySecretName,
		Namespace: req.APIKeySecretNamespace,
	}

	if err := r.k8sClient.Get(ctx, namespacedName, secret); err != nil {
		return "", fmt.Errorf("failed to get secret %s/%s: %w", req.APIKeySecretNamespace, req.APIKeySecretName, err)
	}

	secretKey := req.APIKeySecretKey
	if secretKey == "" {
		secretKey = "api-key"
	}

	apiKeyBytes, ok := secret.Data[secretKey]
	if !ok {
		return "", fmt.Errorf("secret %s/%s does not contain key %s",
			req.APIKeySecretNamespace, req.APIKeySecretName, secretKey)
	}

	apiKey := string(apiKeyBytes)
	if apiKey == "" {
		return "", fmt.Errorf("API key in secret %s/%s key %s is empty",
			req.APIKeySecretNamespace, req.APIKeySecretName, secretKey)
	}

	return apiKey, nil
}
