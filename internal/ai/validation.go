package ai

import "fmt"

// validateRCAResult performs strict validation of the RCAResult against the schema.
// This is shared across all provider implementations.
func validateRCAResult(result *RCAResult) error {
	// Validate primary_category enum
	validCategories := map[string]bool{
		"OOMKilled":              true,
		"ProbeFailure":           true,
		"ConfigError":            true,
		"ImagePullError":         true,
		"DependencyUnavailable":  true,
		"StorageMountError":      true,
		"PermissionDenied":       true,
		"NodePressure":           true,
		"ApplicationCrash":       true,
		"Unknown":                true,
	}
	if !validCategories[result.PrimaryCategory] {
		return fmt.Errorf("invalid primary_category: %s", result.PrimaryCategory)
	}

	// Validate severity enum
	validSeverities := map[string]bool{
		"Info":     true,
		"Warning":  true,
		"Critical": true,
	}
	if !validSeverities[result.Severity] {
		return fmt.Errorf("invalid severity: %s", result.Severity)
	}

	// Validate confidence range
	if result.Confidence < 0.0 || result.Confidence > 1.0 {
		return fmt.Errorf("confidence must be between 0.0 and 1.0, got %f", result.Confidence)
	}

	// Validate top_evidence limits (max 6)
	if len(result.TopEvidence) > 6 {
		return fmt.Errorf("top_evidence exceeds maximum of 6 items, got %d", len(result.TopEvidence))
	}

	// Validate hypotheses limits (max 3)
	if len(result.Hypotheses) > 3 {
		return fmt.Errorf("hypotheses exceeds maximum of 3 items, got %d", len(result.Hypotheses))
	}

	// Validate each hypothesis
	for i, hyp := range result.Hypotheses {
		if hyp.Confidence < 0.0 || hyp.Confidence > 1.0 {
			return fmt.Errorf("hypothesis[%d].confidence must be between 0.0 and 1.0, got %f", i, hyp.Confidence)
		}
		if len(hyp.VerificationSteps) > 6 {
			return fmt.Errorf("hypothesis[%d].verification_steps exceeds maximum of 6 items, got %d", i, len(hyp.VerificationSteps))
		}
		if len(hyp.SuggestedFixes) > 6 {
			return fmt.Errorf("hypothesis[%d].suggested_fixes exceeds maximum of 6 items, got %d", i, len(hyp.SuggestedFixes))
		}
	}

	// Validate limitations (max 5)
	if len(result.Limitations) > 5 {
		return fmt.Errorf("limitations exceeds maximum of 5 items, got %d", len(result.Limitations))
	}

	// Validate follow_up_questions (max 3)
	if len(result.FollowUpQuestions) > 3 {
		return fmt.Errorf("follow_up_questions exceeds maximum of 3 items, got %d", len(result.FollowUpQuestions))
	}

	return nil
}
