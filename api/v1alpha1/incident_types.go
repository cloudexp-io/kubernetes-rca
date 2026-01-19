package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,shortName=inc,categories=all
// +kubebuilder:storageversion
// +kubebuilder:printcolumn:name="State",type=string,JSONPath=`.status.summary.state`
// +kubebuilder:printcolumn:name="Workload",type=string,JSONPath=`.spec.workloadRef.name`
// +kubebuilder:printcolumn:name="Category",type=string,JSONPath=`.status.classification.category`
// +kubebuilder:printcolumn:name="Severity",type=string,JSONPath=`.status.classification.severity`
// +kubebuilder:printcolumn:name="Confidence",type=number,JSONPath=`.status.classification.confidence`
// +kubebuilder:printcolumn:name="LastObserved",type=date,JSONPath=`.status.summary.lastObservedAt`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object

// Incident represents a single operational incident affecting a Kubernetes workload.
// It is the system's source of truth for incident identity, evidence snapshots,
// RCA classification, and lifecycle state.
type Incident struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   IncidentSpec   `json:"spec,omitempty"`
	Status IncidentStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object

// IncidentList contains a list of Incident
type IncidentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Incident `json:"items"`
}

// IncidentSpec defines the desired state of Incident.
// Spec describes what the incident is about and should not contain volatile evidence blobs.
type IncidentSpec struct {
	// DedupeWindowSeconds is an optional override for the deduplication window.
	// If not set, a default window (e.g., 30-120 minutes) is used.
	// +kubebuilder:validation:Minimum=0
	// +optional
	DedupeWindowSeconds *int64 `json:"dedupeWindowSeconds,omitempty"`

	// Routing contains optional notification routing configuration.
	// +optional
	Routing *NotificationRouting `json:"routing,omitempty"`

	// WorkloadRef identifies the Kubernetes workload affected by this incident.
	// +kubebuilder:validation:Required
	WorkloadRef WorkloadReference `json:"workloadRef"`

	// Scope defines the namespace and container scope of this incident.
	// +kubebuilder:validation:Required
	Scope IncidentScope `json:"scope"`

	// Trigger describes what triggered the creation of this incident.
	// +kubebuilder:validation:Required
	Trigger IncidentTrigger `json:"trigger"`

	// IncidentKey is a stable identifier computed from workload, container, and failure signature.
	// Used for deduplication of repeated restarts into a single incident record.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=512
	IncidentKey string `json:"incidentKey"`
}

// WorkloadReference identifies a Kubernetes workload.
type WorkloadReference struct {
	// Kind is the Kubernetes resource kind (e.g., Deployment, StatefulSet, DaemonSet).
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Enum=Deployment;StatefulSet;DaemonSet;ReplicaSet;Job;CronJob
	Kind string `json:"kind"`

	// Name is the name of the workload resource.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// UID is the unique identifier of the workload resource (optional but preferred).
	// +optional
	UID string `json:"uid,omitempty"`
}

// IncidentScope defines the namespace and container scope.
type IncidentScope struct {
	// Namespace is the Kubernetes namespace where the incident occurred.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Namespace string `json:"namespace"`

	// ContainerName is the name of the container within the pod that is affected.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	ContainerName string `json:"containerName"`
}

// IncidentTrigger describes what triggered the incident creation.
type IncidentTrigger struct {
	// FirstObservedAt is the timestamp when this incident was first observed.
	// +kubebuilder:validation:Required
	FirstObservedAt metav1.Time `json:"firstObservedAt"`

	// Type is the type of trigger (e.g., Restart, CrashLoopBackOff).
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Enum=Restart;CrashLoopBackOff;ProbeFailure;OOMKilled;ImagePullError;Unknown
	Type string `json:"type"`
}

// NotificationRouting contains routing configuration for notifications.
type NotificationRouting struct {
	// Team is a team identifier or label for routing.
	// +optional
	Team string `json:"team,omitempty"`

	// Channel is a notification channel identifier (e.g., Slack channel name).
	// +optional
	Channel string `json:"channel,omitempty"`

	// SeverityThreshold is the minimum severity level required to send notifications.
	// +kubebuilder:validation:Enum=Info;Warning;Critical
	// +optional
	SeverityThreshold string `json:"severityThreshold,omitempty"`

	// Notifiers is a list of notifier types to use for this incident.
	// +listType=set
	// +optional
	Notifiers []string `json:"notifiers,omitempty"`
}

