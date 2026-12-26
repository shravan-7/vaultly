//go:build integration

package integration

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// A custom expiry is accepted from 5 minutes to 30 days ahead, and nothing
// outside that range, nor a preset and a custom time together.
func TestShareOptions_CustomExpiryBounds(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "P", "fields": map[string]string{"password": "p"}})
	at := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }

	for name, body := range map[string]map[string]any{
		"too soon":           {"expiresAt": at(4 * time.Minute)},
		"in the past":        {"expiresAt": at(-time.Hour)},
		"too far":            {"expiresAt": at(30*24*time.Hour + time.Hour)},
		"preset and custom":  {"ttl": "1h", "expiresAt": at(time.Hour)},
		"neither":            {},
		"unknown preset":     {"ttl": "2d"},
		"malformed datetime": {"expiresAt": "tomorrow"},
	} {
		res := e.do(t, http.MethodPost, "/"+s.ID+"/share", body)
		assert.Equalf(t, http.StatusBadRequest, res.statusCode, "%s: %s", name, res.body)
	}

	for name, d := range map[string]time.Duration{
		"just over the minimum": 6 * time.Minute,
		"a week and a bit":      8*24*time.Hour + 3*time.Hour,
		"just under 30 days":    30*24*time.Hour - time.Hour,
	} {
		want := time.Now().Add(d).UTC().Truncate(time.Second)
		link := e.share(t, s.ID, map[string]any{"expiresAt": want.Format(time.RFC3339)})
		got, err := time.Parse(time.RFC3339, link.ExpiresAt)
		require.NoError(t, err)
		assert.WithinDurationf(t, want, got, time.Second, "%s: the link expires when asked", name)
		assert.Equal(t, "active", link.State, name)
	}
	var meta string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT metadata->>'ttl' FROM audit_logs WHERE action = 'share_link.created' ORDER BY created_at DESC LIMIT 1`).Scan(&meta))
	assert.Equal(t, "custom", meta, "the audit log says the expiry was custom")
}

// A link shares the version asked for, not just the current one, and only a
// version of its own secret.
func TestShareOptions_VersionChoice(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "api_key", "label": "Stripe", "fields": map[string]string{"key": "sk_v1"}})
	res := e.do(t, http.MethodPatch, "/"+s.ID, map[string]any{"fields": map[string]string{"key": "sk_v2"}})
	require.Equal(t, http.StatusOK, res.statusCode)
	versions := e.versions(t, s.ID)
	require.Len(t, versions, 2)
	var v1 dto.SecretVersionResponse
	for _, v := range versions {
		if v.VersionNumber == 1 {
			v1 = v
		}
	}

	old := e.share(t, s.ID, map[string]any{"ttl": "1h", "versionId": v1.ID})
	assert.Equal(t, 1, old.VersionNumber)
	current := e.share(t, s.ID, map[string]any{"ttl": "1h"})
	assert.Equal(t, 2, current.VersionNumber, "the current version by default")

	res = publicGet(t, old.Token, "?reveal=true")
	require.Equal(t, http.StatusOK, res.statusCode)
	var opened dto.PublicShareResponse
	decodeData(t, res.body, &opened)
	assert.Equal(t, "sk_v1", opened.Fields["key"], "the older version's values")

	// A version of another secret, of nothing, or a malformed id: refused.
	other := e.create(t, map[string]any{"type": "api_key", "label": "Other", "fields": map[string]string{"key": "other"}})
	foreign := e.versions(t, other.ID)[0].ID
	for name, c := range map[string]struct {
		id   string
		want int
	}{
		"another secret's version": {foreign, http.StatusNotFound},
		"no such version":          {"00000000-0000-4000-8000-000000000000", http.StatusNotFound},
		"not an id":                {"nope", http.StatusBadRequest},
	} {
		res = e.do(t, http.MethodPost, "/"+s.ID+"/share", map[string]any{"ttl": "1h", "versionId": c.id})
		assert.Equalf(t, c.want, res.statusCode, "%s: %s", name, res.body)
	}
	var n int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM share_links WHERE secret_id = $1`, s.ID).Scan(&n))
	assert.Equal(t, 2, n, "no link was made for a bad version")
}

