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

| Demo                   | Failure Playbook          | Category              |
| ---------------------- | ------------------------- | --------------------- |
| OOM                    | #1 OOMKilled              | OOMKilled             |
| Probe Failure          | #2 Probe Failure          | ProbeFailure          |
| Application Crash      | #3 Application Crash      | ApplicationCrash      |
| Config Error           | #4 Config Error           | ConfigError           |
| Image Pull Error       | #5 Image Pull Error       | ImagePullError        |
| Storage Mount Error    | #6 Storage / Mount Error  | StorageMountError     |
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