// IncidentStatus defines the observed state of Incident.
// Status contains evidence snapshots, classification, and lifecycle state.
type IncidentStatus struct {
	// Summary contains high-level incident state and metrics.
	// +optional
	Summary IncidentSummary `json:"summary,omitempty"`

	// Evidence contains bounded evidence snapshots collected during analysis.
	// +optional
	Evidence EvidenceSnapshot `json:"evidence,omitempty"`

	// Classification contains the deterministic or AI-assisted classification result.
	// +optional
	Classification *IncidentClassification `json:"classification,omitempty"`

	// Hypotheses contains the top N hypotheses generated during analysis.
	// +kubebuilder:validation:MaxItems=3
	// +listType=atomic
	// +optional
	Hypotheses []Hypothesis `json:"hypotheses,omitempty"`

	// AI contains metadata about AI processing (for audit/debug).
	// +optional
	AI *AIMetadata `json:"ai,omitempty"`

	// Notifications contains a list of notification deliveries.
	// +kubebuilder:validation:MaxItems=10
	// +listType=atomic
	// +optional
	Notifications []NotificationDelivery `json:"notifications,omitempty"`
}

// IncidentState represents the lifecycle state of an incident.
// +kubebuilder:validation:Enum=Pending;CollectingEvidence;Analyzed;Notified;Resolved;NeedsReview
type IncidentState string

const (
	// IncidentStatePending indicates the incident was created and is awaiting evidence gathering.
	IncidentStatePending IncidentState = "Pending"
	// IncidentStateCollectingEvidence indicates the worker has started collecting evidence.
	IncidentStateCollectingEvidence IncidentState = "CollectingEvidence"
	// IncidentStateAnalyzed indicates RCA has been produced (deterministic and/or AI).
	IncidentStateAnalyzed IncidentState = "Analyzed"
	// IncidentStateNotified indicates a notification has been sent.
	IncidentStateNotified IncidentState = "Notified"
	// IncidentStateResolved indicates the workload has stabilized and restart storm ended.
	IncidentStateResolved IncidentState = "Resolved"
	// IncidentStateNeedsReview indicates analysis failed, evidence insufficient, or AI unavailable.
	IncidentStateNeedsReview IncidentState = "NeedsReview"
)

// IncidentSummary contains high-level incident state and metrics.
type IncidentSummary struct {
	// State is the current lifecycle state of the incident.
	// +kubebuilder:validation:Required
	State IncidentState `json:"state"`

	// LastUpdatedAt is the timestamp when the status was last updated.
	// +kubebuilder:validation:Required
	LastUpdatedAt metav1.Time `json:"lastUpdatedAt"`

	// LastObservedAt is the timestamp when the failure signature was last seen.
	// +optional
	LastObservedAt *metav1.Time `json:"lastObservedAt,omitempty"`

	// RestartCountDelta is the number of restarts that occurred during this incident.
	// +kubebuilder:validation:Minimum=0
	// +optional
	RestartCountDelta *int32 `json:"restartCountDelta,omitempty"`

	// AffectedPods is a bounded list of pod names affected by this incident.
	// +kubebuilder:validation:MaxItems=20
	// +listType=set
	// +optional
	AffectedPods []string `json:"affectedPods,omitempty"`
}

// EvidenceSnapshot contains bounded evidence collected during analysis.
type EvidenceSnapshot struct {
	// PodSnapshot contains information about the affected pod(s).
	// +optional
	PodSnapshot *PodSnapshot `json:"podSnapshot,omitempty"`

	// EventSummary contains top recent events related to the incident.
	// +optional
	EventSummary *EventSummary `json:"eventSummary,omitempty"`

	// LogSummary contains selected log excerpts and extracted key lines.
	// +optional
	LogSummary *LogSummary `json:"logSummary,omitempty"`

	// ResourceSnapshot contains resource requests/limits and observed usage.
	// +optional
	ResourceSnapshot *ResourceSnapshot `json:"resourceSnapshot,omitempty"`

	// ChangeContext contains information about recent changes that may be relevant.
	// +optional
	ChangeContext *ChangeContext `json:"changeContext,omitempty"`
}

