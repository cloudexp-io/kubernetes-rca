# Pilot Onboarding Checklist

This is the **repeatable onboarding playbook** for paid pilots: install → verify → prove value → tune → handover.

It intentionally uses the **same commands** as:
- `docs/QUICKSTART.md`
- `docs/RUNBOOK.md`
- `docs/SLACK_SETUP.md` (Slack specifics)

---

## Goal (definition of success)

Within 30–60 minutes, achieve:
- The operator is installed and healthy (controller + worker).
- At least one incident is created and analyzed (`Incident.status` populated).
- If Slack is enabled, at least one Slack notification is delivered.
- Target namespaces + evidence bounds are tuned for the customer environment.
- The customer has the runbook and knows how to collect a “support bundle”.

---

## Prerequisites (customer confirms)

- [ ] Kubernetes cluster v1.19+
- [ ] `kubectl` access with permission to create CRDs/RBAC/Deployments in the chosen namespace(s)
- [ ] Chosen target namespaces for monitoring (recommended): `<comma-separated list>`
- [ ] Notification target decision:
  - [ ] Slack (recommended for pilots)
  - [ ] PagerDuty / Alertmanager (optional)
- [ ] AI mode decision:
  - [ ] Deterministic-only (recommended first install)
  - [ ] Vertex AI (Workload Identity)
  - [ ] OpenAI/Anthropic (BYO API key in Kubernetes Secret)

---

## 1) Install

### Option 1 (recommended): Minimal deterministic-only

- [ ] Deploy:

```bash
kubectl apply -k examples/minimal-deterministic-only
```

### Option 2: Slack enabled (deterministic by default)

- [ ] Create Slack webhook secret:

```bash
kubectl create secret generic slack-webhook \
  --from-literal=webhook-url='https://hooks.slack.com/services/YOUR/WEBHOOK/URL' \
  --namespace default
```

- [ ] Deploy:

```bash
kubectl apply -k examples/slack-enabled
```

### Option 3: Vertex AI enabled

- [ ] Deploy:

```bash
kubectl apply -k examples/vertex-ai-enabled
```

> Notes:
> - Vertex requires Workload Identity configuration (see `docs/QUICKSTART.md` / `examples/vertex-ai-enabled/README.md`).
> - You can combine AI + Slack by starting from the Vertex overlay and adding the Slack env vars (pilot customization).

---

## 2) Verify installation (health, pods, CRD)

### 2.1 CRD exists

```bash
kubectl get crd incidents.rca.aimarjs.io
```

### 2.2 Controller + worker pods running

```bash
kubectl get pods -n default -l app=kubernetes-rca-controller
kubectl get pods -n default -l app=kubernetes-rca-worker
```

### 2.3 Readiness/health endpoints

Controller:

```bash
kubectl port-forward -n default deploy/kubernetes-rca-controller 8081:8081
curl -sf http://127.0.0.1:8081/readyz && echo
curl -sf http://127.0.0.1:8081/healthz && echo
```

Worker:

```bash
kubectl port-forward -n default deploy/kubernetes-rca-worker 8082:8081
curl -sf http://127.0.0.1:8082/readyz && echo
curl -sf http://127.0.0.1:8082/healthz && echo
```

### 2.4 Metrics endpoint (sanity)

```bash
kubectl port-forward -n default deploy/kubernetes-rca-worker 8080:8080
curl -sf http://127.0.0.1:8080/metrics | egrep "incidents_|ai_|notifications_"
```

---

## 3) Prove end-to-end value (trigger the demo incident)

### 3.1 Deploy the demo workload

```bash
kubectl apply -k demo/
```

### 3.2 Watch incidents

```bash
kubectl get incidents -n demo-oom -w
```

### 3.3 Inspect an incident

```bash
kubectl get incident -n demo-oom <incident-name> -o yaml
```

Expected: the incident progresses through `Pending` → `CollectingEvidence` → `Analyzed` (and `Notified` if notifiers are enabled).

If Slack is enabled, confirm a Slack message arrived (see `docs/SLACK_SETUP.md`).

---

## 4) Tune for the customer (minimum viable “production-ready”)

### 4.1 Scope (recommended)

- [ ] Set `TARGET_NAMESPACES` for controller and worker (limit monitoring to relevant namespaces).

### 4.2 Dedupe defaults

- [ ] Confirm `DEDUPE_WINDOW_SECONDS` (controller). Default is typically `3600` (1h).
- [ ] Confirm behavior: repeated restarts update the **same** incident (no duplicates).

### 4.3 Evidence bounds (cost + privacy + reliability)

- [ ] Confirm log bounds on worker:
  - `EVIDENCE_LOG_WINDOW_MINUTES`
  - `EVIDENCE_LOG_MAX_LINES`
  - `EVIDENCE_LOG_MAX_BYTES`

### 4.4 AI policy

- [ ] If the customer wants **no external AI egress**:
  - set `AI_ENABLED=false`
  - (optional) apply privacy NetworkPolicy: `deploy/networkpolicies/worker-egress-privacy-mode.yaml`
- [ ] If AI is enabled:
  - confirm `AI_PROVIDER`, `AI_MODEL`, `AI_CONFIDENCE_THRESHOLD`
  - confirm credential source (Vertex Workload Identity or BYO Secret)

### 4.5 Notifications policy

- [ ] Confirm minimum severity threshold (e.g. `Warning`) and ensure this matches customer expectations.
- [ ] Confirm “one incident → one thread” behavior in Slack.

### 4.6 Network policy stance (if the cluster enforces NetworkPolicy)

- [ ] Decide and apply the appropriate egress policy from `deploy/networkpolicies/`:
  - notifications-only
  - provider-only (Vertex / OpenAI+Anthropic)
  - privacy mode

---

## 5) Handover (customer operations)

- [ ] Share these docs:
  - `docs/RUNBOOK.md` (operations + troubleshooting)
  - `docs/NOTIFICATIONS.md` (notification behavior/policy)
  - `docs/NON_GOALS.md` (expectation setting)
- [ ] Confirm ownership:
  - who rotates secrets (Slack, AI keys)
  - who changes namespace scope
  - who decides AI policy / egress policy
  - upgrade cadence (pin tags vs `latest`)

### 5.1 Support bundle (for tickets)

Use the “Support bundle” section in `docs/RUNBOOK.md`. Quick pointers:

```bash
kubectl get incidents --all-namespaces
kubectl logs -n default -l app=kubernetes-rca-controller --tail=500
kubectl logs -n default -l app=kubernetes-rca-worker --tail=500
```

---

## 6) Pilot follow-up (recommended)

- [ ] Schedule a review after the first real incident.
- [ ] Capture:
  - one “before vs after” story (time-to-understanding, noise reduced)
  - 1–2 screenshots of the incident output / Slack notification
  - a short list of the top 3 improvements requested (to feed `docs/TASKS.md`)

