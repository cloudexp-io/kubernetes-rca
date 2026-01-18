# AI Usage Policy and Prompt Contract

## Purpose

This document defines how AI is used in this project so that:

- outputs are accurate, consistent, and explainable
- costs stay predictable
- sensitive data is protected
- implementation remains maintainable

This is a behavior contract for the AI integration and a guide for Cursor-generated code.

⸻

## Core Principles

### 1. Evidence-Grounded Only

AI must only reason over the Evidence Packet.

- No AI calls with unstructured dumps
- No "guessing" without citing evidence fields

Every conclusion must reference evidence:

- exit code / termination reason
- specific events
- log excerpts
- resource limits / usage

If evidence is insufficient, AI must explicitly say so.

⸻

### 2. Deterministic Before AI

AI is a fallback when deterministic classification can't confidently explain the failure.

Skip AI when high-confidence deterministic cause exists, e.g.:

- OOMKilled
- ImagePullBackOff
- FailedMount
- CreateContainerConfigError
- probe failure pattern with clear Unhealthy events

In these cases, the system should still produce a structured RCA, but locally.

⸻

### 3. Bounded Inputs and Outputs

To control cost and latency:

- evidence packet must be bounded by limits in EVIDENCE_PACKET.md
- AI output must be limited and structured (JSON schema)

No uncontrolled verbosity.

⸻

### 4. Safety and Privacy First

Before any AI call:

- apply redaction (tokens, secrets, credentials, PII per policy)
- mark redactionApplied=true

If redaction fails or uncertain:

- do not call AI
- mark Incident as NeedsReview

⸻

### 5. Consistency Over Creativity

We prefer consistent, reliable RCAs over "creative explanations."

AI language must be operational, precise, and cautious.

Avoid:

- dramatic phrasing
- certainty without evidence
- broad best-practice lectures

⸻

## When to Call AI

Call AI if:

- deterministic classification yields Unknown, or confidence < threshold
- logs contain stack traces/errors requiring interpretation
- multiple competing hypotheses exist
- cause likely depends on correlation (events + logs + resource snapshot)

Do NOT call AI if:

- deterministic classification has confidence ≥ threshold (default: 0.8)
- evidence packet is missing critical sources (e.g. no events and no logs)
- packet exceeds token budget (must be trimmed first)
- redaction not applied / cannot be confirmed

⸻

## Configuration: Confidence Threshold

The confidence threshold is configurable via environment variable:

- `AI_CONFIDENCE_THRESHOLD` (float, 0.0–1.0, default `0.8`)

Behavior:

- If deterministic classification is `Unknown` → AI is called (when enabled), regardless of threshold.
- Otherwise → AI is called only when deterministic confidence < threshold.

Suggested starting points:

- `0.9`–`0.95`: cost-sensitive production rollout (fewer AI calls)
- `0.8`: balanced default
- `0.6`–`0.7`: aggressive AI usage during early tuning / evaluation

## Provider Neutrality

The system supports multiple AI providers (Vertex, OpenAI, Anthropic) through a provider interface. To maintain consistency and maintainability:

- Output schema must be identical across providers.
- Prompts live in one place and are provider-agnostic.
- Provider selection is config-driven (no branching logic scattered around).

⸻

## Output Requirements

### AI Output Must Be Machine-Readable

AI must output valid JSON only conforming to the schema below.

No markdown. No prose outside JSON.

If the model cannot comply, treat as failure and mark NeedsReview.

⸻

### Root Cause Taxonomy (Stable Enum)

AI must select one primary category:

- OOMKilled
- ProbeFailure
- ConfigError
- ImagePullError
- DependencyUnavailable
- StorageMountError
- PermissionDenied
- NodePressure
- ApplicationCrash
- Unknown

If unsure, select Unknown and explain why in limitations.

⸻

### Confidence Rules

- Confidence is a float: 0.0 to 1.0
- "High confidence" requires direct evidence (exit reason, event reason, explicit log line)
- If evidence is indirect, confidence must be lower and verification steps must be stronger

AI must include:

- what evidence supports the conclusion
- what evidence is missing
- what would confirm/refute the hypothesis

⸻

### Required JSON Schema (Logical)

```json
{
  "summary": "1-3 sentences. What happened and most likely why.",
  "primary_category": "OOMKilled | ProbeFailure | ConfigError | ImagePullError | DependencyUnavailable | StorageMountError | PermissionDenied | NodePressure | ApplicationCrash | Unknown",
  "severity": "Info | Warning | Critical",
  "confidence": 0.0,
  "top_evidence": [
    {
      "source": "podStatus | events | logs | resources | changeContext",
      "reference": "path-or-identifier-within-evidence-packet",
      "detail": "short quote or paraphrase of the evidence"
    }
  ],
  "hypotheses": [
    {
      "title": "Short hypothesis title",
      "description": "What this hypothesis claims, grounded in evidence.",
      "confidence": 0.0,
      "evidence_refs": ["..."],
      "verification_steps": ["..."],
      "suggested_fixes": ["..."]
    }
  ],
  "limitations": [
    "What is missing or uncertain. If insufficient evidence, say it plainly."
  ],
  "follow_up_questions": [
    "Only if truly necessary; prefer verification steps instead."
  ]
}
```

Hard limits:

- top_evidence: max 6
- hypotheses: max 3
- verification_steps: max 6 per hypothesis
- suggested_fixes: max 6 per hypothesis
- limitations: max 5
- follow_up_questions: max 3

⸻

## Prompt Template Guidance (for Cursor)

### System Prompt (conceptual)

- You are an SRE assistant.
- You must only use the provided evidence.
- Output valid JSON only.
- If evidence is insufficient, say so and choose Unknown.

### User Prompt (conceptual)

- Provide evidence packet
- Ask for structured RCA per schema
- Remind token/output limits

Keep prompts stable across codebase. Avoid creating new prompt variants in multiple places.

⸻

## Error Handling Policy

### AI Call Failure

If AI call fails (timeout, quota, invalid JSON):

- do not retry aggressively (avoid thundering herd)
- apply exponential backoff with jitter
- update Incident:
  - state = NeedsReview if repeated failure
  - store error summary in status.ai.errors

### Invalid or Non-JSON Output

- treat as failure
- optionally attempt a single "repair pass" locally:
  - extract JSON substring
  - validate schema
  - if still invalid: NeedsReview

⸻

## Credential Handling Rules

- API keys must come from Secrets (never CRDs, never logs).
- For Vertex, prefer Workload Identity.
- If credentials missing/invalid → NeedsReview, don't spam retries.

⸻

## Model Selection Guidance

Default preference:

- a "balanced" model tier for most RCAs
- optionally use a cheaper tier for low-severity incidents
- reserve the most expensive tier only for escalations

Model choice should be configurable.

⸻

## Quality Bar (What "Good" Looks Like)

A good RCA output:

- correctly identifies common failures (OOM, probes, mounts, image pulls)
- cites 2–5 strong evidence items
- provides actionable verification steps
- avoids overconfidence
- is short, structured, and consistent

A bad RCA output:

- invents causes not supported by evidence
- ignores exit codes/events
- provides generic advice only
- is long and hard to scan

⸻

## Non-Negotiables

- No AI calls without redaction
- No AI calls from reconcilers
- No unbounded logs in prompts
- No prose-only output; JSON is required

⸻