// PodSnapshot contains information about an affected pod.
type PodSnapshot struct {
	// StartTime is when the pod started.
	// +optional
	StartTime *metav1.Time `json:"startTime,omitempty"`

	// FinishedAt is when the container finished.
	// +optional
	FinishedAt *metav1.Time `json:"finishedAt,omitempty"`

	// StartedAt is when the container started.
	// +optional
	StartedAt *metav1.Time `json:"startedAt,omitempty"`

	// ExitCode is the container exit code.
	// +optional
	ExitCode *int32 `json:"exitCode,omitempty"`

	// ReadinessProbe contains the readiness probe configuration.
	// +optional
	ReadinessProbe *ProbeConfig `json:"readinessProbe,omitempty"`

	// LivenessProbe contains the liveness probe configuration.
	// +optional
	LivenessProbe *ProbeConfig `json:"livenessProbe,omitempty"`

	// Name is the name of the pod.
	// +kubebuilder:validation:Required
	Name string `json:"name"`

	// Node is the node name where the pod was running.
	// +optional
	Node string `json:"node,omitempty"`

	// ContainerImage is the container image being used.
	// +kubebuilder:validation:MaxLength=512
	// +optional
	ContainerImage string `json:"containerImage,omitempty"`

	// TerminationReason is the reason for container termination (e.g., OOMKilled).
	// +kubebuilder:validation:MaxLength=128
	// +optional
	TerminationReason string `json:"terminationReason,omitempty"`
}

// ProbeConfig represents a Kubernetes probe configuration.
type ProbeConfig struct {
	// InitialDelaySeconds is the initial delay before the probe starts.
	// +optional
	InitialDelaySeconds *int32 `json:"initialDelaySeconds,omitempty"`

	// PeriodSeconds is how often to perform the probe.
	// +optional
	PeriodSeconds *int32 `json:"periodSeconds,omitempty"`

	// TimeoutSeconds is the timeout for the probe.
	// +optional
	TimeoutSeconds *int32 `json:"timeoutSeconds,omitempty"`

	// SuccessThreshold is the minimum consecutive successes for the probe to be considered successful.
	// +optional
	SuccessThreshold *int32 `json:"successThreshold,omitempty"`

	// FailureThreshold is the minimum consecutive failures for the probe to be considered failed.
	// +optional
	FailureThreshold *int32 `json:"failureThreshold,omitempty"`

	// Type is the probe type (HTTPGet, Exec, TCPSocket).
	// +optional
	Type string `json:"type,omitempty"`
}

// EventSummary contains a summary of relevant Kubernetes events.
type EventSummary struct {
	// Events is a bounded list of recent events.
	// +kubebuilder:validation:MaxItems=30
	// +listType=atomic
	// +optional
	Events []EventEntry `json:"events,omitempty"`

	// NormalizedReasons is a list of normalized event reasons (e.g., BackOff, Killing, Unhealthy).
	// +listType=set
	// +optional
	NormalizedReasons []string `json:"normalizedReasons,omitempty"`
}

// EventEntry represents a single Kubernetes event.
type EventEntry struct {
	// Count is the number of times this event occurred.
	// +kubebuilder:validation:Minimum=1
	// +optional
	Count *int32 `json:"count,omitempty"`

	// FirstTimestamp is when the event first occurred.
	// +optional
	FirstTimestamp *metav1.Time `json:"firstTimestamp,omitempty"`

	// LastTimestamp is when the event last occurred.
	// +optional
	LastTimestamp *metav1.Time `json:"lastTimestamp,omitempty"`

	// Type is the event type (Normal, Warning).
	// +kubebuilder:validation:MaxLength=20
	// +optional
	Type string `json:"type,omitempty"`

	// Reason is the event reason.
	// +kubebuilder:validation:MaxLength=128
	// +optional
	Reason string `json:"reason,omitempty"`

	// Message is the event message (bounded to prevent etcd bloat).
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Message string `json:"message,omitempty"`
}

