# Tasks (Now → Market)

This is the project’s **execution checklist** from “where we are now” to a **market-ready, supportable MVP** (consulting-led first, then repeatable product). It aligns with `ROADMAP_MVP.md`.

Guidelines:
- Keep this file as the **single source of truth** for “what’s next”.
- Prefer tasks that end with a **demoable outcome** or a **customer-facing deliverable**.
- If a task becomes “big”, split it into smaller checkboxes.

---

## Milestone A — Pilot-ready (first paying customers)

### A1) Onboarding package (repeatable)
- [ ] **Write “pilot onboarding checklist”** (install → verify → tune → handover) and include exact commands from `docs/QUICKSTART.md` + `docs/RUNBOOK.md`.
- [ ] **Create a “standard customer config template”** for:
  - `TARGET_NAMESPACES` (recommended practice)
  - severity threshold defaults
  - evidence bounds defaults
- [ ] **Define the wedge promise** (one sentence) and 3–5 “supported incident categories” for the pilot (start with restarts/CrashLoop with OOM, probes, image pull, config error).

### A2) Noise control (pilot experience)
- [ ] **Verify “one incident → one notification thread” in Slack** under a restart storm (no spam).
- [ ] **Define “meaningful change” rules** (when to update vs stay silent) and document them in `docs/NOTIFICATIONS.md`.
- [ ] **Confirm dedupe behavior** across `CrashLoopBackOff` ↔ restart transitions (no duplicate incidents).

### A3) Supportability (reduce your support load)
- [ ] **Finish `docs/RUNBOOK.md` review**: ensure commands match current manifests/overlays and include a minimal “support bundle” checklist (customer tickets).
- [ ] **Add a “known limitations” section** (what the MVP does not handle yet) to reduce expectation mismatch (link `docs/NON_GOALS.md`).

### A4) Demo quality (sales enablement)
- [ ] **Demo script**: 5–10 minute “live demo” runbook (deploy overlay → trigger demo → show `Incident` → show Slack message).
- [ ] **Screenshots**: capture 2–3 canonical Slack messages (OOM, image pull, probes) for future landing page / pitch deck.

---

## Milestone B — Product MVP (self-hosted + support subscription)

### B1) Install/upgrade discipline
- [ ] **Document “recommended production install”** path (non-`latest` images, namespace scoping, privacy mode options).
- [ ] **Add an “upgrade + rollback” section** to `docs/QUICKSTART.md` that links to `docs/RUNBOOK.md` (keep it short).
- [ ] **Publish a versioning policy** (how tags are cut, how upgrades should be performed): add to `docs/RELEASE.md` or `README.md`.

### B2) Reliability under load (bursty incidents)
- [ ] **Run a burst test** (many pods failing) and validate:
  - worker queue doesn’t fall over
  - API server not overwhelmed
  - incident processing time stays reasonable
- [ ] **Tune defaults** for `WORKER_MAX_CONCURRENT_RECONCILES` and evidence bounds based on the burst test.

### B3) Observability for operators
- [ ] **Document metrics that matter** (what to alert on) in `docs/RUNBOOK.md`:
  - incidents created/analyzed rate
  - AI call failures
  - notification failures
  - processing duration histograms
- [ ] **Add a minimal Prometheus scrape example** (ServiceMonitor or scrape config snippet) for `/metrics`.

### B4) “BYO AI key” story (enterprise-friendly MVP)
- [ ] **Document BYO key mode** clearly (OpenAI/Anthropic secrets, minimal permissions, how to rotate keys).
- [ ] **Document privacy mode** clearly: `AI_ENABLED=false` + NetworkPolicy options in `deploy/networkpolicies/`.

---

## Milestone C — Go-to-market assets (so you can sell it)

### C1) Messaging + offer
- [ ] **Write a 1-page “pilot offer”** (scope, outcomes, timeline, prerequisites, pricing range).
- [ ] **Write a 1-page “support subscription”** description (what’s included, SLA, upgrade cadence).
- [ ] **Define ICP + wedge** (platform/SRE teams running K8s; start with CrashLoop/OOM triage + Slack-first).

### C2) Proof and credibility
- [ ] **Case study template** (even anonymized): problem → setup → before/after (MTTR/noise) → screenshots.
- [ ] **Collect baseline metrics** during pilots (time-to-first-RCA, number of noisy alerts avoided, AI usage rate).

---

## Milestone D — “Ready to add SaaS later” preparation (do now, build later)

These tasks reduce future rewrite cost without committing to building SaaS yet.

- [ ] **Stabilize the “incident packet” contract** (version it and keep changes additive): `docs/EVIDENCE_PACKET.md`
- [ ] **Ensure redaction is test-covered** and documented (what patterns are scrubbed): `internal/ai/redact.go` + tests
- [ ] **Define what would be sent off-cluster** (metadata vs bounded excerpts) as a policy statement (doc-only for now)

---

## Completed (historical)

### Correctness fixes (done)
- [x] **Fix AI metadata provider name**: Remove the hardcoded provider `"vertex"` in `internal/worker/analyzer.go` and populate it from the configured provider (`openai` / `vertex` / `anthropic`). (Implemented via `AnalyzerConfig.AIProviderName` + `AnalyzerConfig.AIModel` in `cmd/worker/main.go` → `internal/worker/analyzer.go`.)
- [x] **Add retry logic for status updates (AI metadata)**: When saving `Incident.status` (especially after AI analysis), retry on optimistic-lock conflicts (`the object has been modified`). (Implemented in `internal/worker/analyzer.go` using `Status().Patch()` + conflict retry.)
- [x] **Add logging for AI metadata persistence**: Emit a log when AI metadata is successfully written to `Incident.status` (provider, model, confidence, incident name). (Implemented in `internal/worker/analyzer.go`.)
- [x] **Implement optimistic-lock handling for status updates**: Add a reusable helper (or use controller-runtime retry patterns) to `Get()` latest + `Status().Update()` with backoff. (Implemented as a status-patch helper in `internal/worker/analyzer.go`, plus controller-side conflict-safe patching in `internal/controller/incident_controller.go`.)
- [x] **Refresh incident before final status update**: Ensure the worker updates the latest `resourceVersion` before writing final status (reduce lost updates / conflicts). (Implemented by patching against the latest fetched object in the worker; controller uses the same pattern.)

### Optimization notes (partially done)
- [x] **Review Unknown classifications**: Investigate why many incidents end up as `Unknown` (false positives vs. insufficient evidence). Improve evidence collection/classifiers accordingly.
- [ ] **Review AI confidence thresholds**: Validate if default threshold (`0.8`) is appropriate for RCA; consider making it configurable and tuning based on results.
- [ ] **Add AI usage metrics**: Track cost/value signals (AI called count, AI success rate, confidence improvement rate, time spent, error rates).

