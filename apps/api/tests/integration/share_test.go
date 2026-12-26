//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

func (e secretEnv) share(t *testing.T, secretID string, body map[string]any) dto.CreatedShareLinkResponse {
	t.Helper()
	res := e.do(t, http.MethodPost, "/"+secretID+"/share", body)
	require.Equalf(t, http.StatusCreated, res.statusCode, "share: %s", res.body)
	var out dto.CreatedShareLinkResponse
	decodeData(t, res.body, &out)
	return out
}

func withUnlock(token string) requestOpt {
	return func(r *http.Request) { r.Header.Set("X-Share-Unlock", token) }
}

// publicGet calls the public share endpoint with no credentials at all.
func publicGet(t *testing.T, token, query string, opts ...requestOpt) response {
	t.Helper()
	return app.do(t, http.MethodGet, "/api/v1/share"+query, nil, append(opts, withShareToken(token))...)
}

// withShareToken sends the link's token as the web app does: in a header.
func withShareToken(token string) requestOpt {
	return func(r *http.Request) { r.Header.Set("X-Share-Token", token) }
}

// A link opens with its token in a header, so no log of URLs holds it
// (ADR-086).
func TestShare_TokenInHeader(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "P", "fields": map[string]string{"password": "header-value"}})
	link := e.share(t, s.ID, map[string]any{"ttl": "1h", "maxViews": 1, "password": "correct horse"})
	token := withShareToken(link.Token)

	res := app.do(t, http.MethodGet, "/api/v1/share", nil, token)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	assert.Equal(t, "no-store", res.header.Get("Cache-Control"))

	res = app.do(t, http.MethodPost, "/api/v1/share/unlock", map[string]string{"password": "correct horse"}, token)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var granted dto.UnlockShareResponse
	decodeData(t, res.body, &granted)

	res = app.do(t, http.MethodGet, "/api/v1/share?reveal=true", nil, token)
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, "the password still counts")
	res = app.do(t, http.MethodGet, "/api/v1/share?reveal=true", nil, token, withUnlock(granted.UnlockToken))
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	assert.Contains(t, string(res.body), "header-value")
	res = app.do(t, http.MethodGet, "/api/v1/share?reveal=true", nil, token, withUnlock(granted.UnlockToken))
	assert.Equal(t, http.StatusGone, res.statusCode, "one view, spent")

	for _, opts := range [][]requestOpt{nil, {withShareToken("not-a-token")}} {
		res = app.do(t, http.MethodGet, "/api/v1/share", nil, opts...)
		assert.Equal(t, http.StatusNotFound, res.statusCode)
	}
}

// The API takes no token in the path, where a proxy's log could keep it
// (ADR-106).
func TestShare_NoTokenInThePath(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "P", "fields": map[string]string{"password": "p"}})
	link := e.share(t, s.ID, map[string]any{"ttl": "1h", "maxViews": 1})

	res := app.do(t, http.MethodGet, "/api/v1/share/"+link.Token+"?reveal=true", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode)
	res = app.do(t, http.MethodPost, "/api/v1/share/"+link.Token+"/unlock", map[string]string{"password": "p"})
	assert.Equal(t, http.StatusNotFound, res.statusCode)
	assert.Equal(t, http.StatusOK, publicGet(t, link.Token, "?reveal=true").statusCode, "and the view isn't spent")
}

