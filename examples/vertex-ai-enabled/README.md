# Vertex AI Enabled Overlay

This overlay deploys the Kubernetes RCA operator with AI-assisted analysis enabled using Google Cloud Vertex AI.

## Prerequisites

- **GKE cluster** with Workload Identity enabled
- **GCP project** with Vertex AI API enabled
- **Service account** with Vertex AI User permissions
- **Service account annotation** for Workload Identity binding

### Setup Steps

1. **Enable Vertex AI API:**
   ```bash
   gcloud services enable aiplatform.googleapis.com --project=YOUR_GCP_PROJECT_ID
   ```

2. **Create or select a GCP service account:**
   ```bash
   # Create service account
   gcloud iam service-accounts create kubernetes-rca-worker \
     --project=YOUR_GCP_PROJECT_ID \
     --display-name="Kubernetes RCA Worker"

   # Grant Vertex AI User role
   gcloud projects add-iam-policy-binding YOUR_GCP_PROJECT_ID \
     --member="serviceAccount:kubernetes-rca-worker@YOUR_GCP_PROJECT_ID.iam.gserviceaccount.com" \
     --role="roles/aiplatform.user"
   ```

3. **Configure Workload Identity (GKE):**
   ```bash
   # Get the GKE service account
   GKE_SA="kubernetes-rca-worker@YOUR_GCP_PROJECT_ID.iam.gserviceaccount.com"
   K8S_SA="system:serviceaccount:default:kubernetes-rca-worker"

   # Allow KSA to impersonate GSA
   gcloud iam service-accounts add-iam-policy-binding $GKE_SA \
     --role roles/iam.workloadIdentityUser \
     --member "serviceAccount:YOUR_GCP_PROJECT_ID.svc.id.goog[default/kubernetes-rca-worker]"

   # Annotate Kubernetes service account
   kubectl annotate serviceaccount kubernetes-rca-worker \
     --namespace default \
     iam.gke.io/gcp-service-account=$GKE_SA
   ```

## Configuration

1. **Update `kustomization.yaml`:**
   ```yaml
   # Replace YOUR_GCP_PROJECT_ID with your actual project ID
   - name: GCP_PROJECT_ID
     value: "your-actual-project-id"
   
   # Optionally update region
   - name: GCP_REGION
     value: "us-central1"  # or your preferred region
   ```

## Deployment

```bash
kubectl apply -k examples/vertex-ai-enabled
```

## What's Included

- Controller and Worker deployments
- RBAC resources
- CRDs
- **AI enabled** with Vertex AI provider
- **Default model**: `claude-3-5-sonnet@20241022`
- **AI confidence threshold**: `0.8`
- **Workload Identity** authentication (no API keys needed)

## Expected Output

After deployment:

```bash
# Worker logs show AI initialization
$ kubectl logs -l app=kubernetes-rca-worker --tail=30
...
INFO    AI provider initialized    {"provider": "vertex", "model": "claude-3-5-sonnet@20241022", "threshold": 0.8, "auth_method": "workload-identity"}
INFO    worker manager started
...

# Worker pod running
$ kubectl get pods -l app=kubernetes-rca-worker
NAME                                    READY   STATUS    RESTARTS   AGE
kubernetes-rca-worker-xxxxxxxxxx-xxxxx    1/1     Running   0          30s

# Verify service account annotation
$ kubectl get sa kubernetes-rca-worker -o yaml | grep iam.gke.io
    iam.gke.io/gcp-service-account: kubernetes-rca-worker@YOUR_PROJECT.iam.gserviceaccount.com
```

## Verification

1. **Trigger an incident** (deploy crashing workload or wait for one)
2. **Check incident classification** includes AI analysis:
   ```bash
   kubectl get incident <incident-name> -o jsonpath='{.status.classification}' | jq
   ```
3. **Check worker logs** for AI calls:
   ```bash
   kubectl logs -l app=kubernetes-rca-worker | grep -i "ai\|vertex\|claude"
   ```

## Troubleshooting

| Issue | Solution |
|-------|----------|
| "GCP_PROJECT_ID is required" | Update `kustomization.yaml` with your project ID |
| "Permission denied" or "authentication failed" | Verify Workload Identity: `kubectl get sa kubernetes-rca-worker -o yaml \| grep iam.gke.io` |
| "Vertex AI API not enabled" | Enable API: `gcloud services enable aiplatform.googleapis.com` |
| "Service account lacks permissions" | Grant role: `gcloud projects add-iam-policy-binding PROJECT --member="serviceAccount:..." --role="roles/aiplatform.user"` |
| AI calls returning 403 | Check service account has Vertex AI User role |
| "Region not found" | Verify region is valid and Vertex AI is available there |
| Worker pod fails to start | Check logs: `kubectl logs -l app=kubernetes-rca-worker` |
| Workload Identity binding error | Verify annotation matches GSA email exactly |

### Common Error Messages

**"failed to create Vertex AI client: permission denied"**
- Ensure Workload Identity is enabled on GKE cluster
- Verify service account annotation is correct
- Check IAM binding allows impersonation

**"Vertex AI API not enabled"**
```bash
gcloud services enable aiplatform.googleapis.com --project=YOUR_PROJECT
```

**"invalid project ID"**
- Verify project ID is correct in `kustomization.yaml`
- Check project exists: `gcloud projects list`

## Customization

### Change AI Model

Edit `kustomization.yaml`:
```yaml
- name: AI_MODEL
  value: "claude-3-opus@20240229"  # or another available model
```

### Adjust Confidence Threshold

Edit `kustomization.yaml`:
```yaml
- name: AI_CONFIDENCE_THRESHOLD
  value: "0.9"  # Higher = less AI usage, lower = more AI usage
```

### Change Region

Edit `kustomization.yaml`:
```yaml
- name: GCP_REGION
  value: "us-east1"  # or your preferred region
```

## Uninstall

```bash
kubectl delete -k examples/vertex-ai-enabled
```

> **Note**: This does not delete the GCP service account or IAM bindings. Clean those up separately if needed.
