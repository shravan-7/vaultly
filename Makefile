# Vaultly - Makefile
# https://github.com/shravan-7/vaultly

.PHONY: dev dev-infra dev-api dev-worker dev-web
.PHONY: migrate-up migrate-down migrate-create sqlc
.PHONY: test test-int lint type-check
.PHONY: build-api build-worker clean
.PHONY: prod-up prod-down

# -----------------------------------------------------------------------------
# Development
# -----------------------------------------------------------------------------

# Start only infrastructure (Postgres + Redis)
dev-infra: ## Start Postgres and Redis in Docker
	docker compose up -d postgres redis

# Start all services (infrastructure + app processes locally)
dev: dev-infra ## Start infrastructure for local development
	@echo "Infrastructure started. Run 'make dev-api', 'make dev-worker', and 'make dev-web' in separate terminals."

dev-api: ## Run API server locally (requires .env in apps/api)
	cd apps/api && go run cmd/api/main.go

dev-worker: ## Run worker locally (requires .env in apps/api)
	cd apps/api && go run cmd/worker/main.go

dev-web: ## Run Next.js dev server locally (requires .env.local in apps/web)
	cd apps/web && npm run dev

# -----------------------------------------------------------------------------
# Production (Docker)
# -----------------------------------------------------------------------------

prod-up: ## Start all services in Docker (production mode)
	docker compose -f docker-compose.prod.yml up -d --build

prod-down: ## Stop all production services
	docker compose -f docker-compose.prod.yml down

prod-logs: ## View production logs
	docker compose -f docker-compose.prod.yml logs -f

# -----------------------------------------------------------------------------
# Database
# -----------------------------------------------------------------------------

migrate-up: ## Run all pending migrations
	cd apps/api && migrate -path migrations -database $$DATABASE_URL up

migrate-down: ## Rollback one migration
	cd apps/api && migrate -path migrations -database $$DATABASE_URL down 1

migrate-create: ## Create a new migration (usage: make migrate-create name=add_users)
	cd apps/api && migrate create -ext sql -dir migrations -seq $(name)

sqlc: ## Generate Go code from SQL queries
	cd apps/api && sqlc generate

# -----------------------------------------------------------------------------
# Testing
# -----------------------------------------------------------------------------

test: ## Run all Go tests
	cd apps/api && go test ./...

test-int: ## Run integration tests
	cd apps/api && go test ./tests/integration/...

lint: ## Run golangci-lint
	cd apps/api && golangci-lint run

type-check: ## Run TypeScript type checking
	cd apps/web && npm run type-check

# -----------------------------------------------------------------------------
# Build
# -----------------------------------------------------------------------------

build-api: ## Build API server binary
	cd apps/api && go build -o bin/api cmd/api/main.go

build-worker: ## Build worker binary
	cd apps/api && go build -o bin/worker cmd/worker/main.go

clean: ## Remove build artifacts
	cd apps/api && rm -rf bin/
	cd apps/web && rm -rf .next/

# -----------------------------------------------------------------------------
# Help
# -----------------------------------------------------------------------------

help: ## Display this help screen
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'
