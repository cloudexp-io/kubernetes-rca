# Storage Mount Error Demo Workload

This demo showcases the Kubernetes RCA system's ability to detect and analyze storage mount error incidents (FailedMount, MountVolume.SetUp failed).

## Overview

The demo deploys a sample workload that references a non-existent PersistentVolumeClaim (PVC), causing `FailedMount` events. The pod will be stuck in `ContainerCreating` state. The RCA controller will detect this failure, create an Incident resource, and the worker will analyze it to produce a `StorageMountError` classification.

## Prerequisites

- Kubernetes cluster (v1.19+)
- kubectl configured to access your cluster
- kustomize (v3.1.0+) or kubectl with --kustomize support (v1.14+)
- The Kubernetes RCA controller and worker must be deployed and running

## Deployment

### Deploy the Storage Mount Error workload:

```bash
kubectl apply -k demo/storage-mount-error/
```

Or using kustomize:

```bash
kustomize build demo/storage-mount-error/ | kubectl apply -f -
```

This will create a namespace `demo-storage-mount-error` and deploy a deployment that references a missing PVC.

### Verify the deployment:

```bash
# Watch the pod status
kubectl get pods -n demo-storage-mount-error -w

# Check pod events
kubectl describe pod -n demo-storage-mount-error -l app=storage-mount-error-demo-workload
```

The pod should be stuck in `ContainerCreating` state with `FailedMount` events.

### Check for Incident creation:

```bash
# List incidents
kubectl get incidents -n demo-storage-mount-error

# Or if incidents are cluster-scoped or in default namespace:
kubectl get incidents --all-namespaces

# View a specific incident
kubectl get incident <incident-name> -n demo-storage-mount-error -o yaml
```

## Expected Incident Output

Once the RCA system processes the incident, you should see an Incident resource with the following characteristics:

### Incident Spec

```yaml
spec:
  workloadRef:
    kind: Deployment
    name: storage-mount-error-demo-workload
  scope:
    namespace: demo-storage-mount-error
    containerName: storage-container
  trigger:
    type: FailedMount
    firstObservedAt: "<timestamp>"
  incidentKey: "demo-storage-mount-error/Deployment/storage-mount-error-demo-workload/storage-container:FailedMount"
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
      - "storage-mount-error-demo-workload-<hash>-<id>"
```

#### Evidence

```yaml
evidence:
  podSnapshot:
    name: "storage-mount-error-demo-workload-<hash>-<id>"
    phase: "Pending" # Pod stuck in ContainerCreating

  eventSummary:
    events:
      - type: Warning
        reason: FailedMount
        message: "MountVolume.SetUp failed for volume \"data-volume\" : persistentvolumeclaim \"missing-pvc\" not found"
        firstTimestamp: "<timestamp>"
        lastTimestamp: "<timestamp>"
        count: <number>
    normalizedReasons:
      - "FailedMount"
```

#### Classification

```yaml
classification:
  category: "StorageMountError"
  severity: "Warning"
  confidence: 1.0 # High confidence when FailedMount events present
  primaryEvidence:
    - "eventSummary.events:reason=FailedMount"
  timestamp: "<timestamp>"
```

## Expected Behavior

1. **Immediate Detection**: The controller should detect the pod creation failure and create an Incident resource within seconds.

2. **Evidence Collection**: The worker will collect:
   - Pod status showing the pod stuck in Pending/ContainerCreating
   - Kubernetes events with `FailedMount` reason
   - Event messages referencing the missing PVC

3. **Deterministic Classification**: The mount error classifier should identify this as `StorageMountError` with high confidence (1.0) because:
   - `FailedMount` events are present

4. **AI Analysis (optional)**: If AI is configured and enabled, the system may provide additional hypotheses and suggested fixes.

5. **Incident Lifecycle**: The incident should progress through states:
   - `Pending` → `CollectingEvidence` → `Analyzed` → `Notified` (if notifications configured)

## Verification Commands

```bash
# Check pod status (should be ContainerCreating)
kubectl get pods -n demo-storage-mount-error

# View pod details and events
kubectl describe pod -n demo-storage-mount-error -l app=storage-mount-error-demo-workload

# Check for mount-related events
kubectl get events -n demo-storage-mount-error --field-selector reason=FailedMount

# View incident details
kubectl get incidents -n demo-storage-mount-error -o yaml

# Watch incident status updates
kubectl get incidents -n demo-storage-mount-error -w
```

## Testing Resolution Detection

To test resolution detection, create the missing PVC:

1. **Create a StorageClass** (if not exists):
   ```bash
   kubectl get storageclass
   # If none exists, create one or use default
   ```

2. **Create the PVC**:
   ```bash
   cat <<EOF | kubectl apply -f -
   apiVersion: v1
   kind: PersistentVolumeClaim
   metadata:
     name: missing-pvc
     namespace: demo-storage-mount-error
   spec:
     accessModes:
       - ReadWriteOnce
     resources:
       requests:
         storage: 1Gi
   EOF
   ```

3. **Wait for pod to start**:
   ```bash
   kubectl get pods -n demo-storage-mount-error -w
   ```

4. **Wait for resolution** (15-30 minutes after last failure):
   - The controller checks when pods are healthy (Ready state)
   - After cooldown period, incident state changes to `Resolved`
   - Worker sends resolution notification as thread reply

5. **Verify resolution**:
   ```bash
   # Check incident state
   kubectl get incidents -n demo-storage-mount-error
   
   # View incident details
   kubectl get incident <incident-name> -n demo-storage-mount-error -o yaml | grep -A 5 "state:"
   
   # Check pod is Running
   kubectl get pods -n demo-storage-mount-error
   ```

## Cleanup

To remove the demo workload:

```bash
kubectl delete -k demo/storage-mount-error/
```

Or:

```bash
kubectl delete deployment storage-mount-error-demo-workload -n demo-storage-mount-error
kubectl delete pvc missing-pvc -n demo-storage-mount-error 2>/dev/null || true
kubectl delete namespace demo-storage-mount-error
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

- Check if the PVC was created: `kubectl get pvc -n demo-storage-mount-error`
- Verify the deployment references the correct PVC name
- Check pod events: `kubectl describe pod -n demo-storage-mount-error`
