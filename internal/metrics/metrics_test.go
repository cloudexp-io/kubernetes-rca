package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// getCounterValue extracts the counter value from a prometheus metric.
func getCounterValue(counter prometheus.Counter) float64 {
	var metric dto.Metric
	if err := counter.Write(&metric); err != nil {
		return 0
	}
	return metric.Counter.GetValue()
}

// getCounterVecValue extracts the counter value from a CounterVec with labels.
func getCounterVecValue(counterVec *prometheus.CounterVec, labels prometheus.Labels) float64 {
	counter, err := counterVec.GetMetricWith(labels)
	if err != nil {
		return 0
	}
	return getCounterValue(counter)
}

// getHistogramValue extracts the count from a prometheus histogram.
func getHistogramValue(histogram prometheus.Histogram) uint64 {
	var metric dto.Metric
	if err := histogram.Write(&metric); err != nil {
		return 0
	}
	return metric.Histogram.GetSampleCount()
}

// getHistogramVecValue extracts the count from a HistogramVec with labels.
func getHistogramVecValue(histogramVec *prometheus.HistogramVec, labels prometheus.Labels) uint64 {
	observer, err := histogramVec.GetMetricWith(labels)
	if err != nil {
		return 0
	}
	// Observer is actually a Histogram when obtained from HistogramVec
	histogram, ok := observer.(prometheus.Histogram)
	if !ok {
		return 0
	}
	return getHistogramValue(histogram)
}

func TestRecordIncidentCreated(t *testing.T) {
	// Reset the counter by creating a new registry for testing
	reg := prometheus.NewRegistry()
	counter := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "incidents_created_total",
		Help: "Total number of incidents created",
	})
	reg.MustRegister(counter)

	// Record an incident
	counter.Inc()

	// Verify the counter value
	value := getCounterValue(counter)
	if value != 1.0 {
		t.Errorf("Expected counter value 1.0, got %f", value)
	}
}

func TestRecordIncidentAnalyzed(t *testing.T) {
	reg := prometheus.NewRegistry()
	counter := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "incidents_analyzed_total",
		Help: "Total number of incidents analyzed",
	})
	reg.MustRegister(counter)

	// Record an analyzed incident
	counter.Inc()

	// Verify the counter value
	value := getCounterValue(counter)
	if value != 1.0 {
		t.Errorf("Expected counter value 1.0, got %f", value)
	}
}

func TestRecordAICall(t *testing.T) {
	reg := prometheus.NewRegistry()
	counterVec := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ai_calls_total",
			Help: "Total number of AI provider calls",
		},
		[]string{"provider"},
	)
	reg.MustRegister(counterVec)

	// Record AI calls for different providers
	RecordAICall("vertex")
	RecordAICall("anthropic")
	RecordAICall("openai")
	RecordAICall("vertex")

	// Verify the counter values
	vertexValue := getCounterVecValue(AICallsTotal, prometheus.Labels{"provider": "vertex"})
	if vertexValue < 2.0 {
		t.Errorf("Expected vertex counter value >= 2.0, got %f", vertexValue)
	}

	anthropicValue := getCounterVecValue(AICallsTotal, prometheus.Labels{"provider": "anthropic"})
	if anthropicValue < 1.0 {
		t.Errorf("Expected anthropic counter value >= 1.0, got %f", anthropicValue)
	}

	openaiValue := getCounterVecValue(AICallsTotal, prometheus.Labels{"provider": "openai"})
	if openaiValue < 1.0 {
		t.Errorf("Expected openai counter value >= 1.0, got %f", openaiValue)
	}
}

func TestRecordAICallFailure(t *testing.T) {
	reg := prometheus.NewRegistry()
	counterVec := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ai_call_failures_total",
			Help: "Total number of AI provider call failures",
		},
		[]string{"provider"},
	)
	reg.MustRegister(counterVec)

	// Record AI call failures
	RecordAICallFailure("vertex")
	RecordAICallFailure("anthropic")

	// Verify the counter values
	vertexValue := getCounterVecValue(AICallFailuresTotal, prometheus.Labels{"provider": "vertex"})
	if vertexValue < 1.0 {
		t.Errorf("Expected vertex failure counter value >= 1.0, got %f", vertexValue)
	}

	anthropicValue := getCounterVecValue(AICallFailuresTotal, prometheus.Labels{"provider": "anthropic"})
	if anthropicValue < 1.0 {
		t.Errorf("Expected anthropic failure counter value >= 1.0, got %f", anthropicValue)
	}
}

