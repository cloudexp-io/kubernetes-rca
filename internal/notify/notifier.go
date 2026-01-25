// Package notify provides notification delivery interfaces and utilities.
package notify

import (
	"context"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// Notifier defines the interface for notification delivery.
// Each notifier implementation handles formatting, delivery, and retries.
type Notifier interface {
	// Notify sends a notification for an incident.
	// It returns a NotificationResult containing delivery status and external ID (e.g., thread timestamp).
	// The notifier should handle deduplication internally (e.g., using thread replies for Slack).
	Notify(ctx context.Context, incident *v1alpha1.Incident, deliveryContext *DeliveryContext) (*NotificationResult, error)
}

// DeliveryContext provides context for notification delivery.
type DeliveryContext struct {
	// ExistingDelivery is the existing notification delivery if one exists for this incident.
	// This allows notifiers to update existing notifications (e.g., thread replies).
	ExistingDelivery *v1alpha1.NotificationDelivery
	// Target is the target identifier (e.g., Slack channel name, PagerDuty service ID).
	Target string
	// IsResolution indicates this is a resolution notification (sent when incident is resolved).
	IsResolution bool
}

// NotificationResult contains the result of a notification delivery.
type NotificationResult struct {
	// ExternalID is the message ID / incident ID / fingerprint from the external system.
	// For Slack, this would be the thread timestamp (ts) for thread updates.
	ExternalID string

	// ThreadTS is the Slack thread timestamp (ts) for the root message.
	// This is used to ensure all updates for an incident reply in the same thread.
	// Only populated for Slack notifications.
	ThreadTS string

	// Error contains an error message if delivery failed.
	Error string

	// Success indicates whether the notification was successfully delivered.
	Success bool
}

// RecordDelivery records a notification delivery in the Incident status.
// It updates or appends to the Notifications list, maintaining the max 10 item limit.
// If an existing delivery with the same notifier type and target exists, it updates it.
// Otherwise, it appends a new delivery.
func RecordDelivery(incident *v1alpha1.Incident, notifierType, target string, result *NotificationResult) {
	now := metav1.Now()

	// Determine status
	var status v1alpha1.NotificationDeliveryStatus
	if result.Success {
		status = v1alpha1.NotificationStatusSuccess
	} else {
		status = v1alpha1.NotificationStatusFailure
	}

	delivery := v1alpha1.NotificationDelivery{
		NotifierType: notifierType,
		Target:       target,
		ExternalID:   result.ExternalID,
		ThreadTS:     result.ThreadTS,
		SentAt:       now,
		Status:       status,
	}

	if result.Error != "" {
		// Bound error message to max 1024 chars
		errorMsg := result.Error
		if len(errorMsg) > 1024 {
			errorMsg = errorMsg[:1021] + "..."
		}
		delivery.Error = errorMsg
	}

	// Initialize Notifications if nil
	if incident.Status.Notifications == nil {
		incident.Status.Notifications = []v1alpha1.NotificationDelivery{}
	}

	// Check if an existing delivery exists for this notifier type and target
	found := false
	for i := range incident.Status.Notifications {
		existing := &incident.Status.Notifications[i]
		if existing.NotifierType == notifierType && existing.Target == target {
			// Update existing delivery
			*existing = delivery
			found = true
			break
		}
	}

	// If not found, append new delivery
	if !found {
		// Enforce max 10 items limit
		if len(incident.Status.Notifications) >= 10 {
			// Remove oldest delivery (first item)
			incident.Status.Notifications = incident.Status.Notifications[1:]
		}
		incident.Status.Notifications = append(incident.Status.Notifications, delivery)
	}
}

// RecordDeliveryWithFingerprint records a notification delivery with fingerprint awareness.
// The fingerprint is used for idempotency checks - if a notification with the same fingerprint
// already exists, this function will still record the new delivery but the fingerprint helps
// identify duplicate notifications.
//
// The fingerprint is combined with ExternalID in the format: "externalID|fp:fingerprint"
// If ExternalID is empty, only the fingerprint is stored.
func RecordDeliveryWithFingerprint(
	incident *v1alpha1.Incident,
	notifierType, target string,
	result *NotificationResult,
	fingerprint string,
) {
	// Combine external ID with fingerprint for deduplication
	combinedExternalID := result.ExternalID
	if fingerprint != "" {
		if combinedExternalID != "" {
			combinedExternalID = fmt.Sprintf("%s|fp:%s", combinedExternalID, fingerprint)
		} else {
			combinedExternalID = fingerprint
		}
	}

	// Create a copy of result with combined ExternalID
	resultWithFingerprint := *result
	resultWithFingerprint.ExternalID = combinedExternalID

	// Use existing RecordDelivery logic
	RecordDelivery(incident, notifierType, target, &resultWithFingerprint)
}

// FindExistingDelivery finds an existing notification delivery for the given notifier type and target.
func FindExistingDelivery(incident *v1alpha1.Incident, notifierType, target string) *v1alpha1.NotificationDelivery {
	if incident.Status.Notifications == nil {
		return nil
	}

	for i := range incident.Status.Notifications {
		delivery := &incident.Status.Notifications[i]
		if delivery.NotifierType == notifierType && delivery.Target == target {
			return delivery
		}
	}

	return nil
}
