package ai

import (
	"context"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// Provider defines the interface for AI-assisted RCA analysis.
// All implementations must:
// - Accept a redacted evidence packet
// - Return structured JSON conforming to the schema in PROMPT_TEMPLATES.md
// - Handle timeouts and retries
// - Validate output schema strictly
type Provider interface {
	// Analyze performs AI-assisted root cause analysis on the provided evidence.
	// The evidence packet must be redacted before calling this method.
	// Returns a structured RCA result or an error if analysis fails.
	Analyze(ctx context.Context, evidence *v1alpha1.EvidenceSnapshot) (*RCAResult, error)
}

// RCAResult represents the structured output from AI analysis.
// This matches the JSON schema defined in PROMPT_TEMPLATES.md.
type RCAResult struct {
	Confidence        float64        `json:"confidence"`
	TopEvidence       []EvidenceItem `json:"top_evidence"`
	Hypotheses        []Hypothesis   `json:"hypotheses"`
	Limitations       []string       `json:"limitations"`
	FollowUpQuestions []string       `json:"follow_up_questions"`
	Summary           string         `json:"summary"`
	PrimaryCategory   string         `json:"primary_category"`
	Severity          string         `json:"severity"`
}

// EvidenceItem represents a piece of evidence cited in the analysis.
type EvidenceItem struct {
	Source    string `json:"source"`
	Reference string `json:"reference"`
	Detail    string `json:"detail"`
}

// Hypothesis represents a hypothesis about the root cause.
type Hypothesis struct {
	Confidence        float64  `json:"confidence"`
	EvidenceRefs      []string `json:"evidence_refs"`
	VerificationSteps []string `json:"verification_steps"`
	SuggestedFixes    []string `json:"suggested_fixes"`
	Title             string   `json:"title"`
	Description       string   `json:"description"`
}