// Slice 1.8 end to end: a link opens without an account, shows the version
// it was made from, counts views, and its views are audited.
func TestShare_PublicFlow(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "api_key", "label": "Stripe", "fields": map[string]string{"key": "sk_shared_v1"}})
	link := e.share(t, s.ID, map[string]any{"ttl": "24h", "maxViews": 2})
	assert.Equal(t, "/share#"+link.Token, link.Path, "the token is in the part a browser never sends")
	assert.Len(t, link.Token, 64)
	assert.Equal(t, "active", link.State)

	// The stored row holds only the token's hash.
	var stored string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT token_hash FROM share_links WHERE id = $1`, link.ID).Scan(&stored))
	assert.NotEqual(t, link.Token, stored)

	// A later edit doesn't change what the link shows.
	res := e.do(t, http.MethodPatch, "/"+s.ID, map[string]any{"fields": map[string]string{"key": "sk_v2"}})
	require.Equal(t, http.StatusOK, res.statusCode)

	res = publicGet(t, link.Token, "")
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	assert.Equal(t, "no-store", res.header.Get("Cache-Control"))
	assert.Equal(t, "no-referrer", res.header.Get("Referrer-Policy"))
	var meta dto.PublicShareResponse
	decodeData(t, res.body, &meta)
	require.NotNil(t, meta.SecretLabel, "an open link shows its secret's label up front")
	assert.Equal(t, "Stripe", *meta.SecretLabel)
	assert.Equal(t, "api_key", *meta.SecretType)
	assert.Nil(t, meta.Fields)
	require.NotNil(t, meta.ViewsRemaining)
	assert.Equal(t, 2, *meta.ViewsRemaining, "looking spends nothing")

	for left := 1; left >= 0; left-- {
		res = publicGet(t, link.Token, "?reveal=true")
		require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
		var opened dto.PublicShareResponse
		decodeData(t, res.body, &opened)
		assert.Equal(t, "sk_shared_v1", opened.Fields["key"], "a snapshot of the shared version")
		assert.Equal(t, left, *opened.ViewsRemaining)
	}
	res = publicGet(t, link.Token, "?reveal=true")
	assert.Equal(t, http.StatusGone, res.statusCode)
	requireErrorCode(t, res.body, "share_link_exhausted")

	// Views are audited with the recipient's origin and no account.
	page := e.auditLog(t, "?action=share_link.viewed")
	require.Len(t, page.Data, 2)
	assert.Nil(t, page.Data[0].ActorID)
	assert.Equal(t, "share link recipient", page.Data[0].ActorEmail)
	assert.Equal(t, "127.0.0.1", page.Data[0].IPAddress)
	assert.NotContains(t, string(page.Data[0].Metadata), "sk_shared")

	res = publicGet(t, "0000000000000000000000000000000000000000000000000000000000000000", "")
	assert.Equal(t, http.StatusNotFound, res.statusCode)
}

// Concurrent viewers can't exceed max views: the view is spent atomically.
func TestShare_ViewLimitHoldsUnderConcurrency(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "P", "fields": map[string]string{"password": "p"}})
	link := e.share(t, s.ID, map[string]any{"ttl": "1h", "maxViews": 3})

	const parallel = 12
	codes := make(chan int, parallel)
	var wg sync.WaitGroup
	for range parallel {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
				app.server.URL+"/api/v1/share?reveal=true", http.NoBody)
			if err != nil {
				codes <- 0
				return
			}
			withShareToken(link.Token)(req)
			resp, err := app.client.Do(req)
			if err != nil {
				codes <- 0
				return
			}
			_ = resp.Body.Close()
			codes <- resp.StatusCode
		}()
	}
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for c := range codes {
		counts[c]++
	}
	assert.Equal(t, map[int]int{http.StatusOK: 3, http.StatusGone: parallel - 3}, counts)
}

func TestShare_PasswordProtected(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "P", "fields": map[string]string{"password": "guarded-value"}})
	link := e.share(t, s.ID, map[string]any{"ttl": "1h", "password": "correct horse"})
	assert.True(t, link.PasswordProtected)

	var hash string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT password_hash FROM share_links WHERE id = $1`, link.ID).Scan(&hash))
	assert.Contains(t, hash, "$2a$", "bcrypt")

	// Before unlocking, the link says nothing about what it holds.
	res := publicGet(t, link.Token, "")
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var sealed dto.PublicShareResponse
	decodeData(t, res.body, &sealed)
	assert.Nil(t, sealed.SecretLabel)
	assert.Nil(t, sealed.SecretType)
	assert.NotContains(t, string(res.body), `"P"`)

	res = publicGet(t, link.Token, "?reveal=true")
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, "locked until unlocked")
	assert.NotContains(t, string(res.body), "guarded-value")

	unlock := func(pw string) response {
		return app.do(t, http.MethodPost, "/api/v1/share/unlock", map[string]string{"password": pw}, withShareToken(link.Token))
	}
	res = unlock("wrong password")
	assert.Equal(t, http.StatusUnauthorized, res.statusCode)
	requireErrorCode(t, res.body, "invalid_auth")

	res = unlock("correct horse")
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var granted dto.UnlockShareResponse
	decodeData(t, res.body, &granted)
	assert.Equal(t, 300, granted.ExpiresInSeconds)

	// The grant belongs to whoever unlocked: the link alone isn't enough.
	res = publicGet(t, link.Token, "?reveal=true")
	assert.Equal(t, http.StatusUnauthorized, res.statusCode)
	res = publicGet(t, link.Token, "?reveal=true", withUnlock(granted.UnlockToken))
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var opened dto.PublicShareResponse
	decodeData(t, res.body, &opened)
	assert.Equal(t, "guarded-value", opened.Fields["password"])
	require.NotNil(t, opened.SecretLabel)
	assert.Equal(t, "P", *opened.SecretLabel, "the label comes with the values")

	assert.Len(t, e.auditLog(t, "?action=share_link.unlock_failed").Data, 1)
}

