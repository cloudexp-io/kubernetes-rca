# Custom Resource Definition (CRD) Reference

## Overview

The **Incident** Custom Resource Definition (CRD) is the core data model for CloudExp Kubernetes RCA. It represents a single operational incident affecting a Kubernetes workload and serves as the system's source of truth for:

- Incident identity and deduplication
- Evidence snapshots (bounded and curated)
- Root cause analysis (RCA) classification
- AI-assisted analysis results
- Lifecycle state and notifications

## API Information

- **Group**: `rca.cloudexp.io`
- **Version**: `v1alpha1`
- **Kind**: `Incident`
- **Plural**: `incidents`
- **Short Name**: `inc`
- **Scope**: `Namespaced`

## Resource Definition

```yaml
apiVersion: rca.cloudexp.io/v1alpha1
kind: Incident
metadata:
  name: <incident-name>
  namespace: <namespace>
spec:
  # See spec section below
status:
  # See status section below
```

## Spec (Desired State)

The `spec` defines the incident identity and scope. It should not contain volatile evidence blobs.

### Required Fields

#### `incidentKey` (string)

A stable identifier computed from workload, container, and failure signature. Used for deduplication of repeated restarts into a single incident record.

- **Min Length**: 1
- **Max Length**: 512
- **Example**: `production/grafana/grafana/OOMKilled-exit-137`

#### `scope` (object)

Defines the namespace and container scope of this incident.

**Required Fields:**
- `namespace` (string, minLength: 1): Kubernetes namespace where the incident occurred
- `containerName` (string, minLength: 1): Name of the container within the pod that is affected

**Example:**
```yaml
scope:
  namespace: production
  containerName: grafana
```

#### `trigger` (object)

Describes what triggered the creation of this incident.

**Required Fields:**
- `type` (enum): Type of trigger
  - `Restart`: Pod restart detected
  - `CrashLoopBackOff`: Pod in CrashLoopBackOff state
  - `ProbeFailure`: Readiness or liveness probe failure
  - `OOMKilled`: Container killed due to out-of-memory
  - `ImagePullError`: Failed to pull container image
  - `Unknown`: Unknown trigger type
- `firstObservedAt` (string, date-time): Timestamp when this incident was first observed

**Example:**
```yaml
trigger:
  type: CrashLoopBackOff
  firstObservedAt: "2026-01-25T10:30:00Z"
```

#### `workloadRef` (object)

Identifies the Kubernetes workload affected by this incident.

**Required Fields:**
- `kind` (enum): Kubernetes resource kind
  - `Deployment`
  - `StatefulSet`
  - `DaemonSet`
  - `ReplicaSet`
  - `Job`
  - `CronJob`
- `name` (string, minLength: 1): Name of the workload resource

**Optional Fields:**
- `uid` (string): Unique identifier of the workload resource (preferred when available)

**Example:**
```yaml
workloadRef:
  kind: Deployment
  name: grafana
  uid: "12345678-1234-1234-1234-123456789abc"
```

### Optional Fields

#### `dedupeWindowSeconds` (integer)

Optional override for the deduplication window. If not set, a default window (e.g., 30-120 minutes) is used.

- **Minimum**: 0
- **Format**: int64
- **Example**: `3600` (1 hour)

#### `routing` (object)

Contains optional notification routing configuration.

**Fields:**
- `team` (string): Team identifier or label for routing
- `channel` (string): Notification channel identifier (e.g., Slack channel name)
- `severityThreshold` (enum): Minimum severity level required to send notifications
  - `Info`
  - `Warning`
  - `Critical`
- `notifiers` (array of strings): List of notifier types to use for this incident
  - Valid values: `slack`, `pagerduty`, `alertmanager`
  - Type: array (set)

**Example:**
```yaml
routing:
  team: platform
  channel: "#incidents-production"
  severityThreshold: Warning
  notifiers:
    - slack
    - pagerduty
```

## Status (Observed State)

