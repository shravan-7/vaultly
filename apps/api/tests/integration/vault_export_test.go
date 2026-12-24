//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/export"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// exportMail keeps the export emails the worker would send.
type exportMail struct {
	mu        sync.Mutex
	ready     []service.ExportReadyEmail
	passwords []service.ExportPasswordEmail
	failed    []service.ExportFailedEmail
}

func (m *exportMail) SendExportReadyEmail(_ context.Context, e *service.ExportReadyEmail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ready = append(m.ready, *e)
	return nil
}

func (m *exportMail) SendExportPasswordEmail(_ context.Context, e *service.ExportPasswordEmail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.passwords = append(m.passwords, *e)
	return nil
}

func (m *exportMail) SendExportFailedEmail(_ context.Context, e *service.ExportFailedEmail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failed = append(m.failed, *e)
	return nil
}

// exportWorker is the worker's side of exports, over the harness's
// database, key ring and export files.
func exportWorker(mail *exportMail) *service.VaultExportService {
	db := &database.Pool{Pool: app.pool}
	return service.NewVaultExportService(&service.VaultExportDeps{
		Store: postgres.NewVaultExportStore(db), Storage: app.exportFiles, Cipher: app.cipher, Keys: app.cipher,
		Audit: postgres.NewAuditStore(db), Tx: postgres.NewTransactor(db),
		Mailer: mail, WebURL: "http://localhost:3000", Log: zap.NewNop(),
	})
}

// requestExport asks for an export as e's owner, after re-verifying.
func (e secretEnv) requestExport(t *testing.T, format string) dto.VaultExportResponse {
	t.Helper()
	res := app.do(t, http.MethodPost, "/api/v1/vaults/"+e.vault+"/exports", map[string]string{"format": format},
		withBearer(e.token), withWorkspace(e.ws))
	require.Equalf(t, http.StatusAccepted, res.statusCode, "%s", res.body)
	var out dto.VaultExportResponse
	decodeData(t, res.body, &out)
	return out
}

func (e secretEnv) exportLink(t *testing.T, id string) (dto.VaultExportLinkResponse, response) {
	t.Helper()
	res := app.do(t, http.MethodPost, "/api/v1/vaults/"+e.vault+"/exports/"+id+"/link", nil,
		withBearer(e.token), withWorkspace(e.ws))
	var out dto.VaultExportLinkResponse
	if res.statusCode == http.StatusOK {
		decodeData(t, res.body, &out)
	}
	return out, res
}

func (e secretEnv) fillVault(t *testing.T) {
	t.Helper()
	for _, s := range []map[string]any{
		{"type": "api_key", "label": "Stripe live", "fields": map[string]string{"key": "sk_live_export"}},
		{"type": "env_file", "label": "Prod env", "fields": map[string]string{"content": "DB_URL=postgres://x\nDEBUG=0\n"}},
		{"type": "password", "label": "Admin", "fields": map[string]string{"password": "hunter2-export"}},
		{"type": "ssh_key", "label": "Deploy", "fields": map[string]string{"privateKey": "-----BEGIN KEY-----"}},
	} {
		e.create(t, s)
	}
	trashed := e.create(t, map[string]any{"type": "api_key", "label": "Old", "fields": map[string]string{"key": "sk_trashed"}})
	res := e.do(t, http.MethodDelete, "/"+trashed.ID, nil)
	require.Equal(t, http.StatusOK, res.statusCode)
}

