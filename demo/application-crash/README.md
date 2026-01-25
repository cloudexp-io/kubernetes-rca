# Application Crash Demo Workload

This demo showcases the Kubernetes RCA system's ability to detect and analyze application crash incidents (non-zero exit codes, stack traces, panics).

## Overview

The demo deploys a sample workload that crashes immediately on startup with exit code 1, generating error logs that simulate a panic/stack trace. The RCA controller will detect this failure, create an Incident resource, and the worker will analyze it to produce an `ApplicationCrash` classification.

## Prerequisites

- Kubernetes cluster (v1.19+)
- kubectl configured to access your cluster
- kustomize (v3.1.0+) or kubectl with --kustomize support (v1.14+)
- The Kubernetes RCA controller and worker must be deployed and running

## Deployment

### Deploy the Application Crash workload:

```bash
kubectl apply -k demo/application-crash/
```

Or using kustomize:

```bash
kustomize build demo/application-crash/ | kubectl apply -f -
```

This will create a namespace `demo-application-crash` and deploy a deployment that crashes on startup.

### Verify the deployment:

```bash
# Watch the pod status
kubectl get pods -n demo-application-crash -w

# Check pod events
kubectl describe pod -n demo-application-crash -l app=application-crash-demo-workload
```

The pod should enter a CrashLoopBackOff state after crashing.

### Check for Incident creation:

```bash
# List incidents
kubectl get incidents -n demo-application-crash

# Or if incidents are cluster-scoped or in default namespace:
kubectl get incidents --all-namespaces

# View a specific incident
kubectl get incident <incident-name> -n demo-application-crash -o yaml
```

## Expected Incident Output

Once the RCA system processes the incident, you should see an Incident resource with the following characteristics:

### Incident Spec

```yaml
spec:
  workloadRef:
    kind: Deployment
    name: application-crash-demo-workload
  scope:
    namespace: demo-application-crash
    containerName: crash-container
  trigger:
    type: CrashLoopBackOff
    firstObservedAt: "<timestamp>"
  incidentKey: "demo-application-crash/Deployment/application-crash-demo-workload/crash-container:CrashLoopBackOff"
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
      - "application-crash-demo-workload-<hash>-<id>"
```

#### Evidence

```yaml
evidence:
  podSnapshot:
    name: "application-crash-demo-workload-<hash>-<id>"
    exitCode: 1 # Non-zero exit code indicating crash
    terminationReason: "Error" # or empty, but not OOMKilled

  logSummary:
    excerpts:
      - content: "Application starting..."
      - content: "ERROR: Fatal error occurred: database connection failed"
      - content: "panic: runtime error: connection refused"
    keyLines:
      - "panic: runtime error: connection refused"
      - "ERROR: Fatal error occurred: database connection failed"
```

#### Classification

```yaml
classification:
  category: "ApplicationCrash"
  severity: "Critical" # High confidence (0.9+) results in Critical
  confidence: 0.95 # High confidence when panic detected in logs
  primaryEvidence:
    - "logSummary.keyLines:panic: runtime error: connection refused"
    - "podSnapshot.exitCode=1"
  timestamp: "<timestamp>"
```

## Expected Behavior

1. **Immediate Detection**: The controller should detect the pod restart and create an Incident resource within seconds.

2. **Evidence Collection**: The worker will collect:
   - Pod status showing `exitCode: 1` (non-zero, not 137)
   - Log excerpts showing panic/error messages
   - Key lines extracted from logs indicating crash

3. **Deterministic Classification**: The application crash classifier should identify this as `ApplicationCrash` with high confidence (0.9-0.95) because:
   - Non-zero exit code (1) is present and not 137 (OOMKilled)
   - Logs contain panic/error indicators

4. **AI Analysis (optional)**: If AI is configured and enabled, the system may provide additional hypotheses and suggested fixes.

5. **Incident Lifecycle**: The incident should progress through states:
   - `Pending` → `CollectingEvidence` → `Analyzed` → `Notified` (if notifications configured)

## Verification Commands

```bash
# Check pod status and restarts
kubectl get pods -n demo-application-crash

# View pod termination details
kubectl describe pod -n demo-application-crash -l app=application-crash-demo-workload

# Check pod logs for crash messages
kubectl logs -n demo-application-crash -l app=application-crash-demo-workload --tail=20

# View incident details
kubectl get incidents -n demo-application-crash -o yaml

# Watch incident status updates
kubectl get incidents -n demo-application-crash -w
```

## Testing Resolution Detection

To test resolution detection, fix the application:

1. **Edit the deployment** to remove the crash:
   ```bash
   kubectl edit deployment application-crash-demo-workload -n demo-application-crash
   ```
   Change the command to a simple loop that doesn't exit:
   ```yaml
   command:
     - /bin/sh
     - -c
     - |
       echo "Application started successfully"
       while true; do
         echo "Running normally at $(date)"
         sleep 10
       done
   ```

2. **Wait for resolution** (15-30 minutes after last failure):
   - The controller checks when pods are healthy (Ready state)
   - After cooldown period, incident state changes to `Resolved`
   - Worker sends resolution notification as thread reply

3. **Verify resolution**:
   ```bash
   # Check incident state
   kubectl get incidents -n demo-application-crash
   
   # View incident details
   kubectl get incident <incident-name> -n demo-application-crash -o yaml | grep -A 5 "state:"
   
   # Check pod is Ready
   kubectl get pods -n demo-application-crash
   ```

## Cleanup

To remove the demo workload:

```bash
kubectl delete -k demo/application-crash/
```

Or:

```bash
kubectl delete deployment application-crash-demo-workload -n demo-application-crash
kubectl delete namespace demo-application-crash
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

### Pod not crashing

- Check pod logs: `kubectl logs -n demo-application-crash -l app=application-crash-demo-workload`
- Verify the exit code: `kubectl describe pod -n demo-application-crash`
- Ensure the container command is executing correctly
