# Dependency Unavailable Demo Workload

This demo showcases the Kubernetes RCA system's ability to detect and analyze dependency unavailable incidents (connection errors, DNS resolution failures, timeouts to upstream services).

## Overview

The demo deploys a sample workload that attempts to connect to a non-existent service (`database-service`), causing connection refused errors in logs. The application will keep running but log connection errors. The RCA controller will detect pod restarts (if the app crashes) or the worker may detect dependency issues from logs. The worker will analyze it to produce a `DependencyUnavailable` classification.

## Prerequisites

- Kubernetes cluster (v1.19+)
- kubectl configured to access your cluster
- kustomize (v3.1.0+) or kubectl with --kustomize support (v1.14+)
- The Kubernetes RCA controller and worker must be deployed and running

## Deployment

### Deploy the Dependency Unavailable workload:

```bash
kubectl apply -k demo/dependency-unavailable/
```

Or using kustomize:

```bash
kustomize build demo/dependency-unavailable/ | kubectl apply -f -
```

This will create a namespace `demo-dependency-unavailable` and deploy a deployment that tries to connect to a missing service.

### Verify the deployment:

```bash
# Watch the pod status
kubectl get pods -n demo-dependency-unavailable -w

# Check pod logs for connection errors
kubectl logs -n demo-dependency-unavailable -l app=dependency-unavailable-demo-workload --tail=20

# Check pod events
kubectl describe pod -n demo-dependency-unavailable -l app=dependency-unavailable-demo-workload
```

The pod should be running but logs should show connection errors.

### Check for Incident creation:

```bash
# List incidents
kubectl get incidents -n demo-dependency-unavailable

# Or if incidents are cluster-scoped or in default namespace:
kubectl get incidents --all-namespaces

# View a specific incident
kubectl get incident <incident-name> -n demo-dependency-unavailable -o yaml
```

**Note**: This demo may require the application to crash or restart for an incident to be created, as the controller primarily detects pod restarts. The dependency classification happens during analysis of logs and events.

## Expected Incident Output

Once the RCA system processes the incident, you should see an Incident resource with the following characteristics:

### Incident Spec

```yaml
spec:
  workloadRef:
    kind: Deployment
    name: dependency-unavailable-demo-workload
  scope:
    namespace: demo-dependency-unavailable
    containerName: app-container
  trigger:
    type: Restart # or CrashLoopBackOff if app crashes
    firstObservedAt: "<timestamp>"
  incidentKey: "demo-dependency-unavailable/Deployment/dependency-unavailable-demo-workload/app-container:Restart"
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
      - "dependency-unavailable-demo-workload-<hash>-<id>"
```

#### Evidence

```yaml
evidence:
  podSnapshot:
    name: "dependency-unavailable-demo-workload-<hash>-<id>"
    exitCode: <number> # If app crashes

  logSummary:
    excerpts:
      - content: "Attempting to connect to database-service:5432..."
      - content: "ERROR: Failed to connect to database-service:5432 - connection refused"
      - content: "ERROR: Dependency unavailable: database-service"
    keyLines:
      - "ERROR: Failed to connect to database-service:5432 - connection refused"
      - "ERROR: Dependency unavailable: database-service"
```

#### Classification

```yaml
classification:
  category: "DependencyUnavailable"
  severity: "Warning"
  confidence: 0.7 # Medium confidence when connection errors detected in logs
  primaryEvidence:
    - "logSummary.keyLines:connection refused"
    - "logSummary.keyLines:Dependency unavailable"
  timestamp: "<timestamp>"
```

## Expected Behavior

1. **Detection**: The controller may detect pod restarts if the application crashes, or the worker may identify dependency issues from logs during analysis.

2. **Evidence Collection**: The worker will collect:
   - Pod status and logs
   - Log excerpts showing connection errors
   - Key lines extracted from logs indicating dependency failures

3. **Deterministic Classification**: The dependency unavailable classifier should identify this as `DependencyUnavailable` with medium confidence (0.7) because:
   - Logs contain connection refused/timeout errors
   - Logs reference unavailable dependencies

