# Engineering Standards for the Kubernetes RCA Operator

## Purpose

These guidelines exist to keep the codebase:

- consistent and easy for Cursor to extend correctly
- reliable under incident bursts
- secure by default
- observable and testable

They are opinionated on purpose.

⸻

## Language & Tooling

- Language: Go
- Kubernetes libs: controller-runtime / client-go
- API versioning: start at v1alpha1
- Build: go build + golangci-lint
- Manifests: kustomize (preferred) or Helm (acceptable)

⸻

## Architecture Rules (Hard)

### No Heavy Work in Reconcilers

Reconcilers must be fast and deterministic.

They must not:

- call AI Provider / external APIs
- fetch large logs
- do expensive list queries across the cluster
- sleep/wait
- block on retries

Reconcilers may:

- compute incident keys
- create/update CRs
- record minimal metadata
- enqueue work via Kubernetes-native patterns

### AI Calls Only in Worker

All AI requests and evidence gathering happen in the incident worker, not the controller.

⸻

## Project Layout (Recommended)

```
cmd/
  controller/ # main for operator controller
  worker/ # main for incident worker

api/
  v1alpha1/ # CRD types + deepcopy

internal/
  controller/ # reconcilers and watch logic
  worker/ # queue processing and analyzers
  evidence/ # evidence collection + redaction
  rca/ # deterministic classification + AI integration
  ai/
    provider/ # AI Provider interface and implementations (Vertex, Anthropic, OpenAI)
    prompt/ # prompt builder, response parsing (provider-agnostic)
  notify/
    notifier/ # Notifier interface and implementations (Slack, PagerDuty, Alertmanager)
  config/ # config structs + env parsing
  metrics/ # Prometheus metrics definitions
  util/ # small helpers (no god package)

docs/public/
  ... # vision/architecture/contracts
```

Avoid cyclic imports. Keep internal/\* packages small and single-purpose.

⸻

## Coding Style

### Go Style

- Prefer explicitness over cleverness
- Small functions (ideally <50 lines)
- Early returns for errors
- Avoid global state
- Use interfaces for external dependencies (AI client, log source, notifier)

### Error Handling

- Wrap errors with context (fmt.Errorf("...: %w", err))
- Differentiate transient vs permanent failures
- Never swallow errors silently
- Record failures on the Incident status when relevant

### Logging

- Use structured logging (logr)
- Every log line should include at least:
  - incidentKey (if available)
  - namespace
  - workload
- Avoid logging raw unredacted evidence

### Context Usage

- Every external call must accept context.Context
- Respect deadlines/timeouts
- Worker should use tighter timeouts for AI calls than for K8s reads

⸻

## Kubernetes API Usage

### Minimize API Load

- Prefer targeted Get over wide List
- Use field selectors where possible
- Cache where safe (controller-runtime cache is fine)
- Do not repeatedly read the same objects in a single flow

### RBAC Least Privilege

Start with namespace-scoped permissions if possible.

Only add cluster-scoped permissions if required and documented.

⸻

## Evidence Handling Rules

### Hard Constraints

- Always apply evidence limits from EVIDENCE_PACKET.md
- Never store unbounded logs/events in CRDs
- Never send unredacted evidence to AI

### Redaction First

- Evidence collection returns redacted content by default
- Functions should make it difficult to accidentally bypass redaction
- Mark evidence with redactionApplied=true

⸻

## Deterministic RCA First

Implement deterministic classification in a separate package (internal/rca/deterministic).

Guidelines:

- Prefer simple, testable rules:
  - termination reason
  - exit code patterns
  - event reasons
  - known error strings
- Produce:
  - category enum
  - confidence score
  - top evidence references
  - suggested next steps (bounded)

Only call AI when deterministic confidence < threshold.

⸻

## AI Integration Rules

### Provider Interface

AI providers are abstracted through a common interface in `internal/ai/provider`:

```go
type Provider interface {
    Analyze(ctx context.Context, packet EvidencePacket) (RCAResult, error)
}
```

Implementations:

- `VertexClaudeProvider` (Vertex AI with Claude)
- `AnthropicProvider` (Anthropic API)
- `OpenAIProvider` (OpenAI API)

**No direct SDK calls outside provider packages.** All AI SDK interactions must go through the Provider interface.

### Prompt Construction

- Prompt building must be centralized in one place (internal/ai/prompt)
- Prompts must be provider-agnostic
- Do not create prompt variants scattered across the codebase
- Prompts must enforce:
  - JSON-only output
  - stable schema
  - bounded output

### Response Handling

- Validate JSON
- Validate required fields and enums
- If invalid:
  - one optional "repair attempt"
  - then mark NeedsReview

