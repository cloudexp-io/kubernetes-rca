package ai

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ValidationError represents a detailed validation error with context.
type ValidationError struct {
	// OriginalError is the underlying error (JSON parse error or schema validation error)
	OriginalError error
	// RawResponse is the original response that failed validation
	RawResponse string
	// RepairedResponse is the response after repair attempt (if attempted)
	RepairedResponse string
	// RepairAttempted indicates if a repair attempt was made
	RepairAttempted bool
}

func (e *ValidationError) Error() string {
	var parts []string
	if e.OriginalError != nil {
		parts = append(parts, fmt.Sprintf("validation failed: %v", e.OriginalError))
	}
	if e.RepairAttempted {
		parts = append(parts, "repair attempt was made but validation still failed")
	}
	if len(parts) == 0 {
		return "validation failed"
	}
	return strings.Join(parts, "; ")
}

func (e *ValidationError) Unwrap() error {
	return e.OriginalError
}

// validateRCAResult performs strict validation of the RCAResult against the schema.
// This is shared across all provider implementations.
// Per AI_GUIDELINES.md, all required fields must be present and valid.
func validateRCAResult(result *RCAResult) error {
	// Validate required field: summary
	if strings.TrimSpace(result.Summary) == "" {
		return fmt.Errorf("required field 'summary' is empty")
	}

	// Validate primary category
	if err := validatePrimaryCategory(result.PrimaryCategory); err != nil {
		return err
	}

	// Validate severity
	if err := validateSeverity(result.Severity); err != nil {
		return err
	}

	// Validate confidence
	if err := validateConfidence(result.Confidence); err != nil {
		return err
	}

	// Validate top evidence
	if err := validateTopEvidence(result.TopEvidence); err != nil {
		return err
	}

	// Validate hypotheses
	if err := validateHypotheses(result.Hypotheses); err != nil {
		return err
	}

	// Validate limitations (max 5 per AI_GUIDELINES.md)
	if len(result.Limitations) > 5 {
		return fmt.Errorf("limitations exceeds maximum of 5 items, got %d", len(result.Limitations))
	}

	// Validate follow_up_questions (max 3 per AI_GUIDELINES.md)
	if len(result.FollowUpQuestions) > 3 {
		return fmt.Errorf("follow_up_questions exceeds maximum of 3 items, got %d", len(result.FollowUpQuestions))
	}

	return nil
}

// validatePrimaryCategory validates the primary category field.
func validatePrimaryCategory(category string) error {
	if category == "" {
		return fmt.Errorf("required field 'primary_category' is empty")
	}
	validCategories := map[string]bool{
		"OOMKilled":             true,
		"ProbeFailure":          true,
		"ConfigError":           true,
		"ImagePullError":        true,
		"DependencyUnavailable": true,
		"StorageMountError":     true,
		"PermissionDenied":      true,
		"NodePressure":          true,
		"ApplicationCrash":      true,
		"Unknown":               true,
	}
	if !validCategories[category] {
		return fmt.Errorf(
			"invalid primary_category: %s (must be one of: OOMKilled, ProbeFailure, ConfigError, "+
				"ImagePullError, DependencyUnavailable, StorageMountError, PermissionDenied, "+
				"NodePressure, ApplicationCrash, Unknown)",
			category)
	}
	return nil
}

// validateSeverity validates the severity field.
func validateSeverity(severity string) error {
	if severity == "" {
		return fmt.Errorf("required field 'severity' is empty")
	}
	validSeverities := map[string]bool{
		"Info":     true,
		"Warning":  true,
		"Critical": true,
	}
	if !validSeverities[severity] {
		return fmt.Errorf("invalid severity: %s (must be one of: Info, Warning, Critical)", severity)
	}
	return nil
}

// validateConfidence validates the confidence field.
func validateConfidence(confidence float64) error {
	if confidence < 0.0 || confidence > 1.0 {
		return fmt.Errorf("confidence must be between 0.0 and 1.0, got %f", confidence)
	}
	return nil
}

