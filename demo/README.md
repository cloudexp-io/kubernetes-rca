# Demo Workloads

This directory contains demo workloads that showcase the Kubernetes RCA system's ability to detect and analyze different types of failure scenarios. Each demo demonstrates a specific failure playbook from [FAILURE_PLAYBOOKS.md](../docs/FAILURE_PLAYBOOKS.md).

## Available Demos

### 1. OOM (Out-Of-Memory) Demo

**Location**: `demo/` (root demo directory)

Demonstrates OOMKilled incidents where containers exceed their memory limits.

- **Deploy**: `kubectl apply -k demo/`
- **Documentation**: See [demo/README.md](README.md) (this file, original OOM demo)

### 2. Probe Failure Demo

**Location**: `demo/probe-failure/`

Demonstrates ProbeFailure incidents where liveness/readiness probes fail repeatedly.

- **Deploy**: `kubectl apply -k demo/probe-failure/`
- **Documentation**: See [demo/probe-failure/README.md](probe-failure/README.md)
- **Failure Type**: ProbeFailure (liveness/readiness probe failures)

### 3. Application Crash Demo

**Location**: `demo/application-crash/`

Demonstrates ApplicationCrash incidents where applications crash with non-zero exit codes and error logs.

- **Deploy**: `kubectl apply -k demo/application-crash/`
- **Documentation**: See [demo/application-crash/README.md](application-crash/README.md)
- **Failure Type**: ApplicationCrash (non-zero exit codes, stack traces, panics)

### 4. Config Error Demo

**Location**: `demo/config-error/`

Demonstrates ConfigError incidents where containers fail to start due to missing or invalid configuration (ConfigMaps/Secrets).

- **Deploy**: `kubectl apply -k demo/config-error/`
- **Documentation**: See [demo/config-error/README.md](config-error/README.md)
- **Failure Type**: ConfigError (CreateContainerConfigError)

### 5. Image Pull Error Demo

**Location**: `demo/image-pull-error/`

Demonstrates ImagePullError incidents where containers cannot start due to image pull failures.

- **Deploy**: `kubectl apply -k demo/image-pull-error/`
- **Documentation**: See [demo/image-pull-error/README.md](image-pull-error/README.md)
- **Failure Type**: ImagePullError (ImagePullBackOff, ErrImagePull)

### 6. Storage Mount Error Demo

**Location**: `demo/storage-mount-error/`

Demonstrates StorageMountError incidents where containers cannot start due to volume mount failures.

- **Deploy**: `kubectl apply -k demo/storage-mount-error/`
- **Documentation**: See [demo/storage-mount-error/README.md](storage-mount-error/README.md)
- **Failure Type**: StorageMountError (FailedMount)

### 7. Dependency Unavailable Demo

**Location**: `demo/dependency-unavailable/`

Demonstrates DependencyUnavailable incidents where applications cannot connect to required dependencies.

- **Deploy**: `kubectl apply -k demo/dependency-unavailable/`
- **Documentation**: See [demo/dependency-unavailable/README.md](dependency-unavailable/README.md)
- **Failure Type**: DependencyUnavailable (connection errors, DNS failures)

## Quick Start

1. **Deploy the Kubernetes RCA operator** (if not already deployed):
   ```bash
   kubectl apply -k examples/minimal-deterministic-only
   ```

2. **Choose a demo** from the list above and deploy it:
   ```bash
   kubectl apply -k demo/<demo-name>/
   ```

3. **Watch for incidents**:
   ```bash
   kubectl get incidents --all-namespaces -w
   ```

4. **View incident details**:
   ```bash
   kubectl get incidents -n <demo-namespace> -o yaml
   ```

## Demo Structure

Each demo follows a consistent structure:

```
demo/
├── <demo-name>/
│   ├── kustomization.yaml    # Kustomize configuration
│   ├── README.md             # Demo-specific documentation
│   └── workload/
│       ├── namespace.yaml    # Namespace for the demo
│       └── deployment.yaml   # Deployment that triggers the failure
```

