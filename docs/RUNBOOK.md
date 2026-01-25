# Runbook

Operational guidance for running the Kubernetes RCA operator in production-like environments.

## What this system does (operationally)

- The **controller** detects workload failures and creates/updates `Incident` resources.
- The **worker** collects bounded evidence, runs deterministic classifiers, optionally calls AI, updates `Incident.status`, and sends notifications.

References:
- Architecture: [ARCHITECTURE.MD](ARCHITECTURE.MD)
- Incident model: [INCIDENT_MODEL.md](INCIDENT_MODEL.md)
- Evidence contract: [EVIDENCE_PACKET.md](EVIDENCE_PACKET.md)
- Notifications: [NOTIFICATIONS.md](NOTIFICATIONS.md)
- Quickstart: [QUICKSTART.md](QUICKSTART.md)

---

## Components and endpoints

Both controller and worker expose:
- **Health**: `http://<pod>:8081/healthz`
- **Readiness**: `http://<pod>:8081/readyz`
- **Metrics**: `http://<pod>:8080/metrics`

Deploy manifests (default namespace):
- Controller: `deploy/controller/deployment.yaml`
- Worker: `deploy/worker/deployment.yaml`

---

## Day-0: Install verification (10 minutes)

### 1) Confirm CRD + workloads

```bash
kubectl get crd incidents.rca.cloudexp.io
kubectl get deploy -n default | grep kubernetes-rca
kubectl get pods -n default -l app=kubernetes-rca-controller
kubectl get pods -n default -l app=kubernetes-rca-worker
```

### 2) Confirm health/readiness

```bash
kubectl port-forward -n default deploy/kubernetes-rca-controller 8081:8081
curl -sf http://127.0.0.1:8081/readyz && echo
curl -sf http://127.0.0.1:8081/healthz && echo
```

Repeat for the worker:

```bash
kubectl port-forward -n default deploy/kubernetes-rca-worker 8082:8081
curl -sf http://127.0.0.1:8082/readyz && echo
curl -sf http://127.0.0.1:8082/healthz && echo
```

### 3) Confirm metrics are present

```bash
kubectl port-forward -n default deploy/kubernetes-rca-worker 8080:8080
curl -sf http://127.0.0.1:8080/metrics | egrep "incidents_|ai_|notifications_"
```

Expected families (examples):
- `incidents_created_total`
- `incidents_analyzed_total`
- `ai_calls_total{provider="..."}`
- `notifications_sent_total{notifier_type="..."}`

---

## Day-1: Validate the wedge end-to-end (demo)

Recommended baseline test is the OOM demo:
- Demo docs: `demo/README.md`

Quick flow:

```bash
kubectl apply -k examples/minimal-deterministic-only
kubectl apply -k demo/
kubectl get incidents -n demo-oom -w
```

Then inspect the produced incident:

```bash
kubectl get incident -n demo-oom <incident-name> -o yaml
```

If Slack is enabled, validate the Slack setup:
- [SLACK_SETUP.md](SLACK_SETUP.md)
- `../../examples/slack-enabled/`

---

## Normal operations

### Key configuration knobs

Baseline env defaults: `config/default.env.example`

Common production knobs:
- **Scope**
  - `TARGET_NAMESPACES` (controller + worker): limit to specific namespaces (recommended)
- **Dedupe**
  - `DEDUPE_WINDOW_SECONDS` (controller): restart storms update one Incident within this window
- **Evidence bounds**
  - `EVIDENCE_LOG_WINDOW_MINUTES`, `EVIDENCE_LOG_MAX_LINES`, `EVIDENCE_LOG_MAX_BYTES` (worker)
- **Worker throughput**
  - `WORKER_MAX_CONCURRENT_RECONCILES` (worker)
  - `WORKER_MAX_INCIDENT_AGE_SECONDS` (worker) to avoid processing very old pending incidents on startup
- **AI control**
  - `AI_ENABLED` (privacy mode when `false`)
  - `AI_PROVIDER`, `AI_MODEL`, `AI_CONFIDENCE_THRESHOLD`
- **Notifications**
  - `NOTIFIERS` (e.g. `slack`)
  - notifier-specific secret refs (e.g. Slack webhook secret variables)

### Capacity guidance (rule of thumb)

- If you see backlog/latency during incident bursts, first increase:
  - `WORKER_MAX_CONCURRENT_RECONCILES`
  - worker CPU/memory requests
- If the API server is getting hammered, reduce concurrency and tighten:
  - `TARGET_NAMESPACES`
  - evidence collection bounds (especially logs)

---

## Troubleshooting (common incidents)

### Symptom: No `Incident` resources created

Check controller logs:

```bash
kubectl logs -n default -l app=kubernetes-rca-controller --tail=200
```

Verify controller can watch pods and create incidents:

```bash
kubectl auth can-i watch pods --as=system:serviceaccount:default:kubernetes-rca-controller
kubectl auth can-i create incidents.rca.cloudexp.io --as=system:serviceaccount:default:kubernetes-rca-controller
```

Check namespace scoping:
- If `TARGET_NAMESPACES` is set, ensure the failing workload namespace is included.

### Symptom: `Incident` exists but stays `Pending`

Check worker logs:

```bash
kubectl logs -n default -l app=kubernetes-rca-worker --tail=300
```

Verify worker can read what it needs:

