//go:build integration

package integration

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

type auditPage struct {
	Data []dto.AuditLogResponse `json:"data"`
	Meta dto.CursorMeta         `json:"meta"`
}

func (e secretEnv) auditLog(t *testing.T, query string) auditPage {
	t.Helper()
	res := app.do(t, http.MethodGet, "/api/v1/audit-logs"+query, nil, withBearer(e.token), withWorkspace(e.ws))
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var page auditPage
	require.NoError(t, json.Unmarshal(res.body, &page))
	return page
}

func withUserAgent(ua string) requestOpt {
	return func(r *http.Request) { r.Header.Set("User-Agent", ua) }
}

// Slice 1.7: every vault and secret operation is in the log with actor,
// resource, IP and user agent, and never a value.
func TestAudit_RecordsOperations(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	res := app.do(t, http.MethodPost, e.path(""), map[string]any{
		"type": "password", "label": "Admin", "fields": map[string]string{"password": "pw-audit-secret"},
	}, withBearer(e.token), withWorkspace(e.ws), withUserAgent("audit-test/1.0"))
	require.Equal(t, http.StatusCreated, res.statusCode)
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	e.reveal(t, s.ID)
	res = e.do(t, http.MethodDelete, "/"+s.ID, nil)
	require.Equal(t, http.StatusOK, res.statusCode)

	page := e.auditLog(t, "")
	actions := make([]string, len(page.Data))
	for i, entry := range page.Data {
		actions[i] = entry.Action
		assert.NotContains(t, string(entry.Metadata), "pw-audit-secret")
	}
	assert.Equal(t, []string{"secret.deleted", "secret.viewed", "secret.created", "vault.created", "workspace.created"}, actions, "newest first")

	created := page.Data[2]
	assert.Contains(t, created.ActorEmail, "@")
	require.NotNil(t, created.ActorID)
	require.NotNil(t, created.ResourceID)
	assert.Equal(t, s.ID, *created.ResourceID)
	assert.Equal(t, "Admin", created.ResourceLabel)
	assert.Equal(t, "127.0.0.1", created.IPAddress)
	assert.Equal(t, "audit-test/1.0", created.UserAgent)
	assert.JSONEq(t, `{"type":"password","version":1,"vaultId":"`+e.vault+`"}`, string(created.Metadata))
}

// Cursor pagination walks the whole log without gaps or repeats, and the
// filters narrow it.
func TestAudit_PaginationAndFilters(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t) // workspace.created, vault.created
	s := e.create(t, map[string]any{"type": "password", "label": "A", "fields": map[string]string{"password": "p"}})
	for range 4 {
		e.reveal(t, s.ID)
	}
	// 2 + 1 created + 4 viewed = 7 entries.

	seen := map[string]bool{}
	cursor, pages := "", 0
	for {
		q := "?limit=3"
		if cursor != "" {
			q += "&cursor=" + url.QueryEscape(cursor)
		}
		page := e.auditLog(t, q)
		pages++
		assert.Equal(t, 3, page.Meta.Limit)
		for _, entry := range page.Data {
			assert.False(t, seen[entry.ID], "no entry twice")
			seen[entry.ID] = true
		}
		if !page.Meta.HasMore {
			break
		}
		cursor = page.Meta.NextCursor
	}
	assert.Len(t, seen, 7)
	assert.Equal(t, 3, pages)

	assert.Len(t, e.auditLog(t, "?action=secret.viewed").Data, 4)
	assert.Len(t, e.auditLog(t, "?resource_type=vault").Data, 1)
	assert.Len(t, e.auditLog(t, "?resource_id="+s.ID).Data, 5)
	all := e.auditLog(t, "")
	actor := *all.Data[0].ActorID
	assert.Len(t, e.auditLog(t, "?actor_id="+actor).Data, 7)
	assert.Empty(t, e.auditLog(t, "?actor_id="+uuid.NewString()).Data)
	future := url.QueryEscape(time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	past := url.QueryEscape(time.Now().Add(-time.Hour).UTC().Format(time.RFC3339))
	assert.Empty(t, e.auditLog(t, "?from="+future).Data)
	assert.Len(t, e.auditLog(t, "?from="+past+"&to="+future).Data, 7)

	res := app.do(t, http.MethodGet, "/api/v1/audit-logs?cursor=garbage", nil, withBearer(e.token), withWorkspace(e.ws))
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
	res = app.do(t, http.MethodGet, "/api/v1/audit-logs?from=yesterday", nil, withBearer(e.token), withWorkspace(e.ws))
	assert.Equal(t, http.StatusBadRequest, res.statusCode)

	res = app.do(t, http.MethodGet, "/api/v1/audit-logs/actors", nil, withBearer(e.token), withWorkspace(e.ws))
	require.Equal(t, http.StatusOK, res.statusCode)
	var actors []dto.AuditActorResponse
	decodeData(t, res.body, &actors)
	require.Len(t, actors, 1)
	assert.Equal(t, actor, actors[0].ID)
}

