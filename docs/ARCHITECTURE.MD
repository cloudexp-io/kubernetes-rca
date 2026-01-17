# AI-Assisted Root Cause Analysis Operator for Kubernetes

## Overview

This system is an event-driven Kubernetes operator that detects workload failures (starting with pod restarts / CrashLoopBackOff), gathers evidence, and produces a structured RCA report (often with AI assistance).

Key design choice:

- Reconcilers stay fast and deterministic
- AI calls happen asynchronously in a worker
- All results are stored as Kubernetes resources

⸻

## Components

### 1) Controller (Operator)

Responsibility: Detect incidents and create/update Incident resources.

Watches:

- Pods (status changes / restart count increments)
- Events (Kubernetes events relevant to failing pods)
- Workloads (Deployments/StatefulSets) for context and config changes (optional for MVP)

Does:

- Decide whether a restart qualifies as an “incident” (vs noise)
- Deduplicate incidents (same workload + same pod/container signature within a window)
- Create or update an Incident CR with minimal metadata and pointers

Does NOT:

- Fetch large log blobs
- Call AI / Vertex
- Perform heavy correlation work

⸻

### 2) Incident Worker (Analyzer)

Responsibility: Gather evidence, run RCA logic, call AI if needed, and update the Incident status.

Does:

- Pull evidence for the incident:
- Pod description/status (exit code, termination reason)
- Recent Events
- Relevant logs (bounded window)
- Resource limits/requests
- Optional: metrics snapshot (Prometheus / Metrics Server)
- Optional: workload spec diff / rollout context
- Run deterministic RCA classification first
- If still ambiguous: call Claude on Vertex AI with a structured evidence packet
- Write results back into Incident.status and emit notifications

Scaling:

- Processes incidents from a queue (rate-limited, retryable)
- Concurrency controlled by config

⸻

### 3) AI Client (Vertex AI: Claude)

Responsibility: Provide structured RCA reasoning and recommended actions.

Inputs:

- Strictly bounded evidence packet (never “all logs”)
- Redacted sensitive values

Outputs:

- JSON (preferred) or structured text that includes:
- root cause category
- hypotheses + confidence
- evidence references
- verification steps
- remediation suggestions

⸻

### 4) Notification Integrations

Responsibility: Send incident summaries to systems engineers already use.

Examples:

- Slack webhook
- Alertmanager annotations / alerts
- PagerDuty (later)

Notifications must be deduplicated and linked to the Incident resource.

⸻

## Data Model

### Custom Resources

Minimum set:

1. Incident (CRD)

- Spec: identity + scope (workload/pod/container) + timestamps + incident key
- Status: evidence summary + classification + AI output + lifecycle state

Optional later:

- Policy CRD (per-namespace/workload rules: thresholds, filters, routing)
- RCAProfile CRD (which evidence sources enabled, token budgets, redaction rules)

⸻

## Data Flow

1. Pod restart occurs
2. Controller observes change

- detects restart count increment / CrashLoopBackOff
- computes incident key (dedupe)
- creates/updates Incident CR (state: Pending)

3. Worker picks up Incident

- gathers evidence (events/status/log window/metrics)
- runs deterministic classification
- optionally calls AI
- updates Incident.status (state: Analyzed)

4. Notifier sends update

- sends once per incident (updates on new evidence/significant change)

5. Incident resolves

- controller or worker marks resolved when workload stabilizes (state: Resolved)

⸻

## Key Constraints & Guardrails

### Keep Reconciliation Fast

Controller must not:

- do network calls to external services
- perform long log reads
- block on AI

All heavy work happens in the worker.

### Bounded Evidence Collection

- Logs are capped by:
- time window (e.g. last 2–10 minutes)
- line count (e.g. last 200–500 lines)
- size budget (e.g. 64–256KB)
- Events are capped by time window and count

### Redaction by Default

Before any evidence leaves the cluster boundary:

- redact secrets/tokens/credentials patterns
- optionally drop high-risk fields entirely

### Deterministic First

If the cause is obvious from Kubernetes:

- OOMKilled
- probe failures
- image pull errors
- mount/config errors

…then AI is skipped and the RCA is produced locally.

### Dedupe & Incident Lifecycle

- Repeated restarts with the same signature update the same Incident
- Alerts are sent once, then updated (no spamming)

⸻

## Evidence Sources (MVP → Later)

### MVP

- Pod status (termination reason, exit codes)
- Recent Events related to the pod
- Pod logs (bounded excerpt)

### Later Enhancements

- Prometheus metrics around incident time (CPU/memory/network)
- Config diffs (Deployment/StatefulSet, ConfigMap/Secret versions)
- Dependency correlation (e.g., Grafana DB down)
- Node-level events (DiskPressure, MemoryPressure)
- Audit logs (security-related RCAs)

⸻

## Queueing and Reliability

### Why a Queue

Incidents can burst during outages.

A queue provides:

- backpressure
- retries with exponential backoff
- concurrency control
- separation of concerns

### Implementation Options

- Kubernetes-native work queue using controller-runtime patterns (simple MVP)
- External queue (Pub/Sub) if multi-cluster / high scale is needed later

⸻

## Deployment Topology (Typical)

- operator-controller Deployment
- incident-worker Deployment
- RBAC scoped to watched namespaces (prefer least privilege)
- Optional: Config via ConfigMap + Secret for Vertex credentials (or Workload Identity)

⸻

## Observability

The system should expose:

- Prometheus metrics: incidents created, analyzed, AI calls, failures, latency
- Structured logs with incident keys
- Tracing (optional)

⸻

## Failure Modes We Handle Gracefully

- AI endpoint unavailable → incident still classified deterministically, or marked NeedsReview
- Log retrieval fails → proceed with events/status, note missing evidence
- Alert delivery fails → retry, but don’t block analysis
- Partial evidence → explicit “insufficient evidence” output

⸻

## Security Model (High Level)

- Prefer Workload Identity to access Vertex AI
- Redaction happens before AI call
- Namespace isolation respected (incident visibility follows RBAC)
- No cluster-admin permissions unless absolutely necessary

⸻

## Future Direction

Once stable for restarts, expand to:

- degraded services (error rate spikes)
- rollout failures
- multi-service incident correlation
- opt-in, safe remediation suggestions (non-goal for MVP)

⸻
