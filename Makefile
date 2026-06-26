GO        ?= go
COMPOSE   ?= docker compose
SERVICES  := ingestion validation dispatcher worker results
VERSION   ?= dev

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

## --- Go ---

.PHONY: tidy
tidy: ## go mod tidy
	$(GO) mod tidy

.PHONY: fmt
fmt: ## Format the code
	gofmt -w .

.PHONY: vet
vet: ## Run go vet
	$(GO) vet ./...

.PHONY: lint
lint: ## Run golangci-lint (must be installed)
	golangci-lint run ./...

.PHONY: test
test: ## Run unit tests
	$(GO) test ./...

.PHONY: cover
cover: ## Run tests with coverage
	$(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -1

.PHONY: build
build: ## Build all binaries into bin/
	@mkdir -p bin
	@for s in $(SERVICES) bioctl; do \
		echo "building $$s"; \
		CGO_ENABLED=0 $(GO) build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/$$s ./cmd/$$s; \
	done

## --- Local stack (docker-compose) ---

.PHONY: dev-up
dev-up: ## Build images and start the local stack
	$(COMPOSE) up -d --build

.PHONY: dev-down
dev-down: ## Stop the local stack and remove volumes
	$(COMPOSE) down -v

.PHONY: dev-logs
dev-logs: ## Tail service logs
	$(COMPOSE) logs -f ingestion validation dispatcher results

.PHONY: e2e
e2e: ## Run the end-to-end smoke test against the local stack
	BIOCTL="$(GO) run ./cmd/bioctl" bash scripts/e2e.sh

## --- Observability ---

.PHONY: obs-up
obs-up: ## Start the stack with Prometheus + Grafana + Tempo (Grafana on :3000)
	$(COMPOSE) -f docker-compose.yml -f docker-compose.observability.yml up -d

.PHONY: obs-down
obs-down: ## Stop the observability-enabled stack
	$(COMPOSE) -f docker-compose.yml -f docker-compose.observability.yml down

## --- Kubernetes ---

.PHONY: k8s-render
k8s-render: ## Render the dev overlay (kustomize)
	kubectl kustomize deploy/k8s/overlays/dev

.PHONY: k8s-deploy
k8s-deploy: ## Apply the dev overlay to the current cluster
	kubectl apply -k deploy/k8s/overlays/dev

.PHONY: k8s-delete
k8s-delete: ## Remove the dev overlay
	kubectl delete -k deploy/k8s/overlays/dev
