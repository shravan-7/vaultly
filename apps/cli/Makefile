# Vaultly CLI — Makefile. The root Makefile delegates here.

include ../../tools.mk

.DEFAULT_GOAL := help

.PHONY: build test lint fmt clean help

build: ## Build the CLI to bin/vaultly
	go build -o bin/vaultly ./cmd/vaultly

test: ## Run the tests
	go test ./...

lint: ## Run golangci-lint (linters + formatters)
	$(GOLANGCI) run --timeout=5m --allow-serial-runners

fmt: ## Auto-format the code
	$(GOLANGCI) fmt

clean: ## Remove build artifacts
	rm -rf bin/

help: ## Show this help
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}' Makefile
