# Kubegazer Makefile
# Author: Tariq Scott
# Date: 2026-07-27
# Description: Convenience targets for local development, testing, building,
#              and deploying to a local kind cluster.

IMAGE ?= kubegazer:latest
KIND_CLUSTER ?= kind
NAMESPACE ?= kubegazer

.PHONY: help run build test vet docker-build kind-load helm-install kind-deploy

# Default target executed when running 'make'
.DEFAULT_GOAL := help

help: ## Display available commands
	@echo "Kubegazer Developer Commands:"
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-14s %s\n", $$1, $$2}'

run: ## Run the backend application locally
	go run ./backend/cmd/kubegazer

build: ## Compile the application binary into ./bin/kubegazer
	go build -o bin/kubegazer ./backend/cmd/kubegazer

test: ## Run unit tests across all packages
	go test ./...

vet: ## Analyze code for potential correctness and performance bugs
	go vet ./...

docker-build: ## Build the container image
	docker build -t $(IMAGE) .

kind-load: docker-build ## Build and load the image into the kind cluster
	kind load docker-image $(IMAGE) --name $(KIND_CLUSTER)

helm-install: ## Install or upgrade the Helm release
	helm upgrade --install kubegazer ./deploy/helm/kubegazer \
		--namespace $(NAMESPACE) --create-namespace

kind-deploy: kind-load helm-install ## Build, load into kind, and deploy with Helm
	@echo "Deployed. Reach it with:"
	@echo "  kubectl port-forward -n $(NAMESPACE) svc/kubegazer 8080:8080"
