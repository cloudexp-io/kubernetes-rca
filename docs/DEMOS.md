# Demo Workloads Guide

This guide explains how to use the demo workloads in the `demo/` directory to test and understand the Kubernetes RCA system's failure detection and analysis capabilities.

## Overview

The `demo/` directory contains pre-configured workloads that demonstrate different failure scenarios. Each demo corresponds to a failure playbook from [FAILURE_PLAYBOOKS.md](FAILURE_PLAYBOOKS.md) and shows how the RCA system detects, analyzes, and classifies specific types of Kubernetes failures.

## Prerequisites

- **Kubernetes cluster** (v1.19 or later)
- **kubectl** configured to access your cluster
- **kustomize** v3.8.0+ (included in kubectl 1.14+)
- **Kubernetes RCA operator** deployed and running (see [QUICKSTART.md](QUICKSTART.md))

---

## Available Demos

The following demos are available, each demonstrating a specific failure pattern:

| Demo                       | Failure Type          | Description                       |
| -------------------------- | --------------------- | --------------------------------- |
| **OOM**                    | OOMKilled             | Container exceeds memory limits   |
| **Probe Failure**          | ProbeFailure          | Liveness/readiness probes fail    |
| **Application Crash**      | ApplicationCrash      | Application crashes with errors   |
| **Config Error**           | ConfigError           | Missing or invalid configuration  |
| **Image Pull Error**       | ImagePullError        | Container image cannot be pulled  |
| **Storage Mount Error**    | StorageMountError     | Volume mount failures             |
| **Dependency Unavailable** | DependencyUnavailable | Required dependencies unavailable |

---

## Quick Start

### 1. Deploy the Kubernetes RCA Operator

First, ensure the RCA operator is deployed:

```bash
kubectl apply -k examples/minimal-deterministic-only
```

Verify it's running:

```bash
kubectl get pods -l app=kubernetes-rca-controller
kubectl get pods -l app=kubernetes-rca-worker
```

### 2. Deploy a Demo

Choose a demo from the list above and deploy it:

```bash
# Example: Deploy the OOM demo
kubectl apply -k demo/

# Or deploy a specific demo
kubectl apply -k demo/probe-failure/
kubectl apply -k demo/application-crash/
# ... etc
```

### 3. Watch for Incidents

Monitor the creation and analysis of incidents:

```bash
# Watch all incidents
kubectl get incidents --all-namespaces -w

# Or watch incidents in a specific namespace
kubectl get incidents -n demo-oom -w
```

### 4. View Incident Details

Once an incident is created and analyzed, view its details:

```bash
# List incidents
kubectl get incidents -n <demo-namespace>

# View full incident details
kubectl get incident <incident-name> -n <demo-namespace> -o yaml

# View classification
kubectl get incident <incident-name> -n <demo-namespace> -o jsonpath='{.status.classification}'
```

---

## Demo-Specific Instructions

Each demo has its own README with detailed instructions:

- **OOM Demo**: `demo/README.md` (original demo)
- **Probe Failure**: `demo/probe-failure/README.md`
- **Application Crash**: `demo/application-crash/README.md`
- **Config Error**: `demo/config-error/README.md`
- **Image Pull Error**: `demo/image-pull-error/README.md`
- **Storage Mount Error**: `demo/storage-mount-error/README.md`
- **Dependency Unavailable**: `demo/dependency-unavailable/README.md`

Each README includes:

- Detailed deployment instructions
- Expected incident output
- Verification commands
- Testing resolution detection
- Troubleshooting tips

---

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

# View pod logs
kubectl logs -n <demo-namespace> -l app=<demo-app> --tail=50
```

### Cleanup a Demo

```bash
kubectl delete -k demo/<demo-name>/
```

Or manually:

```bash
kubectl delete deployment <demo-deployment> -n <demo-namespace>
kubectl delete namespace <demo-namespace>
```

---

## Testing Resolution Detection

Most demos support testing the automatic resolution detection feature:

1. **Deploy the demo** - This creates an incident
2. **Fix the underlying issue** - For example:
   - Create missing ConfigMap/PVC
   - Fix probe endpoints
   - Use correct image reference
3. **Wait for resolution** - After 15-30 minutes of no failures, the incident should transition to `Resolved`
4. **Verify resolution**:
   ```bash
   kubectl get incidents -n <demo-namespace>
   kubectl get incident <incident-name> -n <demo-namespace> -o jsonpath='{.status.summary.state}'
   ```

See individual demo README files for specific fix instructions.

---

## Understanding Demo Output

### Incident States

Incidents progress through these states:

- **Pending** - Incident created, waiting for worker
- **CollectingEvidence** - Worker gathering evidence
- **Analyzed** - Analysis complete, classification available
- **Notified** - Notifications sent (if configured)
- **Resolved** - Issue resolved, no failures for cooldown period

### Classification

Each incident includes a classification with:

- **Category** - Failure type (e.g., `OOMKilled`, `ProbeFailure`)
- **Severity** - `Warning` or `Critical`
- **Confidence** - 0.0 to 1.0 (higher = more confident)
- **PrimaryEvidence** - Key indicators that led to classification

### Example Classification

```yaml
classification:
  category: "OOMKilled"
  severity: "Critical"
  confidence: 1.0
  primaryEvidence:
    - "podSnapshot.terminationReason=OOMKilled"
    - "podSnapshot.exitCode=137"
```

---

## Troubleshooting

### No Incidents Created

- Verify RCA controller is running: `kubectl get pods -l app=kubernetes-rca-controller`
- Check controller logs: `kubectl logs -l app=kubernetes-rca-controller`
- Ensure controller has RBAC permissions to watch pods
- Verify the demo workload is actually failing (check pod status)

### Classification Not Appearing

- Verify RCA worker is running: `kubectl get pods -l app=kubernetes-rca-worker`
- Check worker logs: `kubectl logs -l app=kubernetes-rca-worker`
- Ensure worker can access pod logs and events
- Wait a few moments for analysis to complete

### Demo-Specific Issues

See the individual demo README files for demo-specific troubleshooting guidance.

---

## Next Steps

- **Learn about failure playbooks**: See [FAILURE_PLAYBOOKS.md](FAILURE_PLAYBOOKS.md) for detailed failure pattern definitions
- **Understand the incident model**: See [INCIDENT_MODEL.md](INCIDENT_MODEL.md) for how incidents are structured
- **Explore evidence collection**: See [EVIDENCE_PACKET.md](EVIDENCE_PACKET.md) for what evidence is collected
- **Configure notifications**: See [NOTIFICATIONS.md](NOTIFICATIONS.md) to set up Slack, PagerDuty, or Alertmanager notifications

---

## Summary

The demo workloads provide a hands-on way to:

- ✅ Test the RCA system's detection capabilities
- ✅ Understand how different failures are classified
- ✅ Verify deterministic classifiers work correctly
- ✅ Test resolution detection
- ✅ Learn the incident lifecycle

Each demo is self-contained and can be deployed independently. Start with the OOM demo for a complete example, then explore other failure types to see how the system handles different scenarios.
