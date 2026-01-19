#!/bin/bash
# Script to test metrics endpoint locally

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$PROJECT_ROOT"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${GREEN}Building binaries for local testing...${NC}"
go build -o bin/controller-local ./cmd/controller
go build -o bin/worker-local ./cmd/worker

echo -e "\n${YELLOW}Choose which service to test:${NC}"
echo "1) Controller (port 8080)"
echo "2) Worker (port 8080)"
read -p "Enter choice [1 or 2]: " choice

case $choice in
  1)
    BINARY="bin/controller-local"
    SERVICE="controller"
    ;;
  2)
    BINARY="bin/worker-local"
    SERVICE="worker"
    ;;
  *)
    echo -e "${RED}Invalid choice${NC}"
    exit 1
    ;;
esac

echo -e "\n${GREEN}Starting $SERVICE in background...${NC}"
echo -e "${YELLOW}Note: Make sure you have KUBECONFIG set up and the cluster is accessible${NC}\n"

# Start the service in background
$BINARY &
PID=$!

# Wait for the service to start
echo "Waiting for service to start..."
sleep 3

# Check if process is still running
if ! kill -0 $PID 2>/dev/null; then
    echo -e "${RED}Service failed to start. Check the output above for errors.${NC}"
    exit 1
fi

echo -e "${GREEN}Service started with PID: $PID${NC}"
echo -e "\n${GREEN}Testing metrics endpoint...${NC}\n"

# Test metrics endpoint
echo "=== Testing /metrics endpoint ==="
curl -s http://localhost:8080/metrics | head -50

echo -e "\n${GREEN}=== Checking for errors ==="
ERRORS=$(curl -s http://localhost:8080/metrics | grep -i "error" || true)
if [ -n "$ERRORS" ]; then
    echo -e "${RED}Errors found in metrics:${NC}"
    echo "$ERRORS"
else
    echo -e "${GREEN}No errors found!${NC}"
fi

echo -e "\n${GREEN}=== Metrics summary ==="
TOTAL=$(curl -s http://localhost:8080/metrics | grep -c "^[a-z]" || echo "0")
APP_METRICS=$(curl -s http://localhost:8080/metrics | grep -E "^(incidents_|ai_|evidence_collection_|incident_processing_|notifications_)" | wc -l | tr -d ' ')
GO_METRICS=$(curl -s http://localhost:8080/metrics | grep -E "^go_" | wc -l | tr -d ' ')
CERTWATCHER=$(curl -s http://localhost:8080/metrics | grep -E "^certwatcher_" | wc -l | tr -d ' ')

echo "Total metrics: $TOTAL"
echo "Application metrics (incidents_, ai_, etc.): $APP_METRICS"
echo "Go runtime metrics (should be 0): $GO_METRICS"
echo "Certwatcher metrics (should be 0): $CERTWATCHER"

if [ "$GO_METRICS" -gt 0 ] || [ "$CERTWATCHER" -gt 0 ]; then
    echo -e "${YELLOW}Warning: Verbose metrics are still present!${NC}"
else
    echo -e "${GREEN}✓ Filtering is working correctly!${NC}"
fi

echo -e "\n${YELLOW}Press Ctrl+C to stop the service${NC}"
echo "Service PID: $PID"
echo "Metrics URL: http://localhost:8080/metrics"

# Wait for user interrupt
trap "echo -e '\n${YELLOW}Stopping service...${NC}'; kill $PID 2>/dev/null || true; exit" INT TERM
wait $PID
