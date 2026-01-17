# Incident CRD Model and Lifecycle

## Goal

The Incident custom resource represents a single operational incident affecting a Kubernetes workload (initially: pod restarts / CrashLoopBackOff). It is the system's source of truth for:

- incident identity + deduplication
- evidence snapshots
- RCA classification and AI output
- lifecycle state and notifications

The model is designed to be:

- evidence-based
- deduplicated
- auditable
- safe to update incrementally

⸻

## Core Concepts

### Incident vs Restart

A pod may restart many times, but we want one Incident per underlying failure pattern.

Example: Grafana repeatedly OOMKills for 20 minutes → one Incident that gets updated.

⸻

### Identity and Deduplication

#### Incident Key

An incident is uniquely identified by a stable incident key computed from:

Required:

- namespace
- workloadRef.kind + workloadRef.name
- containerName

Plus (for better dedupe):

- a failure signature (e.g., termination reason + exit code + normalized error hash)

This key groups repeated restarts into a single incident record.

#### Deduplication Window

A repeated restart updates the existing Incident if it matches the same key within a configured window (e.g. 30–120 minutes). After the window expires, a new Incident is created.

⸻

## Lifecycle States

### State Machine

Incidents progress through these states:

- Pending

  Created by controller; awaiting evidence gathering and analysis.

- CollectingEvidence

  Worker has started collecting evidence.

- Analyzed

  RCA produced (deterministic and/or AI). Incident may still be ongoing.

- Notified

  A notification has been sent (Slack/Alertmanager/etc).

- Resolved

  Workload stabilized and restart storm ended.

- NeedsReview

  Analysis failed, evidence insufficient, or AI unavailable. Human review needed.

### Resolution Criteria (MVP)

An incident can be considered resolved when:

- no new restarts matching the same incident key occur for a cooldown period (e.g. 10–30 minutes), and
- pod is Ready (or workload meets minimum availability), if applicable

Resolution logic must be conservative to avoid flapping.

⸻

## CRD Shape (Logical)

This section describes the intended structure. The exact OpenAPI schema can be generated later.

### spec (Desired/Immutable-ish)

- workloadRef
  - kind (Deployment, StatefulSet, etc.)
  - name
  - uid (optional but preferred)
- scope
  - namespace
  - containerName
- trigger
  - type (Restart, CrashLoopBackOff, etc.)
  - firstObservedAt
- incidentKey (string)
- dedupeWindowSeconds (optional override)
- routing (optional)
  - team (team identifier or label)
  - channel (notification channel identifier)
  - severityThreshold (minimum severity to notify: Info | Warning | Critical)
  - notifiers[] (list of notifier types to use: slack | pagerduty | alertmanager)

Principle: spec describes what the incident is about. It should not contain volatile evidence blobs.

⸻

### status (Observed/Mutable)

#### Summary

- state (Pending, CollectingEvidence, Analyzed, Notified, Resolved, NeedsReview)
- lastUpdatedAt
- lastObservedAt (last time the signature was seen)
- restartCountDelta (how many restarts occurred during the incident)
- affectedPods (list of pod names; bounded)

#### Evidence Snapshot (bounded)

- podSnapshot
  - pod name, node, start time, container image
  - terminationReason (e.g. OOMKilled)
  - exitCode
  - finishedAt / startedAt timestamps
  - readiness/liveness probe configs (optional)
- eventSummary
  - top recent events (bounded count)
  - normalized reasons (BackOff, Killing, Unhealthy, FailedMount, etc.)
- logSummary
  - selected log excerpts (bounded size)
  - extracted "key lines" / errors
  - pointers/links if integrated with Loki/Elastic (optional)
- resourceSnapshot
  - requests/limits
  - observed usage at time window (optional if metrics available)
- changeContext (optional)
  - last rollout time
  - configmap/secret version hints
  - image tag changes

Principle: Evidence is bounded and curated. Store enough to explain, not everything.

⸻

## RCA Output Model

### status.classification

A deterministic (or AI-assisted) classification:

- category (enum, stable)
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
- severity (enum)
  - Info | Warning | Critical
- confidence (0.0–1.0)
- primaryEvidence (list of references into the evidence snapshot)
  - e.g. podSnapshot.terminationReason, specific event reason, key log line hash
- timestamp

### status.hypotheses (Top N)

Each hypothesis:

- title
- description
- confidence
- evidence (references)
- verificationSteps (bounded list)
- suggestedFixes (bounded list)

### status.ai

AI metadata (for audit/debug):

- provider (VertexAI)
- model (Claude )
- inputTokenEstimate (optional)
- outputTokenEstimate (optional)
- requestId (if available)
- redactionApplied (bool)
- errors (if call failed)

Principle: AI output must be structured and attributable to evidence.

⸻

## Notifications

### Notification Policy (MVP)

- Notify once when the incident reaches Analyzed and severity ≥ configured threshold.
- Subsequent notifications only on meaningful changes:
  - category changes
  - severity increases
  - new dominant evidence (e.g. OOM → ProbeFailure)
  - still failing after long duration

### status.notifications

- list of deliveries (bounded):
  - notifierType (slack | pagerduty | alertmanager)
  - target (channel/service identifier, e.g., Slack channel name, PagerDuty service ID)
  - externalId (message ID / incident ID / fingerprint from the external system)
  - sentAt (timestamp)
  - status (success | failure | pending)
  - error (error message if status is failure)

⸻

## Update Rules and Ownership

### Controller Owns

- spec creation
- incident creation / dedupe decisions
- setting status.lastObservedAt on new matching restarts (optional approach)

### Worker Owns

- evidence collection into status.\*Snapshot
- classification + AI output
- transitions: CollectingEvidence → Analyzed → Notified
- NeedsReview on failures

### Never Do

- store unlimited logs/events in CRD
- rewrite historical evidence without reason (append or summarize instead)

⸻

## Bounded Data Rules (Hard Limits)

Recommended defaults:

- affected pods: max 20
- events stored: max 30
- log excerpt bytes: max 128KB total
- hypotheses: max 3
- verification steps per hypothesis: max 6
- suggested fixes per hypothesis: max 6

These limits protect etcd and keep incidents readable.

⸻

## Example Lifecycle (Grafana OOM)

1. Pod enters CrashLoopBackOff with restarts increasing
2. Controller creates Incident (Pending)
3. Worker collects evidence (CollectingEvidence)
4. Deterministic classification: OOMKilled with high confidence
5. Worker writes RCA + steps (Analyzed)
6. Slack notification sent (Notified)
7. Restarts stop for 20 minutes, pod Ready → mark Resolved

⸻

## Versioning and Compatibility

- The CRD should be versioned (e.g. v1alpha1 initially)
- Avoid breaking changes to fields once adopted
- Prefer additive evolution and deprecations

⸻
