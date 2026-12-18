//go:build integration

package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// Service accounts and their tokens (Slice 8.1, ADR-065).

// someID stands in for a version on routes that refuse a token before any
// lookup.
const someID = "00000000-0000-0000-0000-000000000001"

// saEnv is an access env (owner, admin, member, viewer; Production locked,
// Staging granted to nobody) with one service account and a token for it.
type saEnv struct {
	accessEnv
	sa    string // the service account's id
	token string // a working token's value
}

func (e *saEnv) createAccount(t *testing.T, name, role string) string {
	t.Helper()
	res := e.as(t, "owner", http.MethodPost, "/service-accounts", map[string]any{"name": name, "role": role})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var sa dto.ServiceAccountResponse
	decodeData(t, res.body, &sa)
	return sa.ID
}

func (e *saEnv) createToken(t *testing.T, sa string, body map[string]any) dto.CreatedServiceTokenResponse {
	t.Helper()
	res := e.as(t, "owner", http.MethodPost, "/service-accounts/"+sa+"/tokens", body)
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var out dto.CreatedServiceTokenResponse
	decodeData(t, res.body, &out)
	return out
}

// withToken makes a request with a service token, and the workspace header
// only when ws is given.
func withToken(t *testing.T, token, ws, method, path string, body any) response {
	t.Helper()
	opts := []requestOpt{withBearer(token)}
	if ws != "" {
		opts = append(opts, withWorkspace(ws))
	}
	return app.do(t, method, "/api/v1"+path, body, opts...)
}

func newSAEnv(t *testing.T, role string) saEnv {
	t.Helper()
	e := saEnv{accessEnv: newAccessEnv(t)}
	e.sa = e.createAccount(t, "CI deploy", role)
	e.token = e.createToken(t, e.sa, map[string]any{"name": "GitHub Actions"}).Token
	return e
}

