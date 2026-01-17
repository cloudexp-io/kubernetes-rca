# AI-Assisted Root Cause Analysis Operator for Kubernetes

## Purpose

This project builds a Kubernetes operator that automatically explains why workloads fail, starting with pod restarts and crash loops.

The operator observes Kubernetes-native signals, gathers hard evidence, and produces a clear, human-readable root cause analysis (RCA) using AI — so engineers spend less time digging and more time fixing.

The goal is not to replace engineers, but to compress time-to-understanding during incidents.

⸻

## Problem We Are Solving

Kubernetes provides facts (events, statuses, logs) but not explanations.

When a pod restarts, engineers must manually:

- inspect pod status and exit codes
- search recent events
- correlate logs
- check resource limits
- remember common failure patterns

This process is slow, repetitive, and heavily dependent on individual experience.

⸻

## Our Solution

An event-driven Kubernetes operator that:

1. Detects workload failures (e.g. pod restarts, CrashLoopBackOff)
2. Collects objective evidence from Kubernetes
3. Performs deterministic classification when possible
4. Uses AI only when reasoning is required
5. Produces a structured RCA with confidence and next steps

All outputs are explainable, auditable, and stored as first-class Kubernetes resources.

⸻

## Core Principles

### Evidence First

AI never operates on raw intuition.

All conclusions must be traceable to Kubernetes evidence:

- pod status
- exit codes
- events
- config changes
- logs
- metrics (when available)

### Deterministic Before AI

If Kubernetes already explains the failure (e.g. OOMKilled, probe failure), the system should not call an LLM.

AI is reserved for:

- ambiguous failures
- multi-signal correlation
- log interpretation
- summarization and guidance

### Event-Driven, Not Streaming

The operator reacts to incidents.

It does not continuously analyze logs or metrics.

This keeps:

- cost predictable
- noise low
- architecture simple

### Explainability Over Cleverness

Every RCA must answer:

- What happened
- Why it likely happened
- How confident we are
- What to check or do next

If evidence is insufficient, the system must say so.

### Low Noise, High Signal

Repeated restarts of the same failure should be grouped.

One incident → one explanation → updates over time.

Alert fatigue is a failure.

### Enterprise-Ready by Design

- **Bring-Your-Own-Model Access**: Support multiple AI backends (Vertex, OpenAI, Anthropic) and allow customers to use their own API keys.

- **Pluggable Notifications**: Alerts must be routable to user-chosen destinations (Slack, PagerDuty, Alertmanager, etc.) via a consistent interface.

⸻

## Who This Is For

- SREs and Platform Engineers
- On-call engineers
- Teams operating Kubernetes at scale

This system is designed to integrate into existing observability and incident workflows.

⸻

## What Success Looks Like

- An engineer understands the likely root cause within 30 seconds
- Common failures no longer require manual investigation
- Incident explanations are consistent across the team
- MTTR is reduced without adding operational burden

⸻

## What This Is NOT

This project is intentionally not:

- a full SIEM
- a log aggregation system
- a generic AI observability platform
- an auto-remediation or self-healing system (for now)
- a replacement for Prometheus, Loki, or Alertmanager

It complements existing tooling — it does not replace it.

⸻

## Scope (Initial)

- Pod restarts and CrashLoopBackOff detection
- Deployment and StatefulSet workloads
- Kubernetes events, pod status, and logs
- AI-generated RCA summaries
- Configurable AI provider + credentials (BYO key)
- Configurable notification provider(s)
- Slack / Alertmanager integrations
- All findings stored as Kubernetes resources

⸻

## Long-Term Vision

This operator becomes the reasoning layer of Kubernetes operations:

- richer incident timelines
- cross-service correlation
- trend detection
- eventually: safe, opt-in remediation suggestions

But it always remains:

explainable, evidence-based, and operator-friendly.

⸻

## One-Sentence Summary

An AI-powered Kubernetes operator that explains why workloads fail — using evidence, not guesswork.