// Slice 6.6 end to end, encrypted ZIP: asked for after re-verifying and
// audited; built by the worker; the link email and the password email are
// separate; the signed link downloads a ZIP that opens with the password
// and holds every secret not in the trash.
func TestVaultExport_EncryptedZip(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	e.fillVault(t)

	// Re-verification first, like the CSV exports.
	res := app.do(t, http.MethodPost, "/api/v1/vaults/"+e.vault+"/exports", map[string]string{"format": "zip"},
		withBearer(e.token), withWorkspace(e.ws))
	require.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "reverification_required")
	app.reverify(t, e.token)

	created := e.requestExport(t, "zip")
	assert.Equal(t, "pending", created.Status)
	queued, ok := app.exportQueue.last()
	require.True(t, ok)
	assert.Equal(t, created.ID, queued.String(), "queued for the worker")

	// One at a time.
	res = app.do(t, http.MethodPost, "/api/v1/vaults/"+e.vault+"/exports", map[string]string{"format": "env"},
		withBearer(e.token), withWorkspace(e.ws))
	require.Equal(t, http.StatusConflict, res.statusCode)
	requireErrorCode(t, res.body, "export_in_progress")

	_, res = e.exportLink(t, created.ID)
	require.Equal(t, http.StatusConflict, res.statusCode, "not ready yet")

	var action, format string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT action, metadata->>'format' FROM audit_logs WHERE resource_id = $1 AND action = 'vault.exported'`, e.vault).
		Scan(&action, &format))
	assert.Equal(t, "zip", format)

	mail := &exportMail{}
	worker := exportWorker(mail)
	require.NoError(t, worker.Build(t.Context(), queued))
	require.NoError(t, worker.Build(t.Context(), queued), "a retried task changes nothing")
	require.Len(t, mail.ready, 1)
	require.Len(t, mail.passwords, 1, "the password comes in its own email")
	assert.Contains(t, mail.ready[0].Link, "/vaults/"+e.vault+"/exports/"+created.ID+"?workspace="+e.ws)
	assert.NotContains(t, mail.ready[0].Link, mail.passwords[0].Password)
	password := mail.passwords[0].Password

	link, res := e.exportLink(t, created.ID)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	require.NotNil(t, link.Path, "local storage: the API serves it")
	assert.Nil(t, link.URL)
	assert.Equal(t, "no-store", res.header.Get("Cache-Control"))

	file := app.do(t, http.MethodGet, "/api/v1"+*link.Path, nil) // no credentials: the signature is the key
	require.Equalf(t, http.StatusOK, file.statusCode, "%s", file.body)
	assert.Contains(t, file.header.Get("Content-Disposition"), "attachment")
	assert.Contains(t, file.header.Get("Content-Disposition"), ".zip")
	assert.Equal(t, "no-store", file.header.Get("Cache-Control"))
	assert.NotContains(t, string(file.body), "sk_live_export")

	files, err := export.ReadEncryptedZip(file.body, password)
	require.NoError(t, err)
	var doc export.Document
	require.NoError(t, json.Unmarshal(files["secrets.json"], &doc))
	labels := map[string]map[string]string{}
	for _, s := range doc.Secrets {
		labels[s.Label] = s.Fields
	}
	assert.Len(t, labels, 4, "everything but the trash")
	assert.Equal(t, "sk_live_export", labels["Stripe live"]["key"])
	assert.Equal(t, "hunter2-export", labels["Admin"]["password"])
	assert.NotContains(t, labels, "Old")
	assert.Contains(t, string(files[".env"]), "STRIPE_LIVE=sk_live_export")
	_, err = export.ReadEncryptedZip(file.body, "not the password")
	require.ErrorIs(t, err, export.ErrWrongPassword)

	// A tampered link is refused.
	tampered := strings.Replace(*link.Path, "sig=", "sig=x", 1)
	res = app.do(t, http.MethodGet, "/api/v1"+tampered, nil)
	assert.Equal(t, http.StatusGone, res.statusCode)
	requireErrorCode(t, res.body, "export_link_invalid")

	// The list shows it ready.
	res = app.do(t, http.MethodGet, "/api/v1/vaults/"+e.vault+"/exports", nil, withBearer(e.token), withWorkspace(e.ws))
	require.Equal(t, http.StatusOK, res.statusCode)
	var list []dto.VaultExportResponse
	decodeData(t, res.body, &list)
	require.Len(t, list, 1)
	assert.Equal(t, "ready", list[0].Status)
	require.NotNil(t, list[0].SecretCount)
	assert.Equal(t, 4, *list[0].SecretCount)
}

// The .env export: API keys and environment files only.
func TestVaultExport_Env(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	e.fillVault(t)
	app.reverify(t, e.token)
	created := e.requestExport(t, "env")
	mail := &exportMail{}
	id := uuid.MustParse(created.ID)
	require.NoError(t, exportWorker(mail).Build(t.Context(), id))
	assert.Len(t, mail.ready, 1)
	assert.Empty(t, mail.passwords, "a .env file has no password")

	link, res := e.exportLink(t, created.ID)
	require.Equal(t, http.StatusOK, res.statusCode)
	file := app.do(t, http.MethodGet, "/api/v1"+*link.Path, nil)
	require.Equal(t, http.StatusOK, file.statusCode)
	env := string(file.body)
	assert.Contains(t, env, "STRIPE_LIVE=sk_live_export")
	assert.Contains(t, env, "DB_URL=postgres://x")
	assert.NotContains(t, env, "hunter2-export", "passwords aren't in a .env export")
	assert.NotContains(t, env, "BEGIN KEY")
	assert.NotContains(t, env, "sk_trashed")
}

// Who may export: the reveal permission and access to the vault. Only the
// requester gets links to their export.
func TestVaultExport_Permissions(t *testing.T) {
	e := newPermEnv(t)
	path := "/vaults/" + e.vault + "/exports"
	res := e.as(t, "viewer", http.MethodPost, path, map[string]string{"format": "zip"})
	assert.Equal(t, http.StatusForbidden, res.statusCode, "a viewer can't reveal, so can't export")
	res = e.as(t, "member", http.MethodPost, path, map[string]string{"format": "zip"})
	require.Equalf(t, http.StatusAccepted, res.statusCode, "%s", res.body)
	var mine dto.VaultExportResponse
	decodeData(t, res.body, &mine)
	require.NoError(t, exportWorker(&exportMail{}).Build(t.Context(), uuid.MustParse(mine.ID)))

	res = e.as(t, "owner", http.MethodPost, path+"/"+mine.ID+"/link", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode, "not even the owner gets a link to someone else's export")
	res = e.as(t, "member", http.MethodPost, path+"/"+mine.ID+"/link", nil)
	assert.Equal(t, http.StatusOK, res.statusCode)
	res = e.as(t, "owner", http.MethodGet, path, nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	var ownersList []dto.VaultExportResponse
	decodeData(t, res.body, &ownersList)
	assert.Empty(t, ownersList, "each person sees their own exports")

	res = e.as(t, "member", http.MethodPost, path, map[string]string{"format": "pdf"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
}

// Exports are deleted with their files after 7 days, and a build the worker
// gives up on is marked failed and the requester told.
func TestVaultExport_PurgeAndFailure(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	e.fillVault(t)
	app.reverify(t, e.token)
	created := e.requestExport(t, "zip")
	id := uuid.MustParse(created.ID)
	mail := &exportMail{}
	worker := exportWorker(mail)
	require.NoError(t, worker.Build(t.Context(), id))
	var key string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT storage_key FROM vault_exports WHERE id = $1`, id).Scan(&key))
	f, err := app.exportFiles.Open(key)
	require.NoError(t, err)
	_ = f.Close()

	require.NoError(t, worker.PurgeExpired(t.Context()))
	assert.Equal(t, 1, countWhere(t, `SELECT count(*) FROM vault_exports WHERE id = $1`, id), "not due yet")

	_, err = app.pool.Exec(t.Context(), `UPDATE vault_exports SET expires_at = now() - interval '1 minute' WHERE id = $1`, id)
	require.NoError(t, err)
	require.NoError(t, worker.PurgeExpired(t.Context()))
	assert.Zero(t, countWhere(t, `SELECT count(*) FROM vault_exports WHERE id = $1`, id))
	_, err = app.exportFiles.Open(key)
	require.Error(t, err, "the file is gone too")
	_, res := e.exportLink(t, created.ID)
	assert.Equal(t, http.StatusNotFound, res.statusCode)

	// A build that failed for good.
	again := e.requestExport(t, "env")
	againID := uuid.MustParse(again.ID)
	require.NoError(t, worker.Fail(t.Context(), againID))
	require.Len(t, mail.failed, 1)
	var status string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT status FROM vault_exports WHERE id = $1`, againID).Scan(&status))
	assert.Equal(t, "failed", status)
	require.NoError(t, worker.Build(t.Context(), againID), "a failed export isn't built")
	_ = e.requestExport(t, "env") // and a new one can be asked for
}

// failingPasswordMail fails to queue the password email, as when Redis is
// down mid-build.
type failingPasswordMail struct{ exportMail }

func (m *failingPasswordMail) SendExportPasswordEmail(context.Context, *service.ExportPasswordEmail) error {
	return errors.New("redis down")
}

// A ready export whose emails can't be queued is undone: the ZIP's password
// lives only in its email, and a retry wouldn't resend it. The export is
// failed, its file deleted, the requester told, and a new one can be asked
// for. A pending export whose build was lost stops blocking after 30
// minutes.
func TestVaultExport_EmailFailureAndStalePending(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	e.fillVault(t)
	app.reverify(t, e.token)
	created := e.requestExport(t, "zip")
	id := uuid.MustParse(created.ID)

	mail := &failingPasswordMail{}
	db := &database.Pool{Pool: app.pool}
	worker := service.NewVaultExportService(&service.VaultExportDeps{
		Store: postgres.NewVaultExportStore(db), Storage: app.exportFiles, Cipher: app.cipher, Keys: app.cipher,
		Audit: postgres.NewAuditStore(db), Tx: postgres.NewTransactor(db),
		Mailer: mail, WebURL: "http://localhost:3000", Log: zap.NewNop(),
	})
	require.NoError(t, worker.Build(t.Context(), id), "handled: no retry would help")
	var status string
	var key *string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT status, storage_key FROM vault_exports WHERE id = $1`, id).Scan(&status, &key))
	assert.Equal(t, "failed", status)
	assert.Nil(t, key)
	_, err := app.exportFiles.Open(export.Key(created.ID, "zip"))
	require.Error(t, err, "the unopenable file is gone")
	assert.Len(t, mail.failed, 1, "the requester is told")
	_, res := e.exportLink(t, created.ID)
	assert.Equal(t, http.StatusConflict, res.statusCode)

	// A pending export whose task was lost.
	stuck := e.requestExport(t, "env")
	res = app.do(t, http.MethodPost, "/api/v1/vaults/"+e.vault+"/exports", map[string]string{"format": "env"},
		withBearer(e.token), withWorkspace(e.ws))
	require.Equal(t, http.StatusConflict, res.statusCode, "still in progress")
	_, err = app.pool.Exec(t.Context(), `UPDATE vault_exports SET created_at = now() - interval '31 minutes' WHERE id = $1`, stuck.ID)
	require.NoError(t, err)
	fresh := e.requestExport(t, "env")
	assert.NotEqual(t, stuck.ID, fresh.ID)
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT status FROM vault_exports WHERE id = $1`, stuck.ID).Scan(&status))
	assert.Equal(t, "failed", status, "the lost one counts as failed")
}
