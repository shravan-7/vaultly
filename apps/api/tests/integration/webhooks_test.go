//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/internal/webhook"
)

// Webhooks (Slice 10.2, ADR-074): the API manages them, the database queues
// a delivery with each audit entry, and the worker's dispatcher sends them.

// loopbackOnly is the operator allowing the test receivers' network.
var loopbackOnly = webhook.Policy{Allowed: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}}

type received struct {
	header http.Header
	body   []byte
}

func (r *received) payload(t *testing.T) service.WebhookPayload {
	t.Helper()
	var p service.WebhookPayload
	require.NoError(t, json.Unmarshal(r.body, &p))
	return p
}

// receiver is an endpoint that answers with status and keeps what it got.
type receiver struct {
	*httptest.Server
	mu     sync.Mutex
	status int
	got    []received
	// before runs when a request comes, before it's answered.
	before func()
}

func newReceiver(t *testing.T) *receiver {
	t.Helper()
	rc := &receiver{status: http.StatusOK}
	rc.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if rc.before != nil {
			rc.before()
		}
		rc.mu.Lock()
		defer rc.mu.Unlock()
		rc.got = append(rc.got, received{r.Header.Clone(), body})
		w.WriteHeader(rc.status)
		_, _ = w.Write([]byte("noted"))
	}))
	t.Cleanup(rc.Close)
	return rc
}

func (rc *receiver) answer(status int) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	rc.status = status
}

func (rc *receiver) all() []received {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return append([]received(nil), rc.got...)
}

func newDispatcher(mailer service.WebhookDisabledMailer) *service.WebhookDispatcher {
	return newLoggingDispatcher(mailer, zap.NewNop())
}

func newLoggingDispatcher(mailer service.WebhookDisabledMailer, log *zap.Logger) *service.WebhookDispatcher {
	db := &database.Pool{Pool: app.pool}
	return service.NewWebhookDispatcher(&service.WebhookDispatcherDeps{
		Store: postgres.NewWebhookStore(db), Sealer: app.cipher, Sender: webhook.NewSender(loopbackOnly),
		Managers: postgres.NewVaultGrantStore(db), Tx: postgres.NewTransactor(db), Audit: postgres.NewAuditStore(db),
		Notifications: app.notifications, Mailer: mailer, WebURL: "https://vaultly.test", Log: log,
	})
}

// dispatch sends everything that's due and returns how many attempts that was.
func dispatch(t *testing.T, d *service.WebhookDispatcher) int {
	t.Helper()
	total := 0
	for {
		n, err := d.DispatchDue(t.Context())
		require.NoError(t, err)
		if n == 0 {
			return total
		}
		total += n
	}
}

func createWebhook(t *testing.T, token, ws, url string, events ...string) dto.CreatedWebhookResponse {
	t.Helper()
	app.reverify(t, token)
	res := app.do(t, http.MethodPost, "/api/v1/webhooks", map[string]any{"name": "Hook", "url": url, "events": events},
		withBearer(token), withWorkspace(ws))
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var w dto.CreatedWebhookResponse
	decodeData(t, res.body, &w)
	return w
}

func (e secretEnv) createWebhook(t *testing.T, url string, events ...string) dto.CreatedWebhookResponse {
	t.Helper()
	return createWebhook(t, e.token, e.ws, url, events...)
}

