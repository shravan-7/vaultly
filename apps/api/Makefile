# Vaultly API — Makefile
# https://github.com/shravan-7/vaultly
#
# App-local toolchain for the Go backend. The root Makefile delegates here,
# so these targets work from the repo
# root and from apps/api/.

include ../../tools.mk

.DEFAULT_GOAL := help

.PHONY: dev-api dev-worker \
        migrate-up migrate-down migrate-create seed \
        sqlc \
        test test-unit test-integration \
        lint fmt \
        build-api build-worker \
        clean help

# -----------------------------------------------------------------------------
# Development
# -----------------------------------------------------------------------------

dev-api: ## Run the API server locally
	go run ./cmd/api

dev-worker: ## Run the background worker locally
	go run ./cmd/worker

# -----------------------------------------------------------------------------
# Database
# -----------------------------------------------------------------------------
# The migrate tool doesn't read .env, and sourcing it breaks on values with
# spaces, so only DATABASE_URL is taken from it. The tool is the version the
# API applies the same migrations with.

MIGRATE = go run -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@$(shell go list -m -f '{{.Version}}' github.com/golang-migrate/migrate/v4)
DATABASE_URL_FROM_ENV = DATABASE_URL=$$(grep -E '^DATABASE_URL=' .env | cut -d= -f2-)

.env:
	@echo "ERROR: apps/api/.env not found. Run: make setup (in the repository's root)"; exit 1

migrate-up: .env ## Apply all pending migrations
	@$(DATABASE_URL_FROM_ENV) && $(MIGRATE) -path migrations -database "$$DATABASE_URL" up

migrate-down: .env ## Roll back one migration
	@$(DATABASE_URL_FROM_ENV) && $(MIGRATE) -path migrations -database "$$DATABASE_URL" down 1

migrate-create: ## Create a migration: make migrate-create NAME=add_users
	@[ -n "$(NAME)" ] || { echo "ERROR: NAME is required. Usage: make migrate-create NAME=add_users"; exit 1; }
	$(MIGRATE) create -ext sql -dir migrations -seq $(NAME)

seed: .env ## Fill the local database with a demo workspace (never with APP_ENV=production)
	go run ./cmd/seed

sqlc: ## Generate Go code from SQL queries
	$(SQLC) generate

# -----------------------------------------------------------------------------
# Testing
# -----------------------------------------------------------------------------

# Integration tests (anything needing Docker via testcontainers) live behind the
# `integration` build tag — see .golangci.yml's build-tags and the matching CI
# steps in .github/workflows/ci.yml. `test-unit` is the fast, Docker-free lane.

test: ## Run all tests (unit + integration; integration needs Docker)
	go test -tags=integration ./...

test-unit: ## Run unit tests only (fast, no Docker)
	go test ./...

test-integration: ## Run integration tests only (requires Docker)
	go test -tags=integration ./tests/integration/... ./internal/repository/postgres/... ./internal/dbsetup/... ./internal/export/... ./internal/keyprovider/...

# -----------------------------------------------------------------------------
# Linting / formatting
# -----------------------------------------------------------------------------
# golangci-lint v2 `run` checks formatting too (.golangci.yml); `fmt` fixes it.

lint: ## Run golangci-lint (linters + formatters)
	$(GOLANGCI) run --timeout=5m --allow-serial-runners

fmt: ## Auto-format the code
	$(GOLANGCI) fmt

# -----------------------------------------------------------------------------
# Build
# -----------------------------------------------------------------------------

build-api: ## Build the API server binary to bin/api
	go build -o bin/api ./cmd/api

build-worker: ## Build the worker binary to bin/worker
	go build -o bin/worker ./cmd/worker

# -----------------------------------------------------------------------------
# Cleanup
# -----------------------------------------------------------------------------

clean: ## Remove build artifacts
	rm -rf bin/

# -----------------------------------------------------------------------------
# Help
# -----------------------------------------------------------------------------

help: ## Show this help
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}' Makefile