```bash
kubectl auth can-i get incidents.rca.cloudexp.io --as=system:serviceaccount:default:kubernetes-rca-worker
kubectl auth can-i patch incidents.rca.cloudexp.io/status --as=system:serviceaccount:default:kubernetes-rca-worker
kubectl auth can-i get pods/log --as=system:serviceaccount:default:kubernetes-rca-worker
kubectl auth can-i list events --as=system:serviceaccount:default:kubernetes-rca-worker
```

Also check:
- `WORKER_MAX_INCIDENT_AGE_SECONDS` (if the incident is older than the max age, the worker may skip it)

### Symptom: Incidents are `Analyzed` but notifications aren’t sent

Confirm notifier config on the worker:
- `NOTIFIERS` includes the notifier (e.g. `slack`)
- notifier enabled flag is set (e.g. `NOTIFIER_SLACK_ENABLED=true`)
- required secret exists (e.g. `slack-webhook`)

Inspect notification status on the incident:

```bash
kubectl get incident -n <ns> <name> -o jsonpath='{.status.notifications}' | jq
```

Confirm severity threshold isn’t filtering:
- If your deployment/overlay sets `SEVERITY_THRESHOLD=Warning`, **Info** incidents won’t notify.

### Symptom: AI calls failing (timeouts/403/credentials)

First decide if this should block you:
- Set `AI_ENABLED=false` to force deterministic-only mode (privacy mode).

Then validate provider-specific requirements:
- **Vertex**: Workload Identity configured and `GCP_PROJECT_ID`/`GCP_REGION` set
- **OpenAI/Anthropic**: secret exists and worker service account can read it

Validate secret wiring (example for OpenAI):

```bash
kubectl get secret -n default openai-api-key -o yaml
kubectl logs -n default -l app=kubernetes-rca-worker --tail=300 | egrep -i "ai|openai|anthropic|vertex|token|quota|permission|timeout"
```

NetworkPolicy is a common cause:
- Check `deploy/networkpolicies/*` overlays (AI egress may be blocked by design).

### Symptom: Evidence is missing (no logs/events)

This should be visible in the incident status (missing evidence flags) and worker logs.

Common causes:
- RBAC for `pods/log` or `events` not granted
- namespace scoping excludes the namespace
- log collection bounds too restrictive
- NetworkPolicy blocks Kubernetes API (less common; usually only external egress is restricted)

---

## Security / privacy operations

### “Privacy mode” (no AI egress)

- Set `AI_ENABLED=false` (worker). This ensures no external AI calls are made.
- Optionally enforce with NetworkPolicy: `deploy/networkpolicies/worker-egress-privacy-mode.yaml`

### Restrict egress

Use the provided NetworkPolicies:
- notifications-only: `deploy/networkpolicies/worker-egress-notifications-only.yaml`
- OpenAI/Anthropic only: `deploy/networkpolicies/worker-egress-openai-anthropic.yaml`
- Vertex only: `deploy/networkpolicies/worker-egress-vertex-only.yaml`

---

## Upgrade / rollback

### Safe upgrade checklist

1. **Pick a versioned image tag** (avoid `latest` in production).
2. Apply updated manifests/overlays (Kustomize) or patch images.
3. Watch rollouts:

```bash
kubectl rollout status -n default deploy/kubernetes-rca-controller
kubectl rollout status -n default deploy/kubernetes-rca-worker
```

4. Confirm health endpoints and metrics.
5. Validate with the demo workload (or a controlled canary namespace).

### Rollback

Rollback deployments:

```bash
kubectl rollout undo -n default deploy/kubernetes-rca-controller
kubectl rollout undo -n default deploy/kubernetes-rca-worker
```

---

## “Support bundle” checklist (copy/paste for customer tickets)

Collect the following and attach to the ticket. **Redact secrets**.

### Cluster + versions

```bash
kubectl version
kubectl cluster-info
kubectl get nodes -o wide
```

### Operator state

```bash
kubectl get crd incidents.rca.cloudexp.io
kubectl get deploy -n default | grep kubernetes-rca
kubectl get pods -n default -l app=kubernetes-rca-controller -o wide
kubectl get pods -n default -l app=kubernetes-rca-worker -o wide
```

### Logs

```bash
kubectl logs -n default -l app=kubernetes-rca-controller --tail=500
kubectl logs -n default -l app=kubernetes-rca-worker --tail=500
```

### Relevant incidents

```bash
kubectl get incidents --all-namespaces
kubectl get incident -n <incident-ns> <incident-name> -o yaml
```

### Configuration snapshot (env + manifests)

```bash
kubectl get deploy -n default kubernetes-rca-controller -o yaml
kubectl get deploy -n default kubernetes-rca-worker -o yaml
```

### RBAC + NetworkPolicy (if applicable)

```bash
kubectl get clusterrole,clusterrolebinding | grep kubernetes-rca
kubectl get networkpolicy --all-namespaces | egrep "kubernetes-rca|worker-egress|rca"
```

---

## FAQ

### Where is the “truth” stored?

In Kubernetes, as `Incident` custom resources (`incidents.rca.cloudexp.io`). The worker updates `Incident.status` with evidence summaries, classification, AI output (if enabled), and notification deliveries.

### Does this replace observability tooling?

No. It consumes Kubernetes signals and produces explanations; it does not replace metrics/logs/tracing backends. See [NON_GOALS.md](NON_GOALS.md).

