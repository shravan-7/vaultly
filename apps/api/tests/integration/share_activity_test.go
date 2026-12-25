//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

const firefoxUA = "Mozilla/5.0 (X11; Linux x86_64; rv:130.0) Gecko/20100101 Firefox/130.0"

// shareAsRole creates a link to the env's secret as the person in role.
func (e permEnv) shareAsRole(t *testing.T, role string, body map[string]any) dto.CreatedShareLinkResponse {
	t.Helper()
	res := e.as(t, role, http.MethodPost, "/vaults/"+e.vault+"/secrets/"+e.secret+"/share", body)
	require.Equalf(t, http.StatusCreated, res.statusCode, "share as %s: %s", role, res.body)
	var link dto.CreatedShareLinkResponse
	decodeData(t, res.body, &link)
	return link
}

func (e permEnv) listLinks(t *testing.T, role, query string) []dto.ShareLinkResponse {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/share-links"+query, nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var out struct{ Data []dto.ShareLinkResponse }
	require.NoError(t, json.Unmarshal(res.body, &out))
	return out.Data
}

func (e permEnv) linkDetail(t *testing.T, role, id string) (dto.ShareLinkDetailResponse, response) {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/share-links/"+id, nil)
	var d dto.ShareLinkDetailResponse
	if res.statusCode == http.StatusOK {
		decodeData(t, res.body, &d)
	}
	return d, res
}

type viewsPage struct {
	Views      []dto.ShareViewResponse `json:"views"`
	NextCursor string                  `json:"nextCursor"`
}

func (e permEnv) linkViews(t *testing.T, role, id, query string) (viewsPage, response) {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/share-links/"+id+"/views"+query, nil)
	var p viewsPage
	if res.statusCode == http.StatusOK {
		decodeData(t, res.body, &p)
	}
	return p, res
}

func ids(links []dto.ShareLinkResponse) []string {
	out := make([]string, len(links))
	for i := range links {
		out[i] = links[i].ID
	}
	return out
}

// Who a link is for is in the list, its details and the search, and never on
// the page of whoever opens it.
func TestShareActivity_Recipient(t *testing.T) {
	e := newPermEnv(t)
	dana := e.shareAsRole(t, "owner", map[string]any{"ttl": "24h", "recipient": "Dana 100%"})
	plain := e.shareAsRole(t, "owner", map[string]any{"ttl": "24h"})
	assert.Equal(t, "Dana 100%", dana.Recipient)
	assert.Empty(t, plain.Recipient)

	assert.Equal(t, []string{dana.ID}, ids(e.listLinks(t, "owner", "?search=dana")))
	assert.Equal(t, []string{dana.ID}, ids(e.listLinks(t, "owner", "?search=0%25")))
	d, _ := e.linkDetail(t, "owner", dana.ID)
	assert.Equal(t, "Dana 100%", d.Recipient)

	for _, query := range []string{"", "?reveal=true"} {
		res := publicGet(t, dana.Token, query)
		require.Equal(t, http.StatusOK, res.statusCode)
		assert.NotContains(t, string(res.body), "Dana")
	}
}

