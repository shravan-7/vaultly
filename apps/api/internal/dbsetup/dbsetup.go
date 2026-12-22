// Package dbsetup prepares a database for Vaultly as its owner: it applies
// the migrations and the app role's grants, and sets the app role's password
// (ADR-039). The migrate command (cmd/migrate) runs it before the API and
// worker start; they connect as the app role, never as the owner.
package dbsetup

import (
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // the pgx5:// driver
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"

	"github.com/shravan-7/vaultly/migrations"
	dbscripts "github.com/shravan-7/vaultly/scripts/db"
)

// AppRole is the role the API and worker connect as.
const AppRole = "vaultly_app"

// MinPasswordLength is the shortest app role password accepted.
const MinPasswordLength = 16

// scramIterations matches Postgres's default (scram_iterations).
const scramIterations = 4096

var (
	// ErrRunAsAppRole means the setup was given the app role's credentials:
	// only the owner may change the schema.
	ErrRunAsAppRole = errors.New("migrations must run as the database owner, not " + AppRole)
	// ErrWeakPassword means the app role password is too short or uses
	// characters that don't fit in a connection URL.
	ErrWeakPassword = fmt.Errorf("the %s password must be at least %d characters of A-Z, a-z, 0-9, '-', '_', '.' or '~'",
		AppRole, MinPasswordLength)
	// ErrSharedPassword means the app role would share the owner's password.
	ErrSharedPassword = errors.New("the " + AppRole + " password must differ from the owner's")
	// ErrDirty means an earlier migration failed half way and needs a person.
	ErrDirty = errors.New("the database is marked dirty by a failed migration")
)

// Migrate applies every pending migration to the database at databaseURL (a
// postgres:// URL with the owner's credentials) and returns the version it
// ends at. It shares the schema_migrations table with the golang-migrate CLI
// (`make migrate-up`), and takes its advisory lock, so two runs can't race.
func Migrate(databaseURL string) (uint, error) {
	return withMigrator(databaseURL, (*migrate.Migrate).Up)
}

// MigrateTo is Migrate up to version and no further, for restoring a backup
// from an older release. There's no way down.
func MigrateTo(databaseURL string, version uint) error {
	_, err := withMigrator(databaseURL, func(m *migrate.Migrate) error { return m.Migrate(version) })
	return err
}

// LatestVersion is the newest migration this binary holds.
func LatestVersion() (uint, error) {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return 0, fmt.Errorf("read embedded migrations: %w", err)
	}
	defer src.Close() //nolint:errcheck // embedded: nothing to close
	version, err := src.First()
	for err == nil {
		var next uint
		if next, err = src.Next(version); err == nil {
			version = next
		}
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return 0, fmt.Errorf("read embedded migrations: %w", err)
	}
	return version, nil
}

// withMigrator runs step and returns the version the database is then at.
func withMigrator(databaseURL string, step func(*migrate.Migrate) error) (uint, error) {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return 0, fmt.Errorf("read embedded migrations: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, pgx5URL(databaseURL))
	if err != nil {
		return 0, fmt.Errorf("open database: %w", err)
	}
	defer m.Close() //nolint:errcheck // the result is already decided

	if err = step(m); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		var dirty migrate.ErrDirty
		if errors.As(err, &dirty) {
			return 0, fmt.Errorf("%w (version %d): fix it by hand, then `migrate force`", ErrDirty, dirty.Version)
		}
		return 0, fmt.Errorf("apply migrations: %w", err)
	}
	version, _, err := m.Version()
	if err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	return version, nil
}

// pgx5URL points golang-migrate at its pgx v5 driver.
func pgx5URL(databaseURL string) string {
	for _, scheme := range []string{"postgres://", "postgresql://"} {
		if rest, ok := strings.CutPrefix(databaseURL, scheme); ok {
			return "pgx5://" + rest
		}
	}
	return databaseURL
}

// CheckOwner refuses a connection made as the app role.
func CheckOwner(ctx context.Context, conn *pgx.Conn) error {
	var user string
	if err := conn.QueryRow(ctx, `SELECT session_user`).Scan(&user); err != nil {
		return fmt.Errorf("read session user: %w", err)
	}
	if user == AppRole {
		return ErrRunAsAppRole
	}
	return nil
}

// ValidatePassword checks the app role password: long enough, URL-safe so it
// fits in DATABASE_URL unescaped, and not the owner's.
func ValidatePassword(password, ownerPassword string) error {
	if len(password) < MinPasswordLength {
		return ErrWeakPassword
	}
	for _, r := range password {
		if !isURLSafe(r) {
			return ErrWeakPassword
		}
	}
	if hmac.Equal([]byte(password), []byte(ownerPassword)) {
		return ErrSharedPassword
	}
	return nil
}

// isURLSafe reports whether r is an RFC 3986 unreserved character.
func isURLSafe(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') ||
		r == '-' || r == '_' || r == '.' || r == '~'
}

// SetupAppRole creates the app role if it's missing, applies its grants
// (scripts/db/app-role.sql) and sets its password. Run it as the owner after
// Migrate. The password is sent as a SCRAM-SHA-256 verifier, so the plain
// text never reaches the server or its logs. Idempotent.
func SetupAppRole(ctx context.Context, conn *pgx.Conn, password string) error {
	if err := CheckOwner(ctx, conn); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, dbscripts.AppRole); err != nil {
		return fmt.Errorf("apply app role grants: %w", err)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("salt: %w", err)
	}
	verifier, err := ScramVerifier(password, salt, scramIterations)
	if err != nil {
		return err
	}
	// The verifier is base64, digits, '$' and ':', so it can't break out of
	// the literal; ALTER ROLE takes no bind parameters.
	if _, err = conn.Exec(ctx, "ALTER ROLE "+AppRole+" WITH LOGIN PASSWORD '"+verifier+"'"); err != nil {
		return fmt.Errorf("set %s password: %w", AppRole, err)
	}
	return nil
}

// ScramVerifier returns the SCRAM-SHA-256 verifier Postgres stores for
// password (RFC 5802, RFC 7677), as `\password` in psql computes it. The
// password must be ASCII, where SASLprep changes nothing.
func ScramVerifier(password string, salt []byte, iterations int) (string, error) {
	salted, err := pbkdf2.Key(sha256.New, password, salt, iterations, sha256.Size)
	if err != nil {
		return "", fmt.Errorf("derive key: %w", err)
	}
	clientKey := hmacSHA256(salted, "Client Key")
	storedKey := sha256.Sum256(clientKey)
	serverKey := hmacSHA256(salted, "Server Key")
	b64 := base64.StdEncoding.EncodeToString
	return fmt.Sprintf("SCRAM-SHA-256$%d:%s$%s:%s", iterations, b64(salt), b64(storedKey[:]), b64(serverKey)), nil
}

func hmacSHA256(key []byte, msg string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(msg))
	return h.Sum(nil)
}
