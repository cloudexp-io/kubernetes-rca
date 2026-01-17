# AI Provider Implementation

This package provides the AI provider interface and Vertex AI Claude implementation for root cause analysis.

## Provider Interface

The `Provider` interface defines a standard way to perform AI-assisted RCA analysis:

```go
type Provider interface {
    Analyze(ctx context.Context, evidence *v1alpha1.EvidenceSnapshot) (*RCAResult, error)
}
```

## VertexClaudeProvider

The `VertexClaudeProvider` implements the `Provider` interface using Google Cloud Vertex AI with Claude models.

### Features

- **Strict JSON Schema Validation**: All responses are validated against the schema defined in `PROMPT_TEMPLATES.md`
- **Timeouts**: Configurable timeout per request (default: 60 seconds)
- **Retries with Exponential Backoff**: Automatic retries with exponential backoff and jitter (default: 3 retries)
- **JSON Repair Pass**: Optional repair pass that attempts to extract valid JSON from markdown-wrapped or malformed responses
- **Prompt Templates**: All prompts come exclusively from `PROMPT_TEMPLATES.md` via `buildPromptsFromTemplates()`

### Configuration

```go
config := &VertexProviderConfig{
    ProjectID:  "my-gcp-project",
    Region:     "us-central1",
    Model:      "claude-3-5-sonnet@20241022",
    Timeout:    60 * time.Second,
    MaxRetries: 3,
    RetryDelay: 1 * time.Second,
}

provider, err := NewVertexClaudeProvider(config)
```

### Usage

```go
result, err := provider.Analyze(ctx, evidence)
if err != nil {
    // Handle error
}
// Use result.Summary, result.PrimaryCategory, result.Hypotheses, etc.
```

## Implementation Details

The `callVertexAI` method is fully implemented using `cloud.google.com/go/vertexai/genai`.

### Client Initialization

The client is initialized lazily on first use to support:
- **Workload Identity** (preferred on GCP)
- **Application Default Credentials (ADC)**
- **Service Account Keys** (via environment variables or credential files)

The client uses the `google.golang.org/api/option` package for credential configuration, which automatically detects and uses the appropriate credential source.

### System Instructions

The implementation uses the `SystemInstruction` field on `GenerativeModel` to set system-level prompts. This is the recommended approach for Claude models on Vertex AI.

### Response Handling

The implementation:
- Extracts text from all parts in the response (concatenating if multiple text parts exist)
- Handles content filtering feedback
- Validates response structure before extracting text
- Returns clear error messages for empty or malformed responses

## Response Schema

The `RCAResult` type matches the JSON schema defined in `PROMPT_TEMPLATES.md`:

- `summary`: 1-3 sentences explaining what happened
- `primary_category`: One of the allowed categories (OOMKilled, ProbeFailure, etc.)
- `severity`: Info, Warning, or Critical
- `confidence`: Float between 0.0 and 1.0
- `top_evidence`: Max 6 evidence items
- `hypotheses`: Max 3 hypotheses, each with max 6 verification steps and suggested fixes
- `limitations`: Max 5 items
- `follow_up_questions`: Max 3 items

All fields are validated strictly according to the schema limits.
