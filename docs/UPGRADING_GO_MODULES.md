# Upgrading Go Modules

This guide explains how to upgrade Go module dependencies in the Kubernetes RCA project.

## Quick Reference

### Upgrade All Modules to Latest Versions
```bash
go get -u ./...
go mod tidy
```

### Upgrade a Specific Module
```bash
go get -u <module-path>@latest
go mod tidy
```

### Upgrade to a Specific Version
```bash
go get <module-path>@<version>
go mod tidy
```

### Upgrade All Modules (Including Indirect Dependencies)
```bash
go get -u -t ./...
go mod tidy
```

## Detailed Commands

### 1. Check for Available Updates

First, check what updates are available:

```bash
# List modules that have updates available
go list -u -m all

# Check for updates to direct dependencies only
go list -u -m -json all | grep -E '"Path"|"Update"'
```

### 2. Upgrade All Dependencies

**Upgrade all direct and indirect dependencies:**
```bash
go get -u ./...
go mod tidy
```

**Upgrade including test dependencies:**
```bash
go get -u -t ./...
go mod tidy
```

**Upgrade to latest patch versions only (safer):**
```bash
go get -u=patch ./...
go mod tidy
```

### 3. Upgrade Specific Modules

**Upgrade a single module to latest:**
```bash
go get -u github.com/stretchr/testify@latest
go mod tidy
```

**Upgrade to a specific version:**
```bash
go get github.com/stretchr/testify@v1.9.0
go mod tidy
```

**Upgrade a module and its dependencies:**
```bash
go get -u github.com/stretchr/testify
go mod tidy
```

### 4. Upgrade Kubernetes Dependencies

For Kubernetes-related modules, it's often best to upgrade them together to maintain compatibility:

```bash
# Upgrade all k8s.io modules
go get -u k8s.io/api@latest k8s.io/apimachinery@latest k8s.io/client-go@latest
go get -u sigs.k8s.io/controller-runtime@latest
go mod tidy
```

### 5. Verify and Test

After upgrading, always:

```bash
# Verify the module graph is correct
go mod verify

# Run tests to ensure nothing broke
make test

# Run linter
make lint

# Build to ensure compilation works
make build
```

## Best Practices

### 1. Upgrade Incrementally

Instead of upgrading everything at once, upgrade in logical groups:

```bash
# 1. Upgrade test dependencies first
go get -u github.com/stretchr/testify@latest
go mod tidy
make test

# 2. Upgrade Kubernetes dependencies together
go get -u k8s.io/api@latest k8s.io/apimachinery@latest k8s.io/client-go@latest
go get -u sigs.k8s.io/controller-runtime@latest
go mod tidy
make test

# 3. Upgrade other dependencies
go get -u ./...
go mod tidy
make test
```

### 2. Review Breaking Changes

Before upgrading major versions (v1 → v2), check:
- Module's changelog/release notes
- Migration guides
- Breaking changes documentation

### 3. Use Patch Updates for Stability

For production code, prefer patch updates:
```bash
go get -u=patch ./...
```

This upgrades to the latest patch version within the same minor version (e.g., v1.2.3 → v1.2.5, but not v1.2.3 → v1.3.0).

### 4. Test Thoroughly

After upgrading:
1. Run all tests: `make test`
2. Run linter: `make lint`
3. Build the project: `make build`
4. Test in a development environment if possible

### 5. Commit Changes Properly

Use conventional commits:
```bash
git add go.mod go.sum
git commit -m "chore(deps): upgrade dependencies"
```

## Common Scenarios

### Scenario 1: Security Update

If a security vulnerability is found in a dependency:

```bash
# Upgrade the specific vulnerable module
go get -u <vulnerable-module>@latest
go mod tidy
make test
```

### Scenario 2: Kubernetes Version Upgrade

When upgrading Kubernetes client libraries:

```bash
# Check current versions
go list -m k8s.io/api k8s.io/apimachinery k8s.io/client-go

# Upgrade together (they must be compatible)
go get -u k8s.io/api@v0.35.0 k8s.io/apimachinery@v0.35.0 k8s.io/client-go@v0.35.0
go get -u sigs.k8s.io/controller-runtime@latest
go mod tidy

# Verify compatibility
go mod verify
make test
```

### Scenario 3: Major Version Upgrade

For major version upgrades (v1 → v2), you need to update import paths:

```bash
# Upgrade to v2
go get <module>@v2

# Update import paths in your code
# e.g., change: import "module/v1"
# to: import "module/v2"

# Then tidy
go mod tidy
```

### Scenario 4: Resolve Conflicts

If you get dependency conflicts:

```bash
# See what's causing the conflict
go mod why <module>

# Try to resolve by upgrading conflicting dependencies
go get -u <conflicting-module>@latest
go mod tidy
```

## Using Dependabot (Recommended)

Dependabot is already configured in `.github/dependabot.yml` and will:
- Automatically create PRs for dependency updates
- Test updates before merging
- Group related updates together

To manually trigger Dependabot:
1. Go to repository → Insights → Dependencies
2. Click "Dependabot" tab
3. Review and merge PRs as they're created

## Makefile Target (Optional)

You can add this to your Makefile for convenience:

```makefile
.PHONY: deps-upgrade deps-update deps-check

deps-check: ## Check for dependency updates
	@echo "Checking for available updates..."
	go list -u -m all

deps-update: ## Update go.mod and go.sum (run after go get)
	go mod tidy
	go mod verify

deps-upgrade: ## Upgrade all dependencies to latest versions
	@echo "Upgrading all dependencies..."
	go get -u ./...
	$(MAKE) deps-update
	@echo "Done! Run 'make test' to verify everything works."
```

Then use:
```bash
make deps-upgrade  # Upgrade all
make deps-check    # Check what's available
```

## Troubleshooting

### Issue: `go get` fails with version conflict

**Solution:**
```bash
# Check what's causing the conflict
go mod why <module>

# Try upgrading the conflicting module first
go get -u <conflicting-module>@latest
go get -u <original-module>@latest
go mod tidy
```

### Issue: Tests fail after upgrade

**Solution:**
1. Check the module's changelog for breaking changes
2. Review test failures for API changes
3. Consider upgrading incrementally instead of all at once
4. If needed, downgrade: `go get <module>@<previous-version>`

### Issue: Build fails after upgrade

**Solution:**
```bash
# Clean module cache
go clean -modcache

# Verify modules
go mod verify

# Download dependencies fresh
go mod download

# Try building again
make build
```

### Issue: Indirect dependencies not updating

**Solution:**
```bash
# Use -u flag to update indirect dependencies
go get -u ./...

# Or explicitly update indirect dependencies
go get -u <indirect-module>@latest
go mod tidy
```

## Current Dependencies

Key dependencies in this project:
- **Kubernetes**: `k8s.io/api`, `k8s.io/apimachinery`, `k8s.io/client-go`
- **Controller Runtime**: `sigs.k8s.io/controller-runtime`
- **AI Providers**: `github.com/openai/openai-go`, `github.com/anthropics/anthropic-sdk-go`, `cloud.google.com/go/vertexai`
- **Testing**: `github.com/stretchr/testify`
- **Metrics**: `github.com/prometheus/client_golang`

## Resources

- [Go Modules Documentation](https://go.dev/ref/mod)
- [go get command reference](https://go.dev/cmd/go/#hdr-Add_dependencies_to_current_module_and_install_them)
- [Module Versioning](https://go.dev/ref/mod#versions)

---

**Last Updated**: 2026-01-25
