#!/bin/bash
# Simple script to test notification sending with an existing analyzed incident

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$PROJECT_ROOT"

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

echo -e "${GREEN}=== Simple Notification Test ===${NC}\n"

# Check for webhook URL
if [ -z "$SLACK_WEBHOOK_URL" ]; then
    token=$(openssl rand -hex 16 2>/dev/null || date +%s | shasum -a 256 | cut -c1-32)
    SLACK_WEBHOOK_URL="https://webhook.site/$token"
    echo -e "${BLUE}Using test webhook: ${SLACK_WEBHOOK_URL}${NC}"
    echo "Monitor at: https://webhook.site/#!/$token"
else
    echo -e "${GREEN}Using SLACK_WEBHOOK_URL from environment${NC}"
fi

# Create test secret
kubectl delete secret slack-webhook-test --ignore-not-found=true >/dev/null
kubectl create secret generic slack-webhook-test \
    --from-literal=webhook-url="$SLACK_WEBHOOK_URL" \
    --namespace default >/dev/null

echo -e "\n${GREEN}Test secret created${NC}"

# Find an existing analyzed incident or create a test one
EXISTING_INCIDENT=$(kubectl get incidents --all-namespaces -o jsonpath='{range .items[?(@.status.summary.state=="Analyzed")]}{.metadata.namespace}{"/"}{.metadata.name}{"\n"}{end}' | head -1)

if [ -n "$EXISTING_INCIDENT" ]; then
    NS=$(echo $EXISTING_INCIDENT | cut -d'/' -f1)
    NAME=$(echo $EXISTING_INCIDENT | cut -d'/' -f2)
    echo -e "${GREEN}Using existing analyzed incident: $NS/$NAME${NC}"
    
    # Get incident details
    SEVERITY=$(kubectl get incident $NAME -n $NS -o jsonpath='{.status.classification.severity}' 2>/dev/null || echo "")
    echo "Severity: $SEVERITY"
    
    # Run a Go test program that directly tests notification sending
    cat > /tmp/test_notification.go <<'EOF'
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	
	"github.com/aimarjs/kubernetes-rca/api/v1alpha1"
	"github.com/aimarjs/kubernetes-rca/internal/config"
	"github.com/aimarjs/kubernetes-rca/internal/worker"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintf(os.Stderr, "Usage: %s <namespace> <incident-name>\n", os.Args[0])
		os.Exit(1)
	}
	
	namespace := os.Args[1]
	incidentName := os.Args[2]
	
	// Load kubeconfig
	config, err := rest.InClusterConfig()
	if err != nil {
		config, err = clientcmd.BuildConfigFromFlags("", "")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading kubeconfig: %v\n", err)
			os.Exit(1)
		}
	}
	
	// Create scheme
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)
	v1alpha1.AddToScheme(scheme)
	
	// Create client
	client, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating client: %v\n", err)
		os.Exit(1)
	}
	
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating clientset: %v\n", err)
		os.Exit(1)
	}
	
	// Load config
	cfg := &config.Config{
		Notifiers: []string{"slack"},
		SlackWebhookSecretName: "slack-webhook-test",
		SlackWebhookSecretNamespace: "default",
		SlackWebhookSecretKey: "webhook-url",
		SeverityThreshold: "Warning",
	}
	
	// Create notification manager
	nm, err := worker.NewNotificationManager(client, client, cfg, scheme)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating notification manager: %v\n", err)
		os.Exit(1)
	}
	
	// Get incident
	var incident v1alpha1.Incident
	key := client.ObjectKey{Namespace: namespace, Name: incidentName}
	if err := client.Get(context.Background(), key, &incident); err != nil {
		fmt.Fprintf(os.Stderr, "Error getting incident: %v\n", err)
		os.Exit(1)
	}
	
	fmt.Printf("Incident: %s/%s\n", namespace, incidentName)
	fmt.Printf("State: %s\n", incident.Status.Summary.State)
	if incident.Status.Classification != nil {
		fmt.Printf("Severity: %s\n", incident.Status.Classification.Severity)
	}
	
	// Send notifications
	fmt.Println("\nSending notifications...")
	if err := nm.SendNotifications(context.Background(), &incident); err != nil {
		fmt.Fprintf(os.Stderr, "Error sending notifications: %v\n", err)
		os.Exit(1)
	}
	
	// Reload incident to see notifications
	if err := client.Get(context.Background(), key, &incident); err != nil {
		fmt.Fprintf(os.Stderr, "Error reloading incident: %v\n", err)
		os.Exit(1)
	}
	
	if len(incident.Status.Notifications) > 0 {
		fmt.Println("\nNotifications sent successfully:")
		notificationsJSON, _ := json.MarshalIndent(incident.Status.Notifications, "", "  ")
		fmt.Println(string(notificationsJSON))
	} else {
		fmt.Println("\nNo notifications recorded")
	}
}
EOF

    echo -e "\n${YELLOW}This requires importing additional packages.${NC}"
    echo "For now, let's test by checking if we can manually trigger notifications on an existing incident"
    echo ""
    echo "The best way to test is:"
    echo "1. Use an existing analyzed incident"
    echo "2. Or wait for a new incident to be analyzed by the deployed worker"
    echo ""
    echo "To manually test with an existing analyzed incident, you can temporarily modify"
    echo "the reconciler to also process 'Analyzed' incidents, or create a unit test."
    
else
    echo -e "${YELLOW}No analyzed incidents found.${NC}"
    echo "Please wait for an incident to be analyzed, or trigger one."
fi
