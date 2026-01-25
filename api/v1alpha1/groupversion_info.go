package v1alpha1

import (
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/scheme"
)

var (
	// GroupVersion is group version used to register these objects
	GroupVersion = schema.GroupVersion{Group: "rca.cloudexp.io", Version: "v1alpha1"}

	// SchemeBuilder is used to add go types to the GroupVersionKind scheme
	// Explicitly register both Incident and IncidentList to ensure they're in the scheme
	SchemeBuilder = (&scheme.Builder{GroupVersion: GroupVersion}).
			Register(&Incident{}, &IncidentList{})

	// AddToScheme adds the types in this group-version to the given scheme.
	AddToScheme = SchemeBuilder.AddToScheme
)

const (
	// Group is the API group name for this API version.
	Group = "rca.cloudexp.io"
	// Version is the API version.
	Version = "v1alpha1"
)