// LogSummary contains selected log excerpts and extracted key information.
type LogSummary struct {
	// Excerpts contains selected log excerpts (bounded size, max 128KB total).
	// +kubebuilder:validation:MaxItems=100
	// +listType=atomic
	// +optional
	Excerpts []LogExcerpt `json:"excerpts,omitempty"`

	// KeyLines contains extracted key lines or error patterns.
	// Each line should be kept concise (recommended max 500 chars per line).
	// +kubebuilder:validation:MaxItems=50
	// +listType=atomic
	// +optional
	KeyLines []string `json:"keyLines,omitempty"`

	// LogPointer is an optional pointer/link to full logs if integrated with Loki/Elastic.
	// +kubebuilder:validation:MaxLength=512
	// +optional
	LogPointer string `json:"logPointer,omitempty"`
}

// LogExcerpt represents a log excerpt.
type LogExcerpt struct {
	// Timestamp is when this log line was generated.
	// +optional
	Timestamp *metav1.Time `json:"timestamp,omitempty"`

	// Content is the log line content (bounded to prevent etcd bloat, max ~1.3KB per excerpt).
	// +kubebuilder:validation:MaxLength=131072
	// +optional
	Content string `json:"content,omitempty"`

	// Level is the log level if available (e.g., ERROR, WARN, INFO).
	// +kubebuilder:validation:MaxLength=20
	// +optional
	Level string `json:"level,omitempty"`
}

// ResourceSnapshot contains resource requests/limits and observed usage.
type ResourceSnapshot struct {
	// Requests contains resource requests (CPU, memory).
	// +optional
	Requests map[string]string `json:"requests,omitempty"`

	// Limits contains resource limits (CPU, memory).
	// +optional
	Limits map[string]string `json:"limits,omitempty"`

	// ObservedUsage contains observed resource usage at the time window (if metrics available).
	// +optional
	ObservedUsage map[string]string `json:"observedUsage,omitempty"`
}

// ChangeContext contains information about recent changes that may be relevant.
type ChangeContext struct {
	// LastRolloutTime is when the last rollout occurred.
	// +optional
	LastRolloutTime *metav1.Time `json:"lastRolloutTime,omitempty"`

	// ConfigMapVersionHints contains hints about ConfigMap versions.
	// +optional
	ConfigMapVersionHints map[string]string `json:"configMapVersionHints,omitempty"`

	// SecretVersionHints contains hints about Secret versions.
	// +optional
	SecretVersionHints map[string]string `json:"secretVersionHints,omitempty"`

	// ImageTagChanges contains information about image tag changes.
	// +listType=atomic
	// +optional
	ImageTagChanges []ImageTagChange `json:"imageTagChanges,omitempty"`
}

// ImageTagChange represents a change in container image tag.
type ImageTagChange struct {
	// ChangedAt is when the change occurred.
	// +optional
	ChangedAt *metav1.Time `json:"changedAt,omitempty"`

	// ContainerName is the name of the container.
	// +optional
	ContainerName string `json:"containerName,omitempty"`

	// OldTag is the previous image tag.
	// +optional
	OldTag string `json:"oldTag,omitempty"`

	// NewTag is the new image tag.
	// +optional
	NewTag string `json:"newTag,omitempty"`
}

// IncidentClassification contains the classification result.
type IncidentClassification struct {
	// PrimaryEvidence is a list of references into the evidence snapshot.
	// +kubebuilder:validation:MaxItems=20
	// +listType=atomic
	// +optional
	PrimaryEvidence []string `json:"primaryEvidence,omitempty"`

	// Confidence is a value between 0.0 and 1.0 indicating classification confidence.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=1
	Confidence float64 `json:"confidence"`

	// Timestamp is when the classification was produced.
	// +kubebuilder:validation:Required
	Timestamp metav1.Time `json:"timestamp"`

	// Category is the deterministic category of the incident.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Enum=OOMKilled;ProbeFailure;ConfigError;ImagePullError;DependencyUnavailable;StorageMountError;PermissionDenied;NodePressure;ApplicationCrash;Unknown
	//nolint:lll // kubebuilder enum tag must be on single line
	Category string `json:"category"`

	// Severity is the severity level.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Enum=Info;Warning;Critical
	Severity string `json:"severity"`
}