func (e permEnv) webhook(t *testing.T, id string) dto.WebhookDetailResponse {
	t.Helper()
	res := e.as(t, "owner", http.MethodGet, "/webhooks/"+id, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var w dto.WebhookDetailResponse
	decodeData(t, res.body, &w)
	return w
}

func (e permEnv) renameVault(t *testing.T, name string) {
	t.Helper()
	res := e.as(t, "owner", http.MethodPatch, "/vaults/"+e.vault, map[string]any{"name": name})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

// An event the webhook chose arrives signed, says who did what, and never
// holds a secret's value; one it didn't choose doesn't arrive.
func TestWebhooks_DeliverSignedEvents(t *testing.T) {
	e := newPermEnv(t)
	rc := newReceiver(t)
	w := createWebhook(t, e.people["owner"].token, e.ws, rc.URL+"/T0/path-token", service.AuditSecretCreated, service.AuditSecretViewed)
	assert.NotContains(t, w.Host, "path-token", "only the host is shown")
	var stored string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT w::text FROM webhooks w WHERE id = $1`, w.ID).Scan(&stored))
	assert.NotContains(t, stored, "path-token")
	assert.NotContains(t, stored, w.Secret)

	s := e.secretAs(t, "member", map[string]any{"label": "Prod DB"})
	res := e.as(t, "member", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+s.ID+"?reveal=true", nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	e.renameVault(t, "Renamed")

	assert.Equal(t, 2, dispatch(t, newDispatcher(nil)))
	got := rc.all()
	require.Len(t, got, 2)
	types := map[string]service.WebhookPayload{}
	for i := range got {
		r := &got[i]
		assert.NotContains(t, string(r.body), "hunter2")
		sig, err := service.SignWebhook(w.Secret, r.header.Get("Webhook-Id"), r.header.Get("Webhook-Timestamp"), r.body)
		require.NoError(t, err)
		assert.Equal(t, sig, r.header.Get("Webhook-Signature"))
		p := r.payload(t)
		assert.Equal(t, p.Data.ID, r.header.Get("Webhook-Id"), "one event, one id")
		types[p.Type] = p
	}
	p, ok := types[service.AuditSecretCreated]
	require.True(t, ok)
	assert.Equal(t, e.ws, p.Data.Workspace.ID)
	assert.Equal(t, e.people["member"].email, p.Data.Actor.Email)
	assert.Equal(t, service.WebhookResource{Type: "secret", ID: s.ID, Label: "Prod DB"}, *p.Data.Resource)
	assert.NotEmpty(t, p.Data.IPAddress)
	assert.Contains(t, string(p.Data.Metadata), e.vault)

	d := e.webhook(t, w.ID)
	require.Len(t, d.Deliveries, 2)
	for _, x := range d.Deliveries {
		assert.Equal(t, service.WebhookDelivered, x.Status)
		assert.Equal(t, 1, x.Attempts)
		assert.Equal(t, http.StatusOK, *x.ResponseStatus)
		assert.Equal(t, "noted", x.ResponseBody)
		assert.Nil(t, x.NextAttemptAt)
	}
	assert.Equal(t, service.WebhookDelivered, *d.LastStatus)
	assert.Zero(t, dispatch(t, newDispatcher(nil)), "sent once")
}

// An event that's rolled back is never sent: the delivery is part of the
// event's transaction.
func TestWebhooks_QueuedWithTheEvent(t *testing.T) {
	e := newPermEnv(t)
	w := createWebhook(t, e.people["owner"].token, e.ws, newReceiver(t).URL, service.AuditVaultUpdated)
	queued := func() (n int) {
		require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM webhook_deliveries WHERE webhook_id = $1`, w.ID).Scan(&n))
		return n
	}
	const insert = `INSERT INTO audit_logs (workspace_id, actor_email, action, resource_type) VALUES ($1, 'system', 'vault.updated', 'vault')`
	tx, err := app.pool.Begin(t.Context())
	require.NoError(t, err)
	_, err = tx.Exec(t.Context(), insert, e.ws)
	require.NoError(t, err)
	require.NoError(t, tx.Rollback(t.Context()))
	assert.Zero(t, queued())
	_, err = app.pool.Exec(t.Context(), insert, e.ws)
	require.NoError(t, err)
	assert.Equal(t, 1, queued())
}

