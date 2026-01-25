# Image Pull Error Demo Workload

This demo showcases the Kubernetes RCA system's ability to detect and analyze image pull error incidents (ImagePullBackOff, ErrImagePull).

## Overview

The demo deploys a sample workload that references a non-existent container image, causing `ImagePullBackOff` or `ErrImagePull` events. The pod will never start. The RCA controller will detect this failure, create an Incident resource, and the worker will analyze it to produce an `ImagePullError` classification.

## Prerequisites

- Kubernetes cluster (v1.19+)
- kubectl configured to access your cluster
- kustomize (v3.1.0+) or kubectl with --kustomize support (v1.14+)
- The Kubernetes RCA controller and worker must be deployed and running

## Deployment

### Deploy the Image Pull Error workload:

```bash
kubectl apply -k demo/image-pull-error/
```

Or using kustomize:

```bash
kustomize build demo/image-pull-error/ | kubectl apply -f -
```

This will create a namespace `demo-image-pull-error` and deploy a deployment with a non-existent image.

### Verify the deployment:

```bash
# Watch the pod status
kubectl get pods -n demo-image-pull-error -w

# Check pod events
kubectl describe pod -n demo-image-pull-error -l app=image-pull-error-demo-workload
```

The pod should show `ImagePullBackOff` or `ErrImagePull` status.

### Check for Incident creation:

```bash
# List incidents
kubectl get incidents -n demo-image-pull-error

# Or if incidents are cluster-scoped or in default namespace:
kubectl get incidents --all-namespaces

# View a specific incident
kubectl get incident <incident-name> -n demo-image-pull-error -o yaml
```

## Expected Incident Output

Once the RCA system processes the incident, you should see an Incident resource with the following characteristics:

### Incident Spec

```yaml
spec:
  workloadRef:
    kind: Deployment
    name: image-pull-error-demo-workload
  scope:
    namespace: demo-image-pull-error
    containerName: image-container
  trigger:
    type: ImagePullBackOff
    firstObservedAt: "<timestamp>"
  incidentKey: "demo-image-pull-error/Deployment/image-pull-error-demo-workload/image-container:ImagePullBackOff"
```

### Incident Status

#### Summary

```yaml
status:
  summary:
    state: Analyzed # or Notified/Resolved after processing
    lastUpdatedAt: "<timestamp>"
    lastObservedAt: "<timestamp>"
    restartCountDelta: 0 # Pod never starts, so no restarts
    affectedPods:
      - "image-pull-error-demo-workload-<hash>-<id>"
```

#### Evidence

```yaml
evidence:
  podSnapshot:
    name: "image-pull-error-demo-workload-<hash>-<id>"
    phase: "Pending" # Pod never reaches Running
    containerImage: "nonexistent-registry.example.com/nonexistent-image:does-not-exist"

  eventSummary:
    events:
      - type: Warning
        reason: ErrImagePull
        message: "Failed to pull image \"nonexistent-registry.example.com/nonexistent-image:does-not-exist\": rpc error: code = Unknown desc = Error response from daemon: pull access denied for nonexistent-registry.example.com/nonexistent-image, repository does not exist or may require 'docker login'"
        firstTimestamp: "<timestamp>"
        lastTimestamp: "<timestamp>"
        count: <number>
      - type: Warning
        reason: ImagePullBackOff
        message: "Back-off pulling image \"nonexistent-registry.example.com/nonexistent-image:does-not-exist\""
        firstTimestamp: "<timestamp>"
        lastTimestamp: "<timestamp>"
        count: <number>
    normalizedReasons:
      - "ErrImagePull"
      - "ImagePullBackOff"
```

#### Classification

```yaml
classification:
  category: "ImagePullError"
  severity: "Warning"
  confidence: 1.0 # High confidence when ImagePullBackOff/ErrImagePull events present
  primaryEvidence:
    - "eventSummary.events:reason=ImagePullBackOff"
    - "eventSummary.events:reason=ErrImagePull"
  timestamp: "<timestamp>"
```

## Expected Behavior

1. **Immediate Detection**: The controller should detect the pod creation failure and create an Incident resource within seconds.

2. **Evidence Collection**: The worker will collect:
   - Pod status showing the pod stuck in Pending
   - Kubernetes events with `ErrImagePull` or `ImagePullBackOff` reasons
   - Container image name from pod spec

3. **Deterministic Classification**: The image pull error classifier should identify this as `ImagePullError` with high confidence (1.0) because:
   - `ImagePullBackOff` or `ErrImagePull` events are present

4. **AI Analysis (optional)**: If AI is configured and enabled, the system may provide additional hypotheses and suggested fixes.

5. **Incident Lifecycle**: The incident should progress through states:
   - `Pending` → `CollectingEvidence` → `Analyzed` → `Notified` (if notifications configured)

## Verification Commands

```bash
# Check pod status (should be ImagePullBackOff)
kubectl get pods -n demo-image-pull-error

# View pod details and events
kubectl describe pod -n demo-image-pull-error -l app=image-pull-error-demo-workload

# Check for image pull events
kubectl get events -n demo-image-pull-error --field-selector reason=ErrImagePull
kubectl get events -n demo-image-pull-error --field-selector reason=ImagePullBackOff

# View incident details
kubectl get incidents -n demo-image-pull-error -o yaml

# Watch incident status updates
kubectl get incidents -n demo-image-pull-error -w
```

## Testing Resolution Detection

To test resolution detection, fix the image reference:

1. **Edit the deployment** to use a valid image:
   ```bash
   kubectl edit deployment image-pull-error-demo-workload -n demo-image-pull-error
   ```
   Change the image to a valid one, e.g.:
   ```yaml
   image: busybox:latest
   ```

2. **Wait for pod to start**:
   ```bash
   kubectl get pods -n demo-image-pull-error -w
   ```

3. **Wait for resolution** (15-30 minutes after last failure):
   - The controller checks when pods are healthy (Ready state)
   - After cooldown period, incident state changes to `Resolved`
   - Worker sends resolution notification as thread reply

4. **Verify resolution**:
   ```bash
   # Check incident state
   kubectl get incidents -n demo-image-pull-error
   
   # View incident details
   kubectl get incident <incident-name> -n demo-image-pull-error -o yaml | grep -A 5 "state:"
   
   # Check pod is Running
   kubectl get pods -n demo-image-pull-error
   ```

## Cleanup

To remove the demo workload:

```bash
kubectl delete -k demo/image-pull-error/
```

Or:

```bash
kubectl delete deployment image-pull-error-demo-workload -n demo-image-pull-error
kubectl delete namespace demo-image-pull-error
```

## Troubleshooting

### Incident not created

- Verify the RCA controller is running: `kubectl get pods -l app=kubernetes-rca-controller`
- Check controller logs: `kubectl logs -l app=kubernetes-rca-controller`
- Ensure the controller has proper RBAC permissions to watch pods

### Classification not appearing

- Verify the RCA worker is running: `kubectl get pods -l app=kubernetes-rca-worker`
- Check worker logs: `kubectl logs -l app=kubernetes-rca-worker`
- Ensure the worker can access pod logs and events

### Pod starts successfully

- Check if the image was pulled: `kubectl describe pod -n demo-image-pull-error`
- Verify the deployment references a non-existent image
- Check pod events: `kubectl get events -n demo-image-pull-error`
