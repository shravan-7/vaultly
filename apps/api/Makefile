# Vaultly API — Makefile
# https://github.com/shravan-7/vaultly
#
# App-local toolchain for the Go backend. The root Makefile delegates here
# via `make -C apps/api <target>`, so these targets work from either the
# repo root or apps/api/.

.DEFAULT_GOAL := help

.PHONY: dev-api dev-worker \
        migrate-up migrate-down migrate-create seed \
        sqlc \
        test test-unit test-integration \
        lint fmt \
        build-api build-worker \
        ci clean help

# -----------------------------------------------------------------------------
# Development
# -----------------------------------------------------------------------------

dev-api: ## Run the API server locally
	go run cmd/api/main.go

dev-worker: ## Run the background worker locally
	go run cmd/worker/main.go

# -----------------------------------------------------------------------------
# Database
# -----------------------------------------------------------------------------
# The golang-migrate CLI does not load .env on its own, and the Go app loads
# .env via godotenv + caarlos0/env. Rather than source the whole .env (which breaks on
# values containing spaces or angle brackets), grep out DATABASE_URL only.

migrate-up: ## Apply all pending migrations
	@[ -f .env ] || { echo "ERROR: .env not found. Run: cp .env.example .env"; exit 1; }
	@command -v migrate >/dev/null 2>&1 || { echo "ERROR: migrate CLI not installed: go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest"; exit 1; }
	@DATABASE_URL=$$(grep -E '^DATABASE_URL=' .env | cut -d= -f2-) && \
		migrate -path migrations -database "$$DATABASE_URL" up

seed: ## Fill the local database with a demo workspace (never with APP_ENV=production)
	@[ -f .env ] || { echo "ERROR: .env not found. Run: cp .env.example .env"; exit 1; }
	go run ./cmd/seed

migrate-down: ## Rollback one migration
	@[ -f .env ] || { echo "ERROR: .env not found. Run: cp .env.example .env"; exit 1; }
	@command -v migrate >/dev/null 2>&1 || { echo "ERROR: migrate CLI not installed: go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest"; exit 1; }
	@DATABASE_URL=$$(grep -E '^DATABASE_URL=' .env | cut -d= -f2-) && \
		migrate -path migrations -database "$$DATABASE_URL" down 1

migrate-create: ## Create a migration: make migrate-create NAME=add_users
	@[ -n "$(NAME)" ] || { echo "ERROR: NAME is required. Usage: make migrate-create NAME=add_users"; exit 1; }
	@command -v migrate >/dev/null 2>&1 || { echo "ERROR: migrate CLI not installed: go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest"; exit 1; }
	migrate create -ext sql -dir migrations -seq $(NAME)

sqlc: ## Generate Go code from SQL queries
	@command -v sqlc >/dev/null 2>&1 || { echo "ERROR: sqlc CLI not installed: go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest"; exit 1; }
	sqlc generate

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
	go test -tags=integration ./tests/integration/... ./internal/repository/postgres/... ./internal/dbsetup/... ./internal/export/...

# -----------------------------------------------------------------------------
# Linting / formatting
# -----------------------------------------------------------------------------
# golangci-lint v2 `run` enforces BOTH linters and formatters (gofmt/goimports)
# per .golangci.yml, so `lint` covers format-check too. `fmt` is the auto-fixer.
# CI pins v2.12.2 via the golangci-lint-action; match it locally.

lint: ## Run golangci-lint (linters + formatters)
	@command -v golangci-lint >/dev/null 2>&1 || { echo "ERROR: golangci-lint not installed. CI uses v2.12.2: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2"; exit 1; }
	golangci-lint run --timeout=5m

fmt: ## Auto-format Go code (golangci-lint fmt)
	@command -v golangci-lint >/dev/null 2>&1 || { echo "ERROR: golangci-lint not installed. CI uses v2.12.2: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2"; exit 1; }
	golangci-lint fmt

# -----------------------------------------------------------------------------
# Build
# -----------------------------------------------------------------------------

build-api: ## Build the API server binary to bin/api
	go build -o bin/api cmd/api/main.go

build-worker: ## Build the worker binary to bin/worker
	go build -o bin/worker cmd/worker/main.go

# -----------------------------------------------------------------------------
# CI gate (local mirror)
# -----------------------------------------------------------------------------
# `ci` mirrors the test + build steps CI runs for the API (CI invokes go
# directly). Lint is excluded so `make ci` (root) can run it once via `lint-api`;
# CI lints separately via the golangci-lint-action. Keep in sync with
# .github/workflows/ci.yml.

ci: test build-api build-worker ## Run the CI gate (test + build)

# -----------------------------------------------------------------------------
# Cleanup
# -----------------------------------------------------------------------------

clean: ## Remove build artifacts
	rm -rf bin/

# -----------------------------------------------------------------------------
# Help
# -----------------------------------------------------------------------------

help: ## Display this help screen
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'