// Only the owner and admins, only here, and only after confirming who they
// are.
func TestWebhooks_WhoMayManage(t *testing.T) {
	e := newPermEnv(t)
	w := createWebhook(t, e.people["admin"].token, e.ws, "https://hooks.example.com/x", service.AuditVaultCreated)
	body := map[string]any{"name": "x", "url": "https://hooks.example.com", "events": []string{service.AuditVaultCreated}}
	for _, role := range []string{"member", "viewer"} {
		app.reverify(t, e.people[role].token)
		for _, c := range [][2]string{
			{http.MethodGet, ""},
			{http.MethodPost, ""},
			{http.MethodGet, "/" + w.ID},
			{http.MethodPatch, "/" + w.ID},
			{http.MethodDelete, "/" + w.ID},
			{http.MethodPost, "/" + w.ID + "/test"},
			{http.MethodPost, "/" + w.ID + "/rotate-secret"},
			{http.MethodPost, "/" + w.ID + "/deliveries/" + uuid.NewString() + "/redeliver"},
		} {
			res := e.as(t, role, c[0], "/webhooks"+c[1], body)
			assert.Equal(t, http.StatusForbidden, res.statusCode, "%s %s %s", role, c[0], c[1])
		}
	}

	// The owner hasn't confirmed it's them lately.
	app.expireReverification(t, e.people["owner"].id)
	for _, c := range [][2]string{{http.MethodPost, ""}, {http.MethodPatch, "/" + w.ID}, {http.MethodPost, "/" + w.ID + "/rotate-secret"}} {
		res := e.as(t, "owner", c[0], "/webhooks"+c[1], body)
		assert.Equal(t, http.StatusForbidden, res.statusCode)
		assert.Contains(t, string(res.body), "reverification_required")
	}

	// Another workspace's owner sees nothing of it.
	other := app.newPerson(t)
	ws := app.createWorkspace(t, other.token, "Elsewhere").ID
	app.reverify(t, other.token)
	for _, c := range [][2]string{
		{http.MethodGet, ""},
		{http.MethodPatch, ""},
		{http.MethodDelete, ""},
		{http.MethodPost, "/test"},
		{http.MethodPost, "/rotate-secret"},
		{http.MethodPost, "/deliveries/" + uuid.NewString() + "/redeliver"},
	} {
		res := app.do(t, c[0], "/api/v1/webhooks/"+w.ID+c[1], body, withBearer(other.token), withWorkspace(ws))
		assert.Equal(t, http.StatusNotFound, res.statusCode, "%s %s", c[0], c[1])
	}
}

func TestWebhooks_Validation(t *testing.T) {
	e := newPermEnv(t)
	owner := e.people["owner"]
	app.reverify(t, owner.token)
	post := func(body map[string]any) response { return e.as(t, "owner", http.MethodPost, "/webhooks", body) }
	events := []string{service.AuditVaultCreated}
	for field, body := range map[string]map[string]any{
		"name":   {"name": "  ", "url": "https://hooks.example.com", "events": events},
		"url":    {"name": "x", "url": "ftp://hooks.example.com", "events": events},
		"events": {"name": "x", "url": "https://hooks.example.com", "events": []string{"made.up"}},
	} {
		res := post(body)
		assert.Equal(t, http.StatusBadRequest, res.statusCode, field)
		assert.Contains(t, string(res.body), `"field":"`+field+`"`)
	}
	res := post(map[string]any{"name": "x", "url": "https://169.254.169.254/latest/meta-data", "events": events})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "the cloud's metadata service")

	for range service.WebhookMaxPerSpace {
		require.Equal(t, http.StatusCreated, post(map[string]any{"name": "x", "url": "https://hooks.example.com", "events": events}).statusCode)
	}
	res = post(map[string]any{"name": "x", "url": "https://hooks.example.com", "events": events})
	assert.Equal(t, http.StatusConflict, res.statusCode)
}

