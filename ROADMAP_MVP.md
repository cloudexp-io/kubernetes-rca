# MVP Roadmap (Consulting → Product → SaaS)

This roadmap is a **high-level project path to a monetizable MVP**, grounded in the **current repo structure**. It’s designed to keep work oriented around customer outcomes, not just features.

## Current state (what already exists)

- **Controller/worker split (fast reconcile + async heavy work)**: `internal/controller/incident_controller.go`, `internal/worker/reconciler.go`
- **Incident CRD + lifecycle model**: `api/v1alpha1/incident_types.go`, `docs/INCIDENT_MODEL.md`, `deploy/crds/rca.aimarjs.io_incidents.yaml`
- **Evidence collection + bounded packet contract**: `internal/collectors/*`, `docs/EVIDENCE_PACKET.md`
- **Deterministic classifiers**: `internal/classifiers/deterministic/*` (OOM, node pressure, image pull, probes, etc.)
- **AI providers + redaction/validation/budgets**: `internal/ai/*`, `docs/AI_GUIDELINES.md`, `docs/PROMPT_TEMPLATES.md`
- **Notifications + routing + integrations**: `internal/notify/*`, `internal/integrations/*` (Slack, PagerDuty, Alertmanager), `docs/NOTIFICATIONS.md`
- **Deploy examples/overlays** (deterministic-only, Slack enabled, Vertex enabled): `examples/*`, `docs/QUICKSTART.md`
- **Network policies for egress/privacy**: `deploy/networkpolicies/*`
- **Demo workload** (OOM): `demo/*`
- **Task tracker** (implementation notes): `docs/TASKS.md`

## MVP wedge (commit to one)

**Default MVP wedge (recommended given current demo + classifiers):**
- **CrashLoopBackOff / restarts**, with a focus on **OOMKilled** and common kube-level failure reasons.

MVP success means:
- A workload fails → an `Incident` is created and analyzed → an engineer receives a **high-signal, deduplicated** notification with **evidence-backed** guidance and next steps.

## Product direction (business ladder)

- **Phase 1**: Consulting-led paid pilots (self-hosted in-cluster)
- **Phase 2**: Productized self-hosted + support subscription (repeatable onboarding)
- **Phase 3**: SaaS foothold (hosted incident history + optional AI orchestration)

## Roadmap rules (to avoid roadmap drift)

- **Deterministic first**: if Kubernetes facts are sufficient, skip AI.
- **Bounded evidence**: never ship “export all logs” as a default behavior.
- **Noise is a bug**: dedupe + routing + severity thresholds are MVP-critical.
- **Every milestone has exit criteria** (demo + acceptance checks).

---

## Phase 0 — “MVP definition & packaging baseline” (1–2 weeks)

### Goal
Make the project **installable, testable, and measurable** with a single wedge.

### Deliverables
- **MVP definition**: explicit “done” criteria + 3–5 canonical failure scenarios for the wedge (OOM, image pull, probes, config error).
- **Install path is repeatable**:
  - deterministic-only install: `examples/minimal-deterministic-only/`
  - Slack install: `examples/slack-enabled/`
  - AI install (Vertex/BYO): `examples/vertex-ai-enabled/` (+ future BYO secret overlay if needed)
- **Basic “operational contract” docs**:
  - what data is collected, bounded, and redacted: `docs/EVIDENCE_PACKET.md`
  - notification policy and routing: `docs/NOTIFICATIONS.md`
  - quickstart + demo steps: `docs/QUICKSTART.md`, `demo/README.md`

### Code areas touched (likely)
- Detection/dedupe logic: `internal/controller/incident_controller.go`
- Worker pipeline entrypoint: `internal/worker/reconciler.go`, `internal/worker/analyzer.go`
- Config defaults: `internal/config/config.go`, `config/default.env.example`
- Deploy manifests: `deploy/controller/*`, `deploy/worker/*`, `deploy/rbac/*`

### Exit criteria (demo)
- On a fresh cluster:
  - `kubectl apply -k examples/minimal-deterministic-only` works
  - `kubectl apply -k demo/` triggers an OOM incident
  - `kubectl get incident -n demo-oom -o yaml` shows evidence + deterministic classification

---

## Phase 1 — “Consulting MVP” (2–6 weeks, 1–3 paying pilots)

### Goal
Prove **real-world** value with low operational risk: reduce triage time and noise for a narrow set of incident types.

### Customer-facing offer (productized)
- **Implementation package**: install + tune + routing + first 2 incident RCAs + handover checklist
- **Support subscription**: upgrades, incident-assist, monthly tuning, SLA for response time

### Product work (what to harden)
- **Noise control**
  - enforce dedupe window + stable incident keys: `internal/controller/incident_controller.go`
  - notification dedupe and “meaningful change” logic: `internal/worker/notification_manager.go`, `internal/notify/routing.go`
