// Package migrations embeds the database migration files so tests can apply
// them to a fresh database (e.g. a testcontainers Postgres) without the
// golang-migrate CLI or an extra library dependency.
package migrations

import "embed"

// FS holds the up-migration SQL files (000001_*.up.sql, …), applied in
// filename order.
//
//go:embed *.up.sql
var FS embed.FS