// Changing, rotating, turning off and on, and deleting; each is in the
// audit log, without the URL or the secret.
func TestWebhooks_Lifecycle(t *testing.T) {
	e := newPermEnv(t)
	rc := newReceiver(t)
	w := createWebhook(t, e.people["owner"].token, e.ws, "https://hooks.example.com/old-token", service.AuditVaultUpdated)
	path := "/webhooks/" + w.ID
	d := newDispatcher(nil)

	res := e.as(t, "owner", http.MethodPatch, path, map[string]any{"name": "Deploys", "url": rc.URL + "/new-token"})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = e.as(t, "owner", http.MethodPost, path+"/rotate-secret", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var rotated dto.WebhookSecretResponse
	decodeData(t, res.body, &rotated)
	assert.NotEqual(t, w.Secret, rotated.Secret)

	e.renameVault(t, "One")
	require.Equal(t, 1, dispatch(t, d))
	got := rc.all()[0]
	sig, err := service.SignWebhook(rotated.Secret, got.header.Get("Webhook-Id"), got.header.Get("Webhook-Timestamp"), got.body)
	require.NoError(t, err)
	assert.Equal(t, sig, got.header.Get("Webhook-Signature"), "the new secret signs")

	// Off: what was queued is dropped, and nothing more is.
	e.renameVault(t, "Two")
	res = e.as(t, "owner", http.MethodPatch, path, map[string]any{"enabled": false})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	e.renameVault(t, "Three")
	assert.Zero(t, dispatch(t, d))
	detail := e.webhook(t, w.ID)
	assert.False(t, detail.Enabled)
	assert.Nil(t, detail.DisabledReason, "a person did it")
	require.Len(t, detail.Deliveries, 2)
	dropped := detail.Deliveries[0]
	assert.Equal(t, service.WebhookFailed, dropped.Status)
	res = e.as(t, "owner", http.MethodPost, path+"/deliveries/"+dropped.ID+"/redeliver", nil)
	assert.Equal(t, http.StatusConflict, res.statusCode, "it's off")

	// A test goes out all the same.
	res = e.as(t, "owner", http.MethodPost, path+"/test", nil)
	require.Equal(t, http.StatusAccepted, res.statusCode, string(res.body))
	require.Equal(t, 1, dispatch(t, d))
	last := rc.all()[1]
	assert.Equal(t, service.WebhookTestEvent, last.payload(t).Type)

	// On again: a dropped one can be sent after all.
	res = e.as(t, "owner", http.MethodPatch, path, map[string]any{"enabled": true})
	require.Equal(t, http.StatusOK, res.statusCode)
	res = e.as(t, "owner", http.MethodPost, path+"/deliveries/"+dropped.ID+"/redeliver", nil)
	require.Equal(t, http.StatusAccepted, res.statusCode, string(res.body))
	res = e.as(t, "owner", http.MethodPost, path+"/deliveries/"+dropped.ID+"/redeliver", nil)
	assert.Equal(t, http.StatusConflict, res.statusCode, "already on its way")
	require.Equal(t, 1, dispatch(t, d))
	res = e.as(t, "owner", http.MethodPost, path+"/deliveries/"+uuid.NewString()+"/redeliver", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode)

	res = e.as(t, "owner", http.MethodDelete, path, nil)
	require.Equal(t, http.StatusNoContent, res.statusCode)
	assert.Equal(t, http.StatusNotFound, e.as(t, "owner", http.MethodGet, path, nil).statusCode)
	e.renameVault(t, "Four")
	assert.Zero(t, dispatch(t, d))

	var log string
	var n int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*), string_agg(action || metadata::text, ' ')
		FROM audit_logs WHERE resource_id = $1`, w.ID).Scan(&n, &log))
	assert.Equal(t, 6, n, "created, updated ×3, rotated, deleted: %s", log)
	for _, hidden := range []string{"old-token", "new-token", w.Secret, rotated.Secret} {
		assert.NotContains(t, log, hidden)
	}
}

// A failed delivery is tried again later with the same id; after the last
// attempt it has failed.
func TestWebhooks_RetriesWithBackoff(t *testing.T) {
	e := newPermEnv(t)
	rc := newReceiver(t)
	rc.answer(http.StatusInternalServerError)
	w := createWebhook(t, e.people["owner"].token, e.ws, rc.URL, service.AuditVaultUpdated)
	d := newDispatcher(nil)
	e.renameVault(t, "One")
	due := func() {
		_, err := app.pool.Exec(t.Context(), `UPDATE webhook_deliveries SET next_attempt_at = now() WHERE webhook_id = $1`, w.ID)
		require.NoError(t, err)
	}

	require.Equal(t, 1, dispatch(t, d), "then it waits")
	x := e.webhook(t, w.ID).Deliveries[0]
	assert.Equal(t, service.WebhookPending, x.Status)
	assert.Equal(t, http.StatusInternalServerError, *x.ResponseStatus)
	next, err := time.Parse(time.RFC3339, *x.NextAttemptAt)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(30*time.Second), next, 10*time.Second)

	for range 7 {
		due()
		require.Equal(t, 1, dispatch(t, d))
	}
	detail := e.webhook(t, w.ID)
	assert.Equal(t, service.WebhookFailed, detail.Deliveries[0].Status)
	assert.Equal(t, 8, detail.Deliveries[0].Attempts)
	assert.True(t, detail.Enabled, "one bad event isn't three days")
	assert.NotNil(t, detail.FailingSince)
	due()
	assert.Zero(t, dispatch(t, d))
	ids := map[string]bool{}
	for _, r := range rc.all() {
		ids[r.header.Get("Webhook-Id")] = true
	}
	assert.Len(t, ids, 1)

	rc.answer(http.StatusNoContent)
	e.renameVault(t, "Two")
	require.Equal(t, 1, dispatch(t, d))
	assert.Nil(t, e.webhook(t, w.ID).FailingSince, "a success clears it")
}

// A webhook failing for three days is turned off when a delivery runs out
// of attempts, and one that answers 410 at once; the owner and admins hear.
func TestWebhooks_TurnedOffWhenItKeepsFailing(t *testing.T) {
	for reason, status := range map[string]int{
		service.WebhookDisabledFailing: http.StatusBadGateway, service.WebhookDisabledGone: http.StatusGone,
	} {
		t.Run(reason, func(t *testing.T) {
			e := newPermEnv(t)
			rc := newReceiver(t)
			rc.answer(status)
			w := createWebhook(t, e.people["owner"].token, e.ws, rc.URL, service.AuditVaultUpdated)
			mailer := mock.NewWebhookDisabledMailer()
			app.muteEmail(t, e.people["admin"], service.NotifyWebhookDisabled)
			e.renameVault(t, "One")
			if reason == service.WebhookDisabledFailing {
				_, err := app.pool.Exec(t.Context(), `UPDATE webhooks SET failing_since = now() - interval '73 hours' WHERE id = $1`, w.ID)
				require.NoError(t, err)
				_, err = app.pool.Exec(t.Context(), `UPDATE webhook_deliveries SET attempts = 7 WHERE webhook_id = $1`, w.ID)
				require.NoError(t, err)
			}
			require.Equal(t, 1, dispatch(t, newDispatcher(mailer)))

			detail := e.webhook(t, w.ID)
			assert.False(t, detail.Enabled)
			assert.Equal(t, reason, *detail.DisabledReason)
			for _, role := range []string{"owner", "admin"} {
				n := app.only(t, e.people[role], service.NotifyWebhookDisabled)
				assert.Equal(t, "Hook", n.Data.WebhookName)
				assert.Equal(t, w.ID, n.Data.WebhookID.String())
			}
			assert.Empty(t, app.notificationsOf(t, e.people["member"], "").ofKind(service.NotifyWebhookDisabled))
			assert.Len(t, mailer.To(e.people["owner"].email), 1)
			assert.Empty(t, mailer.To(e.people["admin"].email), "turned off")
			var by string
			require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT actor_email FROM audit_logs WHERE resource_id = $1 AND action = $2`,
				w.ID, service.AuditWebhookDisabled).Scan(&by))
			assert.Equal(t, "system", by)
		})
	}
}

