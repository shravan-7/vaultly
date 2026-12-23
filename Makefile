# Vaultly - Root Makefile
# https://github.com/shravan-7/vaultly
#
# Run `make help` for the list. The Go targets are in apps/api/Makefile and
# apps/cli/Makefile; the web app's are npm scripts in apps/web.

# No "Entering directory" lines around what a target prints.
MAKEFLAGS += --no-print-directory

.DEFAULT_GOAL := help

.PHONY: setup dev dev-infra dev-infra-down dev-api dev-worker dev-web \
        prod-up prod-down prod-logs docker-build \
        migrate-up migrate-down migrate-create sqlc seed \
        test test-api test-unit test-integration test-cli test-web test-e2e \
        smoke-test upgrade-test backup-test kind-test load-test fuzz \
        lint lint-api lint-cli lint-web type-check fmt format-web \
        build build-api build-worker build-cli build-web \
        ci ci-api ci-web clean help

# -----------------------------------------------------------------------------
##@ Development
# -----------------------------------------------------------------------------

setup: ## Prepare a new checkout: settings with new keys, packages, database
	scripts/setup.sh

dev: dev-infra migrate-up ## Run the API, worker and web app together; Ctrl-C stops them
	@scripts/dev.sh

dev-infra: ## Start Postgres, Redis and Mailpit in Docker
	docker compose up -d --wait postgres redis mailpit

dev-infra-down: ## Stop them (the database keeps its data)
	docker compose down

dev-api: ## Run only the API server
	$(MAKE) -C apps/api dev-api

dev-worker: ## Run only the background worker
	$(MAKE) -C apps/api dev-worker

dev-web: ## Run only the web app's dev server
	cd apps/web && npm run dev

# -----------------------------------------------------------------------------
##@ Self-hosted stack (deploy/)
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

# -----------------------------------------------------------------------------
##@ Database
# -----------------------------------------------------------------------------

migrate-up: ## Apply all pending migrations
	$(MAKE) -C apps/api migrate-up

migrate-down: ## Rollback one migration
	$(MAKE) -C apps/api migrate-down

migrate-create: ## Create a migration: make migrate-create NAME=add_users
	$(MAKE) -C apps/api migrate-create NAME=$(NAME)

sqlc: ## Generate Go code from SQL queries
	$(MAKE) -C apps/api sqlc

seed: ## Fill the local database with a demo workspace (after migrate-up)
	$(MAKE) -C apps/api seed

# -----------------------------------------------------------------------------
##@ Tests
# -----------------------------------------------------------------------------

test: test-api test-cli test-web ## Run the API's, CLI's and web app's tests (needs Docker)

test-api: ## Run all API tests
	$(MAKE) -C apps/api test

test-unit: ## Run the API's unit tests (no Docker)
	$(MAKE) -C apps/api test-unit

test-integration: ## Run the API's integration tests (needs Docker)
	$(MAKE) -C apps/api test-integration

test-cli: ## Run the CLI's tests
	$(MAKE) -C apps/cli test

test-web: ## Run the web app's unit tests
	cd apps/web && npm test

test-e2e: ## Run the browser tests against a live API (needs make dev-infra)
	cd apps/web && npm run test:e2e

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
##@ Lint and format
# -----------------------------------------------------------------------------

lint: lint-api lint-cli lint-web ## Lint everything

lint-api: ## Lint the API (golangci-lint)
	$(MAKE) -C apps/api lint

lint-cli: ## Lint the CLI (golangci-lint)
	$(MAKE) -C apps/cli lint

lint-web: ## Lint the web app (ESLint, zero warnings)
	cd apps/web && npm run lint:ci && npm run unused

type-check: ## Check the web app's types
	cd apps/web && npm run type-check

fmt: ## Format the API and the CLI
	$(MAKE) -C apps/api fmt
	$(MAKE) -C apps/cli fmt

format-web: ## Format the web app (Prettier)
	cd apps/web && npm run format

# -----------------------------------------------------------------------------
##@ Build
# -----------------------------------------------------------------------------

build: build-api build-worker build-cli build-web ## Build all apps

build-api: ## Build the API server binary
	$(MAKE) -C apps/api build-api

build-worker: ## Build the worker binary
	$(MAKE) -C apps/api build-worker

build-cli: ## Build the CLI to apps/cli/bin/vaultly
	$(MAKE) -C apps/cli build

build-web: ## Build the Next.js app
	cd apps/web && npm run build

# -----------------------------------------------------------------------------
##@ CI on this computer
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
##@ Other
# -----------------------------------------------------------------------------

clean: ## Remove build artifacts
	$(MAKE) -C apps/api clean
	$(MAKE) -C apps/cli clean
	cd apps/web && npm run clean

help: ## Show this help
	@awk 'BEGIN {FS = ":.*## "} \
		/^##@ / {printf "\n\033[1m%s\033[0m\n", substr($$0, 5)} \
		/^[a-zA-Z0-9_-]+:.*## / {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}' Makefile
