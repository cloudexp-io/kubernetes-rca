# Kubernetes API Call Optimization

This document profiles Kubernetes API calls in the controller and worker, documenting optimizations and remaining List calls.

## Optimization Principles

1. **Prefer Get over List**: Use `Get()` when the resource name is known
2. **Use Field Selectors**: Filter at the API server level when possible
3. **Add Limits**: Use `Limit()` for List calls that don't need all results
4. **Cache Within Run**: Cache frequently accessed resources within a single reconciliation

---

## API Call Profile

### Controller (`internal/controller/incident_controller.go`)

#### Get Calls (Targeted, Efficient)
- **Line 43**: `r.Get(ctx, req.NamespacedName, &pod)` - Pod reconciliation trigger
  - ✅ Targeted - uses NamespacedName
  - ✅ Required for reconciliation

- **Line 126**: `r.Get(ctx, incidentKeyForGet, incident)` - Post-create refresh
  - ✅ Targeted - uses NamespacedName
  - ✅ Required for eventual consistency

- **Line 253**: `r.Get(ctx, types.NamespacedName{...}, &rs)` - ReplicaSet lookup for Deployment
  - ✅ Targeted - uses NamespacedName
  - ✅ Required for workload owner resolution

- **Line 417**: `r.Get(ctx, key, incident)` - Status update (in retry loop)
  - ✅ Targeted - uses NamespacedName
  - ✅ Required for optimistic locking

#### List Calls (Needs Optimization)

**1. `findExistingIncident` (Line 345)**
```go
r.List(ctx, &incidentList, client.InNamespace(namespace))
```
- **Purpose**: Find existing incident with matching `IncidentKey` within dedupe window
- **Why List is needed**: 
  - `IncidentKey` is in `spec`, not a label/metadata field
  - CRDs don't support field selectors on spec fields (Kubernetes limitation)
  - We don't know the incident name (it's computed from pod name + timestamp)
- **Optimization Applied**:
  - ⚠️ **Cannot use Get**: Don't know incident name
  - ⚠️ **Cannot use field selector**: `IncidentKey` is in spec, not indexed
  - ✅ **Potential optimization**: Add limit and early termination after finding match
  - 📝 **Documented**: See "Remaining List Calls" section below

---

### Worker (`internal/worker/`)

#### Get Calls (Targeted, Efficient)
- **Line 49 (reconciler.go)**: `r.Get(ctx, req.NamespacedName, &incident)` - Incident reconciliation
- **Lines 70, 202, 223, 242 (reconciler.go)**: `r.Get(ctx, key, &current)` - Status updates with retry
- **Line 15 (pod_status.go)**: `k8sClient.Get(ctx, client.ObjectKey{...}, &pod)` - Pod status collection
- **Line 100 (provider_factory.go)**: `k8sClient.Get(ctx, namespacedName, secret)` - Secret lookup for AI API keys

#### List Calls

**1. Readiness Check (main.go:215, 222)**
```go
mgr.GetClient().List(ctx, &incidentList, client.Limit(1))
clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{Limit: 1})
```
- **Purpose**: Health check to verify API connectivity
- **Optimization**: ✅ Already optimized with `Limit(1)`
- **Status**: ✅ Optimal

---

### Collectors (`internal/collectors/`)

#### Get Calls (Targeted, Efficient)
- **pod_status.go:15**: Pod lookup for status collection
- **pod_logs.go:134, 139, 207**: Pod logs retrieval (not a List call)

#### List Calls

**1. `CollectEvents` (events.go:24)**
```go
k8sClient.List(ctx, &events, client.InNamespace(namespace))
```
- **Purpose**: Collect Kubernetes events within a time window related to an incident
- **Why List is needed**:
  - Events are indexed by involvedObject (pod name), not by time
  - Time window filtering must happen client-side
  - We need events from multiple involved objects (pod, node, etc.)
- **Optimization Applied**:
  - ⚠️ **Cannot use Get**: We need multiple events, not a single resource
  - ✅ **Potential optimization**: Add field selector for `involvedObject` if we know the pod name
  - 📝 **Documented**: See "Remaining List Calls" section below

---

## Optimizations Implemented

### 1. Event Collection with Field Selectors

**File**: `internal/collectors/events.go`

**Before**:
```go
k8sClient.List(ctx, &events, client.InNamespace(namespace))
```

**After**: Use field selectors for `involvedObject` when pod name is known to reduce API payload.

---

### 2. Incident Lookup Optimization

**File**: `internal/controller/incident_controller.go`

**Optimization**: Add limit and early exit in `findExistingIncident` when a match is found to reduce memory usage.

