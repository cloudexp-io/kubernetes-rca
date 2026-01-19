#!/bin/bash
# Quick test script for metrics endpoint
# Usage: ./scripts/quick-test-metrics.sh [controller|worker]

SERVICE=${1:-controller}
BINARY="./bin/${SERVICE}-local"

if [ ! -f "$BINARY" ]; then
    echo "Binary not found: $BINARY"
    echo "Building it now..."
    go build -o "$BINARY" "./cmd/${SERVICE}"
fi

echo "Starting $SERVICE in background..."
$BINARY > /tmp/${SERVICE}-test.log 2>&1 &
PID=$!

echo "PID: $PID"
echo "Waiting for metrics server to start..."
sleep 5

echo ""
echo "=== Testing metrics endpoint ==="
curl -s http://localhost:8080/metrics 2>&1 | head -100

echo ""
echo "=== Checking for errors ==="
ERRORS=$(curl -s http://localhost:8080/metrics 2>&1 | grep -i "error" || echo "none")
if [ "$ERRORS" != "none" ]; then
    echo "ERRORS FOUND:"
    echo "$ERRORS"
else
    echo "✓ No errors found"
fi

echo ""
echo "=== Metrics summary ==="
TOTAL=$(curl -s http://localhost:8080/metrics 2>&1 | grep -c "^[a-z]" || echo "0")
APP_METRICS=$(curl -s http://localhost:8080/metrics 2>&1 | grep -E "^(incidents_|ai_|evidence_collection_|incident_processing_|notifications_)" | wc -l | tr -d ' ')
GO_METRICS=$(curl -s http://localhost:8080/metrics 2>&1 | grep -E "^go_" | wc -l | tr -d ' ')
CERTWATCHER=$(curl -s http://localhost:8080/metrics 2>&1 | grep -E "^certwatcher_" | wc -l | tr -d ' ')

echo "Total metrics: $TOTAL"
echo "Application metrics (incidents_, ai_, etc.): $APP_METRICS"
echo "Go runtime metrics (should be 0): $GO_METRICS"
echo "Certwatcher metrics (should be 0): $CERTWATCHER"

if [ "$GO_METRICS" -gt 0 ] || [ "$CERTWATCHER" -gt 0 ]; then
    echo "❌ Filtering is NOT working - verbose metrics still present!"
else
    echo "✓ Filtering is working correctly!"
fi

echo ""
echo "Stopping service (PID: $PID)..."
kill $PID 2>/dev/null || true
echo "Logs saved to: /tmp/${SERVICE}-test.log"