// Each status filter returns exactly the links in that state, and the state
// shown is what the public page does with the link.
func TestShareActivity_StatusFilter(t *testing.T) {
	e := newPermEnv(t)
	active := e.shareAsRole(t, "owner", map[string]any{"ttl": "24h"})
	revoked := e.shareAsRole(t, "owner", map[string]any{"ttl": "24h"})
	exhausted := e.shareAsRole(t, "owner", map[string]any{"ttl": "24h", "maxViews": 1})
	expired := e.shareAsRole(t, "owner", map[string]any{"ttl": "1h"})

	require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, "/share-links/"+revoked.ID, nil).statusCode)
	require.Equal(t, http.StatusOK, publicGet(t, exhausted.Token, "?reveal=true").statusCode)
	_, err := app.pool.Exec(t.Context(), `UPDATE share_links SET expires_at = now() - interval '1 minute' WHERE id = $1`, expired.ID)
	require.NoError(t, err)

	for status, want := range map[string]string{
		"active": active.ID, "revoked": revoked.ID, "exhausted": exhausted.ID, "expired": expired.ID,
	} {
		got := e.listLinks(t, "owner", "?status="+status)
		require.Lenf(t, got, 1, "status=%s", status)
		assert.Equal(t, want, got[0].ID, status)
		assert.Equal(t, status, got[0].State, "the state shown matches the filter")
	}
	assert.Equal(t, ids(e.listLinks(t, "owner", "?status=active")), ids(e.listLinks(t, "owner", "")), "active by default")
	assert.Len(t, e.listLinks(t, "owner", "?status=all"), 4)

	// By the secret's name or who made it, whom each names.
	got := e.listLinks(t, "owner", "")
	require.Len(t, got, 1)
	assert.NotEmpty(t, got[0].CreatorEmail)
	assert.Len(t, e.listLinks(t, "owner", "?search="+url.QueryEscape(got[0].CreatorEmail)), 1)
	assert.Len(t, e.listLinks(t, "owner", "?search="+url.QueryEscape(got[0].SecretLabel)), 1)
	assert.Empty(t, e.listLinks(t, "owner", "?search=%25"), "a percent sign is only itself")

	// What the public page does agrees with the state.
	assert.Equal(t, http.StatusOK, publicGet(t, active.Token, "").statusCode)
	for _, l := range []dto.CreatedShareLinkResponse{revoked, exhausted, expired} {
		assert.Equalf(t, http.StatusGone, publicGet(t, l.Token, "").statusCode, "link in state %s", l.State)
	}

	res := e.as(t, "owner", http.MethodGet, "/share-links?status=bogus", nil)
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "an unknown status is refused")
}

