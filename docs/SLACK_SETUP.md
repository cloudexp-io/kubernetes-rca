# Slack Notifications Setup Guide

This guide provides step-by-step instructions for configuring Slack notifications in the Kubernetes RCA operator.

## Overview

The Kubernetes RCA operator can send incident notifications to Slack channels using Slack Incoming Webhooks. When an incident is analyzed, the operator sends a formatted message with:

- Incident severity and category
- Workload information (namespace, pod, workload type)
- Root cause classification
- Confidence score
- Top evidence items
- Suggested next steps

Notifications are automatically deduplicated using thread-based replies, ensuring one incident creates one notification thread with updates as the incident evolves.

---

## Prerequisites

- **Kubernetes cluster** (v1.19 or later)
- **kubectl** configured to access your cluster
- **Slack workspace** with permissions to create apps
- **RBAC permissions** to create Secrets and Deployments

---

## Step 1: Create a Slack Webhook

### 1.1 Create a Slack App

1. Go to [https://api.slack.com/apps](https://api.slack.com/apps)
2. Click **"Create New App"** → **"From scratch"**
3. Enter an app name (e.g., "Kubernetes RCA")
4. Select your workspace
5. Click **"Create App"**

### 1.2 Enable Incoming Webhooks

1. In the app settings, navigate to **"Incoming Webhooks"** in the left sidebar
2. Toggle **"Activate Incoming Webhooks"** to **ON**
3. Click **"Add New Webhook to Workspace"**
4. Select the Slack channel where notifications should be sent
5. Click **"Allow"**
6. **Copy the webhook URL** (format: `https://hooks.slack.com/services/T00000000/B00000000/YourWebhookTokenHere`)

> **Important:** Keep this webhook URL secure. Anyone with this URL can post messages to your Slack channel.

### 1.3 (Optional) Customize App Appearance

1. Navigate to **"Basic Information"** → **"Display Information"**
2. Set an app name, description, and icon
3. This will appear in Slack notifications

---

## Step 2: Create Kubernetes Secret

Store the Slack webhook URL in a Kubernetes Secret:

```bash
kubectl create secret generic slack-webhook \
  --from-literal=webhook-url='https://hooks.slack.com/services/YOUR/WEBHOOK/URL' \
  --namespace default
```

**Replace `YOUR/WEBHOOK/URL`** with your actual webhook URL from Step 1.2.

### Verify Secret Creation

```bash
kubectl get secret slack-webhook -n default
```

Expected output:
```
NAME           TYPE     DATA   AGE
slack-webhook  Opaque   1      10s
```

### Using a Different Namespace

If you want to store the secret in a different namespace:

```bash
kubectl create secret generic slack-webhook \
  --from-literal=webhook-url='https://hooks.slack.com/services/YOUR/WEBHOOK/URL' \
  --namespace <your-namespace>
```

Update the `NOTIFIER_SLACK_WEBHOOK_SECRET_NAMESPACE` environment variable accordingly (see Step 3).

---

## Step 3: Configure the Worker Deployment

Configure the worker deployment to enable Slack notifications. You can either:

- **Option A:** Use the provided example overlay (recommended for first-time setup)
- **Option B:** Manually configure environment variables

### Option A: Using the Example Overlay (Recommended)

The project includes a pre-configured example overlay:

```bash
kubectl apply -k examples/slack-enabled
```

This overlay configures:
- `NOTIFIERS=slack` - Enables Slack notifier
- `NOTIFIER_SLACK_ENABLED=true` - Explicitly enables Slack
- `NOTIFIER_SLACK_WEBHOOK_SECRET_NAME=slack-webhook` - Secret name
- `NOTIFIER_SLACK_WEBHOOK_SECRET_NAMESPACE=default` - Secret namespace
- `NOTIFIER_SLACK_WEBHOOK_SECRET_KEY=webhook-url` - Key in secret
- `SEVERITY_THRESHOLD=Warning` - Only notify for Warning+ incidents
- `AI_ENABLED=false` - Deterministic mode (can be changed to `true`)

### Option B: Manual Configuration

If you're deploying manually or using a custom configuration, add these environment variables to your worker deployment:

```yaml
env:
  - name: NOTIFIERS
    value: "slack"
  - name: NOTIFIER_SLACK_ENABLED
    value: "true"
  - name: NOTIFIER_SLACK_WEBHOOK_SECRET_NAME
    value: "slack-webhook"
  - name: NOTIFIER_SLACK_WEBHOOK_SECRET_NAMESPACE
    value: "default"
  - name: NOTIFIER_SLACK_WEBHOOK_SECRET_KEY
    value: "webhook-url"
  - name: SEVERITY_THRESHOLD
    value: "Warning"  # Options: Info, Warning, Critical
```

### Configuration Options

| Environment Variable | Description | Default | Required |
|---------------------|-------------|---------|----------|
| `NOTIFIERS` | Comma-separated list of notifiers to enable | - | Yes |
| `NOTIFIER_SLACK_ENABLED` | Explicitly enable Slack notifier (`true`/`false`) | - | Yes |
| `NOTIFIER_SLACK_WEBHOOK_SECRET_NAME` | Name of the Kubernetes Secret containing the webhook URL | - | Yes |
| `NOTIFIER_SLACK_WEBHOOK_SECRET_NAMESPACE` | Namespace where the secret is stored | `default` | No |
| `NOTIFIER_SLACK_WEBHOOK_SECRET_KEY` | Key name in the secret containing the webhook URL | `webhook-url` | No |
| `SEVERITY_THRESHOLD` | Minimum severity to trigger notifications (`Info`, `Warning`, `Critical`) | `Warning` | No |

---

## Step 4: Verify Deployment

### Check Worker Pod Status

```bash
kubectl get pods -l app=kubernetes-rca-worker
```

Expected output:
```
NAME                                    READY   STATUS    RESTARTS   AGE
kubernetes-rca-worker-xxxxxxxxxx-xxxxx  1/1     Running   0          30s
```

### Check Worker Logs

Verify that Slack notifier is initialized:

```bash
kubectl logs -l app=kubernetes-rca-worker --tail=30
```

Look for:
```
INFO    notifiers enabled    {"notifiers": ["slack"]}
INFO    worker manager started
```

If you see errors about the webhook URL, verify the secret exists and contains the correct key.

---

## Step 5: Test Notifications

### Trigger a Test Incident

Create a test workload that will fail (e.g., a pod that crashes):

```bash
kubectl apply -f - <<EOF
apiVersion: v1
kind: Pod
metadata:
  name: test-crash-pod
  namespace: default
spec:
  containers:
  - name: test
    image: busybox
    command: ["/bin/sh", "-c", "exit 1"]
EOF
```

Wait for the incident to be analyzed (usually within 30-60 seconds), then check:

### Verify Notification Delivery

1. **Check Incident Status:**
   ```bash
   kubectl get incident <incident-name> -o jsonpath='{.status.notifications}' | jq
   ```

   Expected output:
   ```json
   [
     {
       "notifierType": "slack",
       "target": "default",
       "status": "Success",
       "externalID": "...",
       "timestamp": "..."
     }
   ]
   ```

2. **Check Slack Channel:**
   - Navigate to the Slack channel you configured
   - You should see a message with:
     - Incident severity (emoji indicator: 🔴 for Critical, ⚠️ for Warning, ℹ️ for Info)
     - Workload information (namespace, pod, workload type)
     - Root cause classification
     - Confidence score
     - Summary and evidence
     - Suggested next steps

### Expected Slack Message Format

A typical Slack notification includes:

- **Header**: Severity emoji and classification (e.g., "🔴 *Critical* - OOMKilled")
- **Summary**: Brief description of the incident
- **Top Evidence**: Key evidence points (up to 3 items)
- **Suggested Next Step**: Actionable recommendation
- **Footer**: Incident reference (name and namespace)

---

## Configuration Examples

### Example 1: Notify for All Severities

To receive notifications for all incidents (including Info severity):

```yaml
env:
  - name: SEVERITY_THRESHOLD
    value: "Info"
```

### Example 2: Critical Only

To receive notifications only for Critical incidents:

```yaml
env:
  - name: SEVERITY_THRESHOLD
    value: "Critical"
```

### Example 3: Custom Secret Name and Namespace

If your secret is named `my-slack-secret` in the `monitoring` namespace:

```yaml
env:
  - name: NOTIFIER_SLACK_WEBHOOK_SECRET_NAME
    value: "my-slack-secret"
  - name: NOTIFIER_SLACK_WEBHOOK_SECRET_NAMESPACE
    value: "monitoring"
  - name: NOTIFIER_SLACK_WEBHOOK_SECRET_KEY
    value: "webhook-url"
```

### Example 4: Combining with AI

To enable both AI-powered analysis and Slack notifications:

```yaml
env:
  - name: AI_ENABLED
    value: "true"
  - name: AI_PROVIDER
    value: "vertex"  # or "openai", "anthropic"
  - name: NOTIFIERS
    value: "slack"
  - name: NOTIFIER_SLACK_ENABLED
    value: "true"
  # ... other AI and Slack config
```

---

## Troubleshooting

### Common Issues

| Issue | Solution |
|-------|----------|
| **"Slack webhook URL not configured"** | Verify secret exists: `kubectl get secret slack-webhook` |
| **Secret not found** | Create secret: `kubectl create secret generic slack-webhook --from-literal=webhook-url='<url>'` |
| **"403 Forbidden" from Slack** | Verify webhook URL is correct and hasn't been revoked. Regenerate in Slack app settings if needed |
| **Notifications not sending** | Check worker logs: `kubectl logs -l app=kubernetes-rca-worker \| grep -i error` |
| **Webhook URL format invalid** | Ensure URL starts with `https://hooks.slack.com/services/` |
| **No notifications for low-severity** | Check `SEVERITY_THRESHOLD` (default: Warning). Info incidents won't trigger notifications |
| **"invalid_payload" from Slack** | Verify webhook URL is for Incoming Webhooks (not Slack API) |
| **Notification sent but not visible** | Check Slack channel settings. Verify webhook has permission to post |
| **Duplicate notifications** | Check notification deduplication in incident status. Updates should appear as thread replies |

### Detailed Error Resolution

#### Error: "slack webhook URL not configured"

**Symptoms:**
- Worker logs show: `"slack webhook URL not configured"`
- Notifications fail with this error

**Resolution:**
```bash
# 1. Verify secret exists
kubectl get secret slack-webhook

# 2. If missing, create it
kubectl create secret generic slack-webhook \
  --from-literal=webhook-url='https://hooks.slack.com/services/YOUR/WEBHOOK/URL' \
  --namespace default

# 3. Verify secret contains the correct key
kubectl get secret slack-webhook -o jsonpath='{.data.webhook-url}' | base64 -d

# 4. Restart worker pod to reload configuration
kubectl delete pod -l app=kubernetes-rca-worker
```

#### Error: "slack API returned status 403"

**Symptoms:**
- Worker logs show: `"slack API returned status 403"`
- Notifications fail to send

**Resolution:**
1. **Verify webhook URL is valid:**
   - Go to [https://api.slack.com/apps](https://api.slack.com/apps)
   - Select your app → "Incoming Webhooks"
   - Verify the webhook is active

2. **Regenerate webhook URL if needed:**
   - Delete the existing webhook
   - Create a new webhook
   - Update the secret:
     ```bash
     kubectl delete secret slack-webhook
     kubectl create secret generic slack-webhook \
       --from-literal=webhook-url='https://hooks.slack.com/services/NEW/WEBHOOK/URL' \
       --namespace default
     ```

3. **Check channel permissions:**
   - Ensure the webhook has permission to post to the channel
   - Verify the channel hasn't been archived or deleted

#### Error: "slack API returned status 404"

**Symptoms:**
- Worker logs show: `"slack API returned status 404"`
- Notifications fail to send

**Resolution:**
- Webhook URL is invalid or malformed
- Verify URL format: `https://hooks.slack.com/services/T00000000/B00000000/YourWebhookTokenHere`
- Ensure no extra characters or spaces in the URL
- Recreate the secret with the correct URL

#### Notifications Not Appearing

**Symptoms:**
- No errors in logs
- Incident is analyzed but no Slack message appears

**Resolution:**
1. **Check severity threshold:**
   ```bash
   kubectl get deployment kubernetes-rca-worker -o jsonpath='{.spec.template.spec.containers[0].env[?(@.name=="SEVERITY_THRESHOLD")].value}'
   ```
   - If set to `Warning` or `Critical`, Info incidents won't notify
   - Lower the threshold or check incident severity

2. **Verify incident was analyzed:**
   ```bash
   kubectl get incident <name> -o jsonpath='{.status.summary.state}'
   ```
   - Should be `Analyzed` or `Notified`

3. **Check notification status:**
   ```bash
   kubectl get incident <name> -o jsonpath='{.status.notifications}' | jq
   ```
   - Look for `"status": "Success"` entries

4. **Check worker logs for notification attempts:**
   ```bash
   kubectl logs -l app=kubernetes-rca-worker | grep -i "slack\|notification"
   ```

---

## Advanced Configuration

### Using Multiple Slack Channels

To route notifications to different channels based on namespace or severity, you can:

1. Create multiple Slack apps (one per channel)
2. Create separate secrets for each channel
3. Use custom routing logic in your deployment (requires code changes)

### Network Policies

If your cluster uses Network Policies, ensure the worker pod can reach `hooks.slack.com`:

```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: worker-egress-slack
spec:
  podSelector:
    matchLabels:
      app: kubernetes-rca-worker
  policyTypes:
  - Egress
  egress:
  - to:
    - namespaceSelector: {}
    ports:
    - protocol: TCP
      port: 443
  - to:
    - ipBlock:
        cidr: 0.0.0.0/0
    ports:
    - protocol: TCP
      port: 443
```

See `deploy/networkpolicies/` for example network policies.

### Secret Management with External Secrets

If you use External Secrets Operator or similar tools:

```yaml
apiVersion: external-secrets.io/v1beta1
kind: ExternalSecret
metadata:
  name: slack-webhook
spec:
  secretStoreRef:
    name: vault-backend
    kind: SecretStore
  target:
    name: slack-webhook
    creationPolicy: Owner
  data:
  - secretKey: webhook-url
    remoteRef:
      key: secrets/slack/webhook-url
```

---

## Notification Behavior

### When Notifications Are Sent

Notifications are sent when:

1. **Incident Analyzed**: First successful root cause analysis (severity ≥ threshold)
2. **Incident Escalation**: Severity increases or root cause category changes
3. **Long-Running Incident**: Incident remains unresolved beyond configured duration
4. **Incident Resolved**: (Optional) Informational notification when issue stabilizes

### Deduplication

- **One incident → one notification thread**: Updates appear as thread replies
- **Fingerprint-based deduplication**: Same incident state won't trigger duplicate notifications
- **Thread-based updates**: Incident changes are posted as replies in the same thread

### Message Format

- **Severity indicators**: Emoji-based (🔴 Critical, ⚠️ Warning, ℹ️ Info)
- **Rich formatting**: Uses Slack Block Kit for structured messages
- **Size limits**: Messages are automatically truncated to 3500 characters
- **Evidence summary**: Top 3 evidence items are included
- **Actionable suggestions**: Category-specific next steps

---

## Security Considerations

1. **Webhook URL Security:**
   - Store webhook URLs in Kubernetes Secrets (never in code or config files)
   - Use RBAC to restrict access to secrets
   - Rotate webhook URLs periodically
   - Revoke unused webhooks in Slack app settings

2. **Network Security:**
   - Use Network Policies to restrict egress to Slack API
   - Consider using a proxy or egress gateway for additional security

3. **Secret Management:**
   - Use external secret management tools (Vault, External Secrets Operator)
   - Encrypt secrets at rest
   - Audit secret access

---

## Uninstalling

To disable Slack notifications:

1. **Remove Slack from notifiers:**
   ```bash
   kubectl set env deployment/kubernetes-rca-worker NOTIFIERS=""
   ```

2. **Or remove the configuration:**
   ```bash
   kubectl delete -k examples/slack-enabled
   ```

3. **Optional: Delete the secret:**
   ```bash
   kubectl delete secret slack-webhook
   ```

4. **Optional: Revoke webhook in Slack:**
   - Go to [https://api.slack.com/apps](https://api.slack.com/apps)
   - Select your app → "Incoming Webhooks"
   - Delete the webhook

> **Note:** Uninstalling the operator does not automatically delete the Slack app. Revoke it manually if needed.

---

## Additional Resources

- [Slack Incoming Webhooks Documentation](https://api.slack.com/messaging/webhooks)
- [Slack Block Kit Documentation](https://api.slack.com/block-kit)
- [Kubernetes Secrets Documentation](https://kubernetes.io/docs/concepts/configuration/secret/)
- [Project Notification System Design](./NOTIFICATIONS.md)
- [Quick Start Guide](./QUICKSTART.md)

---

## Support

If you encounter issues not covered in this guide:

1. Check worker logs: `kubectl logs -l app=kubernetes-rca-worker`
2. Verify incident status: `kubectl get incident <name> -o yaml`
3. Review notification status in incident: `kubectl get incident <name> -o jsonpath='{.status.notifications}'`
4. Check Slack app settings and webhook status
5. Review [Troubleshooting](#troubleshooting) section above

For additional help, refer to the project documentation or open an issue in the project repository.
