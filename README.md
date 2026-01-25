# Kubernetes RCA

[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/go-1.25+-00ADD8.svg)](https://golang.org/)
[![Kubernetes](https://img.shields.io/badge/kubernetes-1.19+-326CE5.svg)](https://kubernetes.io/)
[![Beta](https://img.shields.io/badge/status-beta-orange.svg)](docs/RELEASE.md)

**⚠️ Beta Release** - This project is currently in beta. See [RELEASE.md](docs/RELEASE.md) for versioning information.

AI-Assisted Root Cause Analysis Operator for Kubernetes.

## What is Kubernetes RCA?

An event-driven Kubernetes operator that automatically detects workload failures (starting with pod restarts / CrashLoopBackOff), gathers evidence, and produces structured root cause analysis reports. All results are stored as Kubernetes Custom Resources.

### Key Features

- 🔍 **Automatic Failure Detection** - Monitors pod restarts and CrashLoopBackOff states
- 🧠 **AI-Assisted Analysis** - Optional AI-powered root cause analysis (OpenAI, Anthropic, Vertex AI)
- 🎯 **Deterministic-First** - Rule-based classifiers work without AI for reliable, explainable results
- 📦 **CRD-Driven** - All analysis stored as Kubernetes `Incident` resources
- 🔒 **Privacy-Controlled** - Bounded evidence collection with automatic redaction
- 🔔 **Multi-Channel Notifications** - Slack, PagerDuty, and Alertmanager support
- 🎛️ **Namespace-Scoped** - Monitor only the namespaces you specify

## Quick Start

### Prerequisites

- Kubernetes cluster (v1.19+)
- `kubectl` configured to access your cluster
- RBAC permissions to create CRDs, ClusterRoles, and Deployments

### Installation

```bash
# Apply CRDs
kubectl apply -f https://raw.githubusercontent.com/cloudexp-io/kubernetes-rca/main/deploy/crds/rca.cloudexp.io_incidents.yaml

# Apply RBAC
kubectl apply -f deploy/rbac/

# Deploy Controller and Worker
kubectl apply -f deploy/controller/
kubectl apply -f deploy/worker/
```

See the [Quick Start Guide](docs/QUICKSTART.md) for detailed installation and configuration instructions.

## Documentation

### Getting Started

- [Quick Start](docs/QUICKSTART.md) - Get up and running in minutes
- [Deployment Guide](deploy/README.md) - Detailed deployment instructions

### Overview

- [Vision](docs/VISION.md) - Project goals, principles, and scope
- [Architecture](docs/ARCHITECTURE.MD) - System design and components

### Design & Models

- [Incident Model](docs/INCIDENT_MODEL.md) - CRD structure and lifecycle
- [Evidence Packet](docs/EVIDENCE_PACKET.md) - Evidence collection and AI input contract
- [CRD Schema](docs/CRD.md) - Custom Resource Definitions

### AI & Analysis

- [AI Guidelines](docs/AI_GUIDELINES.md) - AI usage policy and prompt contract

### Operations

- [Runbook](docs/RUNBOOK.md) - Operational procedures
- [Failure Playbooks](docs/FAILURE_PLAYBOOKS.md) - Common failure scenarios and responses
- [Notifications](docs/NOTIFICATIONS.md) - Notification system design and policy
- [Slack Setup](docs/SLACK_SETUP.md) - Configure Slack notifications

### Development

- [Coding Guidelines](docs/CODING_GUIDELINES.md) - Engineering standards and best practices
- [Contributing](CONTRIBUTING.md) - How to contribute to the project
- [Release Process](docs/RELEASE.md) - Versioning and release information
- [GitHub Setup Guide](docs/GITHUB_SETUP.md) - Step-by-step guide for configuring GitHub repository settings

### Scope

- [Non-Goals](docs/NON_GOALS.md) - What this project is intentionally not

## Repository Structure

```
kubernetes-rca/
├── cmd/              # Main application binaries (controller, worker)
├── api/              # Kubernetes API types (CRDs)
├── internal/         # Internal packages (controllers, collectors, AI, etc.)
├── deploy/           # Kubernetes manifests (CRDs, RBAC, Deployments)
├── docs/             # Documentation
├── examples/         # Example configurations
└── workflows/        # GitHub Actions workflows
```

## Contributing

We welcome contributions! Please see [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'feat: add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

Please follow our [Code of Conduct](CODE_OF_CONDUCT.md) and [Coding Guidelines](docs/CODING_GUIDELINES.md).

## License

This project is licensed under the Apache License 2.0 - see the [LICENSE](LICENSE) file for details.

## Support

- 📖 [Documentation](docs)
- 💬 [GitHub Discussions](https://github.com/cloudexp-io/kubernetes-rca/discussions)
- 🐛 [Issue Tracker](https://github.com/cloudexp-io/kubernetes-rca/issues)

## Status

⚠️ **Beta Release** - This project is currently in beta. Features and APIs may change. See [RELEASE.md](docs/RELEASE.md) for versioning information and release notes.

## Acknowledgments

Built with ❤️ by the CloudExp team.