4. **AI Analysis (optional)**: If AI is configured and enabled, the system may provide additional hypotheses and suggested fixes.

5. **Incident Lifecycle**: The incident should progress through states:
   - `Pending` → `CollectingEvidence` → `Analyzed` → `Notified` (if notifications configured)

## Verification Commands

```bash
# Check pod status
kubectl get pods -n demo-dependency-unavailable

# View pod logs for connection errors
kubectl logs -n demo-dependency-unavailable -l app=dependency-unavailable-demo-workload --tail=50

# View pod details
kubectl describe pod -n demo-dependency-unavailable -l app=dependency-unavailable-demo-workload

# View incident details
kubectl get incidents -n demo-dependency-unavailable -o yaml

# Watch incident status updates
kubectl get incidents -n demo-dependency-unavailable -w
```

## Testing Resolution Detection

To test resolution detection, create the missing dependency service:

1. **Create a Service** for the dependency:
   ```bash
   cat <<EOF | kubectl apply -f -
   apiVersion: v1
   kind: Service
   metadata:
     name: database-service
     namespace: demo-dependency-unavailable
   spec:
     ports:
       - port: 5432
         targetPort: 5432
     selector:
       app: database
   EOF
   ```

2. **Create a simple database pod** (optional, for full resolution):
   ```bash
   cat <<EOF | kubectl apply -f -
   apiVersion: apps/v1
   kind: Deployment
   metadata:
     name: database
     namespace: demo-dependency-unavailable
   spec:
     replicas: 1
     selector:
       matchLabels:
         app: database
     template:
       metadata:
         labels:
           app: database
       spec:
         containers:
           - name: db
             image: postgres:alpine
             env:
               - name: POSTGRES_PASSWORD
                 value: "password"
             ports:
               - containerPort: 5432
   EOF
   ```

3. **Wait for resolution** (15-30 minutes after last failure):
   - The controller checks when pods are healthy (Ready state)
   - After cooldown period, incident state changes to `Resolved`
   - Worker sends resolution notification as thread reply

4. **Verify resolution**:
   ```bash
   # Check incident state
   kubectl get incidents -n demo-dependency-unavailable
   
   # View incident details
   kubectl get incident <incident-name> -n demo-dependency-unavailable -o yaml | grep -A 5 "state:"
   
   # Check pod logs (should show successful connections)
   kubectl logs -n demo-dependency-unavailable -l app=dependency-unavailable-demo-workload --tail=20
   ```

## Cleanup

To remove the demo workload:

```bash
kubectl delete -k demo/dependency-unavailable/
```

Or:

```bash
kubectl delete deployment dependency-unavailable-demo-workload -n demo-dependency-unavailable
kubectl delete service database-service -n demo-dependency-unavailable 2>/dev/null || true
kubectl delete deployment database -n demo-dependency-unavailable 2>/dev/null || true
kubectl delete namespace demo-dependency-unavailable
```

## Troubleshooting

### Incident not created

- Verify the RCA controller is running: `kubectl get pods -l app=kubernetes-rca-controller`
- Check controller logs: `kubectl logs -l app=kubernetes-rca-controller`
- Note: This demo may require the app to crash/restart for incident creation, as the controller primarily detects pod restarts
- Check if the app is actually crashing: `kubectl get pods -n demo-dependency-unavailable`

### Classification not appearing

- Verify the RCA worker is running: `kubectl get pods -l app=kubernetes-rca-worker`
- Check worker logs: `kubectl logs -l app=kubernetes-rca-worker`
- Ensure the worker can access pod logs and events
- Check that logs contain connection error messages

### Pod not showing connection errors

- Check pod logs: `kubectl logs -n demo-dependency-unavailable -l app=dependency-unavailable-demo-workload`
- Verify the service doesn't exist: `kubectl get svc -n demo-dependency-unavailable`
- Ensure the application is attempting connections
