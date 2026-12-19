# ====================================================================================
# Variables
# ====================================================================================

# Tool versions
# ENVTEST_K8S_VERSION refers to the version of kubebuilder assets to be downloaded by envtest binary.
ENVTEST_K8S_VERSION = 1.37.0

# `make test` fixes lint issues in place. CI sets LINT_TARGET=lint to only check them.
LINT_TARGET ?= lint-fix

# Helm chart settings
CHART_DIR := charts/mcing
# Version for helm-chart-version and helm-package, with or without a leading "v".
CHART_VERSION ?= $(shell yq '.version' $(CHART_DIR)/Chart.yaml)

# Image settings
IMAGE_PREFIX :=
IMAGE_TAG := latest
CONTROLLER_IMG ?= mcing-controller:dev
INIT_IMG ?= mcing-init:dev
AGENT_IMG ?= mcing-agent:dev

# Build settings
# Get the currently used golang install path (in GOPATH/bin, unless GOBIN is set)
ifeq (,$(shell go env GOBIN))
GOBIN=$(shell go env GOPATH)/bin
else
GOBIN=$(shell go env GOBIN)
endif

# Setting SHELL to bash allows bash commands to be executed by recipes.
# Options are set to exit when a recipe line exits non-zero or a piped command fails.
SHELL = /usr/bin/env bash -o pipefail
.SHELLFLAGS = -ec

CONTAINER_TOOL ?= docker

BUILD_FILES = $(shell go list -f '{{range .GoFiles}}{{$$.Dir}}/{{.}}\
{{end}}' ./...)

# Version info for build
VERSION := $(shell git describe --tags $(shell git rev-list --tags --max-count=1))
DATE_FMT = +%Y-%m-%d
ifdef SOURCE_DATE_EPOCH
    BUILD_DATE ?= $(shell date -u -d "@$(SOURCE_DATE_EPOCH)" "$(DATE_FMT)" 2>/dev/null || date -u -r "$(SOURCE_DATE_EPOCH)" "$(DATE_FMT)" 2>/dev/null || date -u "$(DATE_FMT)")
else
    BUILD_DATE ?= $(shell date "$(DATE_FMT)")
endif
REVISION := $(shell git rev-parse --short HEAD)

GO_LDFLAGS := -X github.com/kmdkuk/mcing/pkg/version.Revision=$(REVISION) $(GO_LDFLAGS)
GO_LDFLAGS := -X github.com/kmdkuk/mcing/pkg/version.BuildDate=$(BUILD_DATE) $(GO_LDFLAGS)
DEV_LDFLAGS := $(GO_LDFLAGS)
GO_LDFLAGS := -X github.com/kmdkuk/mcing/pkg/version.Version=$(VERSION) $(GO_LDFLAGS)


# ====================================================================================
# Targets
# ====================================================================================

.PHONY: all
all: build

.PHONY: clean
clean: ## Clean up local bin directory
	rm -rf bin/

##@ General

.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Development

.PHONY: setup
setup: ## Install tools, Go modules, envtest binaries and Git hooks.
	aqua i
	go mod download
	setup-envtest use $(ENVTEST_K8S_VERSION) -p path > /dev/null
	lefthook install

.PHONY: fmt
fmt: ## Run go fmt against code.
	go fmt ./...

.PHONY: vet
vet: ## Run go vet against code.
	go vet ./...

.PHONY: lint
lint: ## Check lint and formatting without rewriting files
	golangci-lint config verify
	golangci-lint run
	golangci-lint fmt --diff

.PHONY: lint-fix
lint-fix: ## Run golangci-lint linter and perform fixes
	golangci-lint run --fix
	golangci-lint fmt

.PHONY: test
test: manifests generate helm-chart vet $(LINT_TARGET) helm-lint ## Run tests.
	go test -count=1 ./hack/verify/... ./hack/chart/...
	KUBEBUILDER_ASSETS="$(shell setup-envtest use $(ENVTEST_K8S_VERSION) -p path)" go test ./api/... ./cmd/... ./internal/... ./pkg/... -coverprofile cover.out

.PHONY: start
start: ## launc mcing-dev cluster
	ctlptl apply -f ./cluster.yaml
	kubectl apply -f https://github.com/jetstack/cert-manager/releases/latest/download/cert-manager.yaml
	kubectl -n cert-manager wait --for=condition=available --timeout=180s --all deployments

.PHONY: stop
stop: ## stop mcing-dev cluster
	ctlptl delete -f ./cluster.yaml

