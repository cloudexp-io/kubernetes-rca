#!/bin/bash
# Script to test notification functionality locally
# This requires a running Kubernetes cluster (kind/minikube/etc) and kubectl access

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$PROJECT_ROOT"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

echo -e "${GREEN}=== Local Notification Testing ===${NC}\n"

# Check if kubectl is available and cluster is accessible
if ! kubectl cluster-info &>/dev/null; then
    echo -e "${RED}Error: kubectl is not configured or cluster is not accessible${NC}"
    echo "Please configure kubectl to point to your test cluster"
    exit 1
fi

# Check if Slack webhook URL is provided
if [ -z "$SLACK_WEBHOOK_URL" ]; then
    echo -e "${YELLOW}Note: SLACK_WEBHOOK_URL not set.${NC}"
    echo "You can:"
    echo "  1. Set SLACK_WEBHOOK_URL environment variable with your webhook URL"
    echo "  2. Use a test webhook service like https://webhook.site"
    echo ""
    read -p "Enter Slack webhook URL (or press Enter to use webhook.site for testing): " webhook_url
    
    if [ -z "$webhook_url" ]; then
        echo -e "${BLUE}Using webhook.site for testing...${NC}"
        # Generate a simple test webhook URL (webhook.site accepts any path as unique token)
        token=$(openssl rand -hex 16 2>/dev/null || date +%s | shasum -a 256 | cut -c1-32)
        webhook_url="https://webhook.site/$token"
        echo -e "${GREEN}Test webhook URL: ${webhook_url}${NC}"
        echo "You can monitor requests at: https://webhook.site/#!/$token"
    fi
    export SLACK_WEBHOOK_URL="$webhook_url"
else
    echo -e "${GREEN}Using SLACK_WEBHOOK_URL from environment${NC}"
fi

# Create test secret
echo -e "\n${GREEN}Creating test secret...${NC}"
kubectl delete secret slack-webhook-test --ignore-not-found=true
kubectl create secret generic slack-webhook-test \
    --from-literal=webhook-url="$SLACK_WEBHOOK_URL" \
    --namespace default

# Build worker binary
echo -e "\n${GREEN}Building worker binary...${NC}"
go build -o bin/worker-local ./cmd/worker

# Set up environment variables
export NOTIFIERS=slack
export NOTIFIER_SLACK_ENABLED=true
export NOTIFIER_SLACK_WEBHOOK_SECRET_NAME=slack-webhook-test
export NOTIFIER_SLACK_WEBHOOK_SECRET_NAMESPACE=default
export NOTIFIER_SLACK_WEBHOOK_SECRET_KEY=webhook-url
export SEVERITY_THRESHOLD=Warning
export AI_ENABLED=false
export WORKER_MAX_INCIDENT_AGE_SECONDS=86400
export TARGET_NAMESPACES=""
export POD_NAMESPACE=default

echo -e "\n${GREEN}Environment variables set:${NC}"
echo "  NOTIFIERS=$NOTIFIERS"
echo "  NOTIFIER_SLACK_ENABLED=$NOTIFIER_SLACK_ENABLED"
echo "  NOTIFIER_SLACK_WEBHOOK_SECRET_NAME=$NOTIFIER_SLACK_WEBHOOK_SECRET_NAME"
echo "  SEVERITY_THRESHOLD=$SEVERITY_THRESHOLD"
echo "  AI_ENABLED=$AI_ENABLED"

# Create a test namespace if it doesn't exist
TEST_NS="test-notifications"
kubectl create namespace "$TEST_NS" --dry-run=client -o yaml | kubectl apply -f -

# Create a simple test incident YAML
echo -e "\n${GREEN}Creating test incident...${NC}"
FIRST_OBSERVED=$(date -u +%Y-%m-%dT%H:%M:%SZ)
cat <<EOF | kubectl apply -f -
apiVersion: rca.cloudexp.io/v1alpha1
kind: Incident
metadata:
  name: test-notification-incident
  namespace: $TEST_NS
spec:
  incidentKey: "test/Deployment/test-app/test-container:Restart"
  workloadRef:
    kind: Deployment
    name: test-app
  scope:
    namespace: $TEST_NS
    containerName: test-container
  trigger:
    type: Restart
    firstObservedAt: "$FIRST_OBSERVED"
