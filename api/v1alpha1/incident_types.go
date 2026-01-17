package v1alpha1

// Incident is the minimum custom resource described in docs/ARCHITECTURE.MD.
// This is a placeholder schema to establish the repository structure.
//
// TODO: replace with real K8s API types (metav1.TypeMeta/ObjectMeta) and kubebuilder markers.
type Incident struct {
	// Spec: identity + scope (workload/pod/container) + timestamps + incident key
	Spec IncidentSpec
	// Status: evidence summary + classification + AI output + lifecycle state
	Status IncidentStatus
}

type IncidentSpec struct {
	IncidentKey string
	Namespace   string
	WorkloadRef string
	PodRef      string
	Container   string
}

type IncidentStatus struct {
	State       string
	Summary     string
	Confidence  float64
	NeedsReview bool
}

