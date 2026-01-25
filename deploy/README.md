# Deployment Guide

Kubernetes manifests for installing the Kubernetes RCA operator.

## Directory Structure

- `crds/`: CRDs (Incident is the minimum set for MVP)
- `rbac/`: least-privilege RBAC (ServiceAccount, ClusterRole, ClusterRoleBinding)
- `controller/`: controller Deployment
- `worker/`: worker Deployment
- `samples/`: sample custom resources

---

## Prerequisites

Before deploying, ensure you have:

- **Kubernetes cluster** (v1.19 or later)
- **kubectl** configured to access your cluster
- **Docker** or container runtime for building images (if building from source)
- **RBAC permissions** to create ClusterRoles, ClusterRoleBindings, CRDs, and Deployments

Optional (for AI features):

- **GCP Workload Identity** configured (for Vertex AI) OR
- **API keys** for OpenAI/Anthropic (stored as Kubernetes Secrets)

---

## Step-by-Step Deployment

### Step 1: Using Pre-built Images (Recommended)

The project provides pre-built container images via GitHub Container Registry (GHCR).

**GitHub Container Registry (GHCR) Images:**

Images are automatically built and pushed to GHCR for each push to main/master and for tags:

- **Controller**: `ghcr.io/cloudexp-io/kubernetes-rca-controller:<tag>`
- **Worker**: `ghcr.io/cloudexp-io/kubernetes-rca-worker:<tag>`

Available tags:

- `latest` - Latest build from main branch
- `v*.*.*` - Semantic version tags (e.g., `v0.1.0`)
- `<branch>-<sha>` - Branch builds with commit SHA
- `<pr-number>` - Pull request builds

**Example using latest images:**

```bash
# No changes needed - deployments reference default images
# Or update to use GHCR images:
sed -i.bak "s|image: kubernetes-rca/controller:dev|image: ghcr.io/cloudexp-io/kubernetes-rca-controller:latest|g" \
  controller/deployment.yaml

sed -i.bak "s|image: kubernetes-rca/worker:dev|image: ghcr.io/cloudexp-io/kubernetes-rca-worker:latest|g" \
  worker/deployment.yaml
```

**Note:** If images are private, you may need to authenticate with GHCR:

```bash
# Authenticate to GHCR (for private repositories)
kubectl create secret docker-registry ghcr-secret \
  --docker-server=ghcr.io \
  --docker-username=<github-username> \
  --docker-password=<github-token> \
  --namespace=default
```

Then add the secret to your deployments (add to `spec.template.spec.imagePullSecrets`).

**Pull policy:** Set `imagePullPolicy: Always` in deployments to ensure you get the latest images, or use specific version tags for production (recommended for production).

---

### Step 1b: Build Container Images from Source (Optional)

If you're building from source or using a different registry, follow these steps:

**Set your image registry:**

```bash
export REGISTRY="your-registry.io/your-org"  # e.g., docker.io/username or gcr.io/project-id
export IMAGE_TAG="v0.1.0"  # or "dev" for development
```

**Build and push images:**

```bash
# Build controller image
docker build -t ${REGISTRY}/kubernetes-rca-controller:${IMAGE_TAG} -f cmd/controller/Dockerfile .

# Build worker image
docker build -t ${REGISTRY}/kubernetes-rca-worker:${IMAGE_TAG} -f cmd/worker/Dockerfile .

# Push images
docker push ${REGISTRY}/kubernetes-rca-controller:${IMAGE_TAG}
docker push ${REGISTRY}/kubernetes-rca-worker:${IMAGE_TAG}
```

**Update deployment manifests with your image:**

```bash
# Update controller deployment
sed -i.bak "s|image: kubernetes-rca/controller:dev|image: ${REGISTRY}/kubernetes-rca-controller:${IMAGE_TAG}|g" \
  controller/deployment.yaml

# Update worker deployment
sed -i.bak "s|image: kubernetes-rca/worker:dev|image: ${REGISTRY}/kubernetes-rca-worker:${IMAGE_TAG}|g" \
  worker/deployment.yaml
```

---

### Step 2: Deploy Custom Resource Definitions (CRDs)

Deploy the Incident CRD first (required before controller starts):

```bash
kubectl apply -f crds/rca.cloudexp.io_incidents.yaml
```

**Verify CRD installation:**

```bash
kubectl get crd incidents.rca.cloudexp.io
```

