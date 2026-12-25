# Domain Documentation

## Layout

This repository uses a **multi-context** layout. Domain documentation is organized per service:

- `CONTEXT-MAP.md` (root) — Index of all contexts
- `apps/api/CONTEXT.md` — API service domain language
- `apps/web/CONTEXT.md` — Web service domain language

## ADRs

Architectural Decision Records are tracked in `docs/adr/`. Each ADR is a separate markdown file with sequential numbering:

- `docs/adr/001-sqlc-over-gorm.md`
- `docs/adr/002-secret-encryption-single-blob.md`
- `docs/adr/003-worker-shared-codebase.md`
- `docs/adr/004-nextjs-15-over-vite.md` (superseded by 104)
- `docs/adr/005-free-plan-no-credit-card.md`
- `docs/adr/006-share-link-no-account-required.md`
- `docs/adr/007-plan-limit-materialized-view.md`
- `docs/adr/008-jwt-rs256.md`
- `docs/adr/009-router-gin-over-chi.md`
- `docs/adr/010-encryption-aes-256-gcm.md`

**Note:** ADRs are numbered sequentially (001, 002, etc.) for easy reference and ordering.

## When reading domain docs

Skills should read `CONTEXT-MAP.md` first to identify which contexts are relevant, then read the specific `CONTEXT.md` files for those services.
