# The versions of the Go tools the Makefiles run, each in one place. `go run`
# fetches and builds a tool the first time and keeps it, so nothing needs
# installing. Included by apps/api/Makefile and apps/cli/Makefile.

# CI's version, on the Go of the module's go.mod, as in CI: golangci-lint can't
# read the packages of a Go newer than itself.
GOLANGCI_VERSION := $(shell sed -nE 's/^ *version: (v2[0-9.]+)$$/\1/p' ../../.github/workflows/ci.yml | head -1)
GOLANGCI := GOTOOLCHAIN=go$(shell sed -n 's/^go //p' go.mod) go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)

# What internal/database/sqlc was generated with; every file there names it.
SQLC := go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