Expected output:

```
NAME                       CREATED AT
incidents.rca.cloudexp.io   2024-01-01T00:00:00Z
```

---

### Step 3: Deploy RBAC Resources

Deploy the ServiceAccount, ClusterRole, and ClusterRoleBinding:

```bash
kubectl apply -f rbac/
```

This creates:

- **Controller ServiceAccount**: `kubernetes-rca-controller` in the `default` namespace
- **Worker ServiceAccount**: `kubernetes-rca-worker` in the `default` namespace
- **Controller ClusterRole**: `kubernetes-rca-controller` with minimal permissions for pod monitoring and incident creation
- **Worker ClusterRole**: `kubernetes-rca-worker` with minimal permissions for incident analysis and evidence collection
- **ClusterRoleBindings**: bind each ServiceAccount to its respective ClusterRole

See [RBAC documentation](rbac/RBAC.md) for detailed explanation of permissions and why cluster-scoped permissions are required.

**Verify RBAC:**

```bash
# Controller RBAC
kubectl get serviceaccount kubernetes-rca-controller -n default
kubectl get clusterrole kubernetes-rca-controller
kubectl get clusterrolebinding kubernetes-rca-controller

# Worker RBAC
kubectl get serviceaccount kubernetes-rca-worker -n default
kubectl get clusterrole kubernetes-rca-worker
kubectl get clusterrolebinding kubernetes-rca-worker
```

---

### Step 4: Configure Secrets (Optional)

If using AI features or notifications that require API keys, create Kubernetes Secrets.

#### Option A: OpenAI API Key

```bash
kubectl create secret generic openai-api-key \
  --from-literal=api-key='your-openai-api-key' \
  --namespace=default
```

#### Option B: Anthropic API Key

```bash
kubectl create secret generic anthropic-api-key \
  --from-literal=api-key='your-anthropic-api-key' \
  --namespace=default
```

#### Option C: Slack Webhook (for notifications)

```bash
kubectl create secret generic slack-webhook \
  --from-literal=webhook-url='https://hooks.slack.com/services/YOUR/WEBHOOK/URL' \
  --namespace=default
```

#### Option D: PagerDuty API Key (for notifications)

```bash
kubectl create secret generic pagerduty-api-key \
  --from-literal=api-key='your-pagerduty-api-key' \
  --namespace=default
```

> **Note**: For Vertex AI with Workload Identity, you don't need API key secrets. Ensure your GKE cluster has Workload Identity enabled and the ServiceAccount is annotated appropriately.

---

### Step 5: Configure Controller and Worker Deployments

Edit the deployment YAMLs to add environment variables if needed:

**Controller (`controller/deployment.yaml`):**

- No required environment variables for basic operation
- Optional: `DEDUPE_WINDOW_SECONDS` (default: 3600)
- Optional: `TARGET_NAMESPACES` - comma-separated list of namespaces to monitor (default: all namespaces)

**Worker (`worker/deployment.yaml`):**

Add environment variables to enable features. Example:

```yaml
spec:
  template:
    spec:
      containers:
        - name: worker
          image: ${REGISTRY}/kubernetes-rca-worker:${IMAGE_TAG}
          env:
            # AI Configuration (optional)
            - name: AI_ENABLED
              value: "true"
            - name: AI_PROVIDER
              value: "vertex" # or "openai", "anthropic"
            - name: AI_MODEL
              value: "claude-3-5-sonnet@20241022"
            - name: GCP_PROJECT_ID
              value: "your-gcp-project-id"
            - name: GCP_REGION
              value: "us-central1"
          # OR for OpenAI/Anthropic:
          # - name: AI_API_KEY_SECRET_NAME
          #   value: "openai-api-key"
          # - name: AI_API_KEY_SECRET_NAMESPACE
          #   value: "default"

            # Worker Configuration (optional)
            # Maximum age for existing "Pending" incidents to be processed on startup (in seconds)
            # Default: 86400 (24 hours). Set to 0 to process all pending incidents regardless of age
            - name: WORKER_MAX_INCIDENT_AGE_SECONDS
              value: "86400"

            # Target Namespaces Configuration (optional)
            # Comma-separated list of namespaces to monitor for incidents
            # If not set, all namespaces are monitored
            # Example: "default,monitoring,production"
            # - name: TARGET_NAMESPACES
            #   value: "default,monitoring"

          # Notification Configuration (optional)
          # - name: NOTIFIER_SLACK_ENABLED
          #   value: "true"
          # - name: NOTIFIER_SLACK_WEBHOOK_SECRET_NAME
          #   value: "slack-webhook"
```

