// Package metrics provides Prometheus metrics for the controller.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// IncidentsCreatedTotal counts the total number of incidents created.
	IncidentsCreatedTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "incidents_created_total",
			Help: "Total number of incidents created",
		},
		[]string{}, // No labels to avoid high cardinality
	)

	// IncidentsAnalyzedTotal counts the total number of incidents analyzed.
	IncidentsAnalyzedTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "incidents_analyzed_total",
			Help: "Total number of incidents analyzed",
		},
		[]string{}, // No labels to avoid high cardinality
	)

	// AICallsTotal counts the total number of AI provider calls.
	AICallsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ai_calls_total",
			Help: "Total number of AI provider calls",
		},
		[]string{"provider"}, // provider label (vertex, anthropic, openai)
	)

	// AICallFailuresTotal counts the total number of AI provider call failures.
	AICallFailuresTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ai_call_failures_total",
			Help: "Total number of AI provider call failures",
		},
		[]string{"provider"}, // provider label (vertex, anthropic, openai)
	)

	// EvidenceCollectionFailuresTotal counts the total number of evidence collection failures.
	EvidenceCollectionFailuresTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "evidence_collection_failures_total",
			Help: "Total number of evidence collection failures",
		},
		[]string{}, // No labels to avoid high cardinality
	)

	// IncidentProcessingDurationSeconds measures the duration of incident processing.
	IncidentProcessingDurationSeconds = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "incident_processing_duration_seconds",
			Help:    "Duration of incident processing in seconds",
			Buckets: prometheus.DefBuckets, // Default buckets: [.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10]
		},
		[]string{}, // No labels to avoid high cardinality
	)

	// AILatencySeconds measures the latency of AI provider calls.
	AILatencySeconds = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "ai_latency_seconds",
			Help:    "Latency of AI provider calls in seconds",
			Buckets: []float64{0.1, 0.5, 1, 2, 5, 10, 30, 60}, // Buckets for AI call latency
		},
		[]string{"provider"}, // provider label (vertex, anthropic, openai)
	)

	// NotificationsSentTotal counts the total number of notifications sent successfully.
	NotificationsSentTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "notifications_sent_total",
			Help: "Total number of notifications sent successfully",
		},
		[]string{"notifier_type"}, // notifier_type label (slack, pagerduty, alertmanager)
	)

	// NotificationsFailedTotal counts the total number of notification failures.
	NotificationsFailedTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "notifications_failed_total",
			Help: "Total number of notification failures",
		},
		[]string{"notifier_type"}, // notifier_type label (slack, pagerduty, alertmanager)
	)
)

// RecordIncidentCreated increments the incidents_created_total counter.
func RecordIncidentCreated() {
	IncidentsCreatedTotal.WithLabelValues().Inc()
}

// RecordIncidentAnalyzed increments the incidents_analyzed_total counter.
func RecordIncidentAnalyzed() {
	IncidentsAnalyzedTotal.WithLabelValues().Inc()
}

// RecordAICall increments the ai_calls_total counter with the provider label.
func RecordAICall(provider string) {
	AICallsTotal.WithLabelValues(provider).Inc()
}

// RecordAICallFailure increments the ai_call_failures_total counter with the provider label.
func RecordAICallFailure(provider string) {
	AICallFailuresTotal.WithLabelValues(provider).Inc()
}

// RecordEvidenceCollectionFailure increments the evidence_collection_failures_total counter.
func RecordEvidenceCollectionFailure() {
	EvidenceCollectionFailuresTotal.WithLabelValues().Inc()
}

// RecordIncidentProcessingDuration records the duration of incident processing.
func RecordIncidentProcessingDuration(durationSeconds float64) {
	IncidentProcessingDurationSeconds.WithLabelValues().Observe(durationSeconds)
}

// RecordAILatency records the latency of an AI provider call.
func RecordAILatency(provider string, latencySeconds float64) {
	AILatencySeconds.WithLabelValues(provider).Observe(latencySeconds)
}

// RecordNotificationSent increments the notifications_sent_total counter with the notifier_type label.
func RecordNotificationSent(notifierType string) {
	NotificationsSentTotal.WithLabelValues(notifierType).Inc()
}

// RecordNotificationFailed increments the notifications_failed_total counter with the notifier_type label.
func RecordNotificationFailed(notifierType string) {
	NotificationsFailedTotal.WithLabelValues(notifierType).Inc()
}
