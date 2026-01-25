# NetworkPolicy Configuration

This directory contains NetworkPolicy manifests for controlling egress traffic from the Kubernetes RCA worker pods.

## Overview

The Kubernetes RCA worker requires egress access to external services for:
- **AI Providers**: Vertex AI, OpenAI, or Anthropic (for AI-assisted root cause analysis)
- **Notifications**: Slack, PagerDuty, or Alertmanager (for incident notifications)

NetworkPolicies allow you to restrict egress traffic to only the required endpoints, enhancing security and compliance.

## Privacy Mode

**Privacy mode** disables all AI egress entirely by setting `AI_ENABLED=false` in the worker deployment. When privacy mode is enabled:

- No AI provider endpoints are contacted
- All analysis is performed using deterministic classifiers only
- No sensitive data is sent to external AI services
- Only notification endpoints (if configured) are accessed

To enable privacy mode, set the following environment variable in your worker deployment:

```yaml
env:
  - name: AI_ENABLED
    value: "false"
```

When `AI_ENABLED=false`, you can use the **privacy mode** NetworkPolicy that blocks all AI egress while still allowing notifications.

## NetworkPolicy Files

### `worker-egress-allow-all.yaml`

Allows egress to all AI provider endpoints and notification services. Use this when:
- AI is enabled (`AI_ENABLED=true`)
- All notification integrations are configured
- Maximum flexibility is required

**Allowed Destinations:**
- Vertex AI endpoints (region-specific, e.g., `us-central1-aiplatform.googleapis.com`)
- OpenAI (`api.openai.com`)
- Anthropic (`api.anthropic.com`)
- Slack (`hooks.slack.com`)
- PagerDuty (`events.pagerduty.com`)
- Alertmanager (configurable, typically cluster-internal or external webhook URL)

### `worker-egress-privacy-mode.yaml`

**Privacy mode** - Blocks all AI provider egress while allowing notifications. Use this when:
- `AI_ENABLED=false` is set in the worker deployment
- Only deterministic analysis is used
- Notification integrations are configured
- Maximum privacy/security is required

**Allowed Destinations:**
- Slack (`hooks.slack.com`)
- PagerDuty (`events.pagerduty.com`)
- Alertmanager (configurable webhook URL)
- DNS (required for service discovery)
- Kubernetes API server (for cluster operations)

**Blocked:**
- All AI provider endpoints

### `worker-egress-notifications-only.yaml`

Allows only notification endpoints (no AI providers). Use this when:
- AI is disabled or you want to ensure no AI egress
- Only Slack, PagerDuty, or Alertmanager notifications are needed

**Allowed Destinations:**
- Slack (`hooks.slack.com`)
- PagerDuty (`events.pagerduty.com`)
- Alertmanager (configurable webhook URL)
- DNS and Kubernetes API server

### `worker-egress-vertex-only.yaml`

Allows only Vertex AI and notification endpoints. Use this when:
- `AI_PROVIDER=vertex` is configured
- Using GCP Workload Identity (no API keys needed)
- Want to restrict to a single AI provider

**Note:** Update the `GCP_REGION` CIDR or endpoint name if using a different region than `us-central1`.

### `worker-egress-openai-anthropic.yaml`

Allows OpenAI/Anthropic and notification endpoints. Use this when:
- `AI_PROVIDER=openai` or `AI_PROVIDER=anthropic` is configured
- Using API keys stored in Kubernetes Secrets

**Allowed AI Destinations:**
- OpenAI (`api.openai.com`)
- Anthropic (`api.anthropic.com`)

## Deployment

### Step 1: Select Appropriate NetworkPolicy

Choose the NetworkPolicy that matches your configuration:

- **AI enabled + all providers**: `worker-egress-allow-all.yaml`
- **AI disabled (privacy mode)**: `worker-egress-privacy-mode.yaml`
- **Notifications only**: `worker-egress-notifications-only.yaml`
- **Vertex AI only**: `worker-egress-vertex-only.yaml`
- **OpenAI/Anthropic only**: `worker-egress-openai-anthropic.yaml`

### Step 2: Update Namespace and Labels

NetworkPolicies are namespace-scoped. Update the `namespace` and `podSelector` in your chosen NetworkPolicy to match your deployment:

```yaml
metadata:
  name: kubernetes-rca-worker-egress
  namespace: default  # Change to your namespace if different
spec:
  podSelector:
    matchLabels:
      app: kubernetes-rca-worker  # Must match your worker pod labels
```

### Step 3: Configure Region-Specific Endpoints

For Vertex AI policies, update the region-specific endpoints based on your `GCP_REGION`:

- `us-central1`: `us-central1-aiplatform.googleapis.com`
- `us-east1`: `us-east1-aiplatform.googleapis.com`
- `us-west1`: `us-west1-aiplatform.googleapis.com`
- `europe-west1`: `europe-west1-aiplatform.googleapis.com`
- `asia-east1`: `asia-east1-aiplatform.googleapis.com`

