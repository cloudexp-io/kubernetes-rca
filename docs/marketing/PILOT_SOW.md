# Paid Pilot / Onboarding — Statement of Work (1 page)

This document describes the one-time onboarding engagement for the Kubernetes RCA operator (open source) and the success criteria for a paid pilot.

## Objective (definition of success)

Within the pilot window, we will achieve:

- The operator is installed and healthy (controller + worker).
- Monitoring is safely scoped to agreed namespaces (`TARGET_NAMESPACES`).
- Noise is tuned (dedupe + severity threshold) for the customer environment.
- Evidence collection is bounded and aligned to the customer’s privacy stance (log bounds + `AI_ENABLED` + NetworkPolicy).
- At least one **real RCA** is delivered:
  - Either **1–2 safe induced incidents** (e.g. demo OOM) plus **1 real incident** if available, or
  - If no real incident occurs, we deliver a validated end-to-end RCA using induced incidents and provide a readiness checklist for the first real incident.
- The customer has an operational handover: `docs/RUNBOOK.md` and a repeatable “support bundle” workflow.

## Scope (what we will do)

### 1) Install & verify

- Deploy controller + worker using an agreed overlay (deterministic-first; Slack-first if selected).
- Verify CRD, workloads, readiness/health, and metrics.

### 2) Configure for safe rollout

- **Namespace scoping**: set `TARGET_NAMESPACES` (controller + worker).
- **Noise tuning**:
  - tune `DEDUPE_WINDOW_SECONDS` to prevent restart storms from creating duplicate incidents
  - align severity threshold for notifications (avoid noisy Info-level alerts)
- **Evidence bounds tuning**:
  - tune `EVIDENCE_LOG_WINDOW_MINUTES`, `EVIDENCE_LOG_MAX_LINES`, `EVIDENCE_LOG_MAX_BYTES`
- **Privacy / AI stance**:
  - deterministic-only mode (`AI_ENABLED=false`) or AI-enabled (provider/model/threshold)
  - apply an egress stance via NetworkPolicy where applicable (`deploy/networkpolicies/`)

### 3) Prove value end-to-end

- Trigger and validate **1–2 safe induced incidents** (e.g. demo OOM) in an agreed namespace.
- If available, validate on **1 real incident** in the target namespaces.
- Confirm the `Incident.status` contains bounded evidence and classification output, and Slack thread delivery if enabled.

### 4) Handover & next steps

- Share operational docs: `docs/RUNBOOK.md` (and relevant notification/security docs).
- Confirm ownership: who rotates secrets, who changes scope, who decides AI policy, and upgrade cadence.
- Provide a concise “recommended settings” summary (exact env vars / overlays).

## Out of scope

- Building or operating the customer’s cluster or observability stack.
- Custom feature development during the pilot (can be quoted separately).
- Guaranteeing a real production incident occurs during the pilot window.

## Deliverables

- Working installation in the agreed cluster(s) and namespace(s).
- A tuned configuration for scope/noise/evidence bounds and privacy stance.
- At least one validated end-to-end incident analysis (induced and/or real).
- Operational handover (runbook + support bundle workflow).

## Customer responsibilities

- Provide cluster access sufficient to apply CRDs/RBAC/Deployments and view logs/events in agreed namespaces.
- Provide the list of target namespaces and confirm notification target (Slack recommended for pilots).
- If using Slack: provide a webhook secret (or allow creation in Kubernetes).
- If enabling AI: provide required credentials (e.g. Vertex Workload Identity or BYO API key secret) and approve egress stance.

## Timeline

Typical: **1–3 sessions** over **1–2 weeks**, depending on access windows and incident availability.

## Commercials

- **Price**: **€2k–€7k** (single cluster / a few namespaces)
- **Payment terms**: due upfront (unless otherwise agreed)

## Support handoff (post-pilot)

Ongoing help is available via monthly support subscriptions (see `docs/marketing/PRICING.md`).

