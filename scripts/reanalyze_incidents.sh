#!/bin/bash
# Script to re-analyze incidents in NeedsReview state by resetting them to Pending

echo "Finding incidents in NeedsReview state..."

# Get all incidents in NeedsReview state
incidents=$(kubectl get incidents --all-namespaces -o json 2>/dev/null | \
  jq -r '.items[] | select(.status.summary.state == "NeedsReview") | "\(.metadata.namespace) \(.metadata.name)"')

if [ -z "$incidents" ]; then
  echo "No incidents in NeedsReview state found."
  exit 0
fi

count=$(echo "$incidents" | wc -l | tr -d ' ')
echo "Found $count incident(s) in NeedsReview state."
echo ""

# Reset each incident to Pending state
echo "$incidents" | while read -r namespace name; do
  if [ -z "$namespace" ] || [ -z "$name" ]; then
    continue
  fi
  
  echo "Resetting $namespace/$name to Pending state..."
  
  # Patch the status to set state back to Pending
  kubectl patch incident "$name" -n "$namespace" --type='merge' -p '{"status":{"summary":{"state":"Pending"}}}' --subresource=status 2>&1
  
  if [ $? -eq 0 ]; then
    echo "✓ Successfully reset $namespace/$name"
  else
    echo "✗ Failed to reset $namespace/$name"
  fi
done

echo ""
echo "Done! The worker will now re-analyze these incidents with the correct AI model."