// The count, last viewed time and history agree, under concurrent views.
func TestShareActivity_HistoryAgreesWithCountUnderConcurrency(t *testing.T) {
	e := newPermEnv(t)
	link := e.shareAsRole(t, "owner", map[string]any{"ttl": "24h", "maxViews": 5})
	assert.Nil(t, link.LastViewedAt)

	require.Equal(t, http.StatusOK, publicGet(t, link.Token, "?reveal=true", withUserAgent(firefoxUA)).statusCode)

	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for range 8 {
		wg.Go(func() {
			if publicGet(t, link.Token, "?reveal=true").statusCode == http.StatusOK {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	assert.Equal(t, 4, ok, "5 views in all, never more")

	d, res := e.linkDetail(t, "owner", link.ID)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	assert.Equal(t, 5, d.ViewCount)
	require.NotNil(t, d.LastViewedAt)
	require.Len(t, d.Views, 5, "one history row per view")
	assert.Equal(t, *d.LastViewedAt, d.Views[0].ViewedAt, "the newest row is the last viewed time")

	var audited int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM audit_logs WHERE action = 'share_link.viewed' AND resource_id = $1`, link.ID).Scan(&audited))
	assert.Equal(t, 5, audited, "the audit log counts the same views")

	// The viewer's address and browser are for the creator only.
	oldest := d.Views[len(d.Views)-1]
	assert.Equal(t, "Firefox on Linux", oldest.Browser)
	assert.Equal(t, firefoxUA, oldest.UserAgent)
	assert.NotEmpty(t, oldest.IP)
	pub := publicGet(t, link.Token, "")
	assert.NotContains(t, string(pub.body), oldest.IP)
	assert.NotContains(t, string(pub.body), "Firefox")
}

// A link with no view limit keeps its newest 1,000 history rows: the 1,001st
// view still succeeds, and the count and audit log keep counting.
func TestShareActivity_UnlimitedLinkKeepsNewest1000(t *testing.T) {
	e := newPermEnv(t)
	link := e.shareAsRole(t, "owner", map[string]any{"ttl": "7d"})
	ctx := t.Context()
	_, err := app.pool.Exec(ctx, `
		INSERT INTO share_link_views (share_link_id, viewed_at)
		SELECT $1, now() - interval '1 hour' + n * interval '1 second' FROM generate_series(1, 1000) n`, link.ID)
	require.NoError(t, err)
	_, err = app.pool.Exec(ctx, `UPDATE share_links SET view_count = 1000 WHERE id = $1`, link.ID)
	require.NoError(t, err)
	var oldest string
	require.NoError(t, app.pool.QueryRow(ctx,
		`SELECT id FROM share_link_views WHERE share_link_id = $1 ORDER BY viewed_at LIMIT 1`, link.ID).Scan(&oldest))

	res := publicGet(t, link.Token, "?reveal=true")
	require.Equalf(t, http.StatusOK, res.statusCode, "the 1,001st view succeeds: %s", res.body)

	var rows int
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT count(*) FROM share_link_views WHERE share_link_id = $1`, link.ID).Scan(&rows))
	assert.Equal(t, 1000, rows)
	var gone int
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT count(*) FROM share_link_views WHERE id = $1`, oldest).Scan(&gone))
	assert.Zero(t, gone, "the oldest row was pruned")

	d, _ := e.linkDetail(t, "owner", link.ID)
	assert.Equal(t, 1001, d.ViewCount, "the counter still counts every view")
}

// The detail holds the newest 50 views; the cursor pages through the rest.
func TestShareActivity_ViewsPage(t *testing.T) {
	e := newPermEnv(t)
	link := e.shareAsRole(t, "owner", map[string]any{"ttl": "7d"})
	_, err := app.pool.Exec(t.Context(), `
		INSERT INTO share_link_views (share_link_id, viewed_at, ip_address, user_agent)
		SELECT $1, now() - interval '1 hour' + n * interval '1 second', '203.0.113.9', 'curl/8.5.0'
		FROM generate_series(1, 120) n`, link.ID)
	require.NoError(t, err)

	d, res := e.linkDetail(t, "owner", link.ID)
	require.Equal(t, http.StatusOK, res.statusCode)
	require.Len(t, d.Views, 50)
	require.NotEmpty(t, d.NextCursor)
	assert.Equal(t, "203.0.113.9", d.Views[0].IP)
	assert.Equal(t, "curl", d.Views[0].Browser)

	seen := map[string]bool{}
	for _, v := range d.Views {
		seen[v.ID] = true
	}
	cursor := d.NextCursor
	for pages := 0; cursor != ""; pages++ {
		require.Less(t, pages, 5, "paging ends")
		p, vres := e.linkViews(t, "owner", link.ID, "?cursor="+cursor)
		require.Equalf(t, http.StatusOK, vres.statusCode, "%s", vres.body)
		for _, v := range p.Views {
			require.Falsef(t, seen[v.ID], "view %s repeated across pages", v.ID)
			seen[v.ID] = true
		}
		cursor = p.NextCursor
	}
	assert.Len(t, seen, 120)

	_, res = e.linkViews(t, "owner", link.ID, "?cursor=garbage")
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
}

// The detail and the list follow one visibility rule: a member sees only
// their own links (another's is a 404), admins see all, viewers can't use
// share links, and nobody sees links into a vault they can't open.
func TestShareActivity_Visibility(t *testing.T) {
	e := newPermEnv(t)
	memberLink := e.shareAsRole(t, "member", map[string]any{"ttl": "24h"})
	ownerLink := e.shareAsRole(t, "owner", map[string]any{"ttl": "24h"})

	for _, role := range []string{"member", "admin", "owner"} {
		_, res := e.linkDetail(t, role, memberLink.ID)
		assert.Equalf(t, http.StatusOK, res.statusCode, "%s sees the member's link", role)
	}
	_, res := e.linkDetail(t, "member", ownerLink.ID)
	assert.Equal(t, http.StatusNotFound, res.statusCode, "a member can't see another person's link")
	_, res = e.linkViews(t, "member", ownerLink.ID, "")
	assert.Equal(t, http.StatusNotFound, res.statusCode, "nor its views")
	assert.Equal(t, []string{memberLink.ID}, ids(e.listLinks(t, "member", "")), "the list agrees")

	_, res = e.linkDetail(t, "viewer", memberLink.ID)
	assert.Equal(t, http.StatusForbidden, res.statusCode)

	// Another workspace can't see it either.
	other := newSecretEnv(t)
	res = app.do(t, http.MethodGet, "/api/v1/share-links/"+memberLink.ID, nil, withBearer(other.token), withWorkspace(other.ws))
	assert.Equal(t, http.StatusNotFound, res.statusCode)

	// Once the member can't open the vault, their link and its views are
	// gone from the detail and the list.
	res = e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/access/"+e.people["member"].id, nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	_, res = e.linkDetail(t, "member", memberLink.ID)
	assert.Equal(t, http.StatusNotFound, res.statusCode, "no links into a vault the viewer can't open")
	assert.Empty(t, e.listLinks(t, "member", "?status=all"))
	_, res = e.linkViews(t, "member", memberLink.ID, "")
	assert.Equal(t, http.StatusNotFound, res.statusCode)
}

// Opting in emails the creator when the link is opened: once per 5 minutes
// per link, even under concurrent views, and never with the secret, the
// link or its token.
func TestShareActivity_NotifiesTheCreatorAtMostOncePerWindow(t *testing.T) {
	e := newPermEnv(t)
	owner := e.people["owner"]
	quiet := e.shareAsRole(t, "owner", map[string]any{"ttl": "24h"})
	assert.False(t, quiet.NotifyOnView)
	loud := e.shareAsRole(t, "owner", map[string]any{"ttl": "24h", "notifyOnView": true})
	assert.True(t, loud.NotifyOnView)

	require.Equal(t, http.StatusOK, publicGet(t, quiet.Token, "?reveal=true").statusCode)
	assert.Empty(t, app.shareMail.To(owner.email), "notifications are opt-in")

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			assert.Equal(t, http.StatusOK, publicGet(t, loud.Token, "?reveal=true", withUserAgent(firefoxUA)).statusCode)
		})
	}
	wg.Wait()
	sent := app.shareMail.To(owner.email)
	require.Len(t, sent, 1, "ten simultaneous views send one email")
	assert.Equal(t, "Prod DB", sent[0].SecretLabel)
	assert.Equal(t, "Firefox on Linux", sent[0].Browser)

	// A later view inside the window sends nothing; after it, one more.
	require.Equal(t, http.StatusOK, publicGet(t, loud.Token, "?reveal=true").statusCode)
	assert.Len(t, app.shareMail.To(owner.email), 1)
	_, err := app.pool.Exec(t.Context(), `UPDATE share_links SET last_notified_at = now() - interval '6 minutes' WHERE id = $1`, loud.ID)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, publicGet(t, loud.Token, "?reveal=true").statusCode)
	assert.Len(t, app.shareMail.To(owner.email), 2)
}

// A failed view sends nothing: an exhausted link has no one to tell.
func TestShareActivity_FailedViewsAreNotRecordedOrNotified(t *testing.T) {
	e := newPermEnv(t)
	link := e.shareAsRole(t, "owner", map[string]any{"ttl": "24h", "maxViews": 1, "notifyOnView": true})
	require.Equal(t, http.StatusOK, publicGet(t, link.Token, "?reveal=true").statusCode)
	require.Equal(t, http.StatusGone, publicGet(t, link.Token, "?reveal=true").statusCode)
	d, _ := e.linkDetail(t, "owner", link.ID)
	assert.Len(t, d.Views, 1)
	assert.Len(t, app.shareMail.To(e.people["owner"].email), 1)
}

// View rows go with their link: deleted when the link is purged.
func TestShareActivity_ViewsGoWithTheirLink(t *testing.T) {
	e := newPermEnv(t)
	link := e.shareAsRole(t, "owner", map[string]any{"ttl": "1h"})
	require.Equal(t, http.StatusOK, publicGet(t, link.Token, "?reveal=true").statusCode)
	_, err := app.pool.Exec(t.Context(), `DELETE FROM share_links WHERE id = $1`, link.ID)
	require.NoError(t, err)
	var n int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM share_link_views WHERE share_link_id = $1`, link.ID).Scan(&n))
	assert.Zero(t, n)
}
