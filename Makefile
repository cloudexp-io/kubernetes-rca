# Image URL to use all building/pushing image targets
CONTROLLER_IMG ?= kubernetes-rca-controller:latest
WORKER_IMG ?= kubernetes-rca-worker:latest
# Produce CRDs that work back to Kubernetes 1.11 (no version conversion)
CRD_OPTIONS ?= allowDangerousTypes=true,deprecatedV1beta1CompatibilityPreserveUnknownFields=false

# Get the currently used golang install path (in GOPATH/bin, unless GOBIN is set)
ifeq (,$(shell go env GOBIN))
GOBIN=$(shell go env GOPATH)/bin
else
GOBIN=$(shell go env GOBIN)
endif

# Set default registry
REGISTRY ?= ghcr.io
IMAGE_NAME ?= $(shell echo $(PWD) | rev | cut -d'/' -f1 | rev)

.PHONY: help fmt lint test manifests generate build docker-build docker-push controller-gen golangci-lint deps-check deps-update deps-upgrade

help: ## Display this help
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Development

fmt: ## Run go fmt against code
	go fmt ./...

lint: golangci-lint ## Run linter
	$(GOLANGCI_LINT) run

test: ## Run tests
	go test ./... -coverprofile=coverage.out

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

##@ Generate

manifests: controller-gen ## Generate manifests (CRDs, RBAC, etc.)
	$(CONTROLLER_GEN) rbac:roleName=manager-role crd:$(CRD_OPTIONS) webhook paths="./api/..." output:crd:artifacts:config=deploy/crds

generate: controller-gen ## Generate code (deepcopy, etc.)
	$(CONTROLLER_GEN) object paths="./api/..."

##@ Build

build: ## Build binaries
	@echo "Building controller..."
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -a -o bin/controller ./cmd/controller
	@echo "Building worker..."
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -a -o bin/worker ./cmd/worker

docker-build: ## Build docker images
	@echo "Building controller image: $(CONTROLLER_IMG)"
	docker build -t $(CONTROLLER_IMG) -f cmd/controller/Dockerfile .
	@echo "Building worker image: $(WORKER_IMG)"
	docker build -t $(WORKER_IMG) -f cmd/worker/Dockerfile .

docker-build-controller: ## Build controller docker image
	@echo "Building controller image: $(CONTROLLER_IMG)"
	docker build -t $(CONTROLLER_IMG) -f cmd/controller/Dockerfile .

docker-build-worker: ## Build worker docker image
	@echo "Building worker image: $(WORKER_IMG)"
	docker build -t $(WORKER_IMG) -f cmd/worker/Dockerfile .

docker-push: ## Push docker images to registry
	@echo "Pushing controller image: $(REGISTRY)/$(IMAGE_NAME)-controller:latest"
	docker tag $(CONTROLLER_IMG) $(REGISTRY)/$(IMAGE_NAME)-controller:latest
	docker push $(REGISTRY)/$(IMAGE_NAME)-controller:latest
	@echo "Pushing worker image: $(REGISTRY)/$(IMAGE_NAME)-worker:latest"
	docker tag $(WORKER_IMG) $(REGISTRY)/$(IMAGE_NAME)-worker:latest
	docker push $(REGISTRY)/$(IMAGE_NAME)-worker:latest

##@ Tools

controller-gen: ## Download controller-gen locally if necessary
ifeq (,$(shell which controller-gen))
	@{ \
	set -e ;\
	CONTROLLER_GEN_TMP_DIR=$$(mktemp -d) ;\
	cd $$CONTROLLER_GEN_TMP_DIR ;\
	go mod init tmp ;\
	go install sigs.k8s.io/controller-tools/cmd/controller-gen@latest ;\
	rm -rf $$CONTROLLER_GEN_TMP_DIR ;\
	}
CONTROLLER_GEN=$(GOBIN)/controller-gen
else
CONTROLLER_GEN=$(shell which controller-gen)
endif

golangci-lint: ## Download golangci-lint locally if necessary
ifeq (,$(shell which golangci-lint))
	@{ \
	set -e ;\
	GOLANGCI_LINT_TMP_DIR=$$(mktemp -d) ;\
	cd $$GOLANGCI_LINT_TMP_DIR ;\
	go mod init tmp ;\
	curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/master/install.sh | sh -s -- -b $(GOBIN) v1.57.2 ;\
	rm -rf $$GOLANGCI_LINT_TMP_DIR ;\
	}
GOLANGCI_LINT=$(GOBIN)/golangci-lint
else
GOLANGCI_LINT=$(shell which golangci-lint)
endif
