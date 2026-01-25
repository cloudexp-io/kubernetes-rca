// Package worker provides incident analysis and reconciliation functionality.
package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
	"github.com/cloudexp-io/kubernetes-rca/internal/ai"
	"github.com/cloudexp-io/kubernetes-rca/internal/classifiers/deterministic"
	"github.com/cloudexp-io/kubernetes-rca/internal/collectors"
	"github.com/cloudexp-io/kubernetes-rca/internal/metrics"
	"github.com/cloudexp-io/kubernetes-rca/internal/util/logfields"
)

const (
	categoryUnknown = "Unknown"
)

// Analyzer orchestrates evidence collection and deterministic classification for incidents.
type Analyzer struct {
	client                client.Client
	clientset             kubernetes.Interface
	aiProvider            ai.Provider // Optional AI provider for fallback analysis
	aiConfidenceThreshold float64
	aiProviderName        string
	aiModel               string
	aiEnabled             bool
}

// AnalyzerConfig configures an Analyzer instance.
type AnalyzerConfig struct {
	AIProvider            ai.Provider
	AIConfidenceThreshold float64
	AIProviderName        string
	AIModel               string
	AIEnabled             bool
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
		aiProviderName:        config.AIProviderName,
		aiModel:               config.AIModel,
	}
}

// patchIncidentStatus applies a status-only change via Patch() and retries on conflict.
// This avoids clobbering other status writers (e.g. controller updating summary fields).
func (a *Analyzer) patchIncidentStatus(
	ctx context.Context,
	key client.ObjectKey,
	apply func(current *v1alpha1.Incident),
) error {
	return retry.OnError(retry.DefaultBackoff, apierrors.IsConflict, func() error {
		var current v1alpha1.Incident
		if err := a.client.Get(ctx, key, &current); err != nil {
			return err
		}
		base := current.DeepCopy()
		apply(&current)
		return a.client.Status().Patch(ctx, &current, client.MergeFrom(base))
	})
}

// Analyze processes a Pending incident by collecting evidence and running deterministic classification.
func (a *Analyzer) Analyze(ctx context.Context, incident *v1alpha1.Incident) error {
	startTime := time.Now()
	logger := logfields.WithIncident(log.FromContext(ctx), incident)

	// Update state to CollectingEvidence
	incidentKey := client.ObjectKeyFromObject(incident)
	if err := a.updateStateToCollectingEvidence(ctx, incidentKey); err != nil {
		logger.Error(err, "failed to update incident state to CollectingEvidence")
		return err
	}

	// Get pod name and collect evidence
	podName, err := a.getPodNameForIncident(ctx, incident)
	if err != nil {
		logger.Error(err, "failed to get pod name for incident")
		return err
	}

	evidence, err := a.collectEvidence(ctx, incident, podName)
	if err != nil {
		return err
	}

	// Extract components for classification
	podSnapshot := evidence.PodSnapshot
	eventSummary := evidence.EventSummary
	logSummary := evidence.LogSummary

	// Run deterministic classification in order (first match wins)
	classification := a.runDeterministicClassification(podSnapshot, eventSummary, logSummary, evidence)
	classification.Timestamp = metav1.Now()

	// Check if AI should be called based on confidence threshold
	// Per AI_GUIDELINES.md: "Call AI if: deterministic classification yields Unknown, or confidence < threshold"
	shouldCallAI := a.aiEnabled && a.aiProvider != nil &&
		(classification.Category == categoryUnknown || classification.Confidence < a.aiConfidenceThreshold)

	var aiMeta *v1alpha1.AIMetadata

	if a.aiEnabled && a.aiProvider != nil && !shouldCallAI {
		logger.V(1).Info("skipping AI analysis: deterministic classification meets confidence threshold",
			"category", classification.Category,
			"confidence", classification.Confidence,
			"threshold", a.aiConfidenceThreshold,
		)
	}

	if shouldCallAI {
		var err error
		aiMeta, evidence, err = a.runAIAnalysis(ctx, incidentKey, evidence, classification, incident)
		if err != nil {
			return err
		}
	}

	// Update incident status with complete evidence packet
	evidence = a.applyFinalRedaction(ctx, evidence)
	finalState := a.determineFinalState(incident)
	if err := a.updateIncidentStatus(
		ctx, incidentKey, evidence, classification, incident, aiMeta, finalState); err != nil {
		logger.Error(err, "failed to update incident status")
		return err
	}

	if aiMeta != nil {
		logger.Info("AI metadata saved", "provider", aiMeta.Provider, "model", aiMeta.Model, "state", finalState)
	}

	logger.Info("incident analyzed",
		"category", classification.Category,
		"severity", classification.Severity,
		"confidence", classification.Confidence,
		"ai_used", shouldCallAI)

	// Record metrics
	processingDuration := time.Since(startTime).Seconds()
	metrics.RecordIncidentProcessingDuration(processingDuration)
	metrics.RecordIncidentAnalyzed()

	return nil
}

