//go:build integration

package integration

import (
	stdctx "context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

type secretsPage struct {
	Data []dto.SecretSearchResponse `json:"data"`
	Meta struct {
		NextCursor string `json:"nextCursor"`
		HasMore    bool   `json:"hasMore"`
		Limit      int    `json:"limit"`
	} `json:"meta"`
}

// listIn lists the env's vault (path "/vaults/{id}/secrets") or, with an
// empty vault, searches the workspace.
func (e permEnv) listSecrets(t *testing.T, role, vault, query string) (secretsPage, response) {
	t.Helper()
	path := "/secrets/search"
	if vault != "" {
		path = "/vaults/" + vault + "/secrets"
	}
	res := e.as(t, role, http.MethodGet, path+query, nil)
	var page secretsPage
	if res.statusCode == http.StatusOK {
		require.NoError(t, json.Unmarshal(res.body, &page))
	}
	return page, res
}

func labels(p secretsPage) []string {
	out := make([]string, len(p.Data))
	for i := range p.Data {
		out[i] = p.Data[i].Label
	}
	return out
}

func (e permEnv) seed(t *testing.T, label string, extra map[string]any) dto.SecretResponse {
	t.Helper()
	body := map[string]any{"label": label}
	for k, v := range extra {
		body[k] = v
	}
	return e.secretAs(t, "owner", body)
}

// Several values per filter are ORed, filters are ANDed, tags match all or
// any.
func TestSecretSearch_Filters(t *testing.T) {
	e := newPermEnv(t)
	e.seed(t, "prod db", map[string]any{"environmentTag": "production", "tags": []string{"db", "core"}})
	e.seed(t, "stage db", map[string]any{"environmentTag": "staging", "tags": []string{"db"}})
	e.seed(t, "dev api", map[string]any{"environmentTag": "development", "type": "api_key", "fields": map[string]string{"key": "k"}, "tags": []string{"api"}})
	e.seed(t, "other pw", map[string]any{"environmentTag": "other", "tags": []string{"core"}})
	gone := e.seed(t, "old prod", map[string]any{"environmentTag": "production"})
	res := e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/secrets/"+gone.ID, nil)
	require.Equal(t, http.StatusOK, res.statusCode)

	list := func(query string) []string {
		p, r := e.listSecrets(t, "viewer", e.vault, query)
		require.Equalf(t, http.StatusOK, r.statusCode, "%s: %s", query, r.body)
		return labels(p)
	}
	assert.ElementsMatch(t, []string{"prod db", "stage db"}, list("?environment=production&environment=staging"), "repeated values")
	assert.ElementsMatch(t, []string{"prod db", "stage db"}, list("?environment=production,staging"), "comma-separated values")
	assert.ElementsMatch(t, []string{"prod db", "dev api", "other pw"}, list("?environment=development,other,production&type=api_key,password&tags=api,core&tagMatch=any&status=active"),
		"or within a filter, and across filters")
	assert.ElementsMatch(t, []string{"prod db"}, list("?tags=db,core"), "all tags by default")
	assert.ElementsMatch(t, []string{"prod db"}, list("?tags=db,core&tagMatch=all"))
	assert.ElementsMatch(t, []string{"prod db", "stage db", "other pw"}, list("?tags=db,core&tagMatch=any"))
	assert.ElementsMatch(t, []string{"dev api"}, list("?type=api_key"))
	assert.ElementsMatch(t, []string{"prod db", "other pw"}, list("?environment=production,other&tags=core&tagMatch=any"))
	assert.ElementsMatch(t, []string{"old prod"}, list("?status=trashed"))
	assert.Len(t, list("?status=active,trashed"), 6, "five of ours and the one the env made")
	assert.Empty(t, list("?environment=production&type=api_key"), "filters are ANDed")

	for _, bad := range []string{"?type=nope", "?environment=nope", "?status=nope", "?tagMatch=some", "?cursor=garbage"} {
		_, r := e.listSecrets(t, "viewer", e.vault, bad)
		assert.Equalf(t, http.StatusBadRequest, r.statusCode, "%s: %s", bad, r.body)
	}
}

// Search finds substrings of the label, description and tags, with label
// matches first, then description, then tags.
func TestSecretSearch_Ranking(t *testing.T) {
	e := newPermEnv(t)
	e.seed(t, "billing tags", map[string]any{"tags": []string{"zebra-crossing"}})
	e.seed(t, "billing notes", map[string]any{"description": "uses the zebra gateway"})
	e.seed(t, "Zebra label", nil)
	e.seed(t, "unrelated", nil)

	p, r := e.listSecrets(t, "viewer", e.vault, "?q=zebra")
	require.Equal(t, http.StatusOK, r.statusCode, string(r.body))
	assert.Equal(t, []string{"Zebra label", "billing notes", "billing tags"}, labels(p), "label, then description, then tag")
	p, _ = e.listSecrets(t, "viewer", e.vault, "?q=ILLING")
	assert.Len(t, p.Data, 2, "case-insensitive substring")
	p, _ = e.listSecrets(t, "viewer", e.vault, "?search=zebra")
	assert.Len(t, p.Data, 3, "the old search parameter still works")
	p, _ = e.listSecrets(t, "viewer", e.vault, "?q=100%25")
	assert.Empty(t, p.Data, "wildcards are literal")
	e.seed(t, "snake_case key", nil)
	e.seed(t, "snakeXcase key", nil)
	p, _ = e.listSecrets(t, "viewer", e.vault, "?q=ke_case")
	assert.Equal(t, []string{"snake_case key"}, labels(p), "an underscore is not a wildcard: snakeXcase doesn't match")
	p, _ = e.listSecrets(t, "viewer", e.vault, "?q="+strings.Repeat("a", 101))
	assert.Empty(t, p.Data)
	_, r = e.listSecrets(t, "viewer", e.vault, "?q="+strings.Repeat("a", 101))
	assert.Equal(t, http.StatusBadRequest, r.statusCode, "a search has a length limit")
}

// Paging by cursor returns every secret once. A secret edited between pages
// moves to the top: one already seen isn't repeated, one not yet seen is
// passed by.
func TestSecretSearch_CursorPaging(t *testing.T) {
	e := newPermEnv(t)
	const total = 24
	ids := make([]string, total)
	ids[0] = e.secret // made with the env, so the oldest
	for i := 1; i < total; i++ {
		ids[i] = e.seed(t, fmt.Sprintf("secret %02d", i), nil).ID
	}

	collect := func(limit int, between func(page int)) (seen []string, pages int) {
		cursor := ""
		for {
			q := fmt.Sprintf("?limit=%d", limit)
			if cursor != "" {
				q += "&cursor=" + url.QueryEscape(cursor)
			}
			p, r := e.listSecrets(t, "viewer", e.vault, q)
			require.Equalf(t, http.StatusOK, r.statusCode, "%s", r.body)
			for _, s := range p.Data {
				seen = append(seen, s.ID)
			}
			pages++
			require.LessOrEqual(t, pages, 10)
			if between != nil {
				between(pages)
			}
			if !p.Meta.HasMore {
				assert.Empty(t, p.Meta.NextCursor)
				return seen, pages
			}
			require.NotEmpty(t, p.Meta.NextCursor)
			cursor = p.Meta.NextCursor
		}
	}

	seen, pages := collect(10, nil)
	assert.Equal(t, 3, pages)
	assert.Len(t, seen, total)
	assert.ElementsMatch(t, ids, seen, "every secret exactly once")

	// Edit one already seen (the newest, on page 1) and one not yet seen (the oldest).
	newest, oldest := ids[total-1], ids[0]
	seen, _ = collect(10, func(page int) {
		if page == 1 {
			for _, id := range []string{newest, oldest} {
				res := e.updateSecret(t, id, map[string]any{"description": "edited between pages"})
				require.Equal(t, http.StatusOK, res.statusCode)
			}
		}
	})
	counts := map[string]int{}
	for _, id := range seen {
		counts[id]++
	}
	for id, n := range counts {
		assert.Equalf(t, 1, n, "%s is never returned twice", id)
	}
	assert.Equal(t, 1, counts[newest], "seen once, then it moved to the top")
	assert.Zero(t, counts[oldest], "edited before its page: passed by")
	for _, id := range ids[1 : total-1] {
		assert.Equalf(t, 1, counts[id], "%s untouched, so returned", id)
	}
	p, _ := e.listSecrets(t, "viewer", e.vault, "?limit=5")
	assert.Equal(t, oldest, p.Data[0].ID, "a refresh shows the edited ones on top")

	// The legacy page parameter still works.
	res := e.as(t, "viewer", http.MethodGet, "/vaults/"+e.vault+"/secrets?page=2&perPage=10", nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	assert.Contains(t, string(res.body), `"total":24`)
}

// Paging through a search keeps the ranking: label matches first, on every
// page.
func TestSecretSearch_CursorKeepsRankOrder(t *testing.T) {
	e := newPermEnv(t)
	for i := range 12 {
		e.seed(t, fmt.Sprintf("needle label %02d", i), nil)
		e.seed(t, fmt.Sprintf("hay %02d", i), map[string]any{"description": "has a needle inside"})
	}
	var got []string
	cursor := ""
	for range 10 {
		q := "?q=needle&limit=7"
		if cursor != "" {
			q += "&cursor=" + url.QueryEscape(cursor)
		}
		p, _ := e.listSecrets(t, "viewer", e.vault, q)
		got = append(got, labels(p)...)
		if !p.Meta.HasMore {
			break
		}
		cursor = p.Meta.NextCursor
	}
	require.Len(t, got, 24)
	for i, l := range got {
		assert.Equalf(t, i < 12, strings.HasPrefix(l, "needle label"), "label matches come first: %s at %d", l, i)
	}
}

// Workspace search sees only vaults the caller can open, never deleted
// vaults or the trash, and names each result's vault.
func TestSecretSearch_WorkspaceScoping(t *testing.T) {
	e := newPermEnv(t)
	e.seed(t, "shared key", nil)
	trashed := e.seed(t, "shared trashed", nil)
	require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/secrets/"+trashed.ID, nil).statusCode)

	// A second vault nobody was granted, and one that is deleted.
	locked := app.createVault(t, e.people["owner"].token, e.ws, map[string]string{"name": "Locked"}).ID
	res := e.as(t, "owner", http.MethodPost, "/vaults/"+locked+"/secrets", map[string]any{
		"type": "password", "label": "shared locked", "fields": map[string]string{"password": "hunter2-hunter2"},
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	deleted := app.createVault(t, e.people["owner"].token, e.ws, map[string]string{"name": "Deleted"}).ID
	res = e.as(t, "owner", http.MethodPost, "/vaults/"+deleted+"/secrets", map[string]any{
		"type": "password", "label": "shared deleted", "fields": map[string]string{"password": "hunter2-hunter2"},
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	_, err := app.pool.Exec(t.Context(), `UPDATE vaults SET deleted_at = now() WHERE id = $1`, deleted)
	require.NoError(t, err)

	ownerP, r := e.listSecrets(t, "owner", "", "?q=shared")
	require.Equal(t, http.StatusOK, r.statusCode, string(r.body))
	assert.ElementsMatch(t, []string{"shared key", "shared locked"}, labels(ownerP), "owners open every live vault; no trash, no deleted vault")
	vaults := map[string]string{}
	for _, s := range ownerP.Data {
		vaults[s.Label] = s.VaultName
	}
	assert.Equal(t, "Production", vaults["shared key"])
	assert.Equal(t, "Locked", vaults["shared locked"])

	memberP, _ := e.listSecrets(t, "member", "", "?q=shared")
	assert.Equal(t, []string{"shared key"}, labels(memberP), "a member sees only the vaults they were granted")
	trashedP, _ := e.listSecrets(t, "owner", "", "?q=shared&status=trashed")
	assert.Equal(t, []string{"shared trashed"}, labels(trashedP))

	// Same filters and cursor.
	p, _ := e.listSecrets(t, "owner", "", "?q=shared&limit=1")
	require.Len(t, p.Data, 1)
	require.True(t, p.Meta.HasMore)
	next, _ := e.listSecrets(t, "owner", "", "?q=shared&limit=1&cursor="+url.QueryEscape(p.Meta.NextCursor))
	require.Len(t, next.Data, 1)
	assert.NotEqual(t, p.Data[0].ID, next.Data[0].ID)

	// Another workspace sees none of it.
	other := newSecretEnv(t)
	res = app.do(t, http.MethodGet, "/api/v1/secrets/search?q=shared", nil, withBearer(other.token), withWorkspace(other.ws))
	require.Equal(t, http.StatusOK, res.statusCode)
	assert.NotContains(t, string(res.body), "shared")
}

// On a vault of 50,000 secrets, a search of 3 or more characters uses the
// trigram indexes and the plain list uses the sort index. The plans are
// logged (recorded in the PR).
func TestSecretSearch_IndexesAreUsed(t *testing.T) {
	e := newPermEnv(t)
	ctx := t.Context()
	var owner string
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT created_by FROM secrets WHERE id = $1`, e.secret).Scan(&owner))
	_, err := app.pool.Exec(ctx, `
		INSERT INTO secrets (vault_id, workspace_id, type, label, description, tags, environment_tag, created_by, updated_at)
		SELECT $1, $2, 'password', 'secret-' || n, md5(n::text) || ' notes', ARRAY['tag' || (n % 50), 'team-' || md5((n % 977)::text)],
		       'production', $3, now() - n * interval '1 second'
		FROM generate_series(1, 50000) n`, e.vault, e.ws, owner)
	require.NoError(t, err)
	_, err = app.pool.Exec(ctx, `ANALYZE secrets`)
	require.NoError(t, err)

	// Whether an index can answer the query, not whether the planner thinks
	// it's worth it on this table with today's statistics.
	tx, err := app.pool.Begin(ctx)
	require.NoError(t, err)
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `SET LOCAL enable_seqscan = off`)
	require.NoError(t, err)

	plan := func(sql string, args ...any) string {
		rows, qErr := tx.Query(ctx, "EXPLAIN "+sql, args...)
		require.NoError(t, qErr)
		defer rows.Close()
		var b strings.Builder
		for rows.Next() {
			var line string
			require.NoError(t, rows.Scan(&line))
			b.WriteString(line + "\n")
		}
		require.NoError(t, rows.Err())
		return b.String()
	}
	check := func(name, wantIndex, sql string, args ...any) {
		p := plan(sql, args...)
		t.Logf("%s:\n%s", name, p)
		assert.Containsf(t, p, wantIndex, "%s uses %s", name, wantIndex)
	}
	check("plain list", "secrets_vault_updated_idx",
		`SELECT id FROM secrets WHERE vault_id = $1 AND status <> 'trashed' ORDER BY updated_at DESC, id LIMIT 51`, e.vault)
	check("label search", "secrets_label_trgm_idx",
		`SELECT id FROM secrets WHERE vault_id = $1 AND label ILIKE '%' || $2::text || '%'`, e.vault, "secret-4999")
	check("description search", "secrets_description_trgm_idx",
		`SELECT id FROM secrets WHERE vault_id = $1 AND description ILIKE '%' || $2::text || '%'`, e.vault, md5Of("1234"))
	check("tag search", "secrets_tags_trgm_idx",
		`SELECT id FROM secrets WHERE vault_id = $1 AND secret_tags_text(tags) ILIKE '%' || $2::text || '%'`, e.vault, "team-"+md5Of("5")[:10])
}

func md5Of(n string) string {
	var s string
	if err := app.pool.QueryRow(stdctx.Background(), `SELECT md5($1::text)`, n).Scan(&s); err != nil {
		panic(err)
	}
	return s
}

// Each sort, a page at a time: by cursor in its order, everything once.
func TestSecretSearch_Sort(t *testing.T) {
	e := newPermEnv(t)
	in := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }
	trash := e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/secrets/"+e.secret, nil)
	require.Equal(t, http.StatusOK, trash.statusCode)
	for _, s := range []struct{ label, expiresAt string }{
		{"beta | two", in(72 * time.Hour)}, {"Alpha", ""}, {"gamma", in(24 * time.Hour)}, {"beta | two", ""}, {"Delta", in(48 * time.Hour)},
	} {
		var extra map[string]any
		if s.expiresAt != "" {
			extra = map[string]any{"expiresAt": s.expiresAt}
		}
		e.seed(t, s.label, extra)
	}
	walk := func(query string) (labels []string) {
		seen := map[string]bool{}
		cursor := ""
		for range 10 {
			p, r := e.listSecrets(t, "viewer", e.vault, "?limit=2"+query+"&cursor="+url.QueryEscape(cursor))
			require.Equalf(t, http.StatusOK, r.statusCode, "%s", r.body)
			for _, s := range p.Data {
				require.False(t, seen[s.ID], "returned twice")
				seen[s.ID] = true
				labels = append(labels, s.Label)
			}
			if !p.Meta.HasMore {
				return labels
			}
			cursor = p.Meta.NextCursor
		}
		t.Fatal("never ends")
		return nil
	}
	assert.Equal(t, []string{"Alpha", "beta | two", "beta | two", "Delta", "gamma"}, walk("&sort=name"))
	assert.Equal(t, []string{"gamma", "Delta", "beta | two"}, walk("&sort=expiry")[:3])
	assert.Len(t, walk("&sort=expiry"), 5, "the ones that never expire too")
	assert.Equal(t, []string{"Delta", "beta | two", "gamma", "Alpha", "beta | two"}, walk("&sort=updated"))
	assert.Equal(t, []string{"beta | two", "beta | two", "Delta"}, walk("&sort=name&q=t")[:3], "a search sorts too")

	p, _ := e.listSecrets(t, "viewer", e.vault, "?limit=2&sort=name")
	for _, q := range []string{"?sort=size", "?sort=expiry&cursor=" + p.Meta.NextCursor, "?cursor=" + p.Meta.NextCursor} {
		_, r := e.listSecrets(t, "viewer", e.vault, q)
		assert.Equalf(t, http.StatusBadRequest, r.statusCode, "%s", q)
	}
}

// Vaults come by name, or the newest first.
func TestVaults_Sort(t *testing.T) {
	e := newPermEnv(t)
	owner := e.people["owner"].token
	for _, name := range []string{"zz last", "aa first"} {
		app.createVault(t, owner, e.ws, map[string]string{"name": name})
	}
	first := func(query string) string {
		res := e.as(t, "owner", http.MethodGet, "/vaults"+query, nil)
		require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
		var out []dto.VaultResponse
		decodeData(t, res.body, &out)
		return out[0].Name
	}
	assert.Equal(t, "aa first", first(""))
	assert.Equal(t, "aa first", first("?sort=created"))
	app.createVault(t, owner, e.ws, map[string]string{"name": "newest"})
	assert.Equal(t, "newest", first("?sort=created"))
	assert.Equal(t, "aa first", first("?sort=name"))
	assert.Equal(t, http.StatusBadRequest, e.as(t, "owner", http.MethodGet, "/vaults?sort=size", nil).statusCode)
}

// The Secrets page narrows a search to vaults and to the caller's favorites,
// and neither opens anything they couldn't open before.
func TestSecretSearch_VaultsAndFavorites(t *testing.T) {
	e := newPermEnv(t)
	mine := e.seed(t, "in the first vault", nil)
	res := e.as(t, "owner", http.MethodPost, "/vaults", map[string]string{"name": "Second"})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var made struct {
		Data dto.VaultResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(res.body, &made))
	second := made.Data.ID
	res = e.as(t, "owner", http.MethodPost, "/vaults/"+second+"/secrets", map[string]any{
		"type": "password", "label": "in the second vault", "fields": map[string]string{"password": "pw"},
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))

	find := func(role, query string) []string {
		p, r := e.listSecrets(t, role, "", query)
		require.Equalf(t, http.StatusOK, r.statusCode, "%s: %s", query, r.body)
		return labels(p)
	}
	assert.Equal(t, []string{"in the second vault"}, find("owner", "?vaultId="+second))
	assert.Subset(t, find("owner", "?vaultId="+second+","+e.vault), []string{"in the first vault", "in the second vault"})
	assert.Empty(t, find("member", "?vaultId="+second), "a vault they can't open matches nothing")

	assert.Empty(t, find("member", "?favorites=true"))
	require.Equal(t, http.StatusOK, e.as(t, "member", http.MethodPut, "/secrets/"+mine.ID+"/favorite", nil).statusCode)
	assert.Equal(t, []string{"in the first vault"}, find("member", "?favorites=true"))
	assert.Empty(t, find("owner", "?favorites=true"), "favorites are each person's own")

	_, bad := e.listSecrets(t, "owner", "", "?vaultId=nope")
	assert.Equal(t, http.StatusBadRequest, bad.statusCode)
}
