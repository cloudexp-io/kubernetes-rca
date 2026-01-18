package ai

import (
	"errors"
	"strings"
	"testing"
)

const (
	categoryOOMKilled = "OOMKilled"
)

func TestValidateRCAResult_ValidResponse(t *testing.T) {
	validResult := &RCAResult{
		Summary:         "Pod crashed due to OOM",
		PrimaryCategory: "OOMKilled",
		Severity:        "Critical",
		Confidence:      0.95,
		TopEvidence: []EvidenceItem{
			{
				Source:    "podStatus",
				Reference: "status.containerStatuses[0].lastState.terminated.reason",
				Detail:    "OOMKilled exit reason",
			},
		},
		Hypotheses: []Hypothesis{
			{
				Title:             "Memory limit exceeded",
				Description:       "Container exceeded memory limit",
				Confidence:        0.9,
				EvidenceRefs:      []string{"memory_limit", "oom_event"},
				VerificationSteps: []string{"Check pod memory limits", "Review OOM events"},
				SuggestedFixes:    []string{"Increase memory limit", "Optimize memory usage"},
			},
		},
		Limitations:       []string{"No detailed memory usage metrics available"},
		FollowUpQuestions: []string{},
	}

	if err := validateRCAResult(validResult); err != nil {
		t.Errorf("validateRCAResult() returned error for valid result: %v", err)
	}
}

