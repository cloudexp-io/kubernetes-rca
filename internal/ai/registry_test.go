package ai

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// mockProvider is a test implementation of Provider for integration testing.
type mockProvider struct {
	name            string
	shouldFail      bool
	failError       error
	response        *RCAResult
	callCount       int
	timeoutDuration time.Duration
}

func (m *mockProvider) Analyze(ctx context.Context, evidence *v1alpha1.EvidenceSnapshot) (*RCAResult, error) {
	m.callCount++
	if m.shouldFail {
		if m.failError != nil {
			return nil, m.failError
		}
		return nil, fmt.Errorf("mock provider %s failed", m.name)
	}
	if m.timeoutDuration > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(m.timeoutDuration):
			return nil, context.DeadlineExceeded
		}
	}
	if m.response != nil {
		return m.response, nil
	}
	// Default response
	return &RCAResult{
		Summary:           "Mock analysis result",
		PrimaryCategory:   "Unknown",
		Severity:          "Warning",
		Confidence:        0.5,
		TopEvidence:       []EvidenceItem{},
		Hypotheses:        []Hypothesis{},
		Limitations:       []string{},
		FollowUpQuestions: []string{},
	}, nil
}

// mockProviderFactory creates mock providers for testing.
type mockProviderFactory struct {
	providers map[string]*mockProvider
}

func newMockProviderFactory() *mockProviderFactory {
	return &mockProviderFactory{
		providers: make(map[string]*mockProvider),
	}
}

func (f *mockProviderFactory) registerProvider(name string, provider *mockProvider) {
	f.providers[name] = provider
}

func (f *mockProviderFactory) createProvider(name string) (Provider, error) {
	if provider, ok := f.providers[name]; ok {
		return provider, nil
	}
	return nil, fmt.Errorf("unknown provider: %s", name)
}

func TestRegistry_CreateProvider_Vertex(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}
	k8sClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	registry := NewRegistry(k8sClient, &RegistryConfig{
		Timeout:    30 * time.Second,
		MaxRetries: 2,
		RetryDelay: 100 * time.Millisecond,
	})

	req := &ProviderRequest{
		Provider:  "vertex",
		Model:     "claude-3-5-sonnet@20241022",
		ProjectID: "test-project",
		Region:    "us-central1",
	}

	provider, err := registry.CreateProvider(ctx, req)
	if err != nil {
		t.Fatalf("failed to create vertex provider: %v", err)
	}

	if provider == nil {
		t.Fatal("provider is nil")
	}

	// Verify it's a Vertex provider
	_, ok := provider.(*VertexClaudeProvider)
	if !ok {
		t.Fatal("provider is not a VertexClaudeProvider")
	}
}

func TestRegistry_CreateProvider_OpenAI_WithSecret(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}

	// Create a secret with API key
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "openai-api-key",
			Namespace: "default",
		},
		Data: map[string][]byte{
			"api-key": []byte("sk-test-key-12345"),
		},
	}

	k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(secret).Build()

	registry := NewRegistry(k8sClient, &RegistryConfig{
		Timeout:    30 * time.Second,
		MaxRetries: 2,
		RetryDelay: 100 * time.Millisecond,
	})

	req := &ProviderRequest{
		Provider:              "openai",
		Model:                 "gpt-4",
		APIKeySecretName:      "openai-api-key",
		APIKeySecretNamespace: "default",
		APIKeySecretKey:       "api-key",
	}

	provider, err := registry.CreateProvider(ctx, req)
	if err != nil {
		t.Fatalf("failed to create OpenAI provider: %v", err)
	}

	if provider == nil {
		t.Fatal("provider is nil")
	}

	// Verify it's an OpenAI provider
	_, ok := provider.(*OpenAIProvider)
	if !ok {
		t.Fatal("provider is not an OpenAIProvider")
	}
}