// A link takes at most 700 wrong passwords in its life, then refuses every
// unlock, the right password too. The creator sees it as locked.
func TestShareOptions_LifetimeUnlockCap(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "P", "fields": map[string]string{"password": "p"}})
	link := e.share(t, s.ID, map[string]any{"ttl": "7d", "password": "correct horse"})
	unlock := func(pw string) response {
		return app.do(t, http.MethodPost, "/api/v1/share/unlock", map[string]string{"password": pw}, withShareToken(link.Token))
	}

	_, err := app.pool.Exec(t.Context(), `UPDATE share_links SET failed_unlocks = 698 WHERE id = $1`, link.ID)
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, unlock("wrong one").statusCode) // 699
	assert.Equal(t, http.StatusOK, unlock("correct horse").statusCode, "still under the cap")
	assert.Equal(t, http.StatusUnauthorized, unlock("wrong two").statusCode) // 700

	var failed int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT failed_unlocks FROM share_links WHERE id = $1`, link.ID).Scan(&failed))
	assert.Equal(t, 700, failed)

	res := unlock("correct horse")
	assert.Equal(t, http.StatusGone, res.statusCode, "locked for good, even for the right password")
	requireErrorCode(t, res.body, "share_link_locked")
	res = publicGet(t, link.Token, "")
	assert.Equal(t, http.StatusGone, res.statusCode)
	requireErrorCode(t, res.body, "share_link_locked")
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT failed_unlocks FROM share_links WHERE id = $1`, link.ID).Scan(&failed))
	assert.Equal(t, 700, failed, "a locked link counts no more")

	list := func(status string) []dto.ShareLinkResponse {
		r := app.do(t, http.MethodGet, "/api/v1/share-links?status="+status, nil, withBearer(e.token), withWorkspace(e.ws))
		require.Equalf(t, http.StatusOK, r.statusCode, "%s", r.body)
		var out []dto.ShareLinkResponse
		decodeData(t, r.body, &out)
		return out
	}
	assert.Empty(t, list("active"))
	locked := list("locked")
	require.Len(t, locked, 1)
	assert.Equal(t, "locked", locked[0].State)
}

