# kubernetes-rca

AI-Assisted Root Cause Analysis Operator for Kubernetes.

## What this is

An event-driven Kubernetes operator that detects workload failures (starting with pod restarts / CrashLoopBackOff), gathers evidence, and produces a structured RCA report (often with AI assistance). All results are stored as Kubernetes resources.

## Documentation

### Overview

- [Vision](docs/VISION.md) - Project goals, principles, and scope
- [Architecture](docs/ARCHITECTURE.MD) - System design and components

### Design & Models

- [Incident Model](docs/INCIDENT_MODEL.md) - CRD structure and lifecycle
- [Evidence Packet](docs/EVIDENCE_PACKET.md) - Evidence collection and AI input contract
- [CRD Schema](docs/CRD.md) - Custom Resource Definitions

### AI & Analysis

- [AI Guidelines](docs/AI_GUIDELINES.md) - AI usage policy and prompt contract
- [Prompt Templates](docs/PROMPT_TEMPLATES.md) - Standard prompt templates for RCA

### Development

- [Coding Guidelines](docs/CODING_GUIDELINES.md) - Engineering standards and best practices

### Operations

- [Runbook](docs/RUNBOOK.md) - Operational procedures
- [Failure Playbooks](docs/FAILURE_PLAYBOOKS.md) - Common failure scenarios and responses
- [Notifications](docs/NOTIFICATIONS.md) - Notification system design and policy

### Scope

- [Non-Goals](docs/NON_GOALS.md) - What this project is intentionally not

## Repository layout (high level)

- `cmd/`: binaries (controller and worker)
- `api/`: CRD API types (Incident as the minimum set)
- `internal/`: controllers, worker, evidence collectors, deterministic classifiers, AI client, integrations
- `deploy/`: manifests (CRDs/RBAC/Deployments) and sample resources
