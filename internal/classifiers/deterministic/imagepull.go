package deterministic

import (
	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// ClassifyImagePullError determines if an incident is due to image pull errors.
// Returns classification if detected, nil otherwise.
func ClassifyImagePullError(eventSummary *v1alpha1.EventSummary) *v1alpha1.IncidentClassification {
	if eventSummary == nil {
		return nil
	}

	var firstMatchingReason string

	for _, event := range eventSummary.Events {
		if event.Reason == "ErrImagePull" || event.Reason == "ImagePullBackOff" {
			if firstMatchingReason == "" {
				firstMatchingReason = event.Reason
			}
		}
	}

	if firstMatchingReason != "" {
		return &v1alpha1.IncidentClassification{
			Category:   "ImagePullError",
			Severity:   "Critical",
			Confidence: 1.0,
			PrimaryEvidence: []string{
				"eventSummary.events:reason=" + firstMatchingReason,
			},
		}
	}

	return nil
}