// Concurrent wrong guesses never push the count past the cap.
func TestShareOptions_LifetimeCapHoldsUnderConcurrency(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "P", "fields": map[string]string{"password": "p"}})
	link := e.share(t, s.ID, map[string]any{"ttl": "7d", "password": "correct horse"})
	_, err := app.pool.Exec(t.Context(), `UPDATE share_links SET failed_unlocks = 695 WHERE id = $1`, link.ID)
	require.NoError(t, err)
	var wg sync.WaitGroup
	codes := make(chan int, 8)
	for range 8 {
		wg.Go(func() {
			req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
				app.server.URL+"/api/v1/share/unlock", strings.NewReader(`{"password":"nope nope"}`))
			if err != nil {
				return
			}
			req.Header.Set("Content-Type", "application/json")
			withShareToken(link.Token)(req)
			if resp, doErr := app.client.Do(req); doErr == nil {
				codes <- resp.StatusCode
				_ = resp.Body.Close()
			}
		})
	}
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for c := range codes {
		counts[c]++
	}
	assert.Equal(t, map[int]int{http.StatusUnauthorized: 5, http.StatusGone: 3}, counts)
	var failed int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT failed_unlocks FROM share_links WHERE id = $1`, link.ID).Scan(&failed))
	assert.Equal(t, 700, failed, "exactly the five guesses left were counted")
}

// The public page names the sharer and the workspace, and nothing else about
// either; a password-protected link keeps both until it is unlocked.
func TestShareOptions_PublicMetadata(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "P", "fields": map[string]string{"password": "p"}})
	open := e.share(t, s.ID, map[string]any{"ttl": "1h"})
	protected := e.share(t, s.ID, map[string]any{"ttl": "1h", "password": "correct horse"})

	var wsName, email string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT name FROM workspaces WHERE id = $1`, e.ws).Scan(&wsName))
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT email FROM users WHERE id = (SELECT created_by FROM share_links WHERE id = $1)`, open.ID).Scan(&email))

	res := publicGet(t, open.Token, "")
	require.Equal(t, http.StatusOK, res.statusCode)
	var meta dto.PublicShareResponse
	decodeData(t, res.body, &meta)
	require.NotNil(t, meta.SharedBy)
	require.NotNil(t, meta.WorkspaceName)
	assert.Equal(t, testFullName, *meta.SharedBy)
	assert.Equal(t, wsName, *meta.WorkspaceName)
	body := string(res.body)
	assert.NotContains(t, body, email, "never the sharer's email")
	for _, field := range []string{"logo", "slug", "owner", "plan"} {
		assert.NotContainsf(t, strings.ToLower(body), field, "nothing else about the workspace: %s", field)
	}
	assert.Equal(t, "no-store", res.header.Get("Cache-Control"))

	// Protected: withheld, locked out of the inspect; shown after unlocking and revealing.
	res = publicGet(t, protected.Token, "")
	require.Equal(t, http.StatusOK, res.statusCode)
	decodeData(t, res.body, &meta)
	assert.Nil(t, meta.SharedBy)
	assert.Nil(t, meta.WorkspaceName)
	assert.NotContains(t, string(res.body), testFullName)
	assert.NotContains(t, string(res.body), wsName)

	un := app.do(t, http.MethodPost, "/api/v1/share/unlock", map[string]string{"password": "correct horse"}, withShareToken(protected.Token))
	require.Equal(t, http.StatusOK, un.statusCode)
	var unlocked dto.UnlockShareResponse
	decodeData(t, un.body, &unlocked)
	res = publicGet(t, protected.Token, "?reveal=true", withUnlock(unlocked.UnlockToken))
	require.Equal(t, http.StatusOK, res.statusCode)
	var opened dto.PublicShareResponse
	decodeData(t, res.body, &opened)
	require.NotNil(t, opened.SharedBy)
	assert.Equal(t, testFullName, *opened.SharedBy)
	assert.Equal(t, wsName, *opened.WorkspaceName)
}

// A locked link serves nothing, even to a recipient who unlocked just before
// it locked. The service refuses it at the lookup, and spending a view
// re-checks the cap itself, for a link that locks between the two.
func TestShareOptions_LockedLinkRefusesAnUnlockedReveal(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "P", "fields": map[string]string{"password": "p"}})
	link := e.share(t, s.ID, map[string]any{"ttl": "7d", "password": "correct horse"})
	un := app.do(t, http.MethodPost, "/api/v1/share/unlock", map[string]string{"password": "correct horse"}, withShareToken(link.Token))
	require.Equal(t, http.StatusOK, un.statusCode)
	var unlocked dto.UnlockShareResponse
	decodeData(t, un.body, &unlocked)
	_, err := app.pool.Exec(t.Context(), `UPDATE share_links SET failed_unlocks = 700 WHERE id = $1`, link.ID)
	require.NoError(t, err)

	res := publicGet(t, link.Token, "?reveal=true", withUnlock(unlocked.UnlockToken))
	assert.Equal(t, http.StatusGone, res.statusCode)
	requireErrorCode(t, res.body, "share_link_locked")

	// The spend itself, past the service's lookup: no row, no view.
	_, err = app.db.ConsumeShareLinkView(t.Context(), sqlc.ConsumeShareLinkViewParams{
		ID: pgtype.UUID{Bytes: uuid.MustParse(link.ID), Valid: true}, UnlockCap: service.ShareUnlockLifetimeMax,
	})
	require.ErrorIs(t, err, pgx.ErrNoRows, "no view is spent on a locked link")
	var views int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT view_count FROM share_links WHERE id = $1`, link.ID).Scan(&views))
	assert.Zero(t, views)
}