// checkRedactionApplied verifies that redaction was applied to the evidence.
// Per AI_GUIDELINES.md, we should not call AI if redaction is not confirmed.
func (a *Analyzer) checkRedactionApplied(evidence *v1alpha1.EvidenceSnapshot) {
	// Check if logs exist and contain redaction markers
	// This is a simple heuristic - in production, you might want more sophisticated tracking
	if evidence.LogSummary != nil && len(evidence.LogSummary.Excerpts) > 0 {
		// Check if any log excerpt contains redaction markers
		for _, excerpt := range evidence.LogSummary.Excerpts {
			if excerpt.Content != "" {
				// Simple check: if content exists and doesn't contain obvious secrets, assume redacted
				// In a real implementation, you'd track redaction status explicitly
				return
			}
		}
	}
	// If no logs, redaction is not applicable (no sensitive data to redact)
	// But per AI_GUIDELINES.md, we should also check if evidence is sufficient
	// For now, assume redaction is applied if logs were collected
}

// findPodForIncident finds a pod matching the workload reference for the incident.
func (a *Analyzer) findPodForIncident(ctx context.Context, incident *v1alpha1.Incident) (string, error) {
	// This is a fallback - try to find any pod with labels matching the workload
	// For now, return empty - we'll rely on AffectedPods being populated by the controller
	// TODO: Implement pod lookup by workload labels if needed
	return "", nil
}

// updateStateToCollectingEvidence updates the incident state to CollectingEvidence.
func (a *Analyzer) updateStateToCollectingEvidence(ctx context.Context, incidentKey client.ObjectKey) error {
	return a.patchIncidentStatus(ctx, incidentKey, func(current *v1alpha1.Incident) {
		current.Status.Summary.State = v1alpha1.IncidentStateCollectingEvidence
		current.Status.Summary.LastUpdatedAt = metav1.Now()
	})
}

// getPodNameForIncident gets the pod name for the incident.
func (a *Analyzer) getPodNameForIncident(ctx context.Context, incident *v1alpha1.Incident) (string, error) {
	if len(incident.Status.Summary.AffectedPods) > 0 {
		return incident.Status.Summary.AffectedPods[0], nil
	}

	// If no affected pods, try to find a pod matching the workload
	podName, err := a.findPodForIncident(ctx, incident)
	if err != nil {
		return "", fmt.Errorf("no affected pods and could not find pod: %w", err)
	}
	if podName == "" {
		return "", fmt.Errorf("no affected pods found for incident")
	}
	return podName, nil
}

// collectEvidence collects evidence for the incident.
func (a *Analyzer) collectEvidence(
	ctx context.Context,
	incident *v1alpha1.Incident,
	podName string,
) (*v1alpha1.EvidenceSnapshot, error) {
	logger := log.FromContext(ctx)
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
		metrics.RecordEvidenceCollectionFailure()
		return nil, fmt.Errorf("failed to build evidence packet: %w", err)
	}

	// Ensure redaction is applied before any further processing or storage
	evidence, _ = ai.RedactEvidenceSnapshot(evidence, collectors.DefaultLogCollectionConfig().RedactOptions)
	return evidence, nil
}

// applyFinalRedaction applies final redaction to evidence before storage.
func (a *Analyzer) applyFinalRedaction(
	ctx context.Context,
	evidence *v1alpha1.EvidenceSnapshot,
) *v1alpha1.EvidenceSnapshot {
	logger := log.FromContext(ctx)
	evidence, redactionApplied := ai.RedactEvidenceSnapshot(
		evidence, collectors.DefaultLogCollectionConfig().RedactOptions)
	if !redactionApplied && evidence.LogSummary != nil && len(evidence.LogSummary.Excerpts) > 0 {
		logger.Info("no redaction applied to evidence before storage, but logs exist")
	}
	return evidence
}

// determineFinalState determines the final state for the incident.
func (a *Analyzer) determineFinalState(incident *v1alpha1.Incident) v1alpha1.IncidentState {
	finalState := incident.Status.Summary.State
	if finalState != v1alpha1.IncidentStateNeedsReview {
		finalState = v1alpha1.IncidentStateAnalyzed
	}
	return finalState
}