// Hypothesis represents a hypothesis generated during analysis.
type Hypothesis struct {
	// Evidence is a list of references to evidence supporting this hypothesis.
	// Each reference should be a concise path (recommended max 256 chars per reference).
	// +kubebuilder:validation:MaxItems=10
	// +listType=atomic
	// +optional
	Evidence []string `json:"evidence,omitempty"`

	// VerificationSteps is a bounded list of steps to verify this hypothesis.
	// Each step should be kept concise (recommended max 500 chars per step).
	// +kubebuilder:validation:MaxItems=6
	// +listType=atomic
	// +optional
	VerificationSteps []string `json:"verificationSteps,omitempty"`

	// SuggestedFixes is a bounded list of suggested fixes for this hypothesis.
	// Each fix should be kept concise (recommended max 500 chars per fix).
	// +kubebuilder:validation:MaxItems=6
	// +listType=atomic
	// +optional
	SuggestedFixes []string `json:"suggestedFixes,omitempty"`

	// Confidence is a value between 0.0 and 1.0 indicating confidence in this hypothesis.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=1
	Confidence float64 `json:"confidence"`

	// Title is a short title for the hypothesis.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=200
	Title string `json:"title"`

	// Description is a detailed description of the hypothesis (bounded to prevent etcd bloat).
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Description string `json:"description,omitempty"`
}

// AIMetadata contains metadata about AI processing.
type AIMetadata struct {
	// InputTokenEstimate is an estimate of input tokens used.
	// +kubebuilder:validation:Minimum=0
	// +optional
	InputTokenEstimate *int64 `json:"inputTokenEstimate,omitempty"`

	// OutputTokenEstimate is an estimate of output tokens used.
	// +kubebuilder:validation:Minimum=0
	// +optional
	OutputTokenEstimate *int64 `json:"outputTokenEstimate,omitempty"`

	// Errors contains any errors that occurred during AI processing.
	// +kubebuilder:validation:MaxItems=10
	// +listType=atomic
	// +optional
	Errors []string `json:"errors,omitempty"`

	// Provider is the AI provider used (e.g., VertexAI).
	// +optional
	Provider string `json:"provider,omitempty"`

	// Model is the AI model used (e.g., Claude).
	// +optional
	Model string `json:"model,omitempty"`

	// RequestID is the request ID from the AI provider if available.
	// +kubebuilder:validation:MaxLength=256
	// +optional
	RequestID string `json:"requestId,omitempty"`

	// RedactionApplied indicates whether redaction was applied to the input.
	// +optional
	RedactionApplied bool `json:"redactionApplied,omitempty"`
}

// NotificationDeliveryStatus represents the status of a notification delivery.
// +kubebuilder:validation:Enum=success;failure;pending
type NotificationDeliveryStatus string

const (
	// NotificationStatusSuccess indicates the notification was successfully delivered.
	NotificationStatusSuccess NotificationDeliveryStatus = "success"
	// NotificationStatusFailure indicates the notification delivery failed.
	NotificationStatusFailure NotificationDeliveryStatus = "failure"
	// NotificationStatusPending indicates the notification is pending delivery.
	NotificationStatusPending NotificationDeliveryStatus = "pending"
)

// NotificationDelivery represents a single notification delivery.
type NotificationDelivery struct {
	// NotifierType is the type of notifier used (e.g., slack, pagerduty, alertmanager).
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Enum=slack;pagerduty;alertmanager
	NotifierType string `json:"notifierType"`

	// Target is the target identifier (e.g., Slack channel name, PagerDuty service ID).
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Target string `json:"target"`

	// ExternalID is the message ID / incident ID / fingerprint from the external system.
	// +optional
	ExternalID string `json:"externalId,omitempty"`

	// ThreadTS is the Slack thread timestamp (ts) for the root message.
	// This is used to ensure all updates for an incident reply in the same thread.
	// Only populated for Slack notifications.
	// +optional
	ThreadTS string `json:"threadTs,omitempty"`

	// SentAt is when the notification was sent.
	// +kubebuilder:validation:Required
	SentAt metav1.Time `json:"sentAt"`

	// Status is the delivery status.
	// +kubebuilder:validation:Required
	Status NotificationDeliveryStatus `json:"status"`

	// Error contains an error message if status is failure (bounded to prevent etcd bloat).
	// +kubebuilder:validation:MaxLength=1024
	// +optional
	Error string `json:"error,omitempty"`
}