See `config/default.env.example` for all available configuration options.

---

### Step 6: Deploy Controller

Deploy the controller first:

```bash
kubectl apply -f controller/deployment.yaml
```

**Verify controller is running:**

```bash
kubectl get pods -l app=kubernetes-rca-controller
```

Expected output:

```
NAME                                       READY   STATUS    RESTARTS   AGE
kubernetes-rca-controller-xxxxxxxxxx-xxxxx   1/1     Running   0          10s
```

**Check controller logs:**

```bash
kubectl logs -l app=kubernetes-rca-controller -f
```

---

### Step 7: Deploy Worker

Deploy the worker:

```bash
kubectl apply -f worker/deployment.yaml
```

**Verify worker is running:**

```bash
kubectl get pods -l app=kubernetes-rca-worker
```

Expected output:

```
NAME                                    READY   STATUS    RESTARTS   AGE
kubernetes-rca-worker-xxxxxxxxxx-xxxxx    1/1     Running   0          10s
```

**Check worker logs:**

```bash
kubectl logs -l app=kubernetes-rca-worker -f
```

---

### Step 8: Verify Installation

**Check all resources:**

```bash
# Check CRDs
kubectl get crd | grep rca

# Check RBAC
kubectl get clusterrole,clusterrolebinding | grep kubernetes-rca
kubectl get serviceaccount -n default | grep kubernetes-rca

# Check deployments
kubectl get deployments -n default | grep kubernetes-rca

# Check pods
kubectl get pods -n default | grep kubernetes-rca
```

**Test Incident detection:**

The controller should automatically detect pod restarts. To test, you can:

1. Deploy a test workload that crashes (see `../demo/` for an OOM demo)
2. Check for Incident CRs being created:

```bash
# Watch for incidents
kubectl get incidents --all-namespaces -w

# List all incidents
kubectl get incidents --all-namespaces
```

---

## Configuration Reference

### Environment Variables

#### Controller Environment Variables

| Variable                | Description                     | Default |
| ----------------------- | ------------------------------- | ------- |
| `DEDUPE_WINDOW_SECONDS` | Deduplication window in seconds | `3600`  |

#### Worker Environment Variables

| Variable                      | Description                                  | Default                       |
| ----------------------------- | -------------------------------------------- | ----------------------------- |
| `LOG_LEVEL`                   | Log level (debug, info, warn, error)         | `info`                        |
| `EVIDENCE_LOG_WINDOW_MINUTES` | Log collection window in minutes             | `5`                           |
| `EVIDENCE_LOG_MAX_LINES`      | Maximum log lines to collect                 | `300`                         |
| `EVIDENCE_LOG_MAX_BYTES`      | Maximum log bytes to collect                 | `131072` (128KB)              |
| `AI_ENABLED`                  | Enable AI-assisted analysis                  | `false`                       |
| `AI_PROVIDER`                 | AI provider: `vertex`, `openai`, `anthropic` | `vertex`                      |
| `AI_CONFIDENCE_THRESHOLD`     | Confidence threshold for calling AI (0.0-1.0) | `0.8`                         |
| `AI_MODEL`                    | Model identifier (provider-specific)         | See defaults below            |
| `GCP_PROJECT_ID`              | GCP project for Vertex AI                    | Required for Vertex           |
| `GCP_REGION`                  | GCP region for Vertex AI                     | `us-central1`                 |
| `AI_API_KEY_SECRET_NAME`      | Secret name for API key                      | Required for OpenAI/Anthropic |
| `AI_API_KEY_SECRET_NAMESPACE` | Secret namespace                             | `default`                     |
| `AI_API_KEY_SECRET_KEY`       | Key within secret                            | `api-key`                     |

#### Default AI Models

- **Vertex AI**: `claude-3-5-sonnet@20241022`
- **OpenAI**: `gpt-4`
- **Anthropic**: `claude-3-5-sonnet-20241022`

#### Tuning `AI_CONFIDENCE_THRESHOLD`

The worker uses deterministic classifiers first. It will call AI when:

- deterministic classification is `Unknown`, **or**
- deterministic confidence is **below** `AI_CONFIDENCE_THRESHOLD`