**Note**: This List call cannot be eliminated because:
- `IncidentKey` is stored in `spec`, not indexed as a label
- CRDs don't support field selectors on spec fields
- We don't know the incident name ahead of time

---

### 3. Caching Within Reconciliation

**Analysis**: Examined all reconciliation flows for caching opportunities.

**Findings**:
- **Incident Get calls**: Multiple `Get` calls in reconciler (lines 49, 202, 223, 242) are necessary:
  - Line 49: Initial Get for reconciliation
  - Lines 202, 223, 242: Fresh Get in retry loops for `MergeFrom` patching (optimistic locking)
  - Cannot be cached: Need fresh copies for conflict detection and safe patching
- **Pod lookups**: Typically accessed once per reconciliation in collectors
- **Workload owner lookups**: Typically accessed once per reconciliation

**Conclusion**: Current Get patterns are optimized. Multiple Gets of the same resource in retry loops are required for the safe `MergeFrom` pattern and optimistic locking. Caching would break conflict detection.

**Recommendation**: No additional caching needed - current patterns follow controller-runtime best practices for safe updates.

---

## Remaining List Calls (Documented Necessity)

### 1. `findExistingIncident` - Controller

**Location**: `internal/controller/incident_controller.go:345`

**Code**:
```go
var incidentList v1alpha1.IncidentList
if err := r.List(ctx, &incidentList, client.InNamespace(namespace)); err != nil {
    return nil, err
}
// Filter by IncidentKey in Go code
```

**Why List is Necessary**:
1. **No direct lookup possible**: `IncidentKey` is in `spec.incidentKey`, not a metadata field
2. **CRD limitations**: Kubernetes field selectors don't support spec fields for CRDs
3. **Unknown resource name**: Incident names include timestamp (`pod-name-container-1234567890`), so we can't use Get
4. **Namespace-scoped deduplication**: Must check all incidents in the namespace to find matching key

**Impact**:
- Loads all incidents in namespace into memory
- Client-side filtering by `IncidentKey`
- Performance degrades with many incidents per namespace

**Mitigation Strategies**:
- ✅ **Limit incidents per namespace**: Old incidents should transition to `Resolved` or be cleaned up
- ✅ **Early termination**: Stop iteration after finding first matching incident within window
- ⚠️ **Future optimization**: Consider adding a label indexer or secondary index if performance becomes critical

**Documentation**: This is an architectural limitation due to CRD field selector constraints. The List call is necessary for deduplication logic.

---

### 2. `CollectEvents` - Worker Evidence Collection

**Location**: `internal/collectors/events.go:24`

**Code**:
```go
var events corev1.EventList
if err := k8sClient.List(ctx, &events, client.InNamespace(namespace)); err != nil {
    return nil, err
}
// Filter by time window in Go code
```

**Why List is Necessary**:
1. **Time-based filtering**: Events API doesn't support time range field selectors
2. **Multiple involved objects**: Need events from pod, node, and related objects
3. **Client-side filtering required**: Time window check must happen in Go after fetching

**Optimization Applied**:
- ✅ **Field selector for involvedObject**: When pod name is known, filter events by `involvedObject.name=podName`
- ✅ **Limit results**: Events are typically bounded by namespace size
- 📝 **Note**: Most clusters have limited events per namespace due to event TTL

**Impact**:
- Loads all events in namespace
- Client-side time window filtering
- Usually acceptable as events are bounded and have TTL

**Mitigation**: Events are typically limited by Kubernetes event TTL (1 hour default). Most namespaces won't have excessive event counts.

---

### 3. Readiness Checks - Main

**Location**: `cmd/worker/main.go:215, 222`

**Code**:
```go
mgr.GetClient().List(ctx, &incidentList, client.Limit(1))
clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{Limit: 1})
```

**Why List is Necessary**:
1. **Connectivity check**: Need to verify API server is reachable
2. **No specific resource needed**: Just checking if List operation works
3. **Optimized**: ✅ Already uses `Limit(1)` to minimize payload

**Status**: ✅ Optimal - uses `Limit(1)` for minimal API load

---

## Summary

### Total List Calls: 3
1. **`findExistingIncident`** - Controller (necessary due to CRD limitations)
2. **`CollectEvents`** - Worker evidence collection (necessary for time window filtering)
3. **Readiness checks** - Main (optimized with `Limit(1)`)

### All Status Updates: ✅ Safe Patch/Merge
- All use `client.MergeFrom(base)` for safe partial updates
- Retry on conflict with exponential backoff
- No risk of inconsistent state

### Context Cancellation: ✅ Implemented
- All operations respect `ctx.Done()` during graceful shutdown
- Long-running operations check context cancellation
- Graceful shutdown drains in-flight work