.PHONY: manifests
manifests: ## Generate WebhookConfiguration, ClusterRole and CustomResourceDefinition objects.
	controller-gen rbac:roleName=manager-role crd webhook paths="./..." output:crd:artifacts:config=config/crd/bases

.PHONY: generate
generate: ## Generate code containing DeepCopy, DeepCopyInto, and DeepCopyObject method implementations.
	controller-gen object:headerFile="hack/boilerplate.go.txt" paths="./..."

.PHONY: proto
proto: pkg/proto/agentrpc.pb.go pkg/proto/agentrpc_grpc.pb.go docs/product/agentrpc.md ## Generate proto files

pkg/proto/agentrpc.pb.go: pkg/proto/agentrpc.proto
	protoc -I=. --go_out=module=github.com/kmdkuk/mcing:. $<

pkg/proto/agentrpc_grpc.pb.go: pkg/proto/agentrpc.proto
	protoc -I=. --go-grpc_out=module=github.com/kmdkuk/mcing:. $<

docs/product/agentrpc.md: pkg/proto/agentrpc.proto
	protoc -I=. --doc_out=docs/product --doc_opt=markdown,agentrpc.md $<

.PHONY: apidoc
apidoc: $(wildcard api/*/*_types.go) ## Generate API docs
	crd-to-markdown --links docs/links.csv -f api/v1alpha1/minecraft_types.go -n Minecraft > docs/product/crd_minecraft.md

.PHONY: book
book: ## Generate book
	rm -rf docs/book
	cd docs; mdbook build

##@ Helm chart

.PHONY: helm-chart
helm-chart: manifests ## Copy the generated CRD, RBAC and webhook manifests from config/ into the Helm chart.
	hack/sync-chart.sh $(CHART_DIR)

.PHONY: helm-lint
helm-lint: ## Lint the Helm chart and render it with each values file in its ci/ directory.
	helm lint --strict $(CHART_DIR)
	set -e; for f in $(CHART_DIR)/ci/*-values.yaml; do \
		helm lint --strict -f $$f $(CHART_DIR); \
		helm template mcing $(CHART_DIR) --namespace mcing-system -f $$f > /dev/null; \
	done

.PHONY: helm-chart-version
helm-chart-version: ## Set version and appVersion of the Helm chart to CHART_VERSION, e.g. make helm-chart-version CHART_VERSION=v1.2.3
	v="$(CHART_VERSION:v%=%)" yq -i '.version = strenv(v) | .appVersion = strenv(v)' $(CHART_DIR)/Chart.yaml

.PHONY: helm-package
helm-package: ## Package the Helm chart with CHART_VERSION into dist/chart.
	helm package $(CHART_DIR) --version "$(CHART_VERSION:v%=%)" --app-version "$(CHART_VERSION:v%=%)" --destination dist/chart

.PHONY: check-generate
check-generate: ## Check generated files
	# In a fresh checkout, an output can look as new as the source and be skipped.
	touch pkg/proto/agentrpc.proto
	$(MAKE) manifests generate apidoc proto helm-chart
	git diff --exit-code --name-only

##@ Build

.PHONY: build
build: fmt vet $(BUILD_FILES) build-controller build-init build-agent ## Build manager binary.

.PHONY: build-controller
build-controller: fmt vet $(BUILD_FILES) ## Build manager binary.
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(GO_LDFLAGS)" -a -o bin/mcing-controller cmd/mcing-controller/main.go

.PHONY: build-init
build-init: fmt vet $(BUILD_FILES) ## Build manager binary.
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(GO_LDFLAGS)" -a -o bin/mcing-init cmd/mcing-init/main.go

.PHONY: build-agent
build-agent: fmt vet $(BUILD_FILES) ## Build manager binary.
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(GO_LDFLAGS)" -a -o bin/mcing-agent cmd/mcing-agent/main.go

.PHONY: build-kubectl-mcing
build-kubectl-mcing: fmt vet $(BUILD_FILES) ## Build kubectl-mcing binary.
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(GO_LDFLAGS)" -a -o bin/kubectl-mcing cmd/kubectl-mcing/main.go

.PHONY: release-build
release-build: ## Build release artifacts
	kustomize build . > install.yaml
	kustomize build config/samples > minecraft-sample.yaml

.PHONY: init-buildx
init-buildx:
	- docker buildx create --name project-v3-builder --driver docker-container --use
	docker buildx inspect --bootstrap

.PHONY: release
release: init-buildx ## Run goreleaser release
	goreleaser release --clean

.PHONY: dry-run-release
dry-run-release: init-buildx ## Run goreleaser release in dry-run mode
	goreleaser release --snapshot --clean --skip=publish

.PHONY: build-image
build-image: build build-image-controller build-image-init build-image-agent ## Build docker image with the manager.

.PHONY: build-image-controller
.PHONY: build-image-controller
build-image-controller: build-controller ## Build docker image with the manager.
	$(CONTAINER_TOOL) build --build-arg TARGETPLATFORM=./bin --target controller -t ${CONTROLLER_IMG} .

.PHONY: build-image-init
# Set the flag if the GITHUB_TOKEN environment variable is not empty
ifneq ($(GITHUB_TOKEN),)
    SECRET_FLAG := --secret id=github_token,env=GITHUB_TOKEN
endif
build-image-init: build-init ## Build docker image with the manager.
	$(CONTAINER_TOOL) build --build-arg TARGETPLATFORM=./bin ${SECRET_FLAG} --target init -t ${INIT_IMG} .

.PHONY: build-image-agent
build-image-agent: build-agent ## Build docker image with the manager.
	$(CONTAINER_TOOL) build --build-arg TARGETPLATFORM=./bin --target agent -t ${AGENT_IMG} .

.PHONY: tag
tag: build tag-controller tag-init tag-agent ## Tag docker image with the manager.

.PHONY: tag-controller
tag-controller: build-controller
	$(CONTAINER_TOOL) tag ${CONTROLLER_IMG} $(IMAGE_PREFIX)mcing-controller:$(IMAGE_TAG)

.PHONY: tag-init
tag-init: build-init
	$(CONTAINER_TOOL) tag ${INIT_IMG} $(IMAGE_PREFIX)mcing-init:$(IMAGE_TAG)

.PHONY: tag-agent
tag-agent: build-agent
	$(CONTAINER_TOOL) tag ${AGENT_IMG} $(IMAGE_PREFIX)mcing-agent:$(IMAGE_TAG)

.PHONY: push
push: ## Push docker image with the manager.
	$(CONTAINER_TOOL) push $(IMAGE_PREFIX)mcing-controller:$(IMAGE_TAG)
	$(CONTAINER_TOOL) push $(IMAGE_PREFIX)mcing-init:$(IMAGE_TAG)
	$(CONTAINER_TOOL) push $(IMAGE_PREFIX)mcing-agent:$(IMAGE_TAG)

PLATFORMS ?= linux/arm64,linux/amd64,linux/s390x,linux/ppc64le
.PHONY: docker-buildx
docker-buildx: ## Build and push docker image for the manager for cross-platform support
	# copy existing Dockerfile and insert --platform=${BUILDPLATFORM} into Dockerfile.cross, and preserve the original Dockerfile
	sed -e '1 s/\(^FROM\)/FROM --platform=\$$\{BUILDPLATFORM\}/; t' -e ' 1,// s//FROM --platform=\$$\{BUILDPLATFORM\}/' Dockerfile > Dockerfile.cross
	- $(CONTAINER_TOOL) buildx create --name project-v3-builder
	$(CONTAINER_TOOL) buildx use project-v3-builder
	- $(CONTAINER_TOOL) buildx build --push --platform=$(PLATFORMS) --tag ${IMG} -f Dockerfile.cross .
	- $(CONTAINER_TOOL) buildx rm project-v3-builder
	rm Dockerfile.cross

##@ Deployment

ifndef ignore-not-found
  ignore-not-found = false
endif

.PHONY: install
install: manifests ## Install CRDs into the K8s cluster specified in ~/.kube/config.
	(kustomize build config/crd | kubectl replace -f -) || (kustomize build config/crd | kubectl create -f -)

.PHONY: uninstall
uninstall: manifests ## Uninstall CRDs from the K8s cluster specified in ~/.kube/config. Call with ignore-not-found=true to ignore resource not found errors during deletion.
	kustomize build config/crd | kubectl delete --ignore-not-found=$(ignore-not-found) -f -

.PHONY: deploy
deploy: manifests ## Deploy controller to the K8s cluster specified in ~/.kube/config.
	cd config/manager && kustomize edit set image controller=${IMG}
	kustomize build config/default | kubectl apply --server-side -f -

.PHONY: undeploy
undeploy: ## Undeploy controller from the K8s cluster specified in ~/.kube/config. Call with ignore-not-found=true to ignore resource not found errors during deletion.
	kustomize build config/default | kubectl delete --ignore-not-found=$(ignore-not-found) -f -