## Common Operations

### Deploy a Demo

```bash
kubectl apply -k demo/<demo-name>/
```

### Check Demo Status

```bash
# Check pods
kubectl get pods -n <demo-namespace>

# Check incidents
kubectl get incidents -n <demo-namespace>

# View pod events
kubectl describe pod -n <demo-namespace> -l app=<demo-app>
```

### Cleanup a Demo

```bash
kubectl delete -k demo/<demo-name>/
```

## Testing Resolution Detection

Most demos include instructions for testing resolution detection. Generally:

1. Deploy the demo (creates an incident)
2. Fix the underlying issue (e.g., create missing ConfigMap, fix probe path)
3. Wait 15-30 minutes for the cooldown period
4. Verify the incident state changes to `Resolved`

See individual demo README files for specific instructions.

## Mapping to Failure Playbooks

These demos correspond to the failure playbooks defined in [FAILURE_PLAYBOOKS.md](../docs/FAILURE_PLAYBOOKS.md):

| Demo | Failure Playbook | Category |
|------|-----------------|----------|
| OOM | #1 OOMKilled | OOMKilled |
| Probe Failure | #2 Probe Failure | ProbeFailure |
| Application Crash | #3 Application Crash | ApplicationCrash |
| Config Error | #4 Config Error | ConfigError |
| Image Pull Error | #5 Image Pull Error | ImagePullError |
| Storage Mount Error | #6 Storage / Mount Error | StorageMountError |
| Dependency Unavailable | #7 Dependency Unavailable | DependencyUnavailable |

## Troubleshooting

### Incident not created

- Verify the RCA controller is running: `kubectl get pods -l app=kubernetes-rca-controller`
- Check controller logs: `kubectl logs -l app=kubernetes-rca-controller`
- Ensure the controller has proper RBAC permissions to watch pods

### Classification not appearing

- Verify the RCA worker is running: `kubectl get pods -l app=kubernetes-rca-worker`
- Check worker logs: `kubectl logs -l app=kubernetes-rca-worker`
- Ensure the worker can access pod logs and events

### Demo-specific issues

See the individual demo README files for demo-specific troubleshooting guidance.

---

# OOM Demo Workload (Original)

This demo showcases the Kubernetes RCA system's ability to detect and analyze Out-Of-Memory (OOM) incidents.

## Overview

The demo deploys a sample workload that is designed to exceed its memory limits, causing the container to be OOMKilled. The RCA controller will detect this failure, create an Incident resource, and the worker will analyze it to produce a classification.

## Prerequisites

- Kubernetes cluster (v1.19+)
- kubectl configured to access your cluster
- kustomize (v3.1.0+) or kubectl with --kustomize support (v1.14+)
- The Kubernetes RCA controller and worker must be deployed and running

## Deployment

### Deploy the OOM workload:

```bash
kubectl apply -k demo/
```

Or using kustomize:

```bash
kustomize build demo/ | kubectl apply -f -
```

This will create a namespace `demo-oom` (or use the default namespace if you modify the kustomization) and deploy a deployment that will OOM.

### Verify the deployment:

```bash
# Watch the pod status
kubectl get pods -n demo-oom -w

# Check pod events
kubectl describe pod -n demo-oom -l app=oom-demo-workload
```

The pod should enter a CrashLoopBackOff state after being OOMKilled.

### Check for Incident creation:

```bash
# List incidents
kubectl get incidents -n demo-oom

# Or if incidents are cluster-scoped or in default namespace:
kubectl get incidents --all-namespaces

# View a specific incident
kubectl get incident <incident-name> -n demo-oom -o yaml
```

## Expected Incident Output

Once the RCA system processes the incident, you should see an Incident resource with the following characteristics:

### Incident Spec

