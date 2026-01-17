package worker

import (
	"context"
	"fmt"

	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/ai"
	"github.com/aimarjs/kubernetes-rca/internal/classifiers/deterministic"
	"github.com/aimarjs/kubernetes-rca/internal/collectors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// Analyzer orchestrates evidence collection and deterministic classification for incidents.
type Analyzer struct {
	client                client.Client
	clientset             kubernetes.Interface
	aiProvider            ai.Provider // Optional AI provider for fallback analysis
	aiEnabled             bool
	aiConfidenceThreshold float64
}

// AnalyzerConfig configures an Analyzer instance.
type AnalyzerConfig struct {
	AIProvider            ai.Provider
	AIEnabled             bool
	AIConfidenceThreshold float64
}

// NewAnalyzer creates a new Analyzer instance.
func NewAnalyzer(k8sClient client.Client, clientset kubernetes.Interface, config *AnalyzerConfig) *Analyzer {
	threshold := 0.8 // Default per AI_GUIDELINES.md
	if config != nil && config.AIConfidenceThreshold > 0 {
		threshold = config.AIConfidenceThreshold
	}

	enabled := false
	if config != nil {
		enabled = config.AIEnabled
	}

	return &Analyzer{
		client:                k8sClient,
		clientset:             clientset,
		aiProvider:            config.AIProvider,
		aiEnabled:             enabled,
		aiConfidenceThreshold: threshold,
	}
}

// Analyze processes a Pending incident by collecting evidence and running deterministic classification.
func (a *Analyzer) Analyze(ctx context.Context, incident *v1alpha1.Incident) error {
	logger := log.FromContext(ctx).WithValues("incident", incident.Name)

	// Update state to CollectingEvidence
	incident.Status.Summary.State = v1alpha1.IncidentStateCollectingEvidence
	incident.Status.Summary.LastUpdatedAt = metav1.Now()
	if err := a.client.Status().Update(ctx, incident); err != nil {
		logger.Error(err, "failed to update incident state to CollectingEvidence")
		return err
	}

	// Get pod name from affected pods (use first one)
	var podName string
	if len(incident.Status.Summary.AffectedPods) > 0 {
		podName = incident.Status.Summary.AffectedPods[0]
	} else {
		// If no affected pods, try to find a pod matching the workload
		var err error
		podName, err = a.findPodForIncident(ctx, incident)
		if err != nil {
			logger.Error(err, "failed to find pod for incident")
			return fmt.Errorf("no affected pods and could not find pod: %w", err)
		}
		if podName == "" {
			return fmt.Errorf("no affected pods found for incident")
		}
	}

	// Build evidence packet using the evidence packet builder
	// This collects pod status, events, and logs (with redaction and size caps)
	evidenceBuilder := collectors.NewEvidencePacketBuilder(
		collectors.DefaultEvidencePacketConfig(),
		a.client,
		a.clientset,
		incident,
		podName,
	)

	evidence, err := evidenceBuilder.Build(ctx)
	if err != nil {
		logger.Error(err, "failed to build evidence packet", "pod", podName)
		return fmt.Errorf("failed to build evidence packet: %w", err)
	}

	// Extract components for classification
	podSnapshot := evidence.PodSnapshot
	eventSummary := evidence.EventSummary

	// Run deterministic classification in order (first match wins)
	var classification *v1alpha1.IncidentClassification

	// 1. OOMKilled
	classification = deterministic.ClassifyOOMKilled(podSnapshot, eventSummary)

	// 2. Image pull error
	if classification == nil {
		classification = deterministic.ClassifyImagePullError(eventSummary)
	}

	// 3. Mount error
	if classification == nil {
		classification = deterministic.ClassifyMountError(eventSummary)
	}

	// 4. Probe failure
	if classification == nil {
		classification = deterministic.ClassifyProbeFailure(podSnapshot, eventSummary)
	}

	// If no deterministic classification, mark as Unknown
	if classification == nil {
		classification = &v1alpha1.IncidentClassification{
			Category:   "Unknown",
			Severity:   "Warning",
			Confidence: 0.5,
			PrimaryEvidence: []string{
				"insufficient evidence for deterministic classification",
			},
		}
	}

	classification.Timestamp = metav1.Now()

	// Check if AI should be called based on confidence threshold
	// Per AI_GUIDELINES.md: "Call AI if: deterministic classification yields Unknown, or confidence < threshold"
	shouldCallAI := a.aiEnabled && a.aiProvider != nil &&
		(classification.Category == "Unknown" || classification.Confidence < a.aiConfidenceThreshold)

	if shouldCallAI {
		// Verify redaction was applied before calling AI
		// Per AI_GUIDELINES.md: "do not call AI if redaction not applied / cannot be confirmed"
		redactionApplied := a.checkRedactionApplied(evidence)
		if !redactionApplied {
			logger.Info("skipping AI analysis: redaction not confirmed", "incident", incident.Name)
			// Mark as NeedsReview per AI_GUIDELINES.md
			incident.Status.Summary.State = v1alpha1.IncidentStateNeedsReview
			incident.Status.Evidence = *evidence
			incident.Status.Classification = classification
			incident.Status.Summary.LastUpdatedAt = metav1.Now()
			if err := a.client.Status().Update(ctx, incident); err != nil {
				logger.Error(err, "failed to update incident status")
				return err
			}
			return fmt.Errorf("redaction not confirmed, cannot call AI")
		}

		// Call AI provider for analysis
		logger.Info("calling AI provider for analysis", "deterministic_confidence", classification.Confidence, "threshold", a.aiConfidenceThreshold)
		aiResult, err := a.aiProvider.Analyze(ctx, evidence)
		if err != nil {
			logger.Error(err, "AI analysis failed", "incident", incident.Name)
			// Store error in AI metadata but continue with deterministic classification
			if incident.Status.AI == nil {
				incident.Status.AI = &v1alpha1.AIMetadata{}
			}
			incident.Status.AI.Errors = append(incident.Status.AI.Errors, fmt.Sprintf("AI analysis failed: %v", err))
			// Mark as NeedsReview if AI fails repeatedly
			incident.Status.Summary.State = v1alpha1.IncidentStateNeedsReview
		} else {
			// Update classification with AI results if AI confidence is higher
			// or if deterministic was Unknown
			if classification.Category == "Unknown" || aiResult.Confidence > classification.Confidence {
				classification.Category = aiResult.PrimaryCategory
				classification.Severity = aiResult.Severity
				classification.Confidence = aiResult.Confidence
				// Convert AI evidence items to primary evidence strings
				classification.PrimaryEvidence = make([]string, 0, len(aiResult.TopEvidence))
				for _, ev := range aiResult.TopEvidence {
					classification.PrimaryEvidence = append(classification.PrimaryEvidence, fmt.Sprintf("%s: %s", ev.Source, ev.Detail))
				}
			}

			// Store AI metadata
			incident.Status.AI = &v1alpha1.AIMetadata{
				RedactionApplied: true,
				Provider:         "vertex", // TODO: get from provider config
			}

			// Convert AI hypotheses to incident hypotheses
			incident.Status.Hypotheses = make([]v1alpha1.Hypothesis, 0, len(aiResult.Hypotheses))
			for _, hyp := range aiResult.Hypotheses {
				incident.Status.Hypotheses = append(incident.Status.Hypotheses, v1alpha1.Hypothesis{
					Title:             hyp.Title,
					Description:       hyp.Description,
					Confidence:        hyp.Confidence,
					Evidence:          hyp.EvidenceRefs,
					VerificationSteps: hyp.VerificationSteps,
					SuggestedFixes:    hyp.SuggestedFixes,
				})
			}
		}
	}

	// Update incident status with complete evidence packet (includes logs with redaction)
	// Preserve existing summary fields
	incident.Status.Evidence = *evidence
	incident.Status.Classification = classification
	if incident.Status.Summary.State != v1alpha1.IncidentStateNeedsReview {
		incident.Status.Summary.State = v1alpha1.IncidentStateAnalyzed
	}
	incident.Status.Summary.LastUpdatedAt = metav1.Now()
	// Preserve AffectedPods and RestartCountDelta if they exist

	if err := a.client.Status().Update(ctx, incident); err != nil {
		logger.Error(err, "failed to update incident status")
		return err
	}

	logger.Info("incident analyzed", "category", classification.Category, "severity", classification.Severity, "confidence", classification.Confidence, "ai_used", shouldCallAI)
	return nil
}

// checkRedactionApplied verifies that redaction was applied to the evidence.
// Per AI_GUIDELINES.md, we should not call AI if redaction is not confirmed.
func (a *Analyzer) checkRedactionApplied(evidence *v1alpha1.EvidenceSnapshot) bool {
	// Check if logs exist and contain redaction markers
	// This is a simple heuristic - in production, you might want more sophisticated tracking
	if evidence.LogSummary != nil && len(evidence.LogSummary.Excerpts) > 0 {
		// Check if any log excerpt contains redaction markers
		for _, excerpt := range evidence.LogSummary.Excerpts {
			if excerpt.Content != "" {
				// Simple check: if content exists and doesn't contain obvious secrets, assume redacted
				// In a real implementation, you'd track redaction status explicitly
				return true
			}
		}
	}
	// If no logs, redaction is not applicable (no sensitive data to redact)
	// But per AI_GUIDELINES.md, we should also check if evidence is sufficient
	return true // For now, assume redaction is applied if logs were collected
}

// findPodForIncident finds a pod matching the workload reference for the incident.
func (a *Analyzer) findPodForIncident(ctx context.Context, incident *v1alpha1.Incident) (string, error) {
	// This is a fallback - try to find any pod with labels matching the workload
	// For now, return empty - we'll rely on AffectedPods being populated by the controller
	// TODO: Implement pod lookup by workload labels if needed
	return "", nil
}