// Workers never send the same delivery at once, the limits per webhook and
// per workspace hold across them, and a worker that died is taken over from.
func TestWebhooks_Claiming(t *testing.T) {
	e := newPermEnv(t)
	other := app.newPerson(t)
	otherWS := app.createWorkspace(t, other.token, "Elsewhere").ID
	queue := func(id string, n int) {
		_, err := app.pool.Exec(t.Context(), `INSERT INTO webhook_deliveries (webhook_id, event) SELECT $1, 'webhook.test' FROM generate_series(1, $2)`, id, n)
		require.NoError(t, err)
	}
	busy := map[string]bool{}
	for range 3 {
		w := createWebhook(t, e.people["owner"].token, e.ws, "https://busy.example.com", service.AuditVaultUpdated)
		busy[w.ID] = true
		queue(w.ID, 12)
	}
	quiet := createWebhook(t, other.token, otherWS, "https://quiet.example.com", service.AuditVaultDeleted)
	queue(quiet.ID, 1)

	store := postgres.NewWebhookStore(&database.Pool{Pool: app.pool})
	limits := &service.WebhookClaim{Batch: 20, PerWebhook: 3, PerWorkspace: 7, Lease: time.Minute}
	var mu sync.Mutex
	seen, perHook := map[uuid.UUID]int{}, map[string]int{}
	var claimErrs []error
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			got, claimErr := store.Claim(t.Context(), limits)
			mu.Lock()
			defer mu.Unlock()
			claimErrs = append(claimErrs, claimErr)
			for i := range got {
				seen[got[i].ID]++
				perHook[got[i].WebhookID.String()]++
			}
		})
	}
	wg.Wait()
	for _, claimErr := range claimErrs {
		require.NoError(t, claimErr)
	}
	for id, n := range seen {
		assert.Equal(t, 1, n, id)
	}
	ofBusy := 0
	for id := range busy {
		assert.LessOrEqual(t, perHook[id], 3)
		ofBusy += perHook[id]
	}
	assert.Equal(t, 7, ofBusy, "a workspace's share, whatever is queued")
	assert.Equal(t, 1, perHook[quiet.ID])

	// The lease runs out: due again, and a late answer for the old claim
	// changes nothing.
	_, err := app.pool.Exec(t.Context(), `UPDATE webhook_deliveries SET next_attempt_at = now() - interval '1 second',
		claimed_until = now() - interval '1 second' WHERE webhook_id = $1`, quiet.ID)
	require.NoError(t, err)
	again, err := store.Claim(t.Context(), limits)
	require.NoError(t, err)
	require.Len(t, again, 1, "the busy workspace has its share already")
	assert.Equal(t, quiet.ID, again[0].WebhookID.String())
	assert.Equal(t, 2, again[0].Attempts)
	ok, err := store.Finish(t.Context(), &service.WebhookAttempt{ID: again[0].ID, Attempts: 1, Status: service.WebhookDelivered, NextAt: time.Now()})
	require.NoError(t, err)
	assert.False(t, ok)
}

