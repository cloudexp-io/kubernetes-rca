package deterministic

import (
	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// ClassifyMountError determines if an incident is due to storage mount errors.
// Returns classification if detected, nil otherwise.
func ClassifyMountError(eventSummary *v1alpha1.EventSummary) *v1alpha1.IncidentClassification {
	if eventSummary == nil {
		return nil
	}

	for _, event := range eventSummary.Events {
		if event.Reason == "FailedMount" || event.Reason == "MountVolume.SetUpFailed" {
			return &v1alpha1.IncidentClassification{
				Category:   "StorageMountError",
				Severity:   "Critical",
				Confidence: 1.0,
				PrimaryEvidence: []string{
					"eventSummary.events:reason=" + event.Reason,
				},
			}
		}
	}

	return nil
}
