# Vaultly - Root Makefile
# https://github.com/shravan-7/vaultly
#
# Cross-cutting targets (infrastructure, production, cleanup) live here.
# API-specific targets delegate to apps/api/Makefile via `make -C apps/api`.
# Web targets wrap the npm scripts in apps/web. Run `make help` for the list.

.DEFAULT_GOAL := help

.PHONY: dev-infra dev dev-api dev-worker dev-web \
        prod-up prod-down prod-logs docker-build smoke-test upgrade-test backup-test kind-test load-test fuzz \
        migrate-up migrate-down migrate-create sqlc seed \
        test test-unit test-integration test-e2e \
        lint lint-api lint-web type-check fmt format-web \
        build-api build-worker build-web build \
        clean ci-api ci-web ci help

# -----------------------------------------------------------------------------
# Development (infrastructure + local processes)
# -----------------------------------------------------------------------------

dev-infra: ## Start Postgres, Redis and Mailpit in Docker
	docker compose up -d postgres redis mailpit

dev: dev-infra ## Start infrastructure, then run each service in its own terminal
	@echo "Infrastructure started. Run 'make dev-api', 'make dev-worker', and 'make dev-web' in separate terminals."

dev-api: ## Run the API server (delegates to apps/api)
	make -C apps/api dev-api

dev-worker: ## Run the background worker (delegates to apps/api)
	make -C apps/api dev-worker

dev-web: ## Run the Next.js dev server
	cd apps/web && npm run dev

# -----------------------------------------------------------------------------
# Production (Docker)
# -----------------------------------------------------------------------------

prod-up: ## Start the self-hosted stack from deploy/ (needs deploy/.env: deploy/init-env.sh DOMAIN)
	docker compose -f deploy/docker-compose.yml up -d --build

prod-down: ## Stop the self-hosted stack (keeps its volumes)
	docker compose -f deploy/docker-compose.yml down

prod-logs: ## Follow the self-hosted stack's logs
	docker compose -f deploy/docker-compose.yml logs -f

docker-build: ## Build the api, worker and web images
	docker build -f docker/server.Dockerfile --target api -t vaultly-api:local apps/api
	docker build -f docker/server.Dockerfile --target worker -t vaultly-worker:local apps/api
	docker build -f docker/web.Dockerfile -t vaultly-web:local apps/web

smoke-test: ## Start the self-hosted stack from scratch and sign up through it (Docker)
	deploy/smoke-test.sh

upgrade-test: ## Upgrade stacks of every release (or of FROM, e.g. FROM=v0.5.0) to this checkout
	deploy/upgrade-test.sh $(FROM)

fuzz: ## Run every Go fuzz test: make fuzz TIME=5m (default 30s each)
	.github/scripts/fuzz.sh $(or $(TIME),30s)

backup-test: ## Restore a published release's backup with this checkout: make backup-test FROM=v0.5.0
	@[ -n "$(FROM)" ] || { echo "ERROR: FROM is required, e.g. make backup-test FROM=v0.5.0"; exit 1; }
	deploy/backup-test.sh $(FROM)

kind-test: ## Install the Helm chart in a kind cluster and use it (Docker, kind, kubectl, helm)
	deploy/helm/kind-test.sh

load-test: ## Measure sign-in, listing, search and reveal with k6 on 20,000 secrets (docs/PERFORMANCE.md; six minutes)
	deploy/load/load-test.sh

# -----------------------------------------------------------------------------
# Database (delegates to apps/api)
# -----------------------------------------------------------------------------

migrate-up: ## Apply all pending migrations
	make -C apps/api migrate-up

migrate-down: ## Rollback one migration
	make -C apps/api migrate-down

migrate-create: ## Create a migration: make migrate-create NAME=add_users
	make -C apps/api migrate-create NAME=$(NAME)

sqlc: ## Generate Go code from SQL queries
	make -C apps/api sqlc

seed: ## Fill the local database with a demo workspace (after migrate-up)
	make -C apps/api seed

# -----------------------------------------------------------------------------
# Testing (delegates to apps/api)
# -----------------------------------------------------------------------------

test: ## Run all API tests
	make -C apps/api test

test-unit: ## Run API unit tests
	make -C apps/api test-unit

test-integration: ## Run API integration tests (requires Docker)
	make -C apps/api test-integration

test-e2e: ## Run web E2E specs against a live API (requires Postgres: make dev-infra)
	cd apps/web && npm run test:e2e

# -----------------------------------------------------------------------------
# Linting / formatting
# -----------------------------------------------------------------------------

lint: lint-api lint-web ## Lint API and web

lint-api: ## Lint the API (golangci-lint)
	make -C apps/api lint

lint-web: ## Lint the web app (ESLint, zero warnings)
	cd apps/web && npm run lint:ci

type-check: ## TypeScript type checking (web)
	cd apps/web && npm run type-check

fmt: ## Auto-format API code (golangci-lint fmt)
	make -C apps/api fmt

format-web: ## Auto-format web code (Prettier)
	cd apps/web && npm run format

# -----------------------------------------------------------------------------
# Build
# -----------------------------------------------------------------------------

build: build-api build-worker build-web ## Build all apps

build-api: ## Build the API server binary
	make -C apps/api build-api

build-worker: ## Build the worker binary
	make -C apps/api build-worker

build-web: ## Build the Next.js app
	cd apps/web && npm run build

# -----------------------------------------------------------------------------
# CI gate (local mirror of what CI runs)
# -----------------------------------------------------------------------------
# Every job of .github/workflows/ci.yml, E2E included, on a clean copy of the
# working files. The script says how, and fails if ci.yml has a job it hasn't.

ci: ## Run what CI would for this branch's changes; JOBS=all for everything, JOBS="web e2e" for some
	.github/scripts/ci-local.sh $(JOBS)

ci-api: ## Run CI's API jobs (lint, tests, build)
	.github/scripts/ci-local.sh api-lint api api-integration

ci-web: ## Run CI's web job (types, lint, format, unit tests, build)
	.github/scripts/ci-local.sh web

# -----------------------------------------------------------------------------
# Cleanup
# -----------------------------------------------------------------------------

clean: ## Remove build artifacts
	make -C apps/api clean
	cd apps/web && npm run clean

# -----------------------------------------------------------------------------
# Help
# -----------------------------------------------------------------------------

help: ## Display this help screen
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'