func TestServiceAccounts_CreateAndTokenShownOnce(t *testing.T) {
	e := newSAEnv(t, "member")

	created := e.createToken(t, e.sa, map[string]any{"name": "Laptop", "expiresAt": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)})
	assert.True(t, strings.HasPrefix(created.Token, "vlt_"), "the token is prefixed")
	assert.Equal(t, created.Token[:len(created.Prefix)], created.Prefix, "the prefix is the token's start")
	assert.NotNil(t, created.ExpiresAt)

	res := e.as(t, "owner", http.MethodGet, "/service-accounts/"+e.sa, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.NotContains(t, string(res.body), created.Token, "the value is never returned again")
	var d dto.ServiceAccountDetailResponse
	decodeData(t, res.body, &d)
	assert.Equal(t, "CI deploy", d.Name)
	assert.Equal(t, "member", d.Role)
	assert.Len(t, d.Tokens, 2)
	assert.Equal(t, 2, d.LiveTokens)

	res = e.as(t, "owner", http.MethodGet, "/service-accounts", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Contains(t, string(res.body), `"name":"CI deploy"`)

	// Only those who manage members manage service accounts.
	for _, role := range []string{"member", "viewer"} {
		res = e.as(t, role, http.MethodGet, "/service-accounts", nil)
		assert.Equalf(t, http.StatusForbidden, res.statusCode, "%s lists: %s", role, res.body)
		res = e.as(t, role, http.MethodPost, "/service-accounts/"+e.sa+"/tokens", map[string]any{"name": "x"})
		assert.Equalf(t, http.StatusForbidden, res.statusCode, "%s mints: %s", role, res.body)
	}
	res = e.as(t, "admin", http.MethodGet, "/service-accounts", nil)
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// Service accounts are members or readers, nothing else.
	res = e.as(t, "owner", http.MethodPost, "/service-accounts", map[string]any{"name": "Root", "role": "admin"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
	res = e.as(t, "owner", http.MethodPost, "/service-accounts", map[string]any{"name": "ci deploy", "role": "reader"})
	assert.Equal(t, http.StatusConflict, res.statusCode, "names are unique, ignoring case: %s", res.body)
}

func TestServiceAccounts_TokenReadsWhatItIsGranted(t *testing.T) {
	e := newSAEnv(t, "member")
	secretPath := "/vaults/" + e.vault + "/secrets/" + e.secret

	// Without a grant, the vault is listed but stays shut.
	res := withToken(t, e.token, "", http.MethodGet, secretPath+"?reveal=true", nil)
	require.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	assert.Contains(t, string(res.body), "vault_access_denied")

	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, e.sa, nil)

	// No workspace header needed: a token belongs to one workspace.
	res = withToken(t, e.token, "", http.MethodGet, secretPath+"?reveal=true", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Contains(t, string(res.body), "hunter2-hunter2")

	// One field, without the rest.
	res = withToken(t, e.token, e.ws, http.MethodGet, secretPath+"?field=password", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	assert.Equal(t, map[string]string{"password": "hunter2-hunter2"}, s.Fields)
	res = withToken(t, e.token, e.ws, http.MethodGet, secretPath+"?field=nope", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))
	// An empty ?field= names no field: a 404, never the whole secret.
	res = withToken(t, e.token, e.ws, http.MethodGet, secretPath+"?field=", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))
	assert.NotContains(t, string(res.body), "hunter2-hunter2")

	// ?field is the secret read's alone: a version read ignores it, and
	// stays without values unless ?reveal=true.
	res = withToken(t, e.token, e.ws, http.MethodGet, secretPath+"/versions", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var versions []dto.SecretVersionResponse
	decodeData(t, res.body, &versions)
	require.NotEmpty(t, versions)
	res = withToken(t, e.token, e.ws, http.MethodGet, secretPath+"/versions/"+versions[0].ID+"?field=password", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.NotContains(t, string(res.body), "hunter2-hunter2")

	// Still shut: Production was never granted.
	res = withToken(t, e.token, "", http.MethodGet, "/vaults/"+e.locked+"/secrets/"+e.lockedSecret+"?reveal=true", nil)
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))

	// A member writes.
	res = withToken(t, e.token, "", http.MethodPatch, secretPath, map[string]any{"fields": map[string]string{"password": "rotated-by-ci"}})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// Another workspace's id is refused, not ignored.
	other := app.createWorkspace(t, e.people["owner"].token, "Other").ID
	res = withToken(t, e.token, other, http.MethodGet, "/vaults", nil)
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
}

func TestServiceAccounts_ReaderCannotWrite(t *testing.T) {
	e := newSAEnv(t, "reader")
	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, e.sa, nil)
	secretPath := "/vaults/" + e.vault + "/secrets/" + e.secret

	res := withToken(t, e.token, "", http.MethodGet, secretPath+"?field=password", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = withToken(t, e.token, "", http.MethodPatch, secretPath, map[string]any{"description": "nope"})
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	res = withToken(t, e.token, "", http.MethodPost, "/vaults/"+e.vault+"/secrets", vaultRouteBodies["create secret"])
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))

	// Changed to member, it writes on its next request.
	res = e.as(t, "owner", http.MethodPatch, "/service-accounts/"+e.sa, map[string]any{"role": "member"})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = withToken(t, e.token, "", http.MethodPatch, secretPath, map[string]any{"description": "now it can"})
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

// A token can never sign in, manage anything, share or export, whatever
// its role.
func TestServiceAccounts_RefusedRoutes(t *testing.T) {
	e := newSAEnv(t, "member")
	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, e.sa, nil)
	sp := "/vaults/" + e.vault + "/secrets/" + e.secret
	refused := map[string]struct {
		method, path string
		body         any
		status       int
	}{
		"profile":          {http.MethodGet, "/users/me", nil, http.StatusUnauthorized},
		"sessions":         {http.MethodGet, "/users/me/sessions", nil, http.StatusUnauthorized},
		"workspaces":       {http.MethodGet, "/workspaces", nil, http.StatusUnauthorized},
		"members":          {http.MethodGet, "/workspaces/" + e.ws + "/members", nil, http.StatusUnauthorized},
		"invite":           {http.MethodPost, "/workspaces/" + e.ws + "/invites", map[string]any{"email": "x@example.com", "role": "member"}, http.StatusUnauthorized},
		"grant access":     {http.MethodPost, "/vaults/" + e.locked + "/access", map[string]any{"userId": e.sa}, http.StatusForbidden},
		"list access":      {http.MethodGet, "/vaults/" + e.vault + "/access", nil, http.StatusForbidden},
		"service accounts": {http.MethodGet, "/service-accounts", nil, http.StatusForbidden},
		"mint a token":     {http.MethodPost, "/service-accounts/" + e.sa + "/tokens", map[string]any{"name": "more"}, http.StatusForbidden},
		"share":            {http.MethodPost, sp + "/share", vaultRouteBodies["share secret"], http.StatusForbidden},
		"share links":      {http.MethodGet, "/share-links", nil, http.StatusForbidden},
		"export":           {http.MethodPost, "/vaults/" + e.vault + "/exports", map[string]any{"format": "env"}, http.StatusForbidden},
		"trash":            {http.MethodDelete, sp, nil, http.StatusForbidden},
		"audit log":        {http.MethodGet, "/audit-logs", nil, http.StatusForbidden},
		"access requests":  {http.MethodPost, "/access-requests", map[string]any{"vaultId": e.locked}, http.StatusForbidden},
		"create vault":     {http.MethodPost, "/vaults", map[string]any{"name": "Mine"}, http.StatusForbidden},
		"dashboard":        {http.MethodGet, "/dashboard", nil, http.StatusForbidden},
		// Secret routes beyond list, read and write.
		"restore":          {http.MethodPost, sp + "/restore", nil, http.StatusForbidden},
		"extend":           {http.MethodPost, sp + "/extend", map[string]any{"days": 30}, http.StatusForbidden},
		"compare versions": {http.MethodGet, sp + "/versions/compare", nil, http.StatusForbidden},
		"restore version":  {http.MethodPost, sp + "/versions/" + someID + "/restore", nil, http.StatusForbidden},
		"restore preview":  {http.MethodGet, sp + "/versions/" + someID + "/restore-preview", nil, http.StatusForbidden},
		"label version":    {http.MethodPatch, sp + "/versions/" + someID + "/label", map[string]any{"label": "x"}, http.StatusForbidden},
		"expiring":         {http.MethodGet, "/secrets/expiring", nil, http.StatusForbidden},
		"saved filters":    {http.MethodGet, "/saved-filters", nil, http.StatusForbidden},
		"access overview":  {http.MethodGet, "/vault-access", nil, http.StatusForbidden},
		"my access":        {http.MethodGet, "/vault-access/mine", nil, http.StatusForbidden},
		"access export":    {http.MethodGet, "/vault-access/export", nil, http.StatusForbidden},
		"audit export":     {http.MethodGet, "/audit-logs/export", nil, http.StatusForbidden},
	}
	for name, rt := range refused {
		res := withToken(t, e.token, e.ws, rt.method, rt.path, rt.body)
		assert.Equalf(t, rt.status, res.statusCode, "%s: %s", name, res.body)
	}
	// Its account can't sign in, whatever password is tried.
	res := app.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email": e.sa + "@service-accounts.vaultly.invalid", "password": "anything-at-all-1A!",
	})
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, string(res.body))
	// The token is no refresh token either.
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withBearer(e.token))
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, string(res.body))
}