See [Google Cloud Vertex AI regions](https://cloud.google.com/vertex-ai/docs/general/locations) for the complete list.

### Step 4: Configure Alertmanager Endpoint

If using Alertmanager, update the Alertmanager endpoint in your NetworkPolicy. Alertmanager can be:

- **Cluster-internal**: `alertmanager.alertmanager.svc.cluster.local` (use Service DNS)
- **External webhook**: Your external Alertmanager URL (update IP/CIDR accordingly)

For cluster-internal Alertmanager, you may not need explicit egress rules if using cluster DNS.

### Step 5: Apply NetworkPolicy

```bash
# Apply the selected NetworkPolicy
kubectl apply -f deploy/networkpolicies/worker-egress-privacy-mode.yaml

# Verify NetworkPolicy is applied
kubectl get networkpolicy -n default

# Check NetworkPolicy details
kubectl describe networkpolicy kubernetes-rca-worker-egress -n default
```

### Step 6: Test Egress Connectivity

After applying the NetworkPolicy, test egress connectivity:

```bash
# Test DNS resolution
kubectl exec -n default -it $(kubectl get pod -n default -l app=kubernetes-rca-worker -o jsonpath='{.items[0].metadata.name}') -- nslookup hooks.slack.com

# Test HTTP connectivity (if AI is enabled)
kubectl exec -n default -it $(kubectl get pod -n default -l app=kubernetes-rca-worker -o jsonpath='{.items[0].metadata.name}') -- curl -I https://api.openai.com
```

## AI Provider Endpoints

### Vertex AI

Vertex AI uses region-specific endpoints:
- Format: `{region}-aiplatform.googleapis.com`
- Default region: `us-central1`
- Port: `443` (HTTPS)

Common regions:
- `us-central1-aiplatform.googleapis.com`
- `us-east1-aiplatform.googleapis.com`
- `europe-west1-aiplatform.googleapis.com`
- `asia-east1-aiplatform.googleapis.com`

### OpenAI

- Domain: `api.openai.com`
- Port: `443` (HTTPS)
- Uses API keys stored in Kubernetes Secrets

### Anthropic

- Domain: `api.anthropic.com`
- Port: `443` (HTTPS)
- Uses API keys stored in Kubernetes Secrets

## Notification Endpoints

### Slack

- Domain: `hooks.slack.com`
- Port: `443` (HTTPS)
- Webhook URL format: `https://hooks.slack.com/services/{team}/{channel}/{token}`

### PagerDuty

- Domain: `events.pagerduty.com`
- Port: `443` (HTTPS)
- API endpoint: `https://events.pagerduty.com/v2/enqueue`

### Alertmanager

- **Cluster-internal**: Service DNS name (e.g., `alertmanager.alertmanager.svc.cluster.local`)
- **External**: Your Alertmanager webhook URL (configure in NetworkPolicy)

Default Alertmanager webhook path: `/api/v1/alerts`

## NetworkPolicy Selector Matching

The NetworkPolicy `podSelector` must match the labels on your worker pods. Verify your pod labels:

```bash
# Check worker pod labels
kubectl get pods -n default -l app=kubernetes-rca-worker --show-labels
```

The NetworkPolicies in this directory use `app: kubernetes-rca-worker` by default. Update if your labels differ.

## Troubleshooting

### NetworkPolicy Not Applied

**Check NetworkPolicy exists:**
```bash
kubectl get networkpolicy -n <namespace>
```

**Check pod labels match selector:**
```bash
kubectl get pods -n <namespace> -l app=kubernetes-rca-worker --show-labels
```

### Egress Blocked After Applying NetworkPolicy

**Check NetworkPolicy details:**
```bash
kubectl describe networkpolicy <networkpolicy-name> -n <namespace>
```

**Verify allowed CIDRs/domains:**
- Ensure all required endpoints are listed in `to` rules
- Check DNS resolution is allowed (port 53 UDP/TCP)

**Test connectivity:**
```bash
# From within the pod (after exec)
curl -v https://api.openai.com
nslookup hooks.slack.com
```

### AI Calls Failing

**Verify AI_ENABLED setting:**
```bash
kubectl get deployment kubernetes-rca-worker -n <namespace> -o yaml | grep AI_ENABLED
```

**Check NetworkPolicy allows AI provider:**
- Vertex AI: Verify region-specific endpoint is allowed
- OpenAI: Verify `api.openai.com` is allowed
- Anthropic: Verify `api.anthropic.com` is allowed

**Check worker logs:**
```bash
kubectl logs -n <namespace> -l app=kubernetes-rca-worker | grep -i "ai\|error\|failed"
```

### Privacy Mode Not Working

**Verify AI_ENABLED is false:**
```bash
kubectl get deployment kubernetes-rca-worker -n <namespace> -o jsonpath='{.spec.template.spec.containers[0].env[?(@.name=="AI_ENABLED")].value}'
```

**Apply privacy mode NetworkPolicy:**
```bash
kubectl apply -f deploy/networkpolicies/worker-egress-privacy-mode.yaml
```

**Verify no AI endpoints are allowed:**
```bash
kubectl describe networkpolicy kubernetes-rca-worker-egress -n <namespace>
```

## Best Practices

1. **Use Privacy Mode for Sensitive Environments**: Set `AI_ENABLED=false` and use `worker-egress-privacy-mode.yaml` for maximum privacy.

2. **Restrict to Required Providers**: Use provider-specific NetworkPolicies (e.g., `worker-egress-vertex-only.yaml`) instead of allowing all providers.

3. **Use IP Ranges When Possible**: For external endpoints, use CIDR blocks instead of domain names for better security (if IPs are stable).

4. **Test Before Production**: Apply NetworkPolicies in a test environment first and verify all required functionality works.

5. **Monitor Egress Denials**: Use network policy monitoring tools to detect blocked egress attempts.

6. **Regular Audits**: Periodically review NetworkPolicy rules to ensure they match your current configuration.

## See Also

- [Kubernetes NetworkPolicy Documentation](https://kubernetes.io/docs/concepts/services-networking/network-policies/)
- [Worker Deployment Configuration](../worker/deployment.yaml)
- [Configuration Reference](../README.md#configuration-reference)
- [AI Guidelines](../../docs/public/AI_GUIDELINES.md)