```yaml
spec:
  workloadRef:
    kind: Deployment
    name: oom-demo-workload
  scope:
    namespace: demo-oom
    containerName: oom-container
  trigger:
    type: OOMKilled
    firstObservedAt: "<timestamp>"
  incidentKey: "demo-oom/Deployment/oom-demo-workload/oom-container:OOMKilled"
```

### Incident Status

#### Summary

```yaml
status:
  summary:
    state: Analyzed # or Notified/Resolved after processing
    lastUpdatedAt: "<timestamp>"
    lastObservedAt: "<timestamp>"
    restartCountDelta: <number> # Number of OOM restarts
    affectedPods:
      - "oom-demo-workload-<hash>-<id>"
```

#### Evidence

```yaml
evidence:
  podSnapshot:
    name: "oom-demo-workload-<hash>-<id>"
    terminationReason: "OOMKilled" # Key indicator
    exitCode: 137 # SIGKILL (128 + 9), typical OOM exit code
    containerImage: "python:3.11-alpine"
    startedAt: "<timestamp>"
    finishedAt: "<timestamp>"

  eventSummary:
    events:
      - type: Warning
        reason: Killing
        message: "Container oom-container is being killed due to memory limit"
        firstTimestamp: "<timestamp>"
        lastTimestamp: "<timestamp>"
        count: <number>
      # Additional events related to the OOM
    normalizedReasons:
      - "Killing"
      - "BackOff"

  logSummary:
    excerpts:
      # Log excerpts showing memory allocation attempts
      - content: "Allocating 100MB..."
      - content: "Total allocated: 100MB"
      - content: "Allocating 50MB..."
      # Process will be killed before completing
    keyLines:
      - "Memory allocation patterns indicating memory growth"

  resourceSnapshot:
    requests:
      memory: "64Mi"
      cpu: "100m"
    limits:
      memory: "128Mi" # The limit that was exceeded
      cpu: "200m"
```

#### Classification

```yaml
classification:
  category: "OOMKilled"
  severity: "Critical"
  confidence: 1.0 # High confidence for OOM detection
  primaryEvidence:
    - "podSnapshot.terminationReason=OOMKilled"
    # Or: "podSnapshot.exitCode=137"
  timestamp: "<timestamp>"
```

#### Hypotheses (if AI is enabled)

The system may generate hypotheses such as:

```yaml
hypotheses:
  - title: "Memory limit exceeded due to unbounded memory allocation"
    description: "The container was terminated because it exceeded its memory limit of 128Mi. The application appears to be allocating memory in an unbounded fashion."
    confidence: 0.95
    evidence:
      - "podSnapshot.terminationReason=OOMKilled"
      - "resourceSnapshot.limits.memory=128Mi"
      - "logSummary showing memory allocation patterns"
    suggestedFixes:
      - "Increase memory limit if workload genuinely needs more memory"
      - "Fix memory leak in application code"
      - "Review memory allocation patterns and implement bounds"
    verificationSteps:
      - "Check container logs for memory allocation patterns"
      - "Review application code for unbounded memory growth"
      - "Compare memory requests vs actual usage patterns"
```

## Expected Behavior

1. **Immediate Detection**: The controller should detect the pod restart and create an Incident resource within seconds.

2. **Evidence Collection**: The worker will collect:

   - Pod status showing `terminationReason: OOMKilled` and `exitCode: 137`
   - Kubernetes events with `reason: Killing` and messages about memory limits
   - Log excerpts showing memory allocation attempts
   - Resource limits showing the exceeded memory limit

3. **Deterministic Classification**: The OOM classifier should identify this as `OOMKilled` with high confidence (1.0) because:

   - `terminationReason == "OOMKilled"` is the primary indicator
   - Or `exitCode == 137` (SIGKILL) combined with Killing events mentioning memory

4. **AI Analysis (optional)**: If AI is configured and enabled, the system may provide additional hypotheses and suggested fixes.

