# Quick Start Guide

This guide provides step-by-step instructions to deploy the Kubernetes RCA operator with common configurations.

## Prerequisites

- **Kubernetes cluster** (v1.19 or later)
- **kubectl** configured to access your cluster
- **kustomize** v3.8.0+ (included in kubectl 1.14+)
- **RBAC permissions** to create ClusterRoles, ClusterRoleBindings, CRDs, and Deployments

---

## Operations (read this before production use)

- **Runbook**: See [Runbook](RUNBOOK.md) for health checks, troubleshooting, upgrades, and a support bundle checklist.
- **RBAC**: See [RBAC documentation](../../deploy/rbac/RBAC.md) for the permission model.
- **Network policies / privacy mode**: See `../../deploy/networkpolicies/` if you need to restrict egress (Slack-only, AI-only, privacy mode).

---

## Quick Start Options

### Option 1: Minimal Deterministic-Only (Recommended for First Deployment)

This configuration runs without AI features, using only deterministic classifiers. Perfect for testing or environments where AI is not available.

**Deploy:**

```bash
kubectl apply -k examples/minimal-deterministic-only
```

**What's Included:**
- Controller and Worker deployments
- RBAC resources
- CRDs
- AI disabled (deterministic classification only)
- No external API dependencies

**Expected Output:**

```bash
# Check CRDs
kubectl get crd incidents.rca.cloudexp.io

# Check controller
kubectl get pods -l app=kubernetes-rca-controller
# Expected: NAME READY STATUS RESTARTS AGE
#           kubernetes-rca-controller-xxxxx 1/1 Running 0 10s

# Check worker
kubectl get pods -l app=kubernetes-rca-worker
# Expected: NAME READY STATUS RESTARTS AGE
#           kubernetes-rca-worker-xxxxx 1/1 Running 0 10s

# Check logs (no errors)
kubectl logs -l app=kubernetes-rca-worker --tail=20
# Expected: No AI-related errors, worker ready
```

**Verification:**

1. Deploy a test workload that crashes:
   ```bash
   kubectl apply -f demo/workload/deployment.yaml
   ```

2. Watch for incidents:
   ```bash
   kubectl get incidents --all-namespaces -w
   ```

3. Check incident details:
   ```bash
   kubectl get incident <incident-name> -n <namespace> -o yaml
   ```

**Troubleshooting:**

| Issue | Solution |
|-------|----------|
| Controller not starting | Check RBAC permissions: `kubectl auth can-i create incidents --as=system:serviceaccount:default:kubernetes-rca-controller` |
| Worker not processing incidents | Check worker logs: `kubectl logs -l app=kubernetes-rca-worker` |
| No incidents detected | Verify controller is watching the namespace: `kubectl logs -l app=kubernetes-rca-controller \| grep namespace` |
| Pods in ImagePullBackOff | Verify image exists: `kubectl describe pod <pod-name>` |

---

### Option 2: Vertex AI Enabled

This configuration enables AI-assisted analysis using Google Cloud Vertex AI (requires GCP Workload Identity).

**Prerequisites:**
- GKE cluster with Workload Identity enabled
- GCP project with Vertex AI API enabled
- Service account with Vertex AI permissions
- Service account annotation for Workload Identity

**Configure:**

1. Set your GCP project ID in `examples/vertex-ai-enabled/kustomization.yaml`:
   ```yaml
   patches:
     - patch: |-
         - op: replace
           path: /spec/template/spec/containers/0/env/5/value
           value: "your-gcp-project-id"
   ```

2. Ensure Workload Identity is configured (GKE):
   ```bash
   # Annotate the service account
   kubectl annotate serviceaccount kubernetes-rca-worker \
     --namespace default \
     iam.gke.io/gcp-service-account=YOUR_GSA@YOUR_PROJECT.iam.gserviceaccount.com
   ```

**Deploy:**

```bash
kubectl apply -k examples/vertex-ai-enabled
```

**What's Included:**
- Controller and Worker deployments
- RBAC resources
- CRDs
- AI enabled with Vertex AI provider
- GCP project configuration
- Default model: `claude-3-5-sonnet@20241022`

**Expected Output:**

```bash
# Check worker logs for AI initialization
kubectl logs -l app=kubernetes-rca-worker --tail=30
# Expected: "AI provider initialized" with provider=vertex, model=claude-3-5-sonnet@20241022

# Check worker pod status
kubectl get pods -l app=kubernetes-rca-worker
# Expected: READY 1/1, STATUS Running

# Process an incident and check AI was used
kubectl get incident <incident-name> -o yaml | grep -A 5 "classification:"
# Expected: Classification with AI-generated summary
```

**Verification:**

1. Create a test incident or wait for one to be detected
2. Check incident status for AI analysis:
   ```bash
   kubectl get incident <incident-name> -o jsonpath='{.status.classification}'
   ```
3. Check worker logs for AI calls:
   ```bash
   kubectl logs -l app=kubernetes-rca-worker | grep -i "ai\|vertex"
   ```