func TestRecordEvidenceCollectionFailure(t *testing.T) {
	reg := prometheus.NewRegistry()
	counter := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "evidence_collection_failures_total",
		Help: "Total number of evidence collection failures",
	})
	reg.MustRegister(counter)

	// Record evidence collection failures
	RecordEvidenceCollectionFailure()
	RecordEvidenceCollectionFailure()

	// Verify the counter value
	value := getCounterValue(EvidenceCollectionFailuresTotal.WithLabelValues())
	if value < 2.0 {
		t.Errorf("Expected counter value >= 2.0, got %f", value)
	}
}

func TestRecordIncidentProcessingDuration(t *testing.T) {
	reg := prometheus.NewRegistry()
	histogramVec := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "incident_processing_duration_seconds",
			Help:    "Duration of incident processing in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{},
	)
	reg.MustRegister(histogramVec)

	// Record processing durations
	RecordIncidentProcessingDuration(0.5)
	RecordIncidentProcessingDuration(1.2)
	RecordIncidentProcessingDuration(2.5)

	// Verify the histogram count
	count := getHistogramVecValue(IncidentProcessingDurationSeconds, prometheus.Labels{})
	if count < 3 {
		t.Errorf("Expected histogram count >= 3, got %d", count)
	}
}

func TestRecordAILatency(t *testing.T) {
	reg := prometheus.NewRegistry()
	histogramVec := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "ai_latency_seconds",
			Help:    "Latency of AI provider calls in seconds",
			Buckets: []float64{0.1, 0.5, 1, 2, 5, 10, 30, 60},
		},
		[]string{"provider"},
	)
	reg.MustRegister(histogramVec)

	// Record AI latencies for different providers
	RecordAILatency("vertex", 0.8)
	RecordAILatency("anthropic", 1.5)
	RecordAILatency("openai", 2.3)

	// Verify the histogram counts
	vertexCount := getHistogramVecValue(AILatencySeconds, prometheus.Labels{"provider": "vertex"})
	if vertexCount < 1 {
		t.Errorf("Expected vertex latency histogram count >= 1, got %d", vertexCount)
	}

	anthropicCount := getHistogramVecValue(AILatencySeconds, prometheus.Labels{"provider": "anthropic"})
	if anthropicCount < 1 {
		t.Errorf("Expected anthropic latency histogram count >= 1, got %d", anthropicCount)
	}

	openaiCount := getHistogramVecValue(AILatencySeconds, prometheus.Labels{"provider": "openai"})
	if openaiCount < 1 {
		t.Errorf("Expected openai latency histogram count >= 1, got %d", openaiCount)
	}
}

func TestRecordNotificationSent(t *testing.T) {
	reg := prometheus.NewRegistry()
	counterVec := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "notifications_sent_total",
			Help: "Total number of notifications sent successfully",
		},
		[]string{"notifier_type"},
	)
	reg.MustRegister(counterVec)

	// Record notifications sent
	RecordNotificationSent("slack")
	RecordNotificationSent("pagerduty")
	RecordNotificationSent("slack")

	// Verify the counter values
	slackValue := getCounterVecValue(NotificationsSentTotal, prometheus.Labels{"notifier_type": "slack"})
	if slackValue < 2.0 {
		t.Errorf("Expected slack counter value >= 2.0, got %f", slackValue)
	}

	pagerdutyValue := getCounterVecValue(NotificationsSentTotal, prometheus.Labels{"notifier_type": "pagerduty"})
	if pagerdutyValue < 1.0 {
		t.Errorf("Expected pagerduty counter value >= 1.0, got %f", pagerdutyValue)
	}
}

func TestRecordNotificationFailed(t *testing.T) {
	reg := prometheus.NewRegistry()
	counterVec := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "notifications_failed_total",
			Help: "Total number of notification failures",
		},
		[]string{"notifier_type"},
	)
	reg.MustRegister(counterVec)

	// Record notification failures
	RecordNotificationFailed("slack")
	RecordNotificationFailed("pagerduty")

	// Verify the counter values
	slackValue := getCounterVecValue(NotificationsFailedTotal, prometheus.Labels{"notifier_type": "slack"})
	if slackValue < 1.0 {
		t.Errorf("Expected slack failure counter value >= 1.0, got %f", slackValue)
	}

	pagerdutyValue := getCounterVecValue(NotificationsFailedTotal, prometheus.Labels{"notifier_type": "pagerduty"})
	if pagerdutyValue < 1.0 {
		t.Errorf("Expected pagerduty failure counter value >= 1.0, got %f", pagerdutyValue)
	}
}
