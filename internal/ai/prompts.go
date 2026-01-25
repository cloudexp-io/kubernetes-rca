package ai

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/cloudexp-io/kubernetes-rca/api/v1alpha1"
)

// buildPromptsFromTemplates constructs the system and user prompts according to PROMPT_TEMPLATES.md.
// This ensures all prompts come from the canonical source.
func buildPromptsFromTemplates(evidence *v1alpha1.EvidenceSnapshot) (systemPrompt, userPrompt string, err error) {
	// System prompt from PROMPT_TEMPLATES.md - RCA_ANALYZER
	systemPrompt = `You are an SRE assistant performing root cause analysis for Kubernetes incidents.

Rules you must follow:

- Use only the provided evidence.
- Do not invent causes or assume missing data.
- If evidence is insufficient, say so explicitly.
- Output valid JSON only.
- Follow the required JSON schema exactly.
- Be concise, precise, and operational.`

	// User prompt from PROMPT_TEMPLATES.md - RCA_REQUEST
	userPrompt = `Analyze the following Kubernetes incident.

You are given a structured evidence packet describing:

- pod lifecycle and termination details
- Kubernetes events
- bounded log excerpts
- resource configuration and usage
- recent change context (if available)

Your task:

1. Determine the most likely root cause category.
2. Provide up to three hypotheses with confidence scores.
3. Cite specific evidence for each conclusion.
4. Provide concrete verification steps and suggested fixes.
5. If evidence is insufficient, choose "Unknown" and explain why.

Constraints:

- Use only the evidence provided.
- Do not reference information outside this packet.
- Keep all fields within their defined limits.
- Output JSON only. No markdown.

Required JSON schema:

{
  "summary": "1-3 sentences explaining what happened and why.",
  "primary_category": "OOMKilled | ProbeFailure | ConfigError | ImagePullError | " +
		"DependencyUnavailable | StorageMountError | PermissionDenied | NodePressure | " +
		"ApplicationCrash | Unknown",
  "severity": "Info | Warning | Critical",
  "confidence": 0.0,
  "top_evidence": [
    {
      "source": "podStatus | events | logs | resources | changeContext",
      "reference": "path-or-identifier",
      "detail": "short evidence description"
    }
  ],
  "hypotheses": [
    {
      "title": "short title",
      "description": "evidence-based explanation",
      "confidence": 0.0,
      "evidence_refs": ["reference"],
      "verification_steps": ["step"],
      "suggested_fixes": ["fix"]
    }
  ],
  "limitations": ["explicit uncertainties or missing evidence"],
  "follow_up_questions": ["only if absolutely required"]
}

Now analyze this evidence packet:`

	// Serialize evidence packet to JSON
	evidenceJSON, err := json.Marshal(evidence)
	if err != nil {
		return "", "", fmt.Errorf("failed to marshal evidence: %w", err)
	}

	// Append evidence packet to user prompt as specified in PROMPT_TEMPLATES.md
	userPrompt += "\n\n" + string(evidenceJSON)

	return systemPrompt, userPrompt, nil
}

// extractJSONFromResponse attempts to extract valid JSON from a response that may contain markdown or extra text.
func extractJSONFromResponse(rawResponse string) string {
	// Remove markdown code fences if present
	jsonPattern := regexp.MustCompile("(?s)```(?:json)?\\s*(.*?)\\s*```")
	matches := jsonPattern.FindStringSubmatch(rawResponse)
	if len(matches) > 1 {
		return strings.TrimSpace(matches[1])
	}

	// Try to find JSON object boundaries
	startIdx := strings.Index(rawResponse, "{")
	endIdx := strings.LastIndex(rawResponse, "}")
	if startIdx >= 0 && endIdx > startIdx {
		return rawResponse[startIdx : endIdx+1]
	}

	// Return original if no extraction possible
	return rawResponse
}
