# Explicit Non-Goals and Out-of-Scope Areas

### Purpose

This document defines what this project **intentionally does NOT do**.

These non-goals are critical to:

- prevent scope creep
- keep Cursor from generating the wrong abstractions
- maintain a focused, shippable product
- avoid accidentally becoming a different tool category

If a feature is not clearly aligned with the core vision, assume it is **out of scope** unless explicitly added later.

---

## What This Project Is NOT

### ❌ Not a SIEM

- No continuous security event ingestion
- No long-term log retention or querying
- No threat intelligence feeds
- No correlation across arbitrary data sources

Security-related RCA may exist, but this is **not** a security monitoring platform.

---

### ❌ Not a Log Aggregation or Observability Platform

- Does not replace:
  - Prometheus
  - Loki
  - Elasticsearch
  - Datadog
- Does not provide dashboards, queries, or metrics storage
- Does not continuously stream or analyze logs

This project **consumes** observability signals; it does not own them.

---

### ❌ Not Continuous AI Log Analysis

- AI is not running constantly
- AI is not watching all logs in real time
- AI is not scanning the cluster for anomalies

AI is invoked **only** in response to specific incidents.

---

### ❌ Not Self-Healing or Auto-Remediation (Initial Scope)

- The system does not:
  - restart workloads automatically
  - change resource limits
  - modify configs
  - roll back deployments
- Suggestions may be provided, but **no automatic actions are taken**

Any remediation must be performed by humans.

---

### ❌ Not a Replacement for On-Call Engineers

- Does not make final decisions
- Does not claim absolute certainty
- Does not override human judgment

The operator assists engineers; it does not replace them.

---

### ❌ Not a Generic “AI Platform”

- No plugin marketplace
- No user-defined arbitrary prompts
- No free-form LLM playground
- No multi-model experimentation framework

AI usage is opinionated and constrained by design.

---

### ❌ Not Multi-Cluster or Cross-Cluster Correlation (Initially)

- Incidents are cluster-local
- No global fleet-wide RCA
- No cross-cluster dependency mapping

Multi-cluster support may come later, but is **out of scope for MVP**.

---

### ❌ Not a Full Incident Management System

- Does not manage:
  - on-call schedules
  - escalation policies
  - paging workflows
- Does not replace PagerDuty, Opsgenie, or similar tools

It integrates with incident tools; it does not become one.

---

### ❌ Not a Long-Term Incident Knowledge Base

- No historical analytics
- No trend dashboards
- No RCA comparison over months/years

Incident CRs are operational artifacts, not a data warehouse.

---

## Explicit Out-of-Scope Features (MVP)

The following are **explicitly excluded** from the initial scope:

- anomaly detection without an incident trigger
- proactive predictions
- custom user-written RCA logic
- training custom AI models
- storing raw logs or metrics
- automatic configuration changes
- policy enforcement
- compliance reporting

---

## Guardrails for Future Work

Before adding any new feature, it must answer **yes** to all:

1. Does it reduce time-to-understanding during an incident?
2. Does it rely on existing Kubernetes evidence?
3. Does it keep AI usage bounded and explainable?
4. Does it avoid becoming a monitoring or SIEM system?

If not, it likely violates a non-goal.

---

## One-Sentence Summary

> This project explains _why_ Kubernetes workloads fail — it does not monitor everything, fix issues automatically, or replace existing observability tools.

---