// Another workspace's log is out of reach.
func TestAudit_Isolation(t *testing.T) {
	app.resetTables(t)
	alice := newSecretEnv(t)
	bob := newSecretEnv(t)

	res := app.do(t, http.MethodGet, "/api/v1/audit-logs", nil, withBearer(bob.token), withWorkspace(alice.ws))
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	for _, entry := range bob.auditLog(t, "").Data {
		assert.NotEqual(t, alice.vault, *entry.ResourceID)
	}
}

// The database refuses to change or remove history, for any role, except the
// FK's own actor_id → NULL and the explicit purge door.
func TestAudit_AppendOnlyIsEnforcedByTheDatabase(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	ctx := t.Context()

	_, err := app.pool.Exec(ctx, `UPDATE audit_logs SET action = 'tampered'`)
	require.ErrorContains(t, err, "append-only")
	_, err = app.pool.Exec(ctx, `UPDATE audit_logs SET actor_email = 'someone-else@example.com'`)
	require.ErrorContains(t, err, "append-only")
	_, err = app.pool.Exec(ctx, `DELETE FROM audit_logs`)
	require.ErrorContains(t, err, "append-only")
	// CASCADE, or the webhook deliveries' foreign key refuses it first.
	_, err = app.pool.Exec(ctx, `TRUNCATE audit_logs CASCADE`)
	require.ErrorContains(t, err, "append-only")
	assert.Len(t, e.auditLog(t, "").Data, 2, "nothing was changed")

	// The one update the trigger lets through is the users FK's own
	// ON DELETE SET NULL: actor_id → NULL, nothing else, and only as that
	// referential action. The same update issued directly is refused.
	var userID string
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT actor_id FROM audit_logs LIMIT 1`).Scan(&userID))
	_, err = app.pool.Exec(ctx, `UPDATE audit_logs SET actor_id = NULL WHERE actor_id = $1`, userID)
	require.ErrorContains(t, err, "append-only", "a direct update of the FK's shape is still refused")

	// A user with no workspace of their own (so they can be hard-deleted)
	// who appears as an actor in this workspace's log.
	var leaverID string
	require.NoError(t, app.pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ('leaver@example.com') RETURNING id`).Scan(&leaverID))
	_, err = app.pool.Exec(ctx, `INSERT INTO audit_logs (workspace_id, actor_id, actor_email, action, resource_type)
		VALUES ($1, $2, 'leaver@example.com', 'vault.created', 'vault')`, e.ws, leaverID)
	require.NoError(t, err)
	_, err = app.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, leaverID)
	require.NoError(t, err, "deleting a user isn't blocked by their history")
	var actorNull bool
	require.NoError(t, app.pool.QueryRow(ctx,
		`SELECT actor_id IS NULL FROM audit_logs WHERE actor_email = 'leaver@example.com'`).Scan(&actorNull))
	assert.True(t, actorNull, "the FK nulled the actor; the email snapshot survives")
}

// The purge door opens only for the table's owner: another role that holds
// DELETE can't purge history by setting the flag.
func TestAudit_PurgeDoorIsOwnerOnly(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	ctx := t.Context()
	before := len(e.auditLog(t, "").Data)
	require.Positive(t, before)

	conn, err := app.pool.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()
	_, err = conn.Exec(ctx, `DO $$ BEGIN
		IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'audit_door_test') THEN
			CREATE ROLE audit_door_test NOLOGIN;
		END IF; END $$`)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `GRANT SELECT, DELETE ON audit_logs TO audit_door_test`)
	require.NoError(t, err)

	tx, err := conn.Begin(ctx)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `SET LOCAL ROLE audit_door_test`)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `SET LOCAL vaultly.audit_purge = 'on'`)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `DELETE FROM audit_logs`)
	require.ErrorContains(t, err, "append-only", "the flag alone doesn't open the door")
	require.NoError(t, tx.Rollback(ctx))
	assert.Len(t, e.auditLog(t, "").Data, before, "nothing was removed")
}

func TestAudit_ExportCSV(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	e.create(t, map[string]any{"type": "password", "label": "=HYPERLINK(\"http://evil\")", "fields": map[string]string{"password": "p"}})

	app.reverify(t, e.token)
	res := app.do(t, http.MethodGet, "/api/v1/audit-logs/export?action=secret.created", nil, withBearer(e.token), withWorkspace(e.ws))
	require.Equal(t, http.StatusOK, res.statusCode)
	assert.Equal(t, "text/csv; charset=utf-8", res.header.Get("Content-Type"))
	assert.Contains(t, res.header.Get("Content-Disposition"), "attachment")
	records, err := csv.NewReader(strings.NewReader(string(res.body))).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 2, "header + one filtered row")
	assert.Equal(t, "action", records[0][2])
	assert.Equal(t, "secret.created", records[1][2])
	assert.True(t, strings.HasPrefix(records[1][5], "'="), "formula cells are defused: %q", records[1][5])
}