The `status` contains evidence snapshots, classification, and lifecycle state. All evidence is bounded to prevent etcd bloat.

### Summary

#### `summary` (object)

High-level incident state and metrics.

**Required Fields:**
- `state` (enum): Current lifecycle state of the incident
  - `Pending`: Created by controller; awaiting evidence gathering and analysis
  - `CollectingEvidence`: Worker has started collecting evidence
  - `Analyzed`: RCA produced (deterministic and/or AI). Incident may still be ongoing
  - `Notified`: A notification has been sent (Slack/Alertmanager/etc)
  - `Resolved`: Workload stabilized and restart storm ended
  - `NeedsReview`: Analysis failed, evidence insufficient, or AI unavailable. Human review needed
- `lastUpdatedAt` (string, date-time): Timestamp when the status was last updated

**Optional Fields:**
- `lastObservedAt` (string, date-time): Timestamp when the failure signature was last seen
- `restartCountDelta` (integer, min: 0): Number of restarts that occurred during this incident
- `affectedPods` (array of strings, maxItems: 20): Bounded list of pod names affected by this incident (set)

**Example:**
```yaml
summary:
  state: Analyzed
  lastUpdatedAt: "2026-01-25T10:35:00Z"
  lastObservedAt: "2026-01-25T10:34:45Z"
  restartCountDelta: 5
  affectedPods:
    - grafana-7d8f9c4b5-abc12
    - grafana-7d8f9c4b5-def34
```

### Evidence Snapshot

#### `evidence` (object)

Contains bounded evidence snapshots collected during analysis.

##### `evidence.podSnapshot` (object)

Information about the affected pod(s).

**Required Fields:**
- `name` (string): Name of the pod

**Optional Fields:**
- `node` (string): Node name where the pod was running
- `containerImage` (string, maxLength: 512): Container image being used
- `startTime` (string, date-time): When the pod started
- `startedAt` (string, date-time): When the container started
- `finishedAt` (string, date-time): When the container finished
- `exitCode` (integer): Container exit code
- `terminationReason` (string, maxLength: 128): Reason for container termination (e.g., OOMKilled)
- `livenessProbe` (object): Liveness probe configuration
  - `type` (string): Probe type (HTTPGet, Exec, TCPSocket)
  - `initialDelaySeconds` (integer)
  - `periodSeconds` (integer)
  - `timeoutSeconds` (integer)
  - `successThreshold` (integer)
  - `failureThreshold` (integer)
- `readinessProbe` (object): Readiness probe configuration (same structure as livenessProbe)

**Example:**
```yaml
evidence:
  podSnapshot:
    name: grafana-7d8f9c4b5-abc12
    node: worker-node-1
    containerImage: grafana/grafana:10.2.0
    startTime: "2026-01-25T10:30:00Z"
    startedAt: "2026-01-25T10:30:05Z"
    finishedAt: "2026-01-25T10:32:15Z"
    exitCode: 137
    terminationReason: OOMKilled
```

##### `evidence.eventSummary` (object)

Top recent events related to the incident.

**Fields:**
- `events` (array, maxItems: 30): Bounded list of recent events
  - Each event contains:
    - `type` (string, maxLength: 20): Event type (Normal, Warning)
    - `reason` (string, maxLength: 128): Event reason
    - `message` (string, maxLength: 2048): Event message (bounded to prevent etcd bloat)
    - `firstTimestamp` (string, date-time): When the event first occurred
    - `lastTimestamp` (string, date-time): When the event last occurred
    - `count` (integer, min: 1): Number of times this event occurred
- `normalizedReasons` (array of strings, set): List of normalized event reasons (e.g., BackOff, Killing, Unhealthy)

**Example:**
```yaml
evidence:
  eventSummary:
    events:
      - type: Warning
        reason: BackOff
        message: Back-off restarting failed container
        firstTimestamp: "2026-01-25T10:30:00Z"
        lastTimestamp: "2026-01-25T10:34:00Z"
        count: 5
    normalizedReasons:
      - BackOff
      - Killing
```

