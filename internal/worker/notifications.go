package worker

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// Package notifications provides idempotency guarantees for incident notifications.
//
// Notification deduplication is based on a stable fingerprint computed from:
//   - Incident state (e.g., Analyzed, Notified, Resolved)
//   - Classification category (e.g., OOMKilled, ProbeFailure)
//   - Severity (Info, Warning, Critical)
//
// Usage in worker reconciler:
//
//	1. Before sending notification, compute fingerprint:
//	   fingerprint := NotificationFingerprint(incident)
//
//	2. Check if notification already sent:
//	   if HasNotificationForFingerprint(incident, notifierType, target, fingerprint) {
//	       // Skip sending - notification already sent for this state
//	       return
//	   }
//
//	3. After successful notification, record with fingerprint:
//	   import "github.com/cloudexp-io/kubernetes-rca/internal/notify"
//	   notify.RecordDeliveryWithFingerprint(incident, notifierType, target, result, fingerprint)
//
// This ensures that multiple reconciles of the same incident state will not
// trigger duplicate notifications, providing idempotency guarantees.

const (
	// AnnotationNotificationFingerprintPrefix is the prefix for notification fingerprint annotations
	// Format: rca.cloudexp.io/notification-fp-<notifierType>-<target>
	AnnotationNotificationFingerprintPrefix = "rca.cloudexp.io/notification-fp"
)

// NotificationFingerprint generates a stable fingerprint for an incident state that can be used for deduplication.
// The fingerprint is based on:
//   - Incident state (e.g., Analyzed, Notified, Resolved)
//   - Classification category (e.g., OOMKilled, ProbeFailure)
//   - Severity (Info, Warning, Critical)
//
// This ensures that multiple reconciles of the same incident state will produce the same fingerprint,
// preventing duplicate notifications.
//
// The fingerprint is a SHA256 hash (first 16 hex chars) of the state components.
func NotificationFingerprint(incident *v1alpha1.Incident) string {
	state := string(incident.Status.Summary.State)

	// Include classification details if available
	var category, severity string
	if incident.Status.Classification != nil {
		category = incident.Status.Classification.Category
		severity = incident.Status.Classification.Severity
	}

	// Create a stable fingerprint from state components
	// Format: "state:category:severity" (e.g., "Analyzed:OOMKilled:Critical")
	fingerprintInput := fmt.Sprintf("%s:%s:%s", state, category, severity)

	// Generate SHA256 hash and take first 16 chars for brevity
	hash := sha256.Sum256([]byte(fingerprintInput))
	hashStr := hex.EncodeToString(hash[:])[:16]

	return hashStr
}

// HasNotificationForFingerprint checks if a notification with the given fingerprint
// has already been successfully sent (as recorded in status.notifications).
//
// The fingerprint is based on incident state (state + category + severity), ensuring
// that multiple reconciles of the same incident state will not trigger duplicate notifications.
//
// It checks status.notifications for successful deliveries where:
// - notifierType and target match, AND
// - ExternalID contains the fingerprint (stored in format "externalID|fp:fingerprint")
func HasNotificationForFingerprint(incident *v1alpha1.Incident, notifierType, target, fingerprint string) bool {
	if incident.Status.Notifications == nil || fingerprint == "" {
		return false
	}

	for _, delivery := range incident.Status.Notifications {
		// Match by notifier type and target
		if delivery.NotifierType != notifierType || delivery.Target != target {
			continue
		}

		// Only consider successful deliveries
		if delivery.Status != v1alpha1.NotificationStatusSuccess {
			continue
		}

		// Check if ExternalID contains the fingerprint
		// Format from RecordDeliveryWithFingerprint: "externalID|fp:fingerprint" or just "fingerprint"
		externalID := delivery.ExternalID

		// Exact match
		if externalID == fingerprint {
			return true
		}

		// Check if ExternalID ends with "|fp:fingerprint"
		fingerprintSuffix := "|fp:" + fingerprint
		if len(externalID) >= len(fingerprintSuffix) &&
			externalID[len(externalID)-len(fingerprintSuffix):] == fingerprintSuffix {
			return true
		}
	}

	return false
}

// NotificationFingerprintKey generates an annotation key for storing notification fingerprints.
func NotificationFingerprintKey(notifierType, target string) string {
	return fmt.Sprintf("%s-%s-%s", AnnotationNotificationFingerprintPrefix, notifierType, target)
}