- **Evidence quality**
  - ensure bounded logs/events are reliable and clearly annotated when missing: `internal/collectors/*`, `internal/worker/analyzer_missing_evidence_test.go`
- **Operational safety**
  - retry/backoff and conflict-safe status writes: `internal/worker/retry.go`, `internal/worker/analyzer.go`
  - defensive behavior when AI/unavailable: `internal/ai/errors.go`, `internal/worker/analyzer.go`
- **Slack-first UX**
  - concise, scannable messages + thread updates for changes/resolution: `internal/integrations/slack/notifier.go`
  - ensure resolution messaging is optional but consistent: controller/worker state transitions

### Exit criteria (pilot-ready)
- For a real customer incident, the system produces:
  - **1 incident thread per incident key** (no spam)
  - clear category + confidence + top evidence
  - explicit “missing evidence” flags when logs/metrics are unavailable
  - a resolution update when stable (if enabled)

---

## Phase 2 — “Product MVP (self-hosted + support)” (4–8 weeks)

### Goal
Turn Phase 1 learnings into a **repeatable product** that can be sold with a support plan.

### Deliverables
- **One-command onboarding**
  - stable install overlays and documented configuration knobs: `examples/*`, `docs/QUICKSTART.md`
- **Default policy is safe**
  - privacy mode documented and supported via network policies: `deploy/networkpolicies/*`
  - clear guidance for “no logs leaving cluster” vs “redacted excerpts allowed”
- **Supportability**
  - clear metrics for throughput/latency/errors: `internal/metrics/metrics.go`
  - diagnostics guidance in `docs/RUNBOOK.md` (export logs/events, incident YAML, versions)
- **Test coverage for the wedge**
  - deterministic classifiers + evidence collectors have regression tests for common failures: `internal/classifiers/deterministic/*_test.go`, `internal/collectors/*_test.go`

### Recommended “Definition of Done” for Product MVP
- Install docs cover:
  - deterministic-only (no egress)
  - notifications-only egress (Slack/PagerDuty)
  - AI egress (OpenAI/Anthropic/Vertex) via network policy overlays
- The operator is stable under bursty failure conditions (multiple pods restarting) without overwhelming the API server.

---

## Phase 3 — “SaaS foothold MVP” (6–12 weeks, convert early customers)

### Goal
Introduce a hosted control-plane that provides **persistent incident history + UI**, without forcing enterprises to ship raw data off-cluster.

### Note (alignment with `docs/NON_GOALS.md`)
The OSS operator remains **not** a long-term incident knowledge base. This phase represents an **optional commercial control-plane** that can store history/analytics off-cluster for customers who want it.

### Minimal SaaS scope (first sellable hosted add-on)
- **Incident history storage** (metadata + summaries; optionally bounded evidence)
- **Basic UI** (incidents list + detail)
- **Tenant + cluster identity** (token-based for MVP, rotate later)

### Data plane ↔ control plane boundary
- **Do** send: incident metadata, classification, hypothesis summaries, evidence references, redacted/bounded excerpts (optional).
- **Don’t** send by default: raw full logs, secrets, unbounded event streams.

### AI deployment models (sequence recommendation)
- **Start with BYO keys / in-cluster AI** (easier trust story), using:
  - providers already present: `internal/ai/*`
  - egress policies: `deploy/networkpolicies/worker-egress-openai-anthropic.yaml`, `worker-egress-vertex-only.yaml`, `worker-egress-privacy-mode.yaml`
- Add **SaaS-managed AI** only after:
  - the incident packet contract is versioned/stable
  - redaction is demonstrably safe (tests + documentation)

### Exit criteria (SaaS MVP)
- A customer can:
  - keep the operator in-cluster
  - see incident history in your hosted UI
  - receive Slack alerts with a link/identifier back to the hosted incident (or Kubernetes resource for self-hosted)

---

## Post-MVP expansion (only after wedge is “boring”)

- **Additional wedges**: rollout failures, dependency outages, DNS/networking, node-level incidents
- **Enterprise**: SSO/SAML, audit logs, private endpoints/VPN, region controls
- **Integrations**: Jira/ServiceNow, richer PagerDuty workflows, webhooks
- **Correlation**: multi-service “incident grouping” and timeline stitching

---

## Weekly operating cadence (to stay on roadmap)

- Maintain a single “next up” list in `docs/TASKS.md` for implementation items.
- Treat this file (`ROADMAP_MVP.md`) as **milestones and exit criteria**, not a granular task list.
- After each pilot/customer engagement:
  - promote repeated “custom requests” into configurable product features
  - reject or price highly anything that can’t become reusable

