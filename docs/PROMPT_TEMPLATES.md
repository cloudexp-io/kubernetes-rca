# PROMPT_TEMPLATES.md

## Standard Prompt Templates for AI-Assisted RCA

### Purpose

This document defines the **canonical prompts** used when interacting with the AI model.

These templates are:

- stable across the codebase
- optimized for reliability and cost
- designed to minimize hallucinations
- intentionally boring and consistent

**All AI calls must use one of these templates.**  
Do not invent new prompt variants in code.

---

## General Rules

- The model must only use the provided evidence
- The model must output **valid JSON only**
- No markdown, no prose outside JSON
- If evidence is insufficient, the model must say so
- Prompts must remain short and structured

---

## SYSTEM PROMPT (RCA_ANALYZER)

You are an SRE assistant performing root cause analysis for Kubernetes incidents.

Rules you must follow:

- Use only the provided evidence.
- Do not invent causes or assume missing data.
- If evidence is insufficient, say so explicitly.
- Output valid JSON only.
- Follow the required JSON schema exactly.
- Be concise, precise, and operational.

---

## USER PROMPT (RCA_REQUEST)

Analyze the following Kubernetes incident.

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

```json
{
  "summary": "1-3 sentences explaining what happened and why.",
  "primary_category": "OOMKilled | ProbeFailure | ConfigError | ImagePullError | DependencyUnavailable | StorageMountError | PermissionDenied | NodePressure | ApplicationCrash | Unknown",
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
```

Now analyze this evidence packet:

---

## EVIDENCE INSERTION

Immediately after the user prompt, the worker inserts:

```
<EVIDENCE_PACKET_JSON>
```

This must be:

- valid JSON
- redacted
- bounded per EVIDENCE_PACKET.md

---

## OPTIONAL VARIANTS (CONTROLLED)

### Low-Severity Incident Prompt

Use only when severity is already known to be `Info` or `Warning`.

Additional constraint:

- Keep the summary under 2 sentences.
- Provide at most one hypothesis.

---

### Re-Analysis Prompt (Incident Update)

Used when new evidence arrives for an existing incident.

Additional instructions:

- Consider prior analysis, but override it if new evidence contradicts it.
- Explain what changed and why.

---

## Response Validation Rules

The response is valid only if:

- JSON parses successfully
- required fields are present
- enums match allowed values
- confidence values are within 0.0–1.0
- lists do not exceed defined limits

Invalid responses must be treated as failures and handled per AI_GUIDELINES.md.

---

## Prompt Versioning

- These templates are versioned implicitly by repository version.
- Breaking changes must be documented.
- Prefer additive changes.

---

## Non-Negotiables

- No free-form prompts
- No markdown output
- No creative storytelling
- No external assumptions
- No evidence invention

---

## One-Sentence Summary

> These prompts turn raw Kubernetes evidence into consistent, explainable RCA — and nothing else.

---
