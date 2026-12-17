# Kubegazer Makefile
# Author: Tariq Scott
# Date: 2026-07-27
# Description: Convenience targets for local development, testing and building.

.PHONY: help run build test vet

# Default target executed when running 'make'
.DEFAULT_GOAL := help

help: ## Display available commands
	@echo "Kubegazer Developer Commands:"
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-8s %s\n", $$1, $$2}'

run: ## Run the backend application locally
	go run ./backend/cmd/kubegazer

build: ## Compile the application binary into ./bin/kubegazer
	go build -o bin/kubegazer ./backend/cmd/kubegazer

test: ## Run unit tests across all packages
	go test ./...

vet: ## Analyze code for potential correctness and performance bugs
	go vet ./...