func TestServiceAccounts_RevokedExpiredAndDeleted(t *testing.T) {
	e := newSAEnv(t, "member")
	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, e.sa, nil)
	second := e.createToken(t, e.sa, map[string]any{"name": "Second"})
	third := e.createToken(t, e.sa, map[string]any{"name": "Third"})

	for _, tok := range []string{e.token, second.Token, third.Token} {
		res := withToken(t, tok, "", http.MethodGet, "/vaults", nil)
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	}

	// Revoked: at once, and only that one.
	res := e.as(t, "owner", http.MethodDelete, "/service-accounts/"+e.sa+"/tokens/"+second.ID, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = withToken(t, second.Token, "", http.MethodGet, "/vaults", nil)
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, string(res.body))
	res = withToken(t, e.token, "", http.MethodGet, "/vaults", nil)
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// Expired.
	_, err := app.pool.Exec(context.Background(),
		`UPDATE service_account_tokens SET expires_at = now() - interval '1 second' WHERE id = $1`, third.ID)
	require.NoError(t, err)
	res = withToken(t, third.Token, "", http.MethodGet, "/vaults", nil)
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, string(res.body))

	// A made-up token is refused like a revoked one.
	res = withToken(t, "vlt_"+strings.Repeat("A", 43), "", http.MethodGet, "/vaults", nil)
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, string(res.body))

	// Deleted: its tokens stop, its grants end, it leaves the list.
	res = e.as(t, "owner", http.MethodDelete, "/service-accounts/"+e.sa, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = withToken(t, e.token, "", http.MethodGet, "/vaults", nil)
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, string(res.body))
	var grants int
	require.NoError(t, app.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM vault_memberships WHERE user_id = $1 AND revoked_at IS NULL`, e.sa).Scan(&grants))
	assert.Zero(t, grants)
	res = e.as(t, "owner", http.MethodGet, "/service-accounts/"+e.sa, nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))
}

// Every read and change made with a token is audited with the service
// account as the actor and the token's id in the metadata.
func TestServiceAccounts_Audited(t *testing.T) {
	e := newSAEnv(t, "member")
	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, e.sa, nil)
	created := e.createToken(t, e.sa, map[string]any{"name": "Audited"})
	sp := "/vaults/" + e.vault + "/secrets/" + e.secret

	res := withToken(t, created.Token, "", http.MethodGet, sp+"?field=password", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = withToken(t, created.Token, "", http.MethodPatch, sp, map[string]any{"description": "by ci"})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	for action, field := range map[string]string{"secret.viewed": "password", "secret.updated": ""} {
		var actor, tokenID, gotField string
		require.NoErrorf(t, app.pool.QueryRow(context.Background(), `
			SELECT actor_id::text, metadata->>'tokenId', COALESCE(metadata->>'field', '')
			FROM audit_logs WHERE action = $1 AND actor_id = $2`, action, e.sa).Scan(&actor, &tokenID, &gotField), action)
		assert.Equal(t, e.sa, actor, action)
		assert.Equal(t, created.ID, tokenID, action)
		assert.Equal(t, field, gotField, action)
	}

	// The audit log names it.
	res = e.as(t, "owner", http.MethodGet, "/audit-logs?action=secret.viewed", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Contains(t, string(res.body), "CI deploy")

	// Creating and revoking tokens are recorded too.
	res = e.as(t, "owner", http.MethodDelete, "/service-accounts/"+e.sa+"/tokens/"+created.ID, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Equal(t, 2, app.auditCount(t, e.ws, "service_account.token_created"))
	assert.Equal(t, 1, app.auditCount(t, e.ws, "service_account.token_revoked"))
}

// Service accounts aren't people: the members list leaves them out, the
// member routes don't touch them, and nobody is invited as a reader.
func TestServiceAccounts_NotPeople(t *testing.T) {
	e := newSAEnv(t, "member")

	res := app.do(t, http.MethodGet, "/api/v1/workspaces/"+e.ws+"/members", nil, withBearer(e.people["owner"].token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.NotContains(t, string(res.body), e.sa)

	res = app.do(t, http.MethodPatch, "/api/v1/workspaces/"+e.ws+"/members/"+e.sa+"/role",
		map[string]any{"role": "admin"}, withBearer(e.people["owner"].token))
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))
	res = app.do(t, http.MethodDelete, "/api/v1/workspaces/"+e.ws+"/members/"+e.sa, nil, withBearer(e.people["owner"].token))
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))

	res = app.do(t, http.MethodPost, "/api/v1/workspaces/"+e.ws+"/invites",
		map[string]any{"email": "someone@example.com", "role": "reader"}, withBearer(e.people["owner"].token))
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
	res = app.do(t, http.MethodPatch, "/api/v1/workspaces/"+e.ws+"/members/"+e.people["member"].id+"/role",
		map[string]any{"role": "reader"}, withBearer(e.people["owner"].token))
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
}

// Tokens have their own budget: a busy CI job doesn't spend anyone else's,
// not even another token's from the same IP.
func TestServiceAccounts_OwnRateLimit(t *testing.T) {
	e := newSAEnv(t, "member")
	other := e.createToken(t, e.sa, map[string]any{"name": "Other job"}).Token
	scoped := userLimitedServer(t, 2)

	get := func(opts ...requestOpt) int {
		return scoped.do(t, http.MethodGet, "/api/v1/vaults", nil, opts...).statusCode
	}
	assert.Equal(t, http.StatusOK, get(withBearer(e.token)))
	assert.Equal(t, http.StatusOK, get(withBearer(e.token)))
	assert.Equal(t, http.StatusTooManyRequests, get(withBearer(e.token)), "the token's budget is spent")
	assert.Equal(t, http.StatusOK, get(withBearer(other)), "another token's isn't, from the same IP")
	assert.Equal(t, http.StatusOK, get(withBearer(e.people["owner"].token), withWorkspace(e.ws)), "nor the owner's")
}

// Guessing tokens spends the guesser's IP budget of refusals; over it,
// tokens from that IP are refused before any lookup until the window
// resets. People's sessions aren't affected.
func TestServiceAccounts_RefusedTokensBudget(t *testing.T) {
	e := newSAEnv(t, "member")
	srv := httptest.NewServer(app.buildRouter("token-fail-it-"+uuid.NewString(), 2, 100_000))
	t.Cleanup(srv.Close)
	scoped := *app
	scoped.server = srv

	get := func(bearer string, opts ...requestOpt) int {
		return scoped.do(t, http.MethodGet, "/api/v1/vaults", nil, append(opts, withBearer(bearer))...).statusCode
	}
	guess := "vlt_" + strings.Repeat("B", 43)
	assert.Equal(t, http.StatusOK, get(e.token), "working tokens spend nothing")
	assert.Equal(t, http.StatusOK, get(e.token))
	assert.Equal(t, http.StatusOK, get(e.token))
	assert.Equal(t, http.StatusUnauthorized, get(guess))
	assert.Equal(t, http.StatusUnauthorized, get(guess))
	assert.Equal(t, http.StatusTooManyRequests, get(guess), "the refusal budget is spent")
	assert.Equal(t, http.StatusTooManyRequests, get(e.token), "the IP is refused before any lookup")
	assert.Equal(t, http.StatusOK, get(e.people["owner"].token, withWorkspace(e.ws)), "people aren't")
}