##### `evidence.logSummary` (object)

Selected log excerpts and extracted key lines.

**Fields:**
- `excerpts` (array, maxItems: 100): Selected log excerpts (bounded size, max 128KB total)
  - Each excerpt contains:
    - `content` (string, maxLength: 131072): Log line content (bounded to prevent etcd bloat, max ~1.3KB per excerpt)
    - `timestamp` (string, date-time): When this log line was generated
    - `level` (string, maxLength: 20): Log level if available (e.g., ERROR, WARN, INFO)
- `keyLines` (array of strings, maxItems: 50): Extracted key lines or error patterns (recommended max 500 chars per line)
- `logPointer` (string, maxLength: 512): Optional pointer/link to full logs if integrated with Loki/Elastic

**Example:**
```yaml
evidence:
  logSummary:
    excerpts:
      - content: "fatal error: runtime: out of memory"
        timestamp: "2026-01-25T10:32:10Z"
        level: "ERROR"
    keyLines:
      - "fatal error: runtime: out of memory"
      - "goroutine 1 [running]:"
    logPointer: "https://loki.example.com/query?query={pod=\"grafana-7d8f9c4b5-abc12\"}"
```

##### `evidence.resourceSnapshot` (object)

Resource requests/limits and observed usage.

**Fields:**
- `requests` (object): Resource requests (CPU, memory)
  - Keys are resource names (e.g., `cpu`, `memory`)
  - Values are resource quantities (e.g., `"500m"`, `"512Mi"`)
- `limits` (object): Resource limits (CPU, memory)
  - Same structure as requests
- `observedUsage` (object): Observed resource usage at the time window (if metrics available)
  - Same structure as requests/limits

**Example:**
```yaml
evidence:
  resourceSnapshot:
    requests:
      cpu: "500m"
      memory: "512Mi"
    limits:
      cpu: "1000m"
      memory: "1Gi"
    observedUsage:
      memory: "1.2Gi"  # Exceeded limit!
```

##### `evidence.changeContext` (object)

Information about recent changes that may be relevant.

**Fields:**
- `lastRolloutTime` (string, date-time): When the last rollout occurred
- `imageTagChanges` (array): Information about image tag changes
  - Each change contains:
    - `containerName` (string): Name of the container
    - `oldTag` (string): Previous image tag
    - `newTag` (string): New image tag
    - `changedAt` (string, date-time): When the change occurred
- `configMapVersionHints` (object): Hints about ConfigMap versions
  - Keys are ConfigMap names
  - Values are version hints
- `secretVersionHints` (object): Hints about Secret versions
  - Keys are Secret names
  - Values are version hints

**Example:**
```yaml
evidence:
  changeContext:
    lastRolloutTime: "2026-01-25T10:25:00Z"
    imageTagChanges:
      - containerName: grafana
        oldTag: "10.1.0"
        newTag: "10.2.0"
        changedAt: "2026-01-25T10:25:00Z"
```

### Classification

#### `classification` (object)

Contains the deterministic or AI-assisted classification result.

**Required Fields:**
- `category` (enum): Deterministic category of the incident
  - `OOMKilled`: Container killed due to out-of-memory
  - `ProbeFailure`: Readiness or liveness probe failure
  - `ConfigError`: Configuration error
  - `ImagePullError`: Failed to pull container image
  - `DependencyUnavailable`: Required dependency unavailable
  - `StorageMountError`: Storage mount failure
  - `PermissionDenied`: Permission denied error
  - `NodePressure`: Node resource pressure
  - `ApplicationCrash`: Application crashed
  - `Unknown`: Unknown category
- `severity` (enum): Severity level
  - `Info`
  - `Warning`
  - `Critical`
- `confidence` (number): Value between 0.0 and 1.0 indicating classification confidence
- `timestamp` (string, date-time): When the classification was produced

