# Probe Failure Demo Workload

This demo showcases the Kubernetes RCA system's ability to detect and analyze probe failure incidents (liveness/readiness probe failures).

## Overview

The demo deploys a sample workload with misconfigured liveness and readiness probes that check non-existent endpoints (`/healthz` and `/readyz`). This causes the probes to fail repeatedly, generating `Unhealthy` events. The RCA controller will detect this failure, create an Incident resource, and the worker will analyze it to produce a `ProbeFailure` classification.

## Prerequisites

- Kubernetes cluster (v1.19+)
- kubectl configured to access your cluster
- kustomize (v3.1.0+) or kubectl with --kustomize support (v1.14+)
- The Kubernetes RCA controller and worker must be deployed and running

## Deployment

### Deploy the Probe Failure workload:

```bash
kubectl apply -k demo/probe-failure/
```

Or using kustomize:

```bash
kustomize build demo/probe-failure/ | kubectl apply -f -
```

This will create a namespace `demo-probe-failure` and deploy a deployment with failing probes.

### Verify the deployment:

```bash
# Watch the pod status
kubectl get pods -n demo-probe-failure -w

# Check pod events
kubectl describe pod -n demo-probe-failure -l app=probe-failure-demo-workload
```

The pod should show `Unhealthy` events and may restart due to liveness probe failures.

### Check for Incident creation:

```bash
# List incidents
kubectl get incidents -n demo-probe-failure

# Or if incidents are cluster-scoped or in default namespace:
kubectl get incidents --all-namespaces

# View a specific incident
kubectl get incident <incident-name> -n demo-probe-failure -o yaml
```

## Expected Incident Output

Once the RCA system processes the incident, you should see an Incident resource with the following characteristics:

### Incident Spec

```yaml
spec:
  workloadRef:
    kind: Deployment
    name: probe-failure-demo-workload
  scope:
    namespace: demo-probe-failure
    containerName: probe-container
  trigger:
    type: Restart  # or CrashLoopBackOff
    firstObservedAt: "<timestamp>"
  incidentKey: "demo-probe-failure/Deployment/probe-failure-demo-workload/probe-container:Restart"
```

### Incident Status

#### Summary

```yaml
status:
  summary:
    state: Analyzed # or Notified/Resolved after processing
    lastUpdatedAt: "<timestamp>"
    lastObservedAt: "<timestamp>"
    restartCountDelta: <number>
    affectedPods:
      - "probe-failure-demo-workload-<hash>-<id>"
```

#### Evidence

```yaml
evidence:
  podSnapshot:
    name: "probe-failure-demo-workload-<hash>-<id>"
    livenessProbe:
      httpGet:
        path: /healthz
        port: 80
    readinessProbe:
      httpGet:
        path: /readyz
        port: 80

  eventSummary:
    events:
      - type: Warning
        reason: Unhealthy
        message: "Liveness probe failed: HTTP probe failed with statuscode: 404"
        firstTimestamp: "<timestamp>"
        lastTimestamp: "<timestamp>"
        count: <number>
      - type: Warning
        reason: Unhealthy
        message: "Readiness probe failed: HTTP probe failed with statuscode: 404"
        firstTimestamp: "<timestamp>"
        lastTimestamp: "<timestamp>"
        count: <number>
    normalizedReasons:
      - "Unhealthy"
      - "BackOff"
```

#### Classification

```yaml
classification:
  category: "ProbeFailure"
  severity: "Warning"
  confidence: 0.95 # High confidence when Unhealthy events + probe config present
  primaryEvidence:
    - "eventSummary.events:reason=Unhealthy"
    - "podSnapshot.probeConfig"
  timestamp: "<timestamp>"
```

## Expected Behavior

1. **Immediate Detection**: The controller should detect the pod restart and create an Incident resource within seconds.

2. **Evidence Collection**: The worker will collect:
   - Pod status showing probe configuration
   - Kubernetes events with `reason: Unhealthy` and messages about probe failures
   - Probe configuration showing the misconfigured endpoints

3. **Deterministic Classification**: The probe failure classifier should identify this as `ProbeFailure` with high confidence (0.95) because:
   - `Unhealthy` events are present
   - Probe configuration is present in pod snapshot

4. **AI Analysis (optional)**: If AI is configured and enabled, the system may provide additional hypotheses and suggested fixes.

5. **Incident Lifecycle**: The incident should progress through states:
   - `Pending` → `CollectingEvidence` → `Analyzed` → `Notified` (if notifications configured)

## Verification Commands

```bash
# Check pod status and restarts
kubectl get pods -n demo-probe-failure

# View pod termination details
kubectl describe pod -n demo-probe-failure -l app=probe-failure-demo-workload

# Check for Unhealthy events
kubectl get events -n demo-probe-failure --field-selector reason=Unhealthy

# View incident details
kubectl get incidents -n demo-probe-failure -o yaml

# Watch incident status updates
kubectl get incidents -n demo-probe-failure -w
```

## Testing Resolution Detection

To test resolution detection, fix the probe configuration:

1. **Edit the deployment** to use correct probe paths:
   ```bash
   kubectl edit deployment probe-failure-demo-workload -n demo-probe-failure
   ```
   Change the probe paths from `/healthz` and `/readyz` to `/` (which nginx serves)

2. **Wait for resolution** (15-30 minutes after last failure):
   - The controller checks when pods are healthy (Ready state)
   - After cooldown period, incident state changes to `Resolved`
   - Worker sends resolution notification as thread reply

3. **Verify resolution**:
   ```bash
   # Check incident state
   kubectl get incidents -n demo-probe-failure
   
   # View incident details
   kubectl get incident <incident-name> -n demo-probe-failure -o yaml | grep -A 5 "state:"
   
   # Check pod is Ready
   kubectl get pods -n demo-probe-failure
   ```

## Cleanup

To remove the demo workload:

```bash
kubectl delete -k demo/probe-failure/
```

Or:

```bash
kubectl delete deployment probe-failure-demo-workload -n demo-probe-failure
kubectl delete namespace demo-probe-failure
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

### Pod not showing probe failures

- Check if probes are configured: `kubectl describe pod -n demo-probe-failure`
- Verify the probe endpoints don't exist (404 errors expected)
- Ensure the cluster has kubelet probe functionality enabled