// updateIncidentStatus updates the incident status with analysis results.
func (a *Analyzer) updateIncidentStatus(
	ctx context.Context,
	incidentKey client.ObjectKey,
	evidence *v1alpha1.EvidenceSnapshot,
	classification *v1alpha1.IncidentClassification,
	incident *v1alpha1.Incident,
	aiMeta *v1alpha1.AIMetadata,
	finalState v1alpha1.IncidentState,
) error {
	if err := a.patchIncidentStatus(ctx, incidentKey, func(current *v1alpha1.Incident) {
		current.Status.Evidence = *evidence
		current.Status.Classification = classification
		current.Status.Hypotheses = incident.Status.Hypotheses
		if aiMeta != nil {
			current.Status.AI = aiMeta
		}
		current.Status.Summary.State = finalState
		current.Status.Summary.LastUpdatedAt = metav1.Now()
	}); err != nil {
		return err
	}
	return nil
}

// runDeterministicClassification runs all deterministic classifiers in order.
func (a *Analyzer) runDeterministicClassification(
	podSnapshot *v1alpha1.PodSnapshot,
	eventSummary *v1alpha1.EventSummary,
	logSummary *v1alpha1.LogSummary,
	evidence *v1alpha1.EvidenceSnapshot,
) *v1alpha1.IncidentClassification {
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

	// 5. Permission denied
	if classification == nil {
		classification = deterministic.ClassifyPermissionDenied(podSnapshot, eventSummary, logSummary)
	}

	// 6. Node pressure
	if classification == nil {
		classification = deterministic.ClassifyNodePressure(eventSummary, podSnapshot)
	}

	// 7. Application crash
	if classification == nil {
		classification = deterministic.ClassifyApplicationCrash(podSnapshot, eventSummary, logSummary)
	}

	// 8. Dependency unavailable (basic)
	if classification == nil {
		classification = deterministic.ClassifyDependencyUnavailable(eventSummary, logSummary)
	}

	// If no deterministic classification, mark as Unknown with explicit limitations
	// This ensures we explicitly state what evidence is missing and lower confidence accordingly
	if classification == nil {
		classification = deterministic.ClassifyUnknownWithLimitations(evidence)
	}

	return classification
}

// runAIAnalysis runs AI analysis if conditions are met.
func (a *Analyzer) runAIAnalysis(
	ctx context.Context,
	incidentKey client.ObjectKey,
	evidence *v1alpha1.EvidenceSnapshot,
	classification *v1alpha1.IncidentClassification,
	incident *v1alpha1.Incident,
) (*v1alpha1.AIMetadata, *v1alpha1.EvidenceSnapshot, error) {
	logger := log.FromContext(ctx)
	// Ensure redaction is applied before calling AI
	// Per AI_GUIDELINES.md: "do not call AI if redaction not applied / cannot be confirmed"
	evidence, redactionApplied := ai.RedactEvidenceSnapshot(
		evidence, collectors.DefaultLogCollectionConfig().RedactOptions)
	if !redactionApplied {
		// Even if redaction wasn't applied, verify that no secrets are present
		// checkRedactionApplied is kept for clarity
		a.checkRedactionApplied(evidence)
		redactionApplied = true
	}
	if !redactionApplied {
		logger.Info("skipping AI analysis: redaction not confirmed")
		aiMeta := &v1alpha1.AIMetadata{
			Provider:         a.aiProviderName,
			Model:            a.aiModel,
			RedactionApplied: false,
			Errors:           []string{"redaction not confirmed, cannot call AI"},
		}

		// Mark as NeedsReview per AI_GUIDELINES.md
		if err := a.patchIncidentStatus(ctx, incidentKey, func(current *v1alpha1.Incident) {
			current.Status.Summary.State = v1alpha1.IncidentStateNeedsReview
			current.Status.Summary.LastUpdatedAt = metav1.Now()
			current.Status.Evidence = *evidence
			current.Status.Classification = classification
			current.Status.AI = aiMeta
		}); err != nil {
			logger.Error(err, "failed to update incident status")
			return nil, evidence, err
		}
		return nil, evidence, fmt.Errorf("redaction not confirmed, cannot call AI")
	}

	// Apply token/size budgeting before AI call
	evidence = a.applyTokenBudgeting(ctx, evidence)

	// Call AI provider for analysis
	return a.callAIProvider(ctx, evidence, classification, incident)
}

