# RBAC Documentation

This document explains the RBAC (Role-Based Access Control) configuration for the Kubernetes RCA system, including why cluster-scoped permissions are required.

## Overview

The system uses two separate RBAC configurations:
1. **Controller**: Detects pod failures and creates/updates Incident resources
2. **Worker**: Analyzes pending incidents by collecting evidence and running classification

Each component has its own ServiceAccount, ClusterRole, and ClusterRoleBinding for least-privilege access.

## Cluster-Scoped Permissions

Both controller and worker use **ClusterRoles** (cluster-scoped permissions) instead of **Roles** (namespaced permissions) for the following reasons:

### Controller

The controller needs cluster-scoped permissions because:

1. **Pods across multiple namespaces**: The controller watches pods in `TARGET_NAMESPACES` (configured via environment variable), which can include multiple namespaces (e.g., `default,monitoring,argocd`). Controller-runtime requires cluster-scoped permissions when watching resources across multiple namespaces.

2. **Incidents can be in any target namespace**: The controller creates Incident CRs in the same namespace as the failing pod. Since pods can be in any of the `TARGET_NAMESPACES`, incidents can also be in any of those namespaces.

**Required permissions:**
- `pods`: get, list, watch (cluster-scoped - required for watching across namespaces)
- `replicasets`: get (cluster-scoped - resolves workload owner chain: Deployment → ReplicaSet → Pod)
- `incidents`: get, list, watch, create, update, patch (cluster-scoped - manages incidents across namespaces)
- `incidents/status`: get, update, patch (cluster-scoped - updates status across namespaces)

### Worker

The worker needs cluster-scoped permissions because:

1. **Incidents across multiple namespaces**: The worker watches Incident CRs in `TARGET_NAMESPACES`, which can include multiple namespaces. Controller-runtime requires cluster-scoped permissions when watching resources across multiple namespaces.

2. **Accessing resources for incidents in any namespace**: When analyzing an incident, the worker needs to access pods, events, and logs in the same namespace as the incident. Since incidents can be in any of the `TARGET_NAMESPACES`, these resources can also be in any of those namespaces.

**Required permissions:**
- `incidents`: get, list, watch, update, patch (cluster-scoped - required for watching across namespaces)
- `incidents/status`: get, update, patch (cluster-scoped - updates status across namespaces)
- `pods`: get, list, watch (cluster-scoped - reads pod status/evidence for incidents in any namespace)
- `pods/log`: get (cluster-scoped - reads pod logs for incidents in any namespace)
- `events`: get, list, watch (cluster-scoped - reads events for incidents in any namespace)
- `secrets`: get (cluster-scoped - reads AI API keys; typically in same namespace as worker)

## Permission Reduction

The following permissions were removed from the original configuration:

### Controller

- **Removed**: `deployments`, `statefulsets` list/watch
  - **Reason**: Controller only needs to read ReplicaSet owner references to resolve the Deployment owner. It doesn't need to list or watch Deployments/StatefulSets directly. The pod's owner reference chain provides all needed information.

- **Removed**: `events` list/watch (controller doesn't collect events)
- **Removed**: `secrets` get/list/watch (controller doesn't access secrets)
- **Removed**: `pods/log` get (controller doesn't collect logs)

### Worker

- **Removed**: `deployments`, `statefulsets`, `replicasets` list/watch
  - **Reason**: Worker doesn't need to access workload resources directly. All necessary workload information is already captured in the Incident's `Spec.WorkloadRef` field.

- **Removed**: `secrets` list/watch
  - **Reason**: Worker only needs to `get` a specific secret for AI API keys (configured via `AI_API_KEY_SECRET_NAME` and `AI_API_KEY_SECRET_NAMESPACE`). List/watch is unnecessary.

## Security Considerations

1. **Least Privilege**: Each component has only the minimum permissions required for its specific responsibilities.

2. **Namespace Scoping**: While permissions are cluster-scoped, both components are configured with `TARGET_NAMESPACES` to limit the namespaces they actually process.

3. **Read-Only for Evidence**: The worker uses read-only permissions (`get`, `list`, `watch`) for most evidence collection (pods, events, logs). Write permissions are limited to updating Incident resources.

4. **Secret Access**: The worker only needs `get` permission for a specific secret (AI API key). The secret name and namespace are configured via environment variables.

## Future Improvements

If the system is refactored to operate in a single namespace, the cluster-scoped permissions could be replaced with namespaced Roles. However, this would require:

1. Ensuring all pods monitored by the controller are in the same namespace
2. Ensuring all incidents are created in the same namespace
3. Updating controller-runtime configuration to use namespaced watching

Given the multi-namespace monitoring requirement, cluster-scoped permissions are the appropriate choice.
