package ai

import (
	"context"
	"fmt"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	providerAnthropic = "anthropic"
	providerOpenAI    = "openai"
)

// ProviderConfig holds configuration for initializing an AI provider.
// This is kept for backward compatibility but is deprecated in favor of Registry.
//
// Deprecated: Use Registry.CreateProvider instead.
type ProviderConfig struct {
	Provider   string
	Model      string
	APIKey     string // For OpenAI/Anthropic
	ProjectID  string // For Vertex
	Region     string // For Vertex
	Timeout    time.Duration
	MaxRetries int
	RetryDelay time.Duration
}

// NewProviderFromConfig creates an AI provider based on the configuration.
// This function is kept for backward compatibility but delegates to Registry.
//
// Deprecated: Use Registry.CreateProvider instead for better credential management.
func NewProviderFromConfig(ctx context.Context, k8sClient client.Client, config *ProviderConfig) (Provider, error) {
	if config == nil {
		return nil, fmt.Errorf("provider config is required")
	}

	// Create registry with config timeouts
	registryConfig := &RegistryConfig{
		Timeout:    config.Timeout,
		MaxRetries: config.MaxRetries,
		RetryDelay: config.RetryDelay,
	}
	registry := NewRegistry(k8sClient, registryConfig)

	// Build provider request
	req := &ProviderRequest{
		Provider:  config.Provider,
		Model:     config.Model,
		ProjectID: config.ProjectID,
		Region:    config.Region,
	}

	// For API-key providers, we need to handle the API key
	// If APIKey is provided directly (legacy), we can't use the registry's secret loading
	// In this case, we fall back to the old behavior
	if config.Provider == providerOpenAI || config.Provider == providerAnthropic {
		if config.APIKey != "" {
			// Legacy path: API key provided directly
			// Create provider directly without using registry
			switch config.Provider {
			case providerOpenAI:
				openaiConfig := &OpenAIProviderConfig{
					APIKey:     config.APIKey,
					Model:      config.Model,
					Timeout:    config.Timeout,
					MaxRetries: config.MaxRetries,
					RetryDelay: config.RetryDelay,
				}
				return NewOpenAIProvider(openaiConfig)
			case "anthropic":
				anthropicConfig := &AnthropicProviderConfig{
					APIKey:     config.APIKey,
					Model:      config.Model,
					Timeout:    config.Timeout,
					MaxRetries: config.MaxRetries,
					RetryDelay: config.RetryDelay,
				}
				return NewAnthropicProvider(anthropicConfig)
			}
		}
		// If no API key, return error (registry will handle secret loading)
		return nil, fmt.Errorf(
			"API key is required for %s provider (use Registry.CreateProvider for secret-based auth)",
			config.Provider)
	}

	// For Vertex or if using registry path, use registry
	return registry.CreateProvider(ctx, req)
}

// LoadAPIKeyFromSecret loads an API key from a Kubernetes Secret.
// This is kept for backward compatibility but is deprecated.
//
// Deprecated: Use Registry.CreateProvider which handles secret loading automatically.
func LoadAPIKeyFromSecret(
	ctx context.Context,
	k8sClient client.Client,
	secretName, secretNamespace, secretKey string,
) (string, error) {
	registry := NewRegistry(k8sClient, nil)
	req := &ProviderRequest{
		APIKeySecretName:      secretName,
		APIKeySecretNamespace: secretNamespace,
		APIKeySecretKey:       secretKey,
	}
	return registry.loadAPIKeyFromSecret(ctx, req)
}
