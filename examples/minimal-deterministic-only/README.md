# Minimal Deterministic-Only Overlay

This overlay deploys the Kubernetes RCA operator with AI features disabled, using only deterministic classifiers.

## What's Included

- Controller and Worker deployments
- RBAC resources (ServiceAccounts, ClusterRoles, ClusterRoleBindings)
- CRDs (Incident resource definition)
- AI disabled (`AI_ENABLED=false`)
- Deterministic classification only
- No external API dependencies

## Deployment

```bash
kubectl apply -k examples/minimal-deterministic-only
```

## Configuration

This overlay configures:

- **AI_ENABLED**: `false` - AI features disabled
- **SEVERITY_THRESHOLD**: `Warning` - Only notify for Warning and Critical incidents
- **TARGET_NAMESPACES**: Empty (monitors all namespaces)
- **DEDUPE_WINDOW_SECONDS**: `3600` (1 hour)

## Expected Output

After deployment, you should see:

```bash
# CRD installed
$ kubectl get crd incidents.rca.cloudexp.io
NAME                       CREATED AT
incidents.rca.cloudexp.io   2024-01-01T00:00:00Z

# Controller running
$ kubectl get pods -l app=kubernetes-rca-controller
NAME                                       READY   STATUS    RESTARTS   AGE
kubernetes-rca-controller-xxxxxxxxxx-xxxxx   1/1     Running   0          10s

# Worker running
$ kubectl get pods -l app=kubernetes-rca-worker
NAME                                    READY   STATUS    RESTARTS   AGE
kubernetes-rca-worker-xxxxxxxxxx-xxxxx    1/1     Running   0          10s

# Worker logs (no AI errors)
$ kubectl logs -l app=kubernetes-rca-worker --tail=20
...
INFO    AI provider disabled
INFO    worker manager started
...
```

## Verification

1. Deploy a test workload that crashes:
   ```bash
   kubectl apply -f demo/workload/deployment.yaml
   ```

2. Watch for incidents:
   ```bash
   kubectl get incidents --all-namespaces -w
   ```

3. Check incident classification (should be deterministic):
   ```bash
   kubectl get incident <incident-name> -n <namespace> -o jsonpath='{.status.classification}'
   ```

## Troubleshooting

| Issue | Solution |
|-------|----------|
| Controller not starting | Check RBAC: `kubectl auth can-i create incidents --as=system:serviceaccount:default:kubernetes-rca-controller` |
| Worker not processing | Check logs: `kubectl logs -l app=kubernetes-rca-worker` |
| Image pull errors | Verify image exists: `kubectl describe pod <pod-name>` |
| No incidents detected | Verify controller logs: `kubectl logs -l app=kubernetes-rca-controller` |

## Customization

To customize this overlay:

1. Edit `kustomization.yaml`
2. Update environment variables as needed
3. Reapply: `kubectl apply -k examples/minimal-deterministic-only`

## Uninstall

```bash
kubectl delete -k examples/minimal-deterministic-only
```