**Optional Fields:**
- `primaryEvidence` (array of strings, maxItems: 20): List of references into the evidence snapshot
  - Each reference should point to specific evidence (e.g., `podSnapshot.terminationReason`, `eventSummary.events[0].reason`)

**Example:**
```yaml
classification:
  category: OOMKilled
  severity: Critical
  confidence: 0.95
  timestamp: "2026-01-25T10:35:00Z"
  primaryEvidence:
    - "podSnapshot.terminationReason"
    - "resourceSnapshot.observedUsage.memory"
```

### Hypotheses

#### `hypotheses` (array, maxItems: 3)

Top N hypotheses generated during analysis.

Each hypothesis contains:

**Required Fields:**
- `title` (string, minLength: 1, maxLength: 200): Short title for the hypothesis
- `confidence` (number): Value between 0.0 and 1.0 indicating confidence in this hypothesis

**Optional Fields:**
- `description` (string, maxLength: 2048): Detailed description of the hypothesis (bounded to prevent etcd bloat)
- `evidence` (array of strings, maxItems: 10): List of references to evidence supporting this hypothesis (recommended max 256 chars per reference)
- `verificationSteps` (array of strings, maxItems: 6): Bounded list of steps to verify this hypothesis (recommended max 500 chars per step)
- `suggestedFixes` (array of strings, maxItems: 6): Bounded list of suggested fixes (recommended max 500 chars per fix)

**Example:**
```yaml
hypotheses:
  - title: "Memory limit too low"
    confidence: 0.95
    description: "Container is being OOMKilled because memory usage exceeds the configured limit"
    evidence:
      - "podSnapshot.terminationReason"
      - "resourceSnapshot.observedUsage.memory"
      - "resourceSnapshot.limits.memory"
    verificationSteps:
      - "Check current memory usage: kubectl top pod grafana-7d8f9c4b5-abc12"
      - "Review memory limits in deployment spec"
    suggestedFixes:
      - "Increase memory limit to 2Gi"
      - "Review application memory requirements"
```

### AI Metadata

#### `ai` (object)

Contains metadata about AI processing (for audit/debug).

**Optional Fields:**
- `provider` (string): AI provider used (e.g., VertexAI, Anthropic, OpenAI)
- `model` (string): AI model used (e.g., Claude)
- `inputTokenEstimate` (integer, min: 0): Estimate of input tokens used
- `outputTokenEstimate` (integer, min: 0): Estimate of output tokens used
- `requestId` (string, maxLength: 256): Request ID from the AI provider if available
- `redactionApplied` (boolean): Indicates whether redaction was applied to the input
- `errors` (array of strings, maxItems: 10): Any errors that occurred during AI processing

**Example:**
```yaml
ai:
  provider: VertexAI
  model: "claude-3-5-sonnet-20241022"
  inputTokenEstimate: 5000
  outputTokenEstimate: 800
  requestId: "req-abc123"
  redactionApplied: true
```

### Notifications

#### `notifications` (array, maxItems: 10)

List of notification deliveries.

Each notification contains:

**Required Fields:**
- `notifierType` (enum): Type of notifier used
  - `slack`
  - `pagerduty`
  - `alertmanager`
- `target` (string, minLength: 1): Target identifier (e.g., Slack channel name, PagerDuty service ID)
- `status` (enum): Delivery status
  - `success`
  - `failure`
  - `pending`
- `sentAt` (string, date-time): When the notification was sent

**Optional Fields:**
- `externalId` (string): Message ID / incident ID / fingerprint from the external system
- `threadTs` (string): Slack thread timestamp (ts) for the root message (only populated for Slack notifications)
- `error` (string, maxLength: 1024): Error message if status is failure (bounded to prevent etcd bloat)

**Example:**
```yaml
notifications:
  - notifierType: slack
    target: "#incidents-production"
    status: success
    sentAt: "2026-01-25T10:35:30Z"
    externalId: "1234567890.123456"
    threadTs: "1234567890.123456"
```