// validateTopEvidence validates top evidence items.
func validateTopEvidence(evidence []EvidenceItem) error {
	// Validate top_evidence limits (max 6 per AI_GUIDELINES.md)
	if len(evidence) > 6 {
		return fmt.Errorf("top_evidence exceeds maximum of 6 items, got %d", len(evidence))
	}

	// Validate each evidence item structure
	for i, ev := range evidence {
		if strings.TrimSpace(ev.Source) == "" {
			return fmt.Errorf("top_evidence[%d].source is required", i)
		}
		validSources := map[string]bool{
			"podStatus":     true,
			"events":        true,
			"logs":          true,
			"resources":     true,
			"changeContext": true,
		}
		if !validSources[ev.Source] {
			return fmt.Errorf(
				"top_evidence[%d].source must be one of: podStatus, events, logs, resources, changeContext, got: %s",
				i, ev.Source)
		}
		if strings.TrimSpace(ev.Reference) == "" {
			return fmt.Errorf("top_evidence[%d].reference is required", i)
		}
		if strings.TrimSpace(ev.Detail) == "" {
			return fmt.Errorf("top_evidence[%d].detail is required", i)
		}
	}

	return nil
}

// validateHypotheses validates hypotheses items.
func validateHypotheses(hypotheses []Hypothesis) error {
	// Validate hypotheses limits (max 3 per AI_GUIDELINES.md)
	if len(hypotheses) > 3 {
		return fmt.Errorf("hypotheses exceeds maximum of 3 items, got %d", len(hypotheses))
	}

	// Validate each hypothesis structure
	for i, hyp := range hypotheses {
		if strings.TrimSpace(hyp.Title) == "" {
			return fmt.Errorf("hypothesis[%d].title is required", i)
		}
		if strings.TrimSpace(hyp.Description) == "" {
			return fmt.Errorf("hypothesis[%d].description is required", i)
		}
		if hyp.Confidence < 0.0 || hyp.Confidence > 1.0 {
			return fmt.Errorf("hypothesis[%d].confidence must be between 0.0 and 1.0, got %f", i, hyp.Confidence)
		}
		if len(hyp.VerificationSteps) > 6 {
			return fmt.Errorf(
				"hypothesis[%d].verification_steps exceeds maximum of 6 items, got %d",
				i, len(hyp.VerificationSteps))
		}
		if len(hyp.SuggestedFixes) > 6 {
			return fmt.Errorf("hypothesis[%d].suggested_fixes exceeds maximum of 6 items, got %d", i, len(hyp.SuggestedFixes))
		}
	}

	return nil
}

// ValidateAndRepairAIResponse performs strict JSON schema validation with a single repair attempt.
// Per AI_GUIDELINES.md:
// - Attempt to parse JSON
// - If parsing fails, attempt one repair pass (extract JSON substring)
// - Re-validate schema
// - If still invalid, return ValidationError with detailed context
func ValidateAndRepairAIResponse(rawResponse string) (*RCAResult, error) {
	// First attempt: try to parse raw response directly
	result, err := parseAndValidateJSON(rawResponse)
	if err == nil {
		return result, nil
	}

	// Repair attempt: extract JSON substring
	repairedJSON := extractJSONFromResponse(rawResponse)

	// Only attempt repair if the extracted JSON is different from original
	if repairedJSON != rawResponse {
		repairedResult, repairErr := parseAndValidateJSON(repairedJSON)
		if repairErr == nil {
			return repairedResult, nil
		}

		// Repair failed - return detailed error
		return nil, &ValidationError{
			OriginalError:    err,
			RawResponse:      rawResponse,
			RepairAttempted:  true,
			RepairedResponse: repairedJSON,
		}
	}

	// No repair was possible or repair didn't change the response
	return nil, &ValidationError{
		OriginalError:   err,
		RawResponse:     rawResponse,
		RepairAttempted: false,
	}
}

// parseAndValidateJSON parses JSON and validates against the schema.
func parseAndValidateJSON(jsonStr string) (*RCAResult, error) {
	var result RCAResult
	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		return nil, fmt.Errorf("JSON parse error: %w", err)
	}

	// Validate schema
	if err := validateRCAResult(&result); err != nil {
		return nil, fmt.Errorf("schema validation error: %w", err)
	}

	return &result, nil
}
