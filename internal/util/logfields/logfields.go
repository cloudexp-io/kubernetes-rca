// Package logfields provides utilities for standardizing log fields across the application.
package logfields

import (
	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// StandardFields contains the standard log fields that should be included in every log line.
type StandardFields struct {
	IncidentKey   string
	Namespace     string
	WorkloadKind  string
	WorkloadName  string
	ContainerName string
}

// FromIncident extracts standard log fields from an Incident.
// Returns fields with empty strings for missing values.
func FromIncident(incident *v1alpha1.Incident) StandardFields {
	if incident == nil {
		return StandardFields{}
	}

	return StandardFields{
		IncidentKey:   incident.Spec.IncidentKey,
		Namespace:     incident.Spec.Scope.Namespace,
		WorkloadKind:  incident.Spec.WorkloadRef.Kind,
		WorkloadName:  incident.Spec.WorkloadRef.Name,
		ContainerName: incident.Spec.Scope.ContainerName,
	}
}

// FromPodAndWorkload extracts standard log fields from a Pod and WorkloadReference.
// This is used when an Incident hasn't been created yet.
func FromPodAndWorkload(pod *corev1.Pod, workloadRef v1alpha1.WorkloadReference, containerName string) StandardFields {
	namespace := ""
	if pod != nil {
		namespace = pod.Namespace
	}

	return StandardFields{
		Namespace:     namespace,
		WorkloadKind:  workloadRef.Kind,
		WorkloadName:  workloadRef.Name,
		ContainerName: containerName,
	}
}

// FromPodAndIncidentKey extracts standard log fields from a Pod and incidentKey.
// Used when we have a pod and incidentKey but not a full Incident yet.
func FromPodAndIncidentKey(
	pod *corev1.Pod,
	incidentKey string,
	workloadRef v1alpha1.WorkloadReference,
	containerName string,
) StandardFields {
	namespace := ""
	if pod != nil {
		namespace = pod.Namespace
	}

	return StandardFields{
		IncidentKey:   incidentKey,
		Namespace:     namespace,
		WorkloadKind:  workloadRef.Kind,
		WorkloadName:  workloadRef.Name,
		ContainerName: containerName,
	}
}

// WithFields adds standard fields to a logger and returns a new logger with those fields.
func WithFields(logger logr.Logger, fields *StandardFields) logr.Logger {
	values := []interface{}{}

	if fields.IncidentKey != "" {
		values = append(values, "incidentKey", fields.IncidentKey)
	}
	if fields.Namespace != "" {
		values = append(values, "namespace", fields.Namespace)
	}
	if fields.WorkloadKind != "" {
		values = append(values, "workloadKind", fields.WorkloadKind)
	}
	if fields.WorkloadName != "" {
		values = append(values, "workloadName", fields.WorkloadName)
	}
	if fields.ContainerName != "" {
		values = append(values, "containerName", fields.ContainerName)
	}

	return logger.WithValues(values...)
}

// WithIncident adds standard fields from an Incident to a logger.
func WithIncident(logger logr.Logger, incident *v1alpha1.Incident) logr.Logger {
	fields := FromIncident(incident)
	return WithFields(logger, &fields)
}

// WithPodAndWorkload adds standard fields from a Pod and WorkloadReference to a logger.
func WithPodAndWorkload(
	logger logr.Logger,
	pod *corev1.Pod,
	workloadRef v1alpha1.WorkloadReference,
	containerName string,
) logr.Logger {
	fields := FromPodAndWorkload(pod, workloadRef, containerName)
	return WithFields(logger, &fields)
}

// WithPodAndIncidentKey adds standard fields from a Pod and incidentKey to a logger.
func WithPodAndIncidentKey(
	logger logr.Logger,
	pod *corev1.Pod,
	incidentKey string,
	workloadRef v1alpha1.WorkloadReference,
	containerName string,
) logr.Logger {
	fields := FromPodAndIncidentKey(pod, incidentKey, workloadRef, containerName)
	return WithFields(logger, &fields)
}