### Rate Limiting & Retries

- Use exponential backoff with jitter
- Bound max retries
- Fail gracefully and update incident status (no infinite loops)

⸻

## Worker Queue & Concurrency

### Worker Requirements

Use a queue with:

- retry semantics
- per-incident dedupe
- concurrency control

Guidelines:

- Default concurrency: 2–10 (configurable)
- Per-incident processing should be idempotent
- Ensure "one incident doesn't block the world"

⸻

## Notifications

### Notifier Interface

Notifiers are abstracted through a common interface in `internal/notify/notifier`:

```go
type Notifier interface {
    Notify(ctx context.Context, incident Incident, rca RCAResult) error
}
```

Implementations:

- `SlackNotifier` (Slack webhooks)
- `PagerDutyNotifier` (PagerDuty incidents)
- `AlertmanagerNotifier` (Alertmanager alerts)

**No direct SDK calls outside notifier packages.** All notification SDK interactions must go through the Notifier interface.

### Notification Behavior

- Notifications must be deduplicated per incident
- Send on meaningful state transitions:
  - Analyzed (first time)
  - severity increase
  - category change
- Notification payload must be short and actionable:
  - summary
  - category + confidence
  - key evidence
  - link/ref to Incident resource

⸻

## Configuration

- All configs must be overridable by env vars
- Store runtime config in a single struct (internal/config)
- Include:
  - watched namespaces
  - dedupe window
  - evidence limits
  - AI model + token caps
  - notification settings
  - concurrency

### AI Provider Configuration

Required environment variables:

- `AI_PROVIDER`: Provider type (`vertex`, `anthropic`, or `openai`)
- `AI_API_KEY_SECRET_NAME`: Name of Kubernetes Secret containing API key (if not using Workload Identity)
- `AI_API_KEY_SECRET_NAMESPACE`: Namespace containing the Secret (optional, defaults to operator namespace)
- `AI_API_KEY_SECRET_KEY`: Key within the Secret (optional, defaults to `api-key`)
- `AI_MODEL`: Model identifier (e.g., `claude-3-5-sonnet`, `gpt-4`, provider-specific)

For Vertex AI with Workload Identity:

- `GCP_PROJECT_ID`: GCP project ID
- `GCP_REGION`: GCP region (optional)

### Notifier Configuration

Required environment variables:

- `NOTIFIER_SLACK_ENABLED`: Enable Slack notifier (`true`/`false`)
- `NOTIFIER_SLACK_WEBHOOK_SECRET_NAME`: Secret name containing Slack webhook URL
- `NOTIFIER_PAGERDUTY_ENABLED`: Enable PagerDuty notifier (`true`/`false`)
- `NOTIFIER_PAGERDUTY_API_KEY_SECRET_NAME`: Secret name containing PagerDuty API key
- `NOTIFIER_ALERTMANAGER_ENABLED`: Enable Alertmanager notifier (`true`/`false`)
- `NOTIFIER_ALERTMANAGER_URL`: Alertmanager endpoint URL (optional if using service discovery)

Secret keys default to `webhook-url`, `api-key`, etc., but can be configured via additional env vars.

⸻

## Observability

### Metrics (Prometheus)

Minimum metrics:

- incidents_created_total
- incidents_analyzed_total
- ai_calls_total
- ai_call_failures_total
- evidence_collection_failures_total
- incident_processing_duration_seconds
- ai_latency_seconds

### Health

- Controller: readiness/liveness endpoints
- Worker: readiness/liveness endpoints

⸻

## Testing Requirements

### Unit Tests (Required)

- deterministic RCA classifier rules
- evidence redaction (critical)
- incident key generation / dedupe logic
- AI response validation + parsing

### Integration Tests (Recommended)

- envtest for CRD + controller behavior
- mock AI service responses
- incident worker happy-path and retry-path

⸻

## Security & Compliance

- Prefer Workload Identity for Vertex access
- Never log secrets
- Never store secrets in CRDs
- Document all external egress requirements
- If privacy mode is enabled, AI calls must be disabled automatically

⸻

## "Cursor-Friendly" Guidelines

To keep Cursor generating good code:

- Keep contracts stable (docs/public/*.md)
- Keep types and interfaces explicit
- Keep package responsibilities narrow
- Prefer "boring" patterns (controller-runtime conventions)

⸻

## Non-Negotiables

- No AI calls in reconcilers
- No direct SDK calls outside provider/notifier packages
- No unredacted evidence leaving the cluster
- No unbounded data stored in CRDs
- Deterministic classification before AI
- Observable and testable by default