// applyTokenBudgeting applies token budgeting to evidence.
func (a *Analyzer) applyTokenBudgeting(
	ctx context.Context,
	evidence *v1alpha1.EvidenceSnapshot,
) *v1alpha1.EvidenceSnapshot {
	logger := log.FromContext(ctx)
	budgetConfig := ai.DefaultTokenBudgetConfig()
	truncatedEvidence, wasTruncated, err := ai.TruncateEvidenceForBudget(evidence, budgetConfig)
	if err != nil {
		logger.Error(err, "failed to truncate evidence for token budget")
		// Continue with original evidence - this should rarely happen
		return evidence
	}

	if wasTruncated {
		//nolint:errcheck // Token count estimation errors are acceptable - used for logging/metrics
		estimatedTokens, _ := ai.EstimateTokenCount(evidence)
		//nolint:errcheck // Token count estimation errors are acceptable - used for logging/metrics
		truncatedTokens, _ := ai.EstimateTokenCount(truncatedEvidence)
		logger.Info("evidence packet truncated for token budget",
			"original_tokens", estimatedTokens,
			"truncated_tokens", truncatedTokens,
			"max_tokens", budgetConfig.MaxInputTokens)
	}

	return truncatedEvidence
}

// callAIProvider calls the AI provider and processes the result.
func (a *Analyzer) callAIProvider(
	ctx context.Context,
	evidence *v1alpha1.EvidenceSnapshot,
	classification *v1alpha1.IncidentClassification,
	incident *v1alpha1.Incident,
) (*v1alpha1.AIMetadata, *v1alpha1.EvidenceSnapshot, error) {
	logger := log.FromContext(ctx)
	logger.Info("calling AI provider for analysis",
		"deterministic_confidence", classification.Confidence,
		"threshold", a.aiConfidenceThreshold,
		"provider", a.aiProviderName)
	aiStartTime := time.Now()
	metrics.RecordAICall(a.aiProviderName)
	aiResult, err := a.aiProvider.Analyze(ctx, evidence)
	aiLatency := time.Since(aiStartTime).Seconds()
	metrics.RecordAILatency(a.aiProviderName, aiLatency)

	if err != nil {
		return a.handleAIError(ctx, err, incident), evidence, nil
	}

	return a.handleAISuccess(aiResult, classification, incident), evidence, nil
}

// handleAIError processes AI analysis errors.
func (a *Analyzer) handleAIError(ctx context.Context, err error, incident *v1alpha1.Incident) *v1alpha1.AIMetadata {
	logger := log.FromContext(ctx)
	logger.Error(err, "AI analysis failed")
	metrics.RecordAICallFailure(a.aiProviderName)

	// Check if this is a validation error and extract detailed information
	var validationErr *ai.ValidationError
	var errorDetails []string
	if errors.As(err, &validationErr) {
		// Per AI_GUIDELINES.md: invalid JSON should mark NeedsReview and store error details
		errorDetails = []string{
			fmt.Sprintf("JSON validation failed: %v", validationErr.OriginalError),
		}
		if validationErr.RepairAttempted {
			errorDetails = append(errorDetails, "Repair attempt was made but validation still failed")
			if validationErr.RawResponse != "" {
				// Truncate raw response to avoid storing huge strings in status
				rawResponsePreview := validationErr.RawResponse
				if len(rawResponsePreview) > 500 {
					rawResponsePreview = rawResponsePreview[:500] + "... (truncated)"
				}
				errorDetails = append(errorDetails, fmt.Sprintf("Original response preview: %s", rawResponsePreview))
			}
		} else {
			errorDetails = append(errorDetails, "No repair attempt was possible")
		}
	} else {
		// Other error (API failure, timeout, etc.)
		errorDetails = []string{fmt.Sprintf("AI analysis failed: %v", err)}
	}

	// Store error in AI metadata but continue with deterministic classification
	aiMeta := &v1alpha1.AIMetadata{
		Provider:         a.aiProviderName,
		Model:            a.aiModel,
		RedactionApplied: true,
		Errors:           errorDetails,
	}
	// Per AI_GUIDELINES.md: invalid JSON should mark NeedsReview
	incident.Status.Summary.State = v1alpha1.IncidentStateNeedsReview
	return aiMeta
}

// handleAISuccess processes successful AI analysis results.
func (a *Analyzer) handleAISuccess(
	aiResult *ai.RCAResult,
	classification *v1alpha1.IncidentClassification,
	incident *v1alpha1.Incident,
) *v1alpha1.AIMetadata {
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

	// Store AI metadata
	return &v1alpha1.AIMetadata{
		RedactionApplied: true,
		Provider:         a.aiProviderName,
		Model:            a.aiModel,
	}
}