func TestRegistry_CreateProvider_Anthropic_WithSecret(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}

	// Create a secret with API key
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "anthropic-api-key",
			Namespace: "default",
		},
		Data: map[string][]byte{
			"api-key": []byte("sk-ant-test-key-12345"),
		},
	}

	k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(secret).Build()

	registry := NewRegistry(k8sClient, &RegistryConfig{
		Timeout:    30 * time.Second,
		MaxRetries: 2,
		RetryDelay: 100 * time.Millisecond,
	})

	req := &ProviderRequest{
		Provider:              "anthropic",
		Model:                 "claude-3-5-sonnet-20241022",
		APIKeySecretName:      "anthropic-api-key",
		APIKeySecretNamespace: "default",
		APIKeySecretKey:       "api-key",
	}

	provider, err := registry.CreateProvider(ctx, req)
	if err != nil {
		t.Fatalf("failed to create Anthropic provider: %v", err)
	}

	if provider == nil {
		t.Fatal("provider is nil")
	}

	// Verify it's an Anthropic provider
	_, ok := provider.(*AnthropicProvider)
	if !ok {
		t.Fatal("provider is not an AnthropicProvider")
	}
}

func TestRegistry_CreateProvider_MissingSecret(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}
	k8sClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	registry := NewRegistry(k8sClient, nil)

	req := &ProviderRequest{
		Provider:              "openai",
		Model:                 "gpt-4",
		APIKeySecretName:      "missing-secret",
		APIKeySecretNamespace: "default",
		APIKeySecretKey:       "api-key",
	}

	_, err := registry.CreateProvider(ctx, req)
	if err == nil {
		t.Fatal("expected error for missing secret")
	}

	// The error might be wrapped, so check the message
	if !contains(err.Error(), "not found") && !contains(err.Error(), "failed to get secret") {
		t.Fatalf("expected 'not found' or 'failed to get secret' error, got: %v", err)
	}
}

func TestRegistry_CreateProvider_InvalidProvider(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}
	k8sClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	registry := NewRegistry(k8sClient, nil)

	req := &ProviderRequest{
		Provider: "invalid-provider",
		Model:    "test-model",
	}

	_, err := registry.CreateProvider(ctx, req)
	if err == nil {
		t.Fatal("expected error for invalid provider")
	}

	if !contains(err.Error(), "unknown AI provider") {
		t.Fatalf("expected 'unknown AI provider' error, got: %v", err)
	}
}

func TestRegistry_CreateProvider_Vertex_MissingProjectID(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}
	k8sClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	registry := NewRegistry(k8sClient, nil)

	req := &ProviderRequest{
		Provider: "vertex",
		Model:    "claude-3-5-sonnet@20241022",
		// ProjectID missing
	}

	_, err := registry.CreateProvider(ctx, req)
	if err == nil {
		t.Fatal("expected error for missing project ID")
	}

	if !contains(err.Error(), "project ID is required") {
		t.Fatalf("expected 'project ID is required' error, got: %v", err)
	}
}

func TestRegistry_ConsistentTimeouts(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}
	k8sClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	timeout := 45 * time.Second
	maxRetries := 5
	retryDelay := 2 * time.Second
	config := &RegistryConfig{
		Timeout:    timeout,
		MaxRetries: maxRetries,
		RetryDelay: retryDelay,
	}

	registry := NewRegistry(k8sClient, config)

	// Test Vertex provider gets consistent timeout
	t.Run("Vertex provider", func(t *testing.T) {
		vertexReq := &ProviderRequest{
			Provider:  "vertex",
			Model:     "claude-3-5-sonnet@20241022",
			ProjectID: "test-project",
			Region:    "us-central1",
		}

		vertexProvider, err := registry.CreateProvider(ctx, vertexReq)
		if err != nil {
			t.Fatalf("failed to create vertex provider: %v", err)
		}

		vp, ok := vertexProvider.(*VertexClaudeProvider)
		if !ok {
			t.Fatal("vertexProvider is not a *VertexClaudeProvider")
		}
		verifyProviderConfig(t, vp.timeout, timeout, vp.maxRetries, maxRetries, vp.retryDelay, retryDelay)
	})

	// Test OpenAI provider gets consistent timeout (with secret)
	t.Run("OpenAI provider", func(t *testing.T) {
		secret := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "openai-api-key",
				Namespace: "default",
			},
			Data: map[string][]byte{
				"api-key": []byte("sk-test-key"),
			},
		}
		k8sClientWithSecret := fake.NewClientBuilder().WithScheme(scheme).WithObjects(secret).Build()
		registryWithSecret := NewRegistry(k8sClientWithSecret, config)

		openaiReq := &ProviderRequest{
			Provider:              "openai",
			Model:                 "gpt-4",
			APIKeySecretName:      "openai-api-key",
			APIKeySecretNamespace: "default",
			APIKeySecretKey:       "api-key",
		}

		openaiProvider, err := registryWithSecret.CreateProvider(ctx, openaiReq)
		if err != nil {
			t.Fatalf("failed to create OpenAI provider: %v", err)
		}

		op, ok := openaiProvider.(*OpenAIProvider)
		if !ok {
			t.Fatal("openaiProvider is not an *OpenAIProvider")
		}
		verifyProviderConfig(t, op.timeout, timeout, op.maxRetries, maxRetries, op.retryDelay, retryDelay)
	})
}

