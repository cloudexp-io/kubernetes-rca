# deploy

Kubernetes manifests for installing the operator.

- `crds/`: CRDs (Incident is the minimum set for MVP)
- `rbac/`: least-privilege RBAC
- `controller/`: controller Deployment
- `worker/`: worker Deployment
- `samples/`: sample custom resources

See also: [Notifications](../docs/NOTIFICATIONS.md) - notification system design and configuration
