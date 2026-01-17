## Notification System Design and Policy

### Purpose

This document defines how **incident notifications** are produced, routed, deduplicated, and delivered.

Notifications are a **first-class concern** of this system:

- they must be actionable
- they must avoid noise
- they must integrate with tools teams already use

This system **explains incidents** — notifications are how those explanations reach humans.

---

## Core Principles

### Actionable, Not Noisy

A notification must:

- clearly state what happened
- explain why it likely happened
- indicate confidence
- suggest next steps

Repeated restarts of the same failure must **not spam** notifications.

---

### User-Controlled Destinations

Users choose:

- which notifier(s) to enable
- where notifications go
- which severities trigger alerts

The system does not assume a single notification platform.

---

### Provider-Agnostic Design

Notifications are delivered through a common interface with multiple implementations.

Supported notifier types (initial):

- Slack
- PagerDuty
- Alertmanager

More can be added without changing core logic.

---

## Notification Lifecycle

### When Notifications Are Sent

Notifications are sent on **meaningful incident transitions**:

1. **Incident Analyzed**

   - first successful RCA produced
   - severity ≥ configured threshold

2. **Incident Escalation**

   - severity increases
   - root cause category changes
   - confidence increases significantly

3. **Long-Running Incident**

   - incident remains unresolved beyond a configurable duration

4. **Incident Resolved** (optional)
   - informational notification that the issue stabilized

---

### When Notifications Are NOT Sent

- on every pod restart
- on every evidence update
- when deterministic classification is trivial and severity is low (configurable)
- when notification was already sent for the same incident state

---

## Deduplication Rules

### Incident-Centric Deduplication

- One incident → one notification thread / alert
- Updates modify or reply to the existing notification when supported (e.g. Slack threads)

### Signature Stability

Notifications are tied to:

- incident key
- root cause category
- severity

If these do not change, no new alert is sent.

---

## Notification Routing

### Routing Inputs

Routing decisions may use:

- namespace
- workload labels
- incident severity
- root cause category
- explicit routing config in `Incident.spec.routing`

---

### Routing Configuration (Conceptual)

Examples:

- monitoring namespace → platform team Slack
- severity Critical → PagerDuty
- specific workload → dedicated channel
- Info/Warning → Slack only

Routing must be configurable without code changes.

---

## Notification Payload (Standard Fields)

Every notification must include:

- incident identifier
- workload (namespace / name)
- current state
- root cause category
- confidence score
- short summary (1–2 sentences)
- top evidence (1–3 bullets)
- suggested next step
- link or reference to Incident resource

Payloads must be concise and scannable.

---

## Notifier Interface Contract

### Conceptual Interface

Notify(ctx, incident, rca, deliveryContext) -> result

Each notifier implementation is responsible for:

- formatting messages appropriately
- handling delivery retries
- returning success/failure status

---

## Supported Notifiers (Initial)

### Slack

- Channel-based delivery
- Thread updates for incident changes
- Emoji or color to indicate severity
- Message size bounded

### PagerDuty

- Service-based alerts
- One alert per incident
- Severity mapped to PagerDuty urgency
- Resolution updates supported

### Alertmanager

- Emit structured alerts
- Use labels for routing
- Respect Alertmanager deduplication semantics

---

## Credentials and Security

### Credential Sources

- Kubernetes Secrets
- Environment variables (mapped from Secrets)
- Workload Identity (if supported by provider)

Credentials must:

- never be stored in CRDs
- never be logged
- be scoped to minimum required permissions

---

## Failure Handling

### Notification Failure

If a notification fails:

- retry with exponential backoff
- do not block incident analysis
- record failure in `Incident.status.notifications`
- escalate to logs/metrics, not repeated alerts

### Partial Delivery

If one notifier fails but others succeed:

- mark partial success
- do not retry successful deliveries

---

## Configuration Guidelines

Configurable options should include:

- enabled notifiers
- severity thresholds per notifier
- routing rules
- retry limits
- escalation delays
- incident resolution notifications on/off

All configuration must be reloadable without redeploy if possible.

---

## Observability

Expose metrics:

- notifications_sent_total
- notifications_failed_total
- notification_latency_seconds
- notifications_by_notifier

Include incident key and notifier type as labels (bounded cardinality).

---

## Non-Goals

- no custom notification UI
- no long-term alert history storage
- no alert correlation beyond incident model
- no on-call schedule management

---

## One-Sentence Summary

> Notifications deliver clear, deduplicated explanations of incidents to the right people, through the tools they already trust.

---