func TestValidateRCAResult_MissingRequiredFields(t *testing.T) {
	tests := []struct {
		name    string
		result  *RCAResult
		wantErr string
	}{
		{
			name: "missing summary",
			result: &RCAResult{
				Summary:         "",
				PrimaryCategory: "OOMKilled",
				Severity:        "Critical",
				Confidence:      0.95,
			},
			wantErr: "required field 'summary' is empty",
		},
		{
			name: "missing primary_category",
			result: &RCAResult{
				Summary:         "Pod crashed",
				PrimaryCategory: "",
				Severity:        "Critical",
				Confidence:      0.95,
			},
			wantErr: "required field 'primary_category' is empty",
		},
		{
			name: "missing severity",
			result: &RCAResult{
				Summary:         "Pod crashed",
				PrimaryCategory: "OOMKilled",
				Severity:        "",
				Confidence:      0.95,
			},
			wantErr: "required field 'severity' is empty",
		},
		{
			name: "empty summary with whitespace",
			result: &RCAResult{
				Summary:         "   ",
				PrimaryCategory: "OOMKilled",
				Severity:        "Critical",
				Confidence:      0.95,
			},
			wantErr: "required field 'summary' is empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRCAResult(tt.result)
			if err == nil {
				t.Errorf("validateRCAResult() expected error, got nil")
				return
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("validateRCAResult() error = %q, want error containing %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestValidateRCAResult_InvalidPrimaryCategory(t *testing.T) {
	result := &RCAResult{
		Summary:         "Pod crashed",
		PrimaryCategory: "InvalidCategory",
		Severity:        "Critical",
		Confidence:      0.95,
	}

	err := validateRCAResult(result)
	if err == nil {
		t.Errorf("validateRCAResult() expected error, got nil")
		return
	}
	if !strings.Contains(err.Error(), "invalid primary_category") {
		t.Errorf("validateRCAResult() error = %q, want error containing 'invalid primary_category'", err.Error())
	}
}

func TestValidateRCAResult_InvalidSeverity(t *testing.T) {
	result := &RCAResult{
		Summary:         "Pod crashed",
		PrimaryCategory: "OOMKilled",
		Severity:        "InvalidSeverity",
		Confidence:      0.95,
	}

	err := validateRCAResult(result)
	if err == nil {
		t.Errorf("validateRCAResult() expected error, got nil")
		return
	}
	if !strings.Contains(err.Error(), "invalid severity") {
		t.Errorf("validateRCAResult() error = %q, want error containing 'invalid severity'", err.Error())
	}
}

func TestValidateRCAResult_InvalidConfidence(t *testing.T) {
	tests := []struct {
		name    string
		result  *RCAResult
		wantErr string
	}{
		{
			name: "confidence too high",
			result: &RCAResult{
				Summary:         "Pod crashed",
				PrimaryCategory: "OOMKilled",
				Severity:        "Critical",
				Confidence:      1.5,
			},
			wantErr: "confidence must be between 0.0 and 1.0",
		},
		{
			name: "confidence too low",
			result: &RCAResult{
				Summary:         "Pod crashed",
				PrimaryCategory: "OOMKilled",
				Severity:        "Critical",
				Confidence:      -0.1,
			},
			wantErr: "confidence must be between 0.0 and 1.0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRCAResult(tt.result)
			if err == nil {
				t.Errorf("validateRCAResult() expected error, got nil")
				return
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("validateRCAResult() error = %q, want error containing %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestValidateRCAResult_TopEvidenceLimits(t *testing.T) {
	// Create result with 7 evidence items (exceeds max of 6)
	evidence := make([]EvidenceItem, 7)
	for i := range evidence {
		evidence[i] = EvidenceItem{
			Source:    "events",
			Reference: "event-" + string(rune(i)),
			Detail:    "Evidence detail",
		}
	}

	result := &RCAResult{
		Summary:         "Pod crashed",
		PrimaryCategory: "OOMKilled",
		Severity:        "Critical",
		Confidence:      0.95,
		TopEvidence:     evidence,
	}

	err := validateRCAResult(result)
	if err == nil {
		t.Errorf("validateRCAResult() expected error, got nil")
		return
	}
	if !strings.Contains(err.Error(), "top_evidence exceeds maximum of 6 items") {
		t.Errorf("validateRCAResult() error = %q, want error containing 'top_evidence exceeds maximum'", err.Error())
	}
}

func TestValidateRCAResult_TopEvidenceStructure(t *testing.T) {
	tests := []struct {
		name     string
		evidence []EvidenceItem
		wantErr  string
	}{
		{
			name: "missing source",
			evidence: []EvidenceItem{
				{
					Source:    "",
					Reference: "ref1",
					Detail:    "Detail",
				},
			},
			wantErr: "top_evidence[0].source is required",
		},
		{
			name: "invalid source",
			evidence: []EvidenceItem{
				{
					Source:    "invalidSource",
					Reference: "ref1",
					Detail:    "Detail",
				},
			},
			wantErr: "top_evidence[0].source must be one of",
		},
		{
			name: "missing reference",
			evidence: []EvidenceItem{
				{
					Source:    "events",
					Reference: "",
					Detail:    "Detail",
				},
			},
			wantErr: "top_evidence[0].reference is required",
		},
		{
			name: "missing detail",
			evidence: []EvidenceItem{
				{
					Source:    "events",
					Reference: "ref1",
					Detail:    "",
				},
			},
			wantErr: "top_evidence[0].detail is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := &RCAResult{
				Summary:         "Pod crashed",
				PrimaryCategory: "OOMKilled",
				Severity:        "Critical",
				Confidence:      0.95,
				TopEvidence:     tt.evidence,
			}

			err := validateRCAResult(result)
			if err == nil {
				t.Errorf("validateRCAResult() expected error, got nil")
				return
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("validateRCAResult() error = %q, want error containing %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestValidateRCAResult_HypothesesLimits(t *testing.T) {
	// Create result with 4 hypotheses (exceeds max of 3)
	hypotheses := make([]Hypothesis, 4)
	for i := range hypotheses {
		hypotheses[i] = Hypothesis{
			Title:       "Hypothesis",
			Description: "Description",
			Confidence:  0.8,
		}
	}

	result := &RCAResult{
		Summary:         "Pod crashed",
		PrimaryCategory: "OOMKilled",
		Severity:        "Critical",
		Confidence:      0.95,
		Hypotheses:      hypotheses,
	}

	err := validateRCAResult(result)
	if err == nil {
		t.Errorf("validateRCAResult() expected error, got nil")
		return
	}
	if !strings.Contains(err.Error(), "hypotheses exceeds maximum of 3 items") {
		t.Errorf("validateRCAResult() error = %q, want error containing 'hypotheses exceeds maximum'", err.Error())
	}
}

func TestValidateRCAResult_HypothesisStructure(t *testing.T) {
	tests := []struct {
		name       string
		hypothesis Hypothesis
		wantErr    string
	}{
		{
			name: "missing title",
			hypothesis: Hypothesis{
				Title:       "",
				Description: "Description",
				Confidence:  0.8,
			},
			wantErr: "hypothesis[0].title is required",
		},
		{
			name: "missing description",
			hypothesis: Hypothesis{
				Title:       "Title",
				Description: "",
				Confidence:  0.8,
			},
			wantErr: "hypothesis[0].description is required",
		},
		{
			name: "invalid confidence",
			hypothesis: Hypothesis{
				Title:       "Title",
				Description: "Description",
				Confidence:  1.5,
			},
			wantErr: "hypothesis[0].confidence must be between 0.0 and 1.0",
		},
		{
			name: "too many verification steps",
			hypothesis: Hypothesis{
				Title:             "Title",
				Description:       "Description",
				Confidence:        0.8,
				VerificationSteps: make([]string, 7),
			},
			wantErr: "hypothesis[0].verification_steps exceeds maximum of 6 items",
		},
		{
			name: "too many suggested fixes",
			hypothesis: Hypothesis{
				Title:          "Title",
				Description:    "Description",
				Confidence:     0.8,
				SuggestedFixes: make([]string, 7),
			},
			wantErr: "hypothesis[0].suggested_fixes exceeds maximum of 6 items",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := &RCAResult{
				Summary:         "Pod crashed",
				PrimaryCategory: "OOMKilled",
				Severity:        "Critical",
				Confidence:      0.95,
				Hypotheses:      []Hypothesis{tt.hypothesis},
			}

			err := validateRCAResult(result)
			if err == nil {
				t.Errorf("validateRCAResult() expected error, got nil")
				return
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("validateRCAResult() error = %q, want error containing %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestValidateRCAResult_LimitationsLimit(t *testing.T) {
	result := &RCAResult{
		Summary:         "Pod crashed",
		PrimaryCategory: "OOMKilled",
		Severity:        "Critical",
		Confidence:      0.95,
		Limitations:     make([]string, 6), // Exceeds max of 5
	}

	err := validateRCAResult(result)
	if err == nil {
		t.Errorf("validateRCAResult() expected error, got nil")
		return
	}
	if !strings.Contains(err.Error(), "limitations exceeds maximum of 5 items") {
		t.Errorf("validateRCAResult() error = %q, want error containing 'limitations exceeds maximum'", err.Error())
	}
}

func TestValidateRCAResult_FollowUpQuestionsLimit(t *testing.T) {
	result := &RCAResult{
		Summary:           "Pod crashed",
		PrimaryCategory:   "OOMKilled",
		Severity:          "Critical",
		Confidence:        0.95,
		FollowUpQuestions: make([]string, 4), // Exceeds max of 3
	}

	err := validateRCAResult(result)
	if err == nil {
		t.Errorf("validateRCAResult() expected error, got nil")
		return
	}
	if !strings.Contains(err.Error(), "follow_up_questions exceeds maximum of 3 items") {
		t.Errorf("validateRCAResult() error = %q, want error containing 'follow_up_questions exceeds maximum'", err.Error())
	}
}

func TestValidateAndRepairAIResponse_ValidJSON(t *testing.T) {
	validJSON := `{
		"summary": "Pod crashed due to OOM",
		"primary_category": "OOMKilled",
		"severity": "Critical",
		"confidence": 0.95,
		"top_evidence": [
			{
				"source": "podStatus",
				"reference": "status.containerStatuses[0].lastState.terminated.reason",
				"detail": "OOMKilled exit reason"
			}
		],
		"hypotheses": [],
		"limitations": [],
		"follow_up_questions": []
	}`

	result, err := ValidateAndRepairAIResponse(validJSON)
	if err != nil {
		t.Errorf("ValidateAndRepairAIResponse() returned error for valid JSON: %v", err)
		return
	}
	if result == nil {
		t.Fatal("ValidateAndRepairAIResponse() returned nil result")
	}
	if result.Summary != "Pod crashed due to OOM" {
		t.Errorf("ValidateAndRepairAIResponse() result.Summary = %q, want %q", result.Summary, "Pod crashed due to OOM")
	}
	if result.PrimaryCategory != categoryOOMKilled {
		t.Errorf("ValidateAndRepairAIResponse() result.PrimaryCategory = %q, want %q", result.PrimaryCategory, categoryOOMKilled)
	}
}

func TestValidateAndRepairAIResponse_MarkdownWrapped(t *testing.T) {
	// JSON wrapped in markdown code fence
	markdownJSON := "```json\n" + `{
		"summary": "Pod crashed",
		"primary_category": "OOMKilled",
		"severity": "Critical",
		"confidence": 0.9,
		"top_evidence": [],
		"hypotheses": [],
		"limitations": [],
		"follow_up_questions": []
	}` + "\n```"

	result, err := ValidateAndRepairAIResponse(markdownJSON)
	if err != nil {
		t.Errorf("ValidateAndRepairAIResponse() failed to repair markdown-wrapped JSON: %v", err)
		return
	}
	if result == nil {
		t.Fatal("ValidateAndRepairAIResponse() returned nil result")
	}
	if result.PrimaryCategory != categoryOOMKilled {
		t.Errorf("ValidateAndRepairAIResponse() result.PrimaryCategory = %q, want %q", result.PrimaryCategory, categoryOOMKilled)
	}
}

func TestValidateAndRepairAIResponse_ExtraText(t *testing.T) {
	// JSON with extra text before and after
	textWithJSON := `Here is the analysis:
{
	"summary": "Pod crashed",
	"primary_category": "OOMKilled",
	"severity": "Critical",
	"confidence": 0.9,
	"top_evidence": [],
	"hypotheses": [],
	"limitations": [],
	"follow_up_questions": []
}
That's the analysis.`

	result, err := ValidateAndRepairAIResponse(textWithJSON)
	if err != nil {
		t.Errorf("ValidateAndRepairAIResponse() failed to extract JSON from text: %v", err)
		return
	}
	if result == nil {
		t.Fatal("ValidateAndRepairAIResponse() returned nil result")
	}
	if result.PrimaryCategory != categoryOOMKilled {
		t.Errorf("ValidateAndRepairAIResponse() result.PrimaryCategory = %q, want %q", result.PrimaryCategory, categoryOOMKilled)
	}
}

func TestValidateAndRepairAIResponse_InvalidJSON(t *testing.T) {
	// Invalid JSON - missing closing brace
	invalidJSON := `{
		"summary": "Pod crashed",
		"primary_category": "OOMKilled",
		"severity": "Critical"
	`

	result, err := ValidateAndRepairAIResponse(invalidJSON)
	if err == nil {
		t.Errorf("ValidateAndRepairAIResponse() expected error for invalid JSON, got nil")
		return
	}
	if result != nil {
		t.Errorf("ValidateAndRepairAIResponse() expected nil result, got %+v", result)
	}

	// Check that it's a ValidationError
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Errorf("ValidateAndRepairAIResponse() error type = %T, want *ValidationError", err)
		return
	}
	if validationErr.RawResponse != invalidJSON {
		t.Errorf("ValidateAndRepairAIResponse() RawResponse = %q, want %q", validationErr.RawResponse, invalidJSON)
	}
}

func TestValidateAndRepairAIResponse_InvalidSchema(t *testing.T) {
	// Valid JSON but invalid schema - missing required field
	invalidSchemaJSON := `{
		"summary": "",
		"primary_category": "OOMKilled",
		"severity": "Critical",
		"confidence": 0.9,
		"top_evidence": [],
		"hypotheses": [],
		"limitations": [],
		"follow_up_questions": []
	}`

	result, err := ValidateAndRepairAIResponse(invalidSchemaJSON)
	if err == nil {
		t.Errorf("ValidateAndRepairAIResponse() expected error for invalid schema, got nil")
		return
	}
	if result != nil {
		t.Errorf("ValidateAndRepairAIResponse() expected nil result, got %+v", result)
	}

	// Check that it's a ValidationError
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Errorf("ValidateAndRepairAIResponse() error type = %T, want *ValidationError", err)
		return
	}
	if !strings.Contains(validationErr.OriginalError.Error(), "required field 'summary' is empty") {
		t.Errorf("ValidateAndRepairAIResponse() error message doesn't contain expected text")
	}
}

func TestValidateAndRepairAIResponse_RepairAttemptedButStillInvalid(t *testing.T) {
	// JSON wrapped in markdown but with schema errors
	markdownWithInvalidSchema := "```json\n" + `{
		"summary": "",
		"primary_category": "OOMKilled",
		"severity": "Critical",
		"confidence": 0.9,
		"top_evidence": [],
		"hypotheses": [],
		"limitations": [],
		"follow_up_questions": []
	}` + "\n```"

	result, err := ValidateAndRepairAIResponse(markdownWithInvalidSchema)
	if err == nil {
		t.Errorf("ValidateAndRepairAIResponse() expected error, got nil")
		return
	}
	if result != nil {
		t.Errorf("ValidateAndRepairAIResponse() expected nil result, got %+v", result)
	}

	// Check that repair was attempted
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Errorf("ValidateAndRepairAIResponse() error type = %T, want *ValidationError", err)
		return
	}
	if !validationErr.RepairAttempted {
		t.Errorf("ValidateAndRepairAIResponse() RepairAttempted = false, want true")
	}
	if validationErr.RepairedResponse == "" {
		t.Errorf("ValidateAndRepairAIResponse() RepairedResponse is empty")
	}
}

func TestValidateAndRepairAIResponse_EmptyResponse(t *testing.T) {
	emptyResponse := ""

	result, err := ValidateAndRepairAIResponse(emptyResponse)
	if err == nil {
		t.Errorf("ValidateAndRepairAIResponse() expected error for empty response, got nil")
		return
	}
	if result != nil {
		t.Errorf("ValidateAndRepairAIResponse() expected nil result, got %+v", result)
	}
}

func TestValidateAndRepairAIResponse_NotJSON(t *testing.T) {
	// Non-JSON text
	notJSON := "This is not JSON at all"

	result, err := ValidateAndRepairAIResponse(notJSON)
	if err == nil {
		t.Errorf("ValidateAndRepairAIResponse() expected error for non-JSON, got nil")
		return
	}
	if result != nil {
		t.Errorf("ValidateAndRepairAIResponse() expected nil result, got %+v", result)
	}
}

func TestValidationError_Error(t *testing.T) {
	originalErr := errors.New("JSON parse error: invalid character")
	validationErr := &ValidationError{
		OriginalError:    originalErr,
		RawResponse:      `{"invalid": json}`,
		RepairAttempted:  true,
		RepairedResponse: `{"invalid": "json"}`,
	}

	errMsg := validationErr.Error()
	if errMsg == "" {
		t.Error("ValidationError.Error() returned empty string")
	}
	if !strings.Contains(errMsg, "validation failed") {
		t.Errorf("ValidationError.Error() = %q, want error containing 'validation failed'", errMsg)
	}
	if !strings.Contains(errMsg, "repair attempt was made") {
		t.Errorf("ValidationError.Error() = %q, want error containing 'repair attempt was made'", errMsg)
	}
}

func TestValidationError_Unwrap(t *testing.T) {
	originalErr := errors.New("original error")
	validationErr := &ValidationError{
		OriginalError: originalErr,
	}

	unwrapped := validationErr.Unwrap()
	if unwrapped != originalErr {
		t.Errorf("ValidationError.Unwrap() = %v, want %v", unwrapped, originalErr)
	}
}
