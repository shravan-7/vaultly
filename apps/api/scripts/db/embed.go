// Package db embeds the database scripts that ship with the binaries, so the
// migrate command (cmd/migrate) can apply them without the repository.
package db

import _ "embed"

// AppRole is app-role.sql: the least-privilege role the API and worker
// connect as (ADR-039). Idempotent.
//
//go:embed app-role.sql
var AppRole string
