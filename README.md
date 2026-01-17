# kubernetes-rca

AI-Assisted Root Cause Analysis Operator for Kubernetes.

## What this is

An event-driven Kubernetes operator that detects workload failures (starting with pod restarts / CrashLoopBackOff), gathers evidence, and produces a structured RCA report (often with AI assistance). All results are stored as Kubernetes resources.

See:
- `docs/VISION.md`
- `docs/ARCHITECTURE.MD`

## Repository layout (high level)

- `cmd/`: binaries (controller and worker)
- `api/`: CRD API types (Incident as the minimum set)
- `internal/`: controllers, worker, evidence collectors, deterministic classifiers, AI client, integrations
- `deploy/`: manifests (CRDs/RBAC/Deployments) and sample resources

## Next steps

- Define the `Incident` CRD schema in `api/v1alpha1/incident_types.go`
- Decide module path in `go.mod` (replace placeholder if needed)
- Generate CRDs/code via Kubebuilder/controller-tools when you’re ready

