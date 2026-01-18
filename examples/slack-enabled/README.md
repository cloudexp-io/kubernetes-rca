# Slack Enabled Overlay

This overlay deploys the Kubernetes RCA operator with Slack notifications enabled.

## Prerequisites

- Slack workspace
- Slack webhook URL (Incoming Webhook)

### Setup Slack Webhook

1. **Create a Slack App:**
   - Go to https://api.slack.com/apps
   - Click "Create New App" → "From scratch"
   - Give it a name (e.g., "Kubernetes RCA")
   - Select your workspace

2. **Enable Incoming Webhooks:**
   - In the app settings, go to "Incoming Webhooks"
   - Toggle "Activate Incoming Webhooks" to ON
   - Click "Add New Webhook to Workspace"
   - Select the channel where notifications should be sent
   - Click "Allow"
   - Copy the webhook URL (format: `https://hooks.slack.com/services/T00000000/B00000000/YourWebhookTokenHere`)

3. **Create Kubernetes Secret:**
   ```bash
   kubectl create secret generic slack-webhook \
     --from-literal=webhook-url='https://hooks.slack.com/services/YOUR/WEBHOOK/URL' \
     --namespace default
   ```

   **Note**: Replace `YOUR/WEBHOOK/URL` with your actual webhook URL.

4. **(Optional) Use a different secret name:**
   If you use a different secret name, update `kustomization.yaml`:
   ```yaml
   - name: NOTIFIER_SLACK_WEBHOOK_SECRET_NAME
     value: "your-secret-name"
   ```

## Configuration

This overlay configures:

- **NOTIFIERS**: `slack` - Enable Slack notifier
- **NOTIFIER_SLACK_ENABLED**: `true` - Explicitly enable Slack
- **NOTIFIER_SLACK_WEBHOOK_SECRET_NAME**: `slack-webhook` - Secret name
- **NOTIFIER_SLACK_WEBHOOK_SECRET_NAMESPACE**: `default` - Secret namespace
- **NOTIFIER_SLACK_WEBHOOK_SECRET_KEY**: `webhook-url` - Key in secret
- **SEVERITY_THRESHOLD**: `Warning` - Only notify for Warning+ incidents
- **AI_ENABLED**: `false` - Deterministic mode (can be changed to `true` for AI + Slack)

## Deployment

```bash
kubectl apply -k examples/slack-enabled
```

## What's Included

- Controller and Worker deployments
- RBAC resources
- CRDs
- **Slack notifier enabled**
- **Deterministic classification** (AI disabled by default)
- **Notification delivery** for analyzed incidents

## Expected Output

After deployment:

```bash
# Secret exists
$ kubectl get secret slack-webhook
NAME           TYPE     DATA   AGE
slack-webhook  Opaque   1      10s

# Worker pod running
$ kubectl get pods -l app=kubernetes-rca-worker
NAME                                    READY   STATUS    RESTARTS   AGE
kubernetes-rca-worker-xxxxxxxxxx-xxxxx    1/1     Running   0          30s

# Worker logs (check for notifier initialization)
$ kubectl logs -l app=kubernetes-rca-worker --tail=20
...
INFO    notifiers enabled    {"notifiers": ["slack"]}
INFO    worker manager started
...
```

## Verification

1. **Trigger an incident** (deploy a crashing workload or wait for one)

2. **Check incident status** for notification delivery:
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

3. **Check worker logs** for notification attempts:
   ```bash
   kubectl logs -l app=kubernetes-rca-worker | grep -i "slack\|notification"
   ```

4. **Verify notification in Slack channel:**
   - Check the Slack channel you configured
   - You should see a message with:
     - Incident details (namespace, pod, workload)
     - Root cause classification
     - Severity and confidence
     - Summary and evidence

## Expected Slack Message Format

When an incident is analyzed, you'll receive a Slack message with:

- **Header**: Incident severity (emoji indicator)
- **Title**: "Kubernetes Incident: <namespace>/<pod-name>"
- **Details**:
  - **State**: Analyzed
  - **Category**: Root cause (e.g., OOMKilled, ProbeFailure)
  - **Severity**: Info/Warning/Critical
  - **Confidence**: 0.0-1.0
- **Summary**: Brief description of the incident
- **Top Evidence**: Key evidence points
- **Suggested Action**: Next steps

## Troubleshooting

| Issue | Solution |
|-------|----------|
| "Slack webhook URL not configured" | Verify secret exists: `kubectl get secret slack-webhook` |
| Secret not found | Create secret: `kubectl create secret generic slack-webhook --from-literal=webhook-url='<url>'` |
| "403 Forbidden" from Slack | Verify webhook URL is correct and hasn't been revoked |
| Notifications not sending | Check worker logs: `kubectl logs -l app=kubernetes-rca-worker \| grep -i error` |
| Webhook URL format invalid | Ensure URL starts with `https://hooks.slack.com/services/` |
| No notifications for low-severity | Check `SEVERITY_THRESHOLD` (default: Warning). Info incidents won't trigger notifications |
| "invalid_payload" from Slack | Check message format in worker logs. Verify webhook URL is for Incoming Webhooks |
| Notification sent but not visible | Check Slack channel settings. Verify webhook has permission to post |
| Duplicate notifications | Check notification deduplication in incident status |

### Common Error Messages

**"slack webhook URL not configured"**
```bash
# Verify secret exists
kubectl get secret slack-webhook

# If missing, create it
kubectl create secret generic slack-webhook \
  --from-literal=webhook-url='https://hooks.slack.com/services/YOUR/WEBHOOK/URL' \
  --namespace default
```

**"slack API returned status 403"**
- Webhook URL may be invalid or revoked
- Regenerate webhook URL in Slack app settings
- Update secret: `kubectl delete secret slack-webhook && kubectl create secret ...`

**"slack API returned status 404"**
- Webhook URL is invalid
- Check URL format matches: `https://hooks.slack.com/services/T00000000/B00000000/YourWebhookTokenHere`

**Notifications not appearing**
- Check `SEVERITY_THRESHOLD` - Info incidents won't notify
- Verify incident was analyzed: `kubectl get incident <name> -o jsonpath='{.status.summary.state}'`
- Check worker logs for notification errors

## Customization

### Enable AI + Slack

Edit `kustomization.yaml` to add AI configuration:

```yaml
- name: AI_ENABLED
  value: "true"
- name: AI_PROVIDER
  value: "vertex"  # or "openai", "anthropic"
# ... add other AI config
```

### Change Severity Threshold

Edit `kustomization.yaml`:
```yaml
- name: SEVERITY_THRESHOLD
  value: "Info"  # Notify for all incidents, or "Critical" for critical only
```

### Use Different Secret Name or Key

Edit `kustomization.yaml`:
```yaml
- name: NOTIFIER_SLACK_WEBHOOK_SECRET_NAME
  value: "my-slack-secret"
- name: NOTIFIER_SLACK_WEBHOOK_SECRET_KEY
  value: "url"  # Different key name
```

## Combining with Other Overlays

You can combine Slack with Vertex AI by:

1. Copy `vertex-ai-enabled/kustomization.yaml` as base
2. Add Slack configuration patches
3. Set `AI_ENABLED=true` to get AI + Slack notifications

## Uninstall

```bash
kubectl delete -k examples/slack-enabled

# Optional: Delete secret
kubectl delete secret slack-webhook
```

> **Note**: This does not delete the Slack app or webhook. Revoke it in Slack app settings if needed.
