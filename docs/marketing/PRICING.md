# Pricing (OSS + Support)

The Kubernetes RCA operator is **open source**. You pay for **time-to-value** and **reliable operations** via onboarding and support.

## Who this is for

- **Startups**: you want “working in our cluster, in Slack, with sane noise levels” without weeks of internal integration work.
- **Scaleups**: you have real on-call pain and need fast iteration on scope, routing, and evidence bounds.

## What you get (the outcome)

- **Reduce time-to-understanding** during Kubernetes incidents with **evidence-backed** incident summaries.
- **Slack-first triage** (deduped threads) so on-call stays where they already work.
- **Low-risk rollout**: deterministic-first; optional AI that is **bounded**, **configurable**, and can be disabled (`AI_ENABLED=false`) with **privacy NetworkPolicy** enforcement.

---

## One-time: Paid Pilot / Onboarding

**Goal**: “Working in your cluster + tuned + first real RCA delivered.”

**Typical delivery time**: 1–3 sessions over 1–2 weeks (depending on access windows and incident availability).

### Includes

- **Install & verification**
  - Deploy controller + worker and confirm health/readiness.
  - Baseline wedge: deterministic-first, Slack-first.
- **Scope**
  - Set `TARGET_NAMESPACES` (controller + worker) to safely limit monitoring.
- **Noise tuning**
  - Tune `DEDUPE_WINDOW_SECONDS` (restart storms become one evolving `Incident`).
  - Align severity threshold with expectations (avoid noisy Info-level notifications).
- **Evidence bounds & privacy stance**
  - Tune worker evidence controls: `EVIDENCE_LOG_WINDOW_MINUTES`, `EVIDENCE_LOG_MAX_LINES`, `EVIDENCE_LOG_MAX_BYTES`.
  - Decide AI policy: deterministic-only or AI-enabled (`AI_ENABLED`, provider/model/threshold).
  - Apply an appropriate egress stance using `deploy/networkpolicies/` (privacy mode / notifications-only / provider-only).
- **Validation**
  - Validate on **1–2 safe induced incidents** (e.g. demo OOM).
  - If available, validate on **1 real incident** in a target namespace.
- **Handover**
  - Operational handover using `docs/RUNBOOK.md`.
  - Support bundle workflow (“copy/paste” commands from the runbook).
  - A short “what to change next” list (exact env vars / overlays).

### Price

**€2k–€7k** (single cluster / a few namespaces).

---

## Monthly: Support Subscription

Both tiers are **month-to-month** and assume you run your own cluster(s). If you want us to operate upgrades end-to-end, choose Standard.

### Starter Support (async)

**Best for**: 1–3 clusters, small team, wants “answers + guidance”.

- **Support channel**: email or Slack connect
- **Help**: best-effort troubleshooting (operator, RBAC, evidence gaps, notification wiring)
- **Monthly tuning session**: 30–60 minutes (scope, dedupe, severity, evidence bounds)
- **Upgrade guidance**: you apply changes; we tell you exactly what to apply and what to watch
- **SLA**: 1 business day response time

**Price**: **€300–€900 / month**

### Standard Support (hands-on)

**Best for**: scaleups with real on-call pain, wants “make it work and keep it working”.

Everything in Starter, plus:

- **Upgrades performed by us** (or live-assisted), including a rollback plan
- **Incident-assist**: help interpret evidence, refine deterministic rules/routing, reduce recurring noise
- **Quarterly reliability review**: recurring incident patterns + recommended actions
- **SLA**: same-day (e.g. 8 business hours)

**Price**: **€1.5k–€4k / month**

---

## Add-ons (optional)

Simple upsells that don’t change the core product:

- **Extra clusters**: fixed **€/cluster/month**
- **PagerDuty integration setup**: one-time
- **Security review** (egress + secrets + RBAC): one-time
- **Custom routing rules / playbooks**: one-time

---

## What we typically ask you for

- A short list of **target namespaces** to monitor (recommended for pilots).
- A decision on **notification target** (Slack recommended first).
- A decision on **AI policy** (deterministic-only first install is common).
- Cluster access to apply manifests (CRDs/RBAC/Deployments in the chosen namespace).

For operational expectations and troubleshooting, see `docs/RUNBOOK.md`.