// A receiver that hangs holds up nobody else's deliveries.
func TestWebhooks_SlowReceiverHoldsUpNobody(t *testing.T) {
	e := newPermEnv(t)
	slow, quick := newReceiver(t), newReceiver(t)
	release := make(chan struct{})
	slow.before = func() { <-release }
	createWebhook(t, e.people["owner"].token, e.ws, slow.URL, service.AuditVaultUpdated)
	createWebhook(t, e.people["owner"].token, e.ws, quick.URL, service.AuditVaultCreated)
	for range 6 {
		e.renameVault(t, uuid.NewString())
	}

	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		newDispatcher(nil).Run(ctx)
	}()
	defer func() {
		close(release)
		cancel()
		<-stopped
	}()
	time.Sleep(300 * time.Millisecond) // the slow ones are on their way
	app.createVault(t, e.people["owner"].token, e.ws, map[string]string{"name": "Prompt"})
	assert.Eventually(t, func() bool { return len(quick.all()) == 1 }, 5*time.Second, 50*time.Millisecond)
}

// Deliveries answered together don't deadlock, and each keeps its own
// answer though the first turned the webhook off.
func TestWebhooks_SettlingTogether(t *testing.T) {
	e := newPermEnv(t)
	rc := newReceiver(t)
	rc.answer(http.StatusGone)
	var together sync.WaitGroup
	together.Add(5)
	rc.before = func() { together.Done(); together.Wait() }
	w := createWebhook(t, e.people["owner"].token, e.ws, rc.URL, service.AuditVaultUpdated)
	for range 5 {
		e.renameVault(t, uuid.NewString())
	}
	core, logs := observer.New(zap.ErrorLevel)
	require.Equal(t, 5, dispatch(t, newLoggingDispatcher(nil, zap.New(core))))
	assert.Empty(t, logs.All())
	detail := e.webhook(t, w.ID)
	assert.False(t, detail.Enabled)
	for _, x := range detail.Deliveries {
		assert.Equal(t, service.WebhookFailed, x.Status)
		if assert.NotNil(t, x.ResponseStatus) {
			assert.Equal(t, http.StatusGone, *x.ResponseStatus)
		}
	}
	assert.Len(t, app.notificationsOf(t, e.people["owner"], "").ofKind(service.NotifyWebhookDisabled), 1)
}