**Troubleshooting:**

| Issue | Solution |
|-------|----------|
| Worker fails to start: "GCP_PROJECT_ID is required" | Set GCP_PROJECT_ID in kustomization.yaml patch |
| "Permission denied" or "authentication failed" | Verify Workload Identity: `kubectl get sa kubernetes-rca-worker -o yaml \| grep iam.gke.io` |
| "Vertex AI API not enabled" | Enable Vertex AI API: `gcloud services enable aiplatform.googleapis.com` |
| AI calls failing | Check GCP service account has "Vertex AI User" role |
| Worker logs show AI errors | Check project ID, region, and service account permissions |

---

### Option 3: Slack Enabled

This configuration enables Slack notifications when incidents are analyzed.

**Prerequisites:**
- Slack workspace with webhook URL
- Secret containing Slack webhook URL

**Configure:**

1. Create a Slack webhook URL:
   - Go to https://api.slack.com/apps
   - Create a new app or select existing
   - Enable Incoming Webhooks
   - Create a webhook for your channel
   - Copy the webhook URL

2. Create Kubernetes Secret:
   ```bash
   kubectl create secret generic slack-webhook \
     --from-literal=webhook-url='https://hooks.slack.com/services/YOUR/WEBHOOK/URL' \
     --namespace default
   ```

3. (Optional) Update the secret name in `examples/slack-enabled/kustomization.yaml` if using a different name.

**Deploy:**

```bash
kubectl apply -k examples/slack-enabled
```

**What's Included:**
- Controller and Worker deployments
- RBAC resources
- CRDs
- Slack notifier enabled
- Notifiers configuration (`NOTIFIERS=slack`)
- Slack webhook secret reference

**Expected Output:**

```bash
# Check worker logs for notifier initialization
kubectl logs -l app=kubernetes-rca-worker --tail=30
# Expected: "Slack notifier enabled" or similar configuration logs

# Check secret exists
kubectl get secret slack-webhook
# Expected: NAME TYPE DATA AGE
#           slack-webhook Opaque 1 10s

# Trigger an incident and check Slack channel for notification
# Expected: Slack message with incident details, root cause, and severity
```

**Verification:**

1. Create or wait for an incident to be analyzed
2. Check incident status for notification delivery:
   ```bash
   kubectl get incident <incident-name> -o jsonpath='{.status.notifications}'
   # Expected: Array with slack notification entries
   ```
3. Check worker logs for notification attempts:
   ```bash
   kubectl logs -l app=kubernetes-rca-worker | grep -i "slack\|notification"
   ```
4. Verify notification in Slack channel

**Troubleshooting:**

| Issue | Solution |
|-------|----------|
| Worker fails: "Slack webhook URL not configured" | Verify secret exists: `kubectl get secret slack-webhook` |
| Secret not found | Create secret: `kubectl create secret generic slack-webhook --from-literal=webhook-url='<url>'` |
| "403 Forbidden" from Slack | Verify webhook URL is correct and not expired |
| Notifications not sending | Check worker logs for errors: `kubectl logs -l app=kubernetes-rca-worker` |
| Webhook URL format invalid | Ensure URL starts with `https://hooks.slack.com/services/` |
| No notifications for low-severity incidents | Check `SEVERITY_THRESHOLD` setting (default: Warning) |

---

## Common Operations

### View All Incidents

```bash
kubectl get incidents --all-namespaces
```

### Get Incident Details

```bash
kubectl get incident <incident-name> -n <namespace> -o yaml
```

### Check Controller Logs

```bash
kubectl logs -l app=kubernetes-rca-controller -f
```

### Check Worker Logs

```bash
kubectl logs -l app=kubernetes-rca-worker -f
```

### Delete an Incident

```bash
kubectl delete incident <incident-name> -n <namespace>
```

### Update Configuration

To update configuration, edit the kustomization.yaml in your chosen overlay and reapply:

```bash
kubectl apply -k examples/<your-overlay>
```

---

## Next Steps

- **Learn more**: See [Architecture](ARCHITECTURE.MD) for system design
- **Configure AI**: See [AI Guidelines](AI_GUIDELINES.md) for AI configuration options
- **Setup Notifications**: See [Notifications](NOTIFICATIONS.md) for notification configuration
- **Troubleshoot**: See [Runbook](RUNBOOK.md) for operational procedures
- **Deploy Demo**: See [demo/README.md](../../demo/README.md) for OOM demo workload

---

## Uninstall

To remove the operator:

```bash
# Delete using the same overlay you deployed with
kubectl delete -k examples/<your-overlay>

# Or delete components individually
kubectl delete deployment kubernetes-rca-controller kubernetes-rca-worker
kubectl delete -f deploy/rbac/
kubectl delete -f deploy/crds/rca.cloudexp.io_incidents.yaml
```

> **Warning**: Deleting CRDs will delete all Incident custom resources. Export important data first if needed.
