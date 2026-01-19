package collectors

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
)

// CollectPodSnapshot collects pod status information and creates a PodSnapshot.
func CollectPodSnapshot(
	ctx context.Context,
	k8sClient client.Client,
	namespace, podName, containerName string,
) (*v1alpha1.PodSnapshot, error) {
	var pod corev1.Pod
	if err := k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: podName}, &pod); err != nil {
		return nil, err
	}

	snapshot := &v1alpha1.PodSnapshot{
		Name: pod.Name,
		Node: pod.Spec.NodeName,
	}

	if pod.Status.StartTime != nil {
		snapshot.StartTime = &metav1.Time{Time: pod.Status.StartTime.Time}
	}

	// Find the container status
	var containerStatus *corev1.ContainerStatus
	for i := range pod.Status.ContainerStatuses {
		if pod.Status.ContainerStatuses[i].Name == containerName {
			containerStatus = &pod.Status.ContainerStatuses[i]
			break
		}
	}

	if containerStatus != nil {
		snapshot.ContainerImage = containerStatus.Image

		// Extract termination information from last state
		if containerStatus.LastTerminationState.Terminated != nil {
			terminated := containerStatus.LastTerminationState.Terminated
			snapshot.TerminationReason = terminated.Reason
			exitCode := int32(terminated.ExitCode)
			snapshot.ExitCode = &exitCode
			if !terminated.FinishedAt.IsZero() {
				snapshot.FinishedAt = &metav1.Time{Time: terminated.FinishedAt.Time}
			}
			if !terminated.StartedAt.IsZero() {
				snapshot.StartedAt = &metav1.Time{Time: terminated.StartedAt.Time}
			}
		}

		// Extract probe configurations from pod spec
		var containerSpec *corev1.Container
		for i := range pod.Spec.Containers {
			if pod.Spec.Containers[i].Name == containerName {
				containerSpec = &pod.Spec.Containers[i]
				break
			}
		}

		if containerSpec != nil {
			if containerSpec.LivenessProbe != nil {
				snapshot.LivenessProbe = probeConfigFromK8s(containerSpec.LivenessProbe)
			}
			if containerSpec.ReadinessProbe != nil {
				snapshot.ReadinessProbe = probeConfigFromK8s(containerSpec.ReadinessProbe)
			}
		}
	}

	return snapshot, nil
}

// probeConfigFromK8s converts a Kubernetes probe to ProbeConfig.
func probeConfigFromK8s(probe *corev1.Probe) *v1alpha1.ProbeConfig {
	cfg := &v1alpha1.ProbeConfig{}

	// Determine probe type
	if probe.HTTPGet != nil {
		cfg.Type = "HTTPGet"
	} else if probe.Exec != nil {
		cfg.Type = "Exec"
	} else if probe.TCPSocket != nil {
		cfg.Type = "TCPSocket"
	}

	if probe.InitialDelaySeconds > 0 {
		val := int32(probe.InitialDelaySeconds)
		cfg.InitialDelaySeconds = &val
	}
	if probe.PeriodSeconds > 0 {
		val := int32(probe.PeriodSeconds)
		cfg.PeriodSeconds = &val
	}
	if probe.TimeoutSeconds > 0 {
		val := int32(probe.TimeoutSeconds)
		cfg.TimeoutSeconds = &val
	}
	if probe.SuccessThreshold > 0 {
		val := int32(probe.SuccessThreshold)
		cfg.SuccessThreshold = &val
	}
	if probe.FailureThreshold > 0 {
		val := int32(probe.FailureThreshold)
		cfg.FailureThreshold = &val
	}

	return cfg
}
