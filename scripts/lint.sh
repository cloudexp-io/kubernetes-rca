#!/usr/bin/env bash
set -euo pipefail

# Run golangci-lint
# This script can be used directly or called from Makefile

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

cd "$PROJECT_ROOT"

# Check if golangci-lint is installed
if ! command -v golangci-lint &> /dev/null; then
    echo "golangci-lint is not installed. Installing..."
    make golangci-lint
fi

echo "Running golangci-lint..."
golangci-lint run

echo "Linting completed successfully!"