// verifyProviderConfig verifies that provider config matches expected values.
func verifyProviderConfig(t *testing.T, timeout, expectedTimeout time.Duration, maxRetries, expectedMaxRetries int, retryDelay, expectedRetryDelay time.Duration) {
	t.Helper()
	if timeout != expectedTimeout {
		t.Errorf("timeout mismatch: expected %v, got %v", expectedTimeout, timeout)
	}
	if maxRetries != expectedMaxRetries {
		t.Errorf("maxRetries mismatch: expected %d, got %d", expectedMaxRetries, maxRetries)
	}
	if retryDelay != expectedRetryDelay {
		t.Errorf("retryDelay mismatch: expected %v, got %v", expectedRetryDelay, retryDelay)
	}
}

func TestRegistry_DefaultConfig(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}
	k8sClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	// Test with nil config (should use defaults)
	registry := NewRegistry(k8sClient, nil)

	req := &ProviderRequest{
		Provider:  "vertex",
		Model:     "claude-3-5-sonnet@20241022",
		ProjectID: "test-project",
	}

	provider, err := registry.CreateProvider(ctx, req)
	if err != nil {
		t.Fatalf("failed to create provider: %v", err)
	}

	vp, ok := provider.(*VertexClaudeProvider)
	if !ok {
		t.Fatal("provider is not a *VertexClaudeProvider")
	}
	defaultConfig := DefaultRegistryConfig()

	if vp.timeout != defaultConfig.Timeout {
		t.Errorf("timeout mismatch: expected %v, got %v", defaultConfig.Timeout, vp.timeout)
	}
	if vp.maxRetries != defaultConfig.MaxRetries {
		t.Errorf("maxRetries mismatch: expected %d, got %d", defaultConfig.MaxRetries, vp.maxRetries)
	}
	if vp.retryDelay != defaultConfig.RetryDelay {
		t.Errorf("retryDelay mismatch: expected %v, got %v", defaultConfig.RetryDelay, vp.retryDelay)
	}
}

func TestRegistry_SecretKeyDefault(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}

	// Create secret with default key name
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "openai-api-key",
			Namespace: "default",
		},
		Data: map[string][]byte{
			"api-key": []byte("sk-test-key"), // Default key name
		},
	}

	k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(secret).Build()
	registry := NewRegistry(k8sClient, nil)

	req := &ProviderRequest{
		Provider:              "openai",
		Model:                 "gpt-4",
		APIKeySecretName:      "openai-api-key",
		APIKeySecretNamespace: "default",
		// APIKeySecretKey not specified - should default to "api-key"
	}

	provider, err := registry.CreateProvider(ctx, req)
	if err != nil {
		t.Fatalf("failed to create provider: %v", err)
	}

	if provider == nil {
		t.Fatal("provider is nil")
	}
}

func TestRegistry_EmptySecretKey(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add corev1 to scheme: %v", err)
	}

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "openai-api-key",
			Namespace: "default",
		},
		Data: map[string][]byte{
			"api-key": []byte(""), // Empty key
		},
	}

	k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(secret).Build()
	registry := NewRegistry(k8sClient, nil)

	req := &ProviderRequest{
		Provider:              "openai",
		Model:                 "gpt-4",
		APIKeySecretName:      "openai-api-key",
		APIKeySecretNamespace: "default",
		APIKeySecretKey:       "api-key",
	}

	_, err := registry.CreateProvider(ctx, req)
	if err == nil {
		t.Fatal("expected error for empty API key")
	}

	if !contains(err.Error(), "empty") {
		t.Fatalf("expected 'empty' error, got: %v", err)
	}
}