## Lifecycle States

Incidents progress through these states:

1. **Pending**: Created by controller; awaiting evidence gathering and analysis
2. **CollectingEvidence**: Worker has started collecting evidence
3. **Analyzed**: RCA produced (deterministic and/or AI). Incident may still be ongoing
4. **Notified**: A notification has been sent (Slack/Alertmanager/etc)
5. **Resolved**: Workload stabilized and restart storm ended
6. **NeedsReview**: Analysis failed, evidence insufficient, or AI unavailable. Human review needed

See [INCIDENT_MODEL.md](INCIDENT_MODEL.md) for detailed lifecycle documentation.

## Bounded Data Rules

To protect etcd and keep incidents readable, the following hard limits are enforced:

- **Affected pods**: max 20
- **Events stored**: max 30
- **Log excerpt bytes**: max 128KB total
- **Log excerpts**: max 100
- **Key lines**: max 50
- **Hypotheses**: max 3
- **Verification steps per hypothesis**: max 6
- **Suggested fixes per hypothesis**: max 6
- **Evidence references per hypothesis**: max 10
- **Notifications**: max 10
- **AI errors**: max 10

## Example Resource

```yaml
apiVersion: rca.cloudexp.io/v1alpha1
kind: Incident
metadata:
  name: grafana-oom-20260125-103000
  namespace: production
spec:
  incidentKey: "production/grafana/grafana/OOMKilled-exit-137"
  scope:
    namespace: production
    containerName: grafana
  trigger:
    type: CrashLoopBackOff
    firstObservedAt: "2026-01-25T10:30:00Z"
  workloadRef:
    kind: Deployment
    name: grafana
    uid: "12345678-1234-1234-1234-123456789abc"
  routing:
    team: platform
    channel: "#incidents-production"
    severityThreshold: Warning
    notifiers:
      - slack
status:
  summary:
    state: Analyzed
    lastUpdatedAt: "2026-01-25T10:35:00Z"
    lastObservedAt: "2026-01-25T10:34:45Z"
    restartCountDelta: 5
    affectedPods:
      - grafana-7d8f9c4b5-abc12
  classification:
    category: OOMKilled
    severity: Critical
    confidence: 0.95
    timestamp: "2026-01-25T10:35:00Z"
    primaryEvidence:
      - "podSnapshot.terminationReason"
      - "resourceSnapshot.observedUsage.memory"
  evidence:
    podSnapshot:
      name: grafana-7d8f9c4b5-abc12
      node: worker-node-1
      containerImage: grafana/grafana:10.2.0
      exitCode: 137
      terminationReason: OOMKilled
    resourceSnapshot:
      limits:
        memory: "1Gi"
      observedUsage:
        memory: "1.2Gi"
  hypotheses:
    - title: "Memory limit too low"
      confidence: 0.95
      description: "Container is being OOMKilled because memory usage exceeds the configured limit"
      evidence:
        - "podSnapshot.terminationReason"
        - "resourceSnapshot.observedUsage.memory"
      suggestedFixes:
        - "Increase memory limit to 2Gi"
  notifications:
    - notifierType: slack
      target: "#incidents-production"
      status: success
      sentAt: "2026-01-25T10:35:30Z"
```

## Additional Printer Columns

The CRD includes additional printer columns for `kubectl get incidents`:

- **State**: Current lifecycle state
- **Workload**: Workload name
- **Category**: Classification category
- **Severity**: Classification severity
- **Confidence**: Classification confidence (0.0-1.0)
- **LastObserved**: Last observed timestamp
- **Age**: Resource creation timestamp

## Related Documentation

- [Incident Model](INCIDENT_MODEL.md) - Detailed lifecycle and design principles
- [Evidence Packet](EVIDENCE_PACKET.md) - Evidence collection and AI input contract
- [Architecture](ARCHITECTURE.MD) - System design and components