// What changes while a delivery is on its way: turning the webhook off
// keeps the answer it got, and an answer from a replaced URL doesn't count
// against the new one.
func TestWebhooks_ChangedInFlight(t *testing.T) {
	e := newPermEnv(t)
	rc := newReceiver(t)
	w := createWebhook(t, e.people["owner"].token, e.ws, rc.URL, service.AuditVaultUpdated)
	patch := func(body map[string]any) func() {
		return func() {
			res := e.as(t, "owner", http.MethodPatch, "/webhooks/"+w.ID, body)
			assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		}
	}

	rc.before = patch(map[string]any{"enabled": false})
	e.renameVault(t, "One")
	require.Equal(t, 1, dispatch(t, newDispatcher(nil)))
	x := e.webhook(t, w.ID).Deliveries[0]
	assert.Equal(t, service.WebhookDelivered, x.Status)
	assert.Equal(t, http.StatusOK, *x.ResponseStatus)

	patch(map[string]any{"enabled": true})()
	rc.answer(http.StatusGone)
	rc.before = patch(map[string]any{"url": "https://new.example.com/x"})
	e.renameVault(t, "Two")
	require.Equal(t, 1, dispatch(t, newDispatcher(nil)))
	detail := e.webhook(t, w.ID)
	assert.True(t, detail.Enabled)
	assert.Nil(t, detail.FailingSince)
	assert.Equal(t, service.WebhookPending, detail.Deliveries[0].Status, "it goes to the new URL next")
}

// A new URL starts with a clean slate.
func TestWebhooks_NewURLStartsAfresh(t *testing.T) {
	e := newPermEnv(t)
	w := createWebhook(t, e.people["owner"].token, e.ws, "https://old.example.com", service.AuditVaultUpdated)
	_, err := app.pool.Exec(t.Context(), `UPDATE webhooks SET failing_since = now() - interval '4 days' WHERE id = $1`, w.ID)
	require.NoError(t, err)
	res := e.as(t, "owner", http.MethodPatch, "/webhooks/"+w.ID, map[string]any{"name": "Renamed"})
	require.Equal(t, http.StatusOK, res.statusCode)
	assert.NotNil(t, e.webhook(t, w.ID).FailingSince)
	res = e.as(t, "owner", http.MethodPatch, "/webhooks/"+w.ID, map[string]any{"url": "https://new.example.com"})
	require.Equal(t, http.StatusOK, res.statusCode)
	assert.Nil(t, e.webhook(t, w.ID).FailingSince)
}

// A URL the master key can't open is a failed attempt, not an endless one.
func TestWebhooks_UndecryptableConfig(t *testing.T) {
	e := newPermEnv(t)
	w := createWebhook(t, e.people["owner"].token, e.ws, "https://hooks.example.com", service.AuditVaultUpdated)
	e.renameVault(t, "One")
	_, err := app.pool.Exec(t.Context(), `UPDATE webhooks SET config_enc = 'v1:AAAA', failing_since = now() - interval '4 days' WHERE id = $1`, w.ID)
	require.NoError(t, err)
	_, err = app.pool.Exec(t.Context(), `UPDATE webhook_deliveries SET attempts = 7 WHERE webhook_id = $1`, w.ID)
	require.NoError(t, err)
	require.Equal(t, 1, dispatch(t, newDispatcher(nil)))
	detail := e.webhook(t, w.ID)
	assert.Equal(t, service.WebhookFailed, detail.Deliveries[0].Status)
	assert.Contains(t, detail.Deliveries[0].Error, "decrypt")
	assert.False(t, detail.Enabled)
}

