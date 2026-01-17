# Evidence Collection and AI Input Contract

## Purpose

The Evidence Packet is the structured, bounded dataset used to explain an incident and (when needed) sent to the AI model for reasoning.

Its goals are to:

- provide sufficient context for accurate RCA
- prevent hallucination by grounding conclusions in facts
- control cost and latency
- enforce privacy and security constraints

The evidence packet is not a dump of raw data. It is a curated snapshot.

⸻

## Core Principles

### Bounded by Design

Every evidence source has:

- a time window
- a size or count limit
- a clear inclusion rule

No unbounded logs, events, or metrics.

⸻

### Evidence > Interpretation

The packet contains:

- facts (events, exit codes, timestamps)
- selected excerpts (logs)
- normalized summaries

It does not contain:

- inferred conclusions
- speculative explanations

Interpretation happens later.

⸻

### Deterministic First

Evidence should allow deterministic RCA whenever possible (e.g. OOMKilled, probe failures). AI is a fallback for ambiguous cases.

⸻

### Redaction Before Transmission

Any evidence leaving the cluster boundary must be redacted for secrets, tokens, and PII.

⸻

## Evidence Packet Structure (Logical)

The evidence packet is a structured object assembled by the Incident Worker and optionally sent to the AI provider.

### Top-Level Metadata

- incidentId
- incidentKey
- clusterId (optional / hashed)
- namespace
- workload
  - kind
  - name
- containerName
- triggerType
- firstObservedAt
- lastObservedAt

⸻

## Evidence Sources

### 1) Pod Status Snapshot (Required)

Purpose: Identify termination reason and execution context.

Fields:

- pod name
- node name
- container image (tag + digest if available)
- restart count
- last termination:
  - reason (e.g. OOMKilled)
  - exit code
  - startedAt / finishedAt
- current container state
- readiness / liveness probe configs (if present)
- QoS class (Guaranteed / Burstable / BestEffort)

Hard Limits:

- single snapshot only
- no historical pod lists

⸻

### 2) Kubernetes Events (Required)

Purpose: Explain why Kubernetes acted.

Inclusion Rules:

- events involving the pod or owning workload
- timestamps within a defined window around the incident

Defaults:

- time window: ±10 minutes from failure
- max events: 30

Normalized Output:

- timestamp
- type (Warning / Normal)
- reason (BackOff, Killing, Unhealthy, FailedMount, etc.)
- concise message
- count (if aggregated)

⸻

### 3) Log Excerpts (Required for AI, Optional for Deterministic RCA)

Purpose: Capture application-level failures.

Selection Rules:

- primary container only (unless explicitly configured)
- last logs before termination
- early logs after restart (optional)

Defaults:

- pre-crash window: last 2–5 minutes or last 200–500 lines
- post-start window: first 30–60 seconds or first 50–100 lines
- max total size: 128KB (hard cap)

Processing:

- redact secrets
- normalize timestamps
- extract "key lines" (errors, panics, stack traces)

Excluded:

- debug-level floods
- repeated identical lines (deduplicated)

⸻

### 4) Resource Snapshot (Recommended)

Purpose: Correlate restarts with resource pressure.

Fields:

- CPU requests / limits
- memory requests / limits
- ephemeral storage limits (if any)
- observed usage near incident time (if metrics available)
  - max memory
  - CPU saturation

Notes:

- absence of metrics must be explicit
- metrics are supplemental, not required

⸻

### 5) Change Context (Optional but High Value)

Purpose: Detect failures caused by recent changes.

Fields (if available):

- last workload rollout timestamp
- image tag change
- configmap/secret version references
- annotation-based change indicators (e.g. Helm revision)

Limits:

- summary only (no full specs)

⸻

### 6) Dependency Hints (Optional)

Purpose: Support multi-service reasoning.

Examples:

- database service unreachable
- DNS resolution failures
- upstream service errors

Sources:

- events
- logs
- known service references

⸻

## Redaction Rules

### Always Redact

- JWTs
- API keys
- OAuth tokens
- private keys
- passwords
- bearer tokens
- emails (optional policy)
- internal URLs (optional policy)

### Redaction Method

- pattern-based replacement (e.g. <REDACTED_TOKEN>)
- maintain line structure for readability
- annotate packet with redactionApplied: true

⸻

## Evidence Quality Flags

The worker must attach quality indicators:

- logsAvailable (bool)
- eventsAvailable (bool)
- metricsAvailable (bool)
- changeContextAvailable (bool)

Missing evidence must be explicit to guide AI behavior.

⸻

## Token Budget Guidelines (AI Calls)

Recommended maximums per RCA call:

- metadata + status: ~1–2K tokens
- events summary: ~1–2K tokens
- log excerpts: ~4–8K tokens
- total input: ≤12K tokens
- max output: ≤4–6K tokens

These limits keep cost predictable and latency low.

⸻

## What Never Goes Into the Evidence Packet

- entire pod logs
- logs from unrelated pods
- raw Kubernetes object dumps
- secrets or unredacted credentials
- speculative explanations

⸻

## Deterministic RCA Short-Circuit

If any of the following are present with high confidence, the AI call may be skipped:

- terminationReason = OOMKilled
- ImagePullBackOff
- FailedMount
- CreateContainerConfigError
- repeated Unhealthy events from probes

In these cases, the evidence packet is still assembled and stored, but not sent externally.

⸻

## Auditability

Every evidence packet must be:

- reproducible from stored snapshots (where possible)
- referenced by the Incident status
- traceable to the resulting RCA output

⸻

## Summary

The Evidence Packet is the contract between Kubernetes reality and AI reasoning.

If this contract is respected:

- AI quality improves
- hallucinations drop
- costs stay controlled
- incidents become explainable and trustworthy