Practical guidance:

- `0.9`–`0.95`: minimize AI spend; AI mainly runs for truly `Unknown` cases
- `0.8` (default): balanced
- `0.6`–`0.7`: more aggressive AI usage (higher cost), useful during early rollout when you want more coverage

### Notification Configuration

See [Notifications](../docs/public/NOTIFICATIONS.md) for detailed notification setup.

### NetworkPolicy Configuration (Optional)

For enhanced security and compliance, you can restrict egress traffic from worker pods using Kubernetes NetworkPolicies.

**Privacy Mode**: To disable all AI egress entirely, set `AI_ENABLED=false` in your worker deployment. This ensures no data is sent to external AI services.

See [NetworkPolicy Configuration](networkpolicies/README.md) for:
- Sample NetworkPolicy manifests for different configurations
- Privacy mode NetworkPolicy (blocks all AI egress)
- Provider-specific NetworkPolicies (Vertex AI only, OpenAI/Anthropic only)
- Notification-only NetworkPolicies

**Quick Start - Privacy Mode:**

```yaml
# In worker/deployment.yaml
env:
  - name: AI_ENABLED
    value: "false"  # Disable AI egress entirely
```

```bash
# Apply privacy mode NetworkPolicy
kubectl apply -f deploy/networkpolicies/worker-egress-privacy-mode.yaml
```

---

## Troubleshooting

### Controller not detecting incidents

**Check controller logs:**

```bash
kubectl logs -l app=kubernetes-rca-controller
```

**Verify RBAC permissions:**

```bash
# Controller permissions
kubectl auth can-i watch pods --as=system:serviceaccount:default:kubernetes-rca-controller
kubectl auth can-i create incidents --as=system:serviceaccount:default:kubernetes-rca-controller

# Worker permissions
kubectl auth can-i get secrets --as=system:serviceaccount:default:kubernetes-rca-worker
kubectl auth can-i get pods/log --as=system:serviceaccount:default:kubernetes-rca-worker
```

**Verify controller is watching the right namespaces:**

- By default, the controller watches all namespaces
- Check controller logs for namespace filtering

### Worker not processing incidents

**Check worker logs:**

```bash
kubectl logs -l app=kubernetes-rca-worker
```

**Verify Incident CRs exist:**

```bash
kubectl get incidents --all-namespaces
kubectl describe incident <incident-name> -n <namespace>
```

**Check for AI provider errors:**

- If using Vertex AI: Verify Workload Identity is configured
- If using OpenAI/Anthropic: Verify secrets exist and are accessible

### Pods not starting

**Check pod status:**

```bash
kubectl describe pod <pod-name> -n default
```

**Common issues:**

- Image pull errors: Verify image exists and is accessible
- RBAC errors: Ensure ServiceAccount has proper permissions
- Secret missing: Verify required secrets exist if using AI/notifications

---

## Deployment to Different Namespaces

By default, the operator deploys to the `default` namespace. To deploy to a different namespace:

1. **Update namespace in all manifests:**

   ```bash
   # Replace "default" with your namespace
   sed -i.bak 's/namespace: default/namespace: kubernetes-rca-system/g' \
     rbac/*.yaml controller/*.yaml worker/*.yaml
   ```

2. **Create the namespace:**

   ```bash
   kubectl create namespace kubernetes-rca-system
   ```

3. **Apply manifests:**
   ```bash
   kubectl apply -f rbac/
   kubectl apply -f controller/
   kubectl apply -f worker/
   ```

---

## Cleanup

To uninstall the operator:

```bash
# Delete deployments
kubectl delete -f controller/deployment.yaml
kubectl delete -f worker/deployment.yaml

# Delete RBAC
kubectl delete -f rbac/

# Delete CRDs (this will also delete all Incident resources!)
kubectl delete -f crds/rca.cloudexp.io_incidents.yaml
```

> **Warning**: Deleting CRDs will delete all Incident custom resources. Export important data first if needed.

---

## Next Steps

- Deploy a demo workload: See `../demo/README.md` for an OOM demo
- Configure notifications: See `../docs/public/NOTIFICATIONS.md`
- Troubleshoot and operate: See `../docs/public/RUNBOOK.md`
- Review architecture: See `../docs/public/ARCHITECTURE.MD`

---

See also: [Notifications](../docs/public/NOTIFICATIONS.md) - notification system design and configuration
