package ai

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ProviderConfig holds configuration for initializing an AI provider.
type ProviderConfig struct {
	Provider            string
	Model               string
	APIKey              string // For OpenAI/Anthropic
	ProjectID           string // For Vertex
	Region              string // For Vertex
	Timeout             time.Duration
	MaxRetries          int
	RetryDelay          time.Duration
}

// NewProviderFromConfig creates an AI provider based on the configuration.
// For OpenAI and Anthropic, the API key must be provided.
// For Vertex, Workload Identity is used (no API key needed).
func NewProviderFromConfig(ctx context.Context, k8sClient client.Client, config *ProviderConfig) (Provider, error) {
	if config == nil {
		return nil, fmt.Errorf("provider config is required")
	}

	switch config.Provider {
	case "vertex":
		if config.ProjectID == "" {
			return nil, fmt.Errorf("GCP_PROJECT_ID is required for vertex provider")
		}
		vertexConfig := &VertexProviderConfig{
			ProjectID:  config.ProjectID,
			Region:     config.Region,
			Model:      config.Model,
			Timeout:    config.Timeout,
			MaxRetries: config.MaxRetries,
			RetryDelay: config.RetryDelay,
		}
		return NewVertexClaudeProvider(vertexConfig)

	case "openai":
		if config.APIKey == "" {
			return nil, fmt.Errorf("API key is required for openai provider")
		}
		openaiConfig := &OpenAIProviderConfig{
			APIKey:     config.APIKey,
			Model:      config.Model,
			Timeout:    config.Timeout,
			MaxRetries: config.MaxRetries,
			RetryDelay: config.RetryDelay,
		}
		return NewOpenAIProvider(openaiConfig)

	case "anthropic":
		if config.APIKey == "" {
			return nil, fmt.Errorf("API key is required for anthropic provider")
		}
		anthropicConfig := &AnthropicProviderConfig{
			APIKey:     config.APIKey,
			Model:      config.Model,
			Timeout:    config.Timeout,
			MaxRetries: config.MaxRetries,
			RetryDelay: config.RetryDelay,
		}
		return NewAnthropicProvider(anthropicConfig)

	default:
		return nil, fmt.Errorf("unknown AI provider: %s (supported: vertex, openai, anthropic)", config.Provider)
	}
}

// LoadAPIKeyFromSecret loads an API key from a Kubernetes Secret.
// This is used for OpenAI and Anthropic providers that require API keys.
func LoadAPIKeyFromSecret(ctx context.Context, k8sClient client.Client, secretName, secretNamespace, secretKey string) (string, error) {
	if secretName == "" {
		return "", fmt.Errorf("secret name is required")
	}

	// Default namespace to the operator namespace if not specified
	// In practice, this would be the namespace where the operator is running
	if secretNamespace == "" {
		// Try to get from POD_NAMESPACE env var (common in Kubernetes deployments)
		// If not available, we'll need to pass it explicitly
		return "", fmt.Errorf("secret namespace is required (set AI_API_KEY_SECRET_NAMESPACE or POD_NAMESPACE)")
	}

	secret := &corev1.Secret{}
	namespacedName := types.NamespacedName{
		Name:      secretName,
		Namespace: secretNamespace,
	}

	if err := k8sClient.Get(ctx, namespacedName, secret); err != nil {
		return "", fmt.Errorf("failed to get secret %s/%s: %w", secretNamespace, secretName, err)
	}

	// Default key name if not specified
	if secretKey == "" {
		secretKey = "api-key"
	}

	apiKeyBytes, ok := secret.Data[secretKey]
	if !ok {
		return "", fmt.Errorf("secret %s/%s does not contain key %s", secretNamespace, secretName, secretKey)
	}

	apiKey := string(apiKeyBytes)
	if apiKey == "" {
		return "", fmt.Errorf("API key in secret %s/%s key %s is empty", secretNamespace, secretName, secretKey)
	}

	return apiKey, nil
}