status:
  summary:
    state: Pending
    lastUpdatedAt: "$FIRST_OBSERVED"
  classification:
    category: OOMKilled
    severity: Critical
    confidence: 0.95
EOF

echo -e "${GREEN}Test incident created${NC}"

# Start worker in background
echo -e "\n${GREEN}Starting worker locally...${NC}"
echo -e "${YELLOW}Press Ctrl+C to stop the worker${NC}\n"

# Run worker and capture logs
./bin/worker-local 2>&1 | tee /tmp/worker-notification-test.log &
WORKER_PID=$!

# Wait for worker to start
sleep 5

# Check if worker is still running
if ! kill -0 $WORKER_PID 2>/dev/null; then
    echo -e "${RED}Worker failed to start. Check logs:${NC}"
    cat /tmp/worker-notification-test.log
    exit 1
fi

echo -e "${GREEN}Worker started (PID: $WORKER_PID)${NC}"
echo -e "${BLUE}Waiting for incident to be analyzed and notification sent...${NC}"
echo -e "${YELLOW}This may take 10-30 seconds${NC}\n"

# Wait and watch logs for notification activity
TIMEOUT=60
ELAPSED=0
NOTIFICATION_SENT=false

while [ $ELAPSED -lt $TIMEOUT ]; do
    sleep 2
    ELAPSED=$((ELAPSED + 2))
    
    # Check for notification logs
    if grep -q "SendNotifications\|notification sent\|routing decisions" /tmp/worker-notification-test.log 2>/dev/null; then
        NOTIFICATION_SENT=true
        echo -e "${GREEN}✓ Notification activity detected!${NC}"
        break
    fi
    
    # Show progress
    echo -n "."
done

echo ""

# Check incident status
echo -e "\n${GREEN}Checking incident status...${NC}"
kubectl get incident test-notification-incident -n "$TEST_NS" -o jsonpath='{.status.summary.state}' 2>/dev/null || echo "Unknown"
echo ""

# Check for notifications in incident status
echo -e "${GREEN}Checking for notification records in incident...${NC}"
NOTIFICATIONS=$(kubectl get incident test-notification-incident -n "$TEST_NS" -o jsonpath='{.status.notifications}' 2>/dev/null || echo "")
if [ -n "$NOTIFICATIONS" ] && [ "$NOTIFICATIONS" != "null" ]; then
    echo -e "${GREEN}✓ Notifications recorded in incident status:${NC}"
    echo "$NOTIFICATIONS" | jq '.' 2>/dev/null || echo "$NOTIFICATIONS"
else
    echo -e "${YELLOW}No notifications recorded in incident status yet${NC}"
fi

# Show relevant logs
echo -e "\n${GREEN}=== Relevant Worker Logs ===${NC}"
grep -E "(notifiers enabled|SendNotifications|notification sent|routing decisions|skipping notification|failed to send)" /tmp/worker-notification-test.log | tail -20 || echo "No notification-related logs found"

# Check webhook.site if used
if echo "$SLACK_WEBHOOK_URL" | grep -q "webhook.site"; then
    WEBHOOK_TOKEN=$(echo "$SLACK_WEBHOOK_URL" | cut -d'/' -f4)
    echo -e "\n${GREEN}=== Webhook.site Requests ===${NC}"
    echo "View requests at: https://webhook.site/#!/$WEBHOOK_TOKEN"
    echo ""
    echo "Recent requests:"
    curl -s "https://webhook.site/token/$WEBHOOK_TOKEN/requests" | jq -r '.data[] | "\(.created_at) - \(.method) \(.url)"' | head -5 2>/dev/null || echo "No requests yet"
fi

# Cleanup
echo -e "\n${YELLOW}Cleaning up...${NC}"
kill $WORKER_PID 2>/dev/null || true
kubectl delete incident test-notification-incident -n "$TEST_NS" --ignore-not-found=true
kubectl delete secret slack-webhook-test --ignore-not-found=true

echo -e "\n${GREEN}Test complete!${NC}"
echo "Logs saved to: /tmp/worker-notification-test.log"