5. **Incident Lifecycle**: The incident should progress through states:
   - `Pending` → `CollectingEvidence` → `Analyzed` → `Notified` (if notifications configured)

## Verification Commands

```bash
# Check pod status and restarts
kubectl get pods -n demo-oom

# View pod termination details
kubectl describe pod -n demo-oom -l app=oom-demo-workload

# Check for OOM events
kubectl get events -n demo-oom --field-selector reason=Killing

# View incident details
kubectl get incidents -n demo-oom -o yaml

# Watch incident status updates
kubectl get incidents -n demo-oom -w
```

## Testing Resolution Detection

The demo deployment includes a **fixed version** that doesn't OOM, allowing you to test the automatic resolution detection feature.

### How Resolution Detection Works

1. **Deploy the demo** (creates OOM incident):
   ```bash
   kubectl apply -k demo/
   ```

2. **Wait for incident to be created and analyzed**:
   ```bash
   # Watch incidents
   kubectl get incidents -n demo-oom -w
   ```

3. **The deployment is already fixed** - it runs a simple echo loop instead of allocating memory

4. **Wait for resolution** (15-30 minutes after last failure):
   - The controller checks when pods are healthy (Ready state)
   - After cooldown period, incident state changes to `Resolved`
   - Worker sends resolution notification as thread reply

5. **Verify resolution**:
   ```bash
   # Check incident state
   kubectl get incidents -n demo-oom
   
   # View incident details
   kubectl get incident <incident-name> -n demo-oom -o yaml | grep -A 5 "state:"
   
   # Check pod is Ready
   kubectl get pods -n demo-oom
   ```

### To Test OOM Again

If you want to test the OOM scenario again, uncomment the original OOM code in `demo/workload/deployment.yaml` and comment out the fixed version, then reapply:

```bash
# Edit demo/workload/deployment.yaml to swap commented sections
# Then reapply
kubectl apply -k demo/
```

## Cleanup

To remove the demo workload:

```bash
kubectl delete -k demo/
```

Or:

```bash
kubectl delete deployment oom-demo-workload -n demo-oom
kubectl delete namespace demo-oom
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

### Pod not OOMing

- Check if memory limits are actually being enforced
- Verify the pod is using the memory limit: `kubectl top pod -n demo-oom`
- Ensure the cluster has sufficient memory pressure or cgroup limits enabled

### Duplicate Incidents (Fixed)

**Issue (Historical):** Previously, when a pod transitioned between `CrashLoopBackOff` and `Restart` states, the system could create duplicate incidents because these trigger types were treated as different incident keys.

**Fix:** The controller now normalizes `CrashLoopBackOff` and `Restart` triggers to the same base incident key for the same workload/container. This ensures that:
- Only one incident is created per failure pattern
- The incident is updated (not duplicated) when the trigger type changes
- The incident key reflects the current state while maintaining deduplication

**How it works:**
```go
// The fix is implemented in internal/controller/incident_controller.go
// computeBaseIncidentKey() normalizes CrashLoopBackOff and Restart to the same base key
// findExistingIncident() checks both exact matches and base key matches
```

**To verify the fix is working:**
```bash
# Check that only one incident exists for the demo workload
kubectl get incidents -n demo-oom

# Verify the incident key shows the current trigger type
kubectl get incident <incident-name> -n demo-oom -o jsonpath='{.spec.incidentKey}'

# The incident should update (not duplicate) when pod state changes
```

**If you see duplicate incidents:**
1. Check controller version - ensure you're running the latest version with the fix
2. Verify incidents have different incident keys: `kubectl get incidents -n demo-oom -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.spec.incidentKey}{"\n"}{end}'`
3. Clean up old duplicate incidents manually if needed:
   ```bash
   # List all incidents
   kubectl get incidents -n demo-oom
   
   # Delete duplicate incidents (keep the one with the most recent LastObservedAt)
   kubectl delete incident <duplicate-incident-name> -n demo-oom
   ```
