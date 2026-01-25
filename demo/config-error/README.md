# Config Error Demo Workload

This demo showcases the Kubernetes RCA system's ability to detect and analyze configuration error incidents (missing ConfigMaps/Secrets, invalid config).

## Overview

The demo deploys a sample workload that references a non-existent ConfigMap, causing `CreateContainerConfigError` events. The pod will never reach the Running state. The RCA controller will detect this failure, create an Incident resource, and the worker will analyze it.

## Prerequisites

- Kubernetes cluster (v1.19+)
- kubectl configured to access your cluster
- kustomize (v3.1.0+) or kubectl with --kustomize support (v1.14+)
- The Kubernetes RCA controller and worker must be deployed and running

## Deployment

### Deploy the Config Error workload:

```bash
kubectl apply -k demo/config-error/
```

Or using kustomize:

```bash
kustomize build demo/config-error/ | kubectl apply -f -
```

This will create a namespace `demo-config-error` and deploy a deployment that references a missing ConfigMap.

### Verify the deployment:

```bash
# Watch the pod status
kubectl get pods -n demo-config-error -w

# Check pod events
kubectl describe pod -n demo-config-error -l app=config-error-demo-workload
```

The pod should be stuck in `ContainerCreating` or show `CreateContainerConfigError` status.

### Check for Incident creation:

```bash
# List incidents
kubectl get incidents -n demo-config-error

# Or if incidents are cluster-scoped or in default namespace:
kubectl get incidents --all-namespaces

# View a specific incident
kubectl get incident <incident-name> -n demo-config-error -o yaml
```

## Expected Incident Output

Once the RCA system processes the incident, you should see an Incident resource with the following characteristics:

### Incident Spec

```yaml
spec:
  workloadRef:
    kind: Deployment
    name: config-error-demo-workload
  scope:
    namespace: demo-config-error
    containerName: config-container
  trigger:
    type: CreateContainerConfigError
    firstObservedAt: "<timestamp>"
  incidentKey: "demo-config-error/Deployment/config-error-demo-workload/config-container:CreateContainerConfigError"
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
      - "config-error-demo-workload-<hash>-<id>"
```

#### Evidence

```yaml
evidence:
  podSnapshot:
    name: "config-error-demo-workload-<hash>-<id>"
    phase: "Pending" # Pod never reaches Running

  eventSummary:
    events:
      - type: Warning
        reason: Failed
        message: "Error: configmap \"missing-config-map\" not found"
        firstTimestamp: "<timestamp>"
        lastTimestamp: "<timestamp>"
        count: <number>
      - type: Warning
        reason: FailedCreatePodSandbox
        message: "CreateContainerConfigError: configmap \"missing-config-map\" not found"
        firstTimestamp: "<timestamp>"
        lastTimestamp: "<timestamp>"
        count: <number>
    normalizedReasons:
      - "Failed"
      - "FailedCreatePodSandbox"
```

#### Classification

The system may classify this as `ConfigError` if there's a deterministic classifier, or as `Unknown` if the classifier isn't implemented yet. The classification should reference the missing config in evidence.

## Expected Behavior

1. **Immediate Detection**: The controller should detect the pod creation failure and create an Incident resource within seconds.

2. **Evidence Collection**: The worker will collect:
   - Pod status showing the pod stuck in Pending/ContainerCreating
   - Kubernetes events with `CreateContainerConfigError` or `Failed` reasons
   - Event messages referencing the missing ConfigMap

3. **Classification**: The system should identify this as a configuration error based on:
   - Events referencing missing ConfigMaps/Secrets
   - Pod never reaching Running state

4. **AI Analysis (optional)**: If AI is configured and enabled, the system may provide additional hypotheses and suggested fixes.

5. **Incident Lifecycle**: The incident should progress through states:
   - `Pending` → `CollectingEvidence` → `Analyzed` → `Notified` (if notifications configured)

## Verification Commands

```bash
# Check pod status (should be Pending/ContainerCreating)
kubectl get pods -n demo-config-error

# View pod details and events
kubectl describe pod -n demo-config-error -l app=config-error-demo-workload

# Check for config-related events
kubectl get events -n demo-config-error --field-selector reason=Failed

# View incident details
kubectl get incidents -n demo-config-error -o yaml

# Watch incident status updates
kubectl get incidents -n demo-config-error -w
```

## Testing Resolution Detection

To test resolution detection, create the missing ConfigMap:

1. **Create the ConfigMap**:
   ```bash
   kubectl create configmap missing-config-map -n demo-config-error --from-literal=app.conf="server_name=example"
   ```

2. **Wait for pod to start**:
   ```bash
   kubectl get pods -n demo-config-error -w
   ```

3. **Wait for resolution** (15-30 minutes after last failure):
   - The controller checks when pods are healthy (Ready state)
   - After cooldown period, incident state changes to `Resolved`
   - Worker sends resolution notification as thread reply

4. **Verify resolution**:
   ```bash
   # Check incident state
   kubectl get incidents -n demo-config-error
   
   # View incident details
   kubectl get incident <incident-name> -n demo-config-error -o yaml | grep -A 5 "state:"
   
   # Check pod is Running
   kubectl get pods -n demo-config-error
   ```

## Cleanup

To remove the demo workload:

```bash
kubectl delete -k demo/config-error/
```

Or:

```bash
kubectl delete deployment config-error-demo-workload -n demo-config-error
kubectl delete configmap missing-config-map -n demo-config-error 2>/dev/null || true
kubectl delete namespace demo-config-error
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

- Check if the ConfigMap was created: `kubectl get configmap -n demo-config-error`
- Verify the deployment references the correct ConfigMap name
- Check pod events: `kubectl describe pod -n demo-config-error`
