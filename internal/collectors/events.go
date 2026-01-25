// Package collectors provides evidence collection functionality for incidents.
package collectors

import (
	"context"
	"sort"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// CollectEvents collects recent Kubernetes events related to the incident.
// timeWindow is the duration around the incident time to collect events (e.g., ±10 minutes).
// maxEvents limits the number of events returned.
//
// podName is optional - if provided, uses field selector to filter events by involvedObject.name
// This reduces API payload when we know which pod the incident is about.
func CollectEvents(
	ctx context.Context,
	k8sClient client.Client,
	namespace string,
	incidentTime metav1.Time,
	timeWindow time.Duration,
	maxEvents int,
	podName string,
) (*v1alpha1.EventSummary, error) {
	// Calculate time window
	windowStart := metav1.NewTime(incidentTime.Add(-timeWindow))
	windowEnd := metav1.NewTime(incidentTime.Add(timeWindow))

	// Build list options with field selector if pod name is known
	// Field selector: involvedObject.name=podName reduces API payload significantly
	listOptions := []client.ListOption{client.InNamespace(namespace)}
	if podName != "" {
		// Use field selector to filter events by involved object name
		// This reduces payload when we know the specific pod
		listOptions = append(listOptions, client.MatchingFields{
			"involvedObject.name": podName,
		})
	}

	// List events in the namespace
	// NOTE: This List call is necessary because:
	//   - Events API doesn't support time-based field selectors
	//   - Time window filtering must happen client-side
	//   - We may need events from multiple involved objects (pod, node, etc.)
	//   - If podName is provided, field selector reduces payload via involvedObject.name
	var events corev1.EventList
	if err := k8sClient.List(ctx, &events, listOptions...); err != nil {
		return nil, err
	}

	// Filter events within time window and relevant to the incident
	relevantEvents := make([]corev1.Event, 0)
	for i := range events.Items {
		event := &events.Items[i]
		var eventTime metav1.Time
		if !event.FirstTimestamp.IsZero() {
			eventTime = event.FirstTimestamp
		} else if !event.LastTimestamp.IsZero() {
			eventTime = event.LastTimestamp
		} else if !event.EventTime.IsZero() {
			eventTime = metav1.NewTime(event.EventTime.Time)
		} else {
			continue
		}

		// Check if event is within time window
		// Skip if eventTime is before windowStart or after windowEnd
		if !windowStart.Before(&eventTime) || windowEnd.Before(&eventTime) {
			continue
		}

		relevantEvents = append(relevantEvents, events.Items[i])
	}

	// Sort by timestamp (most recent first)
	sortEventsByTimestamp(relevantEvents)

	// Limit to maxEvents
	if len(relevantEvents) > maxEvents {
		relevantEvents = relevantEvents[:maxEvents]
	}

	// Convert to EventEntry and collect normalized reasons
	eventEntries, normalizedReasons := convertEventsToEntries(relevantEvents)

	return &v1alpha1.EventSummary{
		Events:            eventEntries,
		NormalizedReasons: normalizedReasons,
	}, nil
}

// sortEventsByTimestamp sorts events by timestamp (most recent first).
func sortEventsByTimestamp(relevantEvents []corev1.Event) {
	sort.Slice(relevantEvents, func(i, j int) bool {
		var timeI, timeJ metav1.Time
		if !relevantEvents[i].FirstTimestamp.IsZero() {
			timeI = relevantEvents[i].FirstTimestamp
		} else if !relevantEvents[i].EventTime.IsZero() {
			timeI = metav1.NewTime(relevantEvents[i].EventTime.Time)
		} else {
			return false
		}

		if !relevantEvents[j].FirstTimestamp.IsZero() {
			timeJ = relevantEvents[j].FirstTimestamp
		} else if !relevantEvents[j].EventTime.IsZero() {
			timeJ = metav1.NewTime(relevantEvents[j].EventTime.Time)
		} else {
			return true
		}

		return timeI.After(timeJ.Time)
	})
}

// convertEventsToEntries converts events to EventEntry and collects normalized reasons.
func convertEventsToEntries(
	relevantEvents []corev1.Event,
) (eventEntries []v1alpha1.EventEntry, normalizedReasons []string) {
	eventEntries = make([]v1alpha1.EventEntry, 0, len(relevantEvents))
	reasonsSet := make(map[string]bool)

	for i := range relevantEvents {
		event := &relevantEvents[i]
		entry := v1alpha1.EventEntry{
			Type:   event.Type,
			Reason: event.Reason,
		}

		// Truncate message to max length if needed
		msg := event.Message
		if len(msg) > 2048 {
			msg = msg[:2048]
		}
		entry.Message = msg

		if event.Count > 0 {
			count := event.Count
			entry.Count = &count
		}

		if !event.FirstTimestamp.IsZero() {
			entry.FirstTimestamp = &metav1.Time{Time: event.FirstTimestamp.Time}
		}
		if !event.LastTimestamp.IsZero() {
			entry.LastTimestamp = &metav1.Time{Time: event.LastTimestamp.Time}
		}

		eventEntries = append(eventEntries, entry)
		reasonsSet[event.Reason] = true
	}

	// Build normalized reasons list
	normalizedReasons = make([]string, 0, len(reasonsSet))
	for reason := range reasonsSet {
		normalizedReasons = append(normalizedReasons, reason)
	}
	sort.Strings(normalizedReasons)

	return eventEntries, normalizedReasons
}