func TestShare_ListRevokeAndIsolation(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	other := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "P", "fields": map[string]string{"password": "p"}})
	a := e.share(t, s.ID, map[string]any{"ttl": "1h"})
	b := e.share(t, s.ID, map[string]any{"ttl": "7d", "maxViews": 1})

	list := func(env secretEnv, query string) []dto.ShareLinkResponse {
		res := app.do(t, http.MethodGet, "/api/v1/share-links"+query, nil, withBearer(env.token), withWorkspace(env.ws))
		require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
		var out struct{ Data []dto.ShareLinkResponse }
		require.NoError(t, json.Unmarshal(res.body, &out))
		return out.Data
	}
	links := list(e, "?secretId="+s.ID)
	require.Len(t, links, 2)
	assert.Equal(t, b.ID, links[0].ID, "newest first")
	assert.Equal(t, "P", links[0].SecretLabel)
	assert.Empty(t, list(other, ""), "another workspace sees none")

	// Another workspace can't revoke it.
	res := app.do(t, http.MethodDelete, "/api/v1/share-links/"+a.ID, nil, withBearer(other.token), withWorkspace(other.ws))
	assert.Equal(t, http.StatusNotFound, res.statusCode)

	res = app.do(t, http.MethodDelete, "/api/v1/share-links/"+a.ID, nil, withBearer(e.token), withWorkspace(e.ws))
	require.Equal(t, http.StatusOK, res.statusCode)
	res = publicGet(t, a.Token, "")
	assert.Equal(t, http.StatusGone, res.statusCode)
	requireErrorCode(t, res.body, "share_link_expired")

	assert.Len(t, list(e, ""), 1, "active links only by default")
	all := list(e, "?status=all")
	require.Len(t, all, 2)
	assert.Equal(t, "revoked", all[1].State)

	// Trashing the secret ends its remaining links.
	res = e.do(t, http.MethodDelete, "/"+s.ID, nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	res = publicGet(t, b.Token, "")
	assert.Equal(t, http.StatusGone, res.statusCode)

	// ...for good: they were revoked, so restoring the secret doesn't revive them.
	res = e.do(t, http.MethodPost, "/"+s.ID+"/restore", nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	res = publicGet(t, b.Token, "")
	assert.Equal(t, http.StatusGone, res.statusCode)
	for _, l := range list(e, "?status=all") {
		assert.Equalf(t, "revoked", l.State, "link %s", l.ID)
	}

	// A malformed secret filter is an empty page that still carries meta.
	res = app.do(t, http.MethodGet, "/api/v1/share-links?secretId=nope", nil, withBearer(e.token), withWorkspace(e.ws))
	require.Equal(t, http.StatusOK, res.statusCode)
	assert.Contains(t, string(res.body), `"total":0`)

	// Validation.
	s2 := e.create(t, map[string]any{"type": "password", "label": "Q", "fields": map[string]string{"password": "p"}})
	for _, body := range []map[string]any{{"ttl": "2d"}, {"ttl": "1h", "maxViews": 0}, {"ttl": "1h", "password": "short"}} {
		res = e.do(t, http.MethodPost, "/"+s2.ID+"/share", body)
		assert.Equalf(t, http.StatusBadRequest, res.statusCode, "%v: %s", body, res.body)
	}
}

// A link stops serving once its secret expires (it couldn't be created
// then either), but its owner still sees it, as expired.
func TestShare_ExpiredSecretEndsLinks(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "P", "fields": map[string]string{"password": "p"}})
	link := e.share(t, s.ID, map[string]any{"ttl": "1h"})
	require.Equal(t, http.StatusOK, publicGet(t, link.Token, "").statusCode)

	_, err := app.pool.Exec(context.Background(), `UPDATE secrets SET expires_at = now() - interval '1 minute' WHERE id = $1`, s.ID)
	require.NoError(t, err)
	res := publicGet(t, link.Token, "?reveal=true")
	assert.Equal(t, http.StatusGone, res.statusCode)
	requireErrorCode(t, res.body, "share_link_expired")
	var views int
	require.NoError(t, app.pool.QueryRow(context.Background(), `SELECT view_count FROM share_links WHERE id = $1`, link.ID).Scan(&views))
	assert.Zero(t, views, "no view spent")

	res = app.do(t, http.MethodGet, "/api/v1/share-links?status=all", nil, withBearer(e.token), withWorkspace(e.ws))
	require.Equal(t, http.StatusOK, res.statusCode)
	var out struct{ Data []dto.ShareLinkResponse }
	require.NoError(t, json.Unmarshal(res.body, &out))
	require.Len(t, out.Data, 1)
	assert.Equal(t, "expired", out.Data[0].State)
	res = app.do(t, http.MethodGet, "/api/v1/share-links", nil, withBearer(e.token), withWorkspace(e.ws))
	assert.NotContains(t, string(res.body), link.ID, "not among active links")
}

// The unlock lockout is per visitor IP (behind the trusted proxy, RealIP):
// a guesser locks only themselves out, and the recipient can still unlock.
func TestShare_UnlockLockoutIsPerVisitor(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "P", "fields": map[string]string{"password": "v"}})
	link := e.share(t, s.ID, map[string]any{"ttl": "1h", "password": "correct horse"})
	unlockFrom := func(ip, pw string) response {
		return app.do(t, http.MethodPost, "/api/v1/share/unlock",
			map[string]string{"password": pw}, withShareToken(link.Token), func(r *http.Request) { r.Header.Set("X-Forwarded-For", ip) })
	}
	for range 10 {
		require.Equal(t, http.StatusUnauthorized, unlockFrom("203.0.113.9", "guess guess").statusCode)
	}
	res := unlockFrom("203.0.113.9", "correct horse")
	assert.Equal(t, http.StatusUnauthorized, res.statusCode)
	requireErrorCode(t, res.body, "account_locked")

	res = unlockFrom("198.51.100.7", "correct horse")
	assert.Equalf(t, http.StatusOK, res.statusCode, "the recipient isn't locked out: %s", res.body)
}