// Events the database records itself are sent too, and a deleted
// workspace's last event is its deletion.
func TestWebhooks_PurgedSecretAndDeletedWorkspace(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	rc := newReceiver(t)
	w := e.createWebhook(t, rc.URL, service.AuditSecretPurged, service.AuditWorkspaceDeleted)
	purge := func() {
		s := e.create(t, map[string]any{"type": "api_key", "label": "Old", "fields": map[string]string{"key": "k"}})
		e.trashAt(t, s.ID, thirtyDays+time.Hour)
	}
	purge()
	require.NoError(t, newTrashPurge(t, app.pool).PurgeTrashedSecrets(t.Context()))
	require.Equal(t, 1, dispatch(t, newDispatcher(nil)))
	assert.Equal(t, service.AuditSecretPurged, rc.all()[0].payload(t).Type)

	purge()
	res := app.do(t, http.MethodDelete, "/api/v1/workspaces/"+e.ws, nil, withBearer(e.token), withWorkspace(e.ws))
	require.Less(t, res.statusCode, 300, string(res.body))
	require.NoError(t, newTrashPurge(t, app.pool).PurgeTrashedSecrets(t.Context()))
	require.Equal(t, 1, dispatch(t, newDispatcher(nil)))
	assert.Equal(t, service.AuditWorkspaceDeleted, rc.all()[1].payload(t).Type)

	_, err := app.pool.Exec(t.Context(), `UPDATE workspaces SET deleted_at = now() - interval '31 days' WHERE id = $1`, e.ws)
	require.NoError(t, err)
	require.NoError(t, newDispatcher(nil).PurgeWebhookDeliveries(t.Context()))
	assert.Zero(t, countWhere(t, `SELECT count(*) FROM webhooks WHERE id = $1`, w.ID))
}

func TestWebhooks_Purge(t *testing.T) {
	e := newPermEnv(t)
	w := createWebhook(t, e.people["owner"].token, e.ws, "https://hooks.example.com", service.AuditVaultUpdated)
	_, err := app.pool.Exec(t.Context(), `INSERT INTO webhook_deliveries (webhook_id, event, status, created_at)
		SELECT $1, 'webhook.test', 'delivered', now() - make_interval(days => d) FROM unnest(ARRAY[29, 31]) d`, w.ID)
	require.NoError(t, err)
	require.NoError(t, newDispatcher(nil).PurgeWebhookDeliveries(t.Context()))
	assert.Len(t, e.webhook(t, w.ID).Deliveries, 1)

	_, err = app.pool.Exec(t.Context(), `UPDATE webhooks SET enabled = false, deleted_at = now() - interval '31 days' WHERE id = $1`, w.ID)
	require.NoError(t, err)
	require.NoError(t, newDispatcher(nil).PurgeWebhookDeliveries(t.Context()))
	var n int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM webhooks WHERE id = $1`, w.ID).Scan(&n))
	assert.Zero(t, n)
}

// A chat webhook gets a message instead of the signed payload, and an access
// request in it links to where it's reviewed, in the right workspace.
func TestWebhooks_ChatFormats(t *testing.T) {
	e := newAccessEnv(t)
	rc := newReceiver(t)
	app.reverify(t, e.people["admin"].token)
	for _, format := range []string{"slack", "discord", "teams"} {
		res := e.as(t, "admin", http.MethodPost, "/webhooks", map[string]any{
			"name": format, "format": format, "url": rc.URL, "events": []string{service.AuditAccessRequested},
		})
		require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
		var w dto.CreatedWebhookResponse
		decodeData(t, res.body, &w)
		assert.Equal(t, format, w.Format)
		assert.Empty(t, w.Secret, "a chat webhook has no signing secret")

		res = e.as(t, "admin", http.MethodPost, "/webhooks/"+w.ID+"/rotate-secret", nil)
		assert.Equal(t, http.StatusConflict, res.statusCode)
	}

	e.requestAccess(t, "member", "Need it for the migration")
	require.Equal(t, 3, dispatch(t, newDispatcher(nil)))
	link := "https://vaultly.test/access-requests?workspace=" + e.ws
	shapes := map[string]bool{}
	for _, r := range rc.all() {
		assert.Empty(t, r.header.Get("Webhook-Signature"))
		assert.Equal(t, "application/json", r.header.Get("Content-Type"))
		assert.Contains(t, string(r.body), "Need it for the migration")
		assert.Contains(t, string(r.body), link)
		var body map[string]any
		require.NoError(t, json.Unmarshal(r.body, &body))
		for _, k := range []string{"text", "embeds", "attachments"} {
			if _, ok := body[k]; ok {
				shapes[k] = true
			}
		}
	}
	assert.Len(t, shapes, 3, "each its own shape")

	res := e.as(t, "admin", http.MethodPost, "/webhooks", map[string]any{
		"name": "X", "format": "irc", "url": rc.URL, "events": []string{service.AuditAccessRequested},
	})
	require.Equal(t, http.StatusBadRequest, res.statusCode)
}
