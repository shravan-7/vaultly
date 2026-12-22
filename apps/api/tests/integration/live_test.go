//go:build integration

package integration

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/background"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/live"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// liveWait is long enough for anything that is going to arrive.
const liveWait = 5 * time.Second

// liveStream is an open GET /events, read in the background.
type liveStream struct {
	topics chan string
	ended  chan struct{}
	header http.Header
}

func openStream(t *testing.T, base, token, ws string) (stream *liveStream, status int) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v1/events", http.NoBody)
	require.NoError(t, err)
	withBearer(token)(req)
	withWorkspace(ws)(req)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { cancel(); _ = res.Body.Close() })
	if res.StatusCode != http.StatusOK {
		return nil, res.StatusCode
	}
	s := &liveStream{topics: make(chan string, 100), ended: make(chan struct{}), header: res.Header}
	lines := bufio.NewScanner(res.Body)
	require.True(t, lines.Scan())
	require.Equal(t, "event: ready", lines.Text())
	go func() {
		defer close(s.ended)
		for lines.Scan() {
			data, ok := strings.CutPrefix(lines.Text(), "data: ")
			var e struct{ Topics []string }
			if !ok || json.Unmarshal([]byte(data), &e) != nil {
				continue
			}
			for _, topic := range e.Topics {
				s.topics <- topic
			}
		}
	}()
	return s, res.StatusCode
}

// stream opens role's stream on the suite's server.
func (e permEnv) stream(t *testing.T, role string) *liveStream {
	t.Helper()
	return e.streamOn(t, app.server.URL, role)
}

func (e permEnv) streamOn(t *testing.T, base, role string) *liveStream {
	t.Helper()
	var s *liveStream
	// 503 until the instance has subscribed.
	require.Eventually(t, func() bool {
		var status int
		s, status = openStream(t, base, e.people[role].token, e.ws)
		return status == http.StatusOK
	}, liveWait, 50*time.Millisecond)
	return s
}

// hears waits for topic and returns the others that came before it.
func (s *liveStream) hears(t *testing.T, topic string) []string {
	t.Helper()
	var others []string
	timeout := time.After(liveWait)
	for {
		select {
		case got := <-s.topics:
			if got == topic {
				return others
			}
			others = append(others, got)
		case <-s.ended:
			require.Failf(t, "the stream ended", "waiting for %s", topic)
		case <-timeout:
			require.Failf(t, "not heard", "%s; heard %v", topic, others)
		}
	}
}

func (s *liveStream) ends(t *testing.T) {
	t.Helper()
	select {
	case <-s.ended:
	case <-time.After(liveWait):
		require.Fail(t, "the stream is still open")
	}
}

func (s *liveStream) isOpen(t *testing.T) {
	t.Helper()
	select {
	case <-s.ended:
		require.Fail(t, "the stream ended")
	default:
	}
}

func startInstance(t *testing.T, streams int) string {
	t.Helper()
	hub := live.NewHub(app.redis, zap.NewNop())
	stop := background.Start(hub.Run)
	server := httptest.NewServer(app.liveInstance(hub, streams))
	t.Cleanup(func() { hub.Shutdown(); server.Close(); stop() })
	return server.URL
}

func TestLive_ChangesReachOtherInstances(t *testing.T) {
	e := newPermEnv(t)
	other := startInstance(t, 100)
	admin, viewer := e.streamOn(t, other, "admin"), e.streamOn(t, other, "viewer")
	assert.Equal(t, "text/event-stream", admin.header.Get("Content-Type"))
	assert.Contains(t, admin.header.Get("Cache-Control"), "no-transform")
	assert.Equal(t, "no", admin.header.Get("X-Accel-Buffering"))

	// Made on the suite's server, heard on the other.
	e.secretFor(t)
	admin.hears(t, service.LiveSecrets)
	assert.NotContains(t, viewer.hears(t, service.LiveSecrets), service.LiveAudit, "the audit log isn't a viewer's")

	// A read changes only the audit log.
	res := e.as(t, "owner", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret+"?reveal=true", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = e.as(t, "owner", http.MethodPatch, "/vaults/"+e.vault, map[string]string{"name": "Renamed"})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Empty(t, viewer.hears(t, service.LiveVaults))
	admin.hears(t, service.LiveAudit)
}

// A workspace's changes stay in it.
func TestLive_OtherWorkspacesHearNothing(t *testing.T) {
	e := newPermEnv(t)
	outsider := app.newPerson(t)
	theirs := app.createWorkspace(t, outsider.token, "Elsewhere").ID
	s, status := openStream(t, app.server.URL, outsider.token, theirs)
	require.Equal(t, http.StatusOK, status)
	_, status = openStream(t, app.server.URL, outsider.token, e.ws)
	assert.Equal(t, http.StatusForbidden, status)

	mine := e.stream(t, "owner")
	e.secretFor(t)
	mine.hears(t, service.LiveSecrets)
	app.createVault(t, outsider.token, theirs, map[string]string{"name": "Theirs"})
	assert.NotContains(t, s.hears(t, service.LiveVaults), service.LiveSecrets)
}

func TestLive_Notifications(t *testing.T) {
	e := newPermEnv(t)
	admin, viewer := e.stream(t, "admin"), e.stream(t, "viewer")
	id := uuid.MustParse(e.people["admin"].id)
	ws := uuid.MustParse(e.ws)
	require.NoError(t, app.notifications.Notify(t.Context(), &service.NewNotification{
		WorkspaceID: &ws, Kind: service.NotifyAccessRequested,
	}, id))
	admin.hears(t, service.LiveNotifications)
	e.secretFor(t)
	assert.NotContains(t, viewer.hears(t, service.LiveSecrets), service.LiveNotifications)
}

func TestLive_LosingAccessEndsTheStream(t *testing.T) {
	e := newMgmtEnv(t)
	other := startInstance(t, 100)
	member, viewer := e.streamOn(t, other, "member"), e.streamOn(t, other, "viewer")

	res := e.remove(t, "owner", "member")
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	member.ends(t)
	viewer.isOpen(t)
	_, status := openStream(t, other, e.people["member"].token, e.ws)
	assert.Equal(t, http.StatusForbidden, status)

	// A new role is a new stream: it hears what the role may.
	res = e.changeRole(t, "owner", "viewer", "admin")
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	viewer.ends(t)
	promoted := e.streamOn(t, other, "viewer")
	e.secretFor(t)
	promoted.hears(t, service.LiveAudit)

	res = e.leave(t, "member2")
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	promoted.isOpen(t)
}

func TestLive_SigningOutEndsTheStream(t *testing.T) {
	e := newPermEnv(t)
	for _, path := range []string{"/auth/logout", "/auth/logout-all"} {
		role := map[string]string{"/auth/logout": "member", "/auth/logout-all": "viewer"}[path]
		s, bystander := e.stream(t, role), e.stream(t, "admin")
		res := e.as(t, role, http.MethodPost, path, nil)
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		s.ends(t)
		bystander.isOpen(t)
		_, status := openStream(t, app.server.URL, e.people[role].token, e.ws)
		assert.Equal(t, http.StatusUnauthorized, status, path)
	}
}

// The operator's commands sign people out without publishing anything: the
// stream finds out itself.
func TestLive_SignedOutUnannounced(t *testing.T) {
	e := newPermEnv(t)
	other := startInstance(t, 100)
	member, viewer := e.streamOn(t, other, "member"), e.streamOn(t, other, "viewer")
	quiet := service.NewAccessTokenService(postgres.NewAccessTokenStore(&database.Pool{Pool: app.pool}), zap.NewNop())
	require.NoError(t, quiet.RevokeAllForUser(t.Context(), uuid.MustParse(e.people["member"].id)))
	member.ends(t)
	time.Sleep(500 * time.Millisecond)
	viewer.isOpen(t)
}

// The same for a removal or a role nothing published, or whose event Redis
// lost.
func TestLive_RemovedUnannounced(t *testing.T) {
	e := newPermEnv(t)
	other := startInstance(t, 100)
	admin, member, viewer := e.streamOn(t, other, "admin"), e.streamOn(t, other, "member"), e.streamOn(t, other, "viewer")
	_, err := app.pool.Exec(t.Context(), `UPDATE workspace_memberships SET removed_at = now() WHERE workspace_id = $1 AND user_id = $2`, e.ws, e.people["member"].id)
	require.NoError(t, err)
	_, err = app.pool.Exec(t.Context(), `UPDATE workspace_memberships SET role = 'member' WHERE workspace_id = $1 AND user_id = $2`, e.ws, e.people["admin"].id)
	require.NoError(t, err)
	member.ends(t)
	admin.ends(t)
	viewer.isOpen(t)
}

// More events than wait their turn: only what polling makes up for is lost.
func TestLive_CloseIsNeverDropped(t *testing.T) {
	hub := live.NewHub(app.redis, zap.NewNop())
	defer background.Start(hub.Run)()
	user, ws := uuid.New(), uuid.New()
	var s *live.Stream
	require.Eventually(t, func() bool {
		var err error
		s, err = hub.Open(user, ws, false, time.Now())
		return err == nil
	}, liveWait, 20*time.Millisecond)
	pub := live.NewPublisher(app.redis, zap.NewNop())
	for range 3000 {
		pub.Publish(&service.LiveEvent{Workspace: &ws, Topics: []string{service.LiveShareLinks}})
	}
	pub.Publish(&service.LiveEvent{Workspace: &ws, Users: []uuid.UUID{user}, Close: true})
	defer background.Start(pub.Run)()
	select {
	case <-s.Closed():
	case <-time.After(liveWait):
		require.Fail(t, "not closed")
	}
}

// One admin decides: the others' bells no longer ask them to.
func TestLive_SettledNotifications(t *testing.T) {
	e := newAccessEnv(t)
	res := e.as(t, "viewer", http.MethodPost, "/access-requests", map[string]any{"vaultId": e.locked})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var r struct{ ID string }
	decodeData(t, res.body, &r)
	time.Sleep(500 * time.Millisecond) // what creating it said isn't this
	owner := e.stream(t, "owner")
	res = e.as(t, "admin", http.MethodPost, "/access-requests/"+r.ID+"/reject", map[string]any{})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	owner.hears(t, "notifications")
}

func TestLive_DeletedWorkspaceEndsEveryStream(t *testing.T) {
	e := newPermEnv(t)
	owner, viewer := e.stream(t, "owner"), e.stream(t, "viewer")
	res := app.do(t, http.MethodDelete, "/api/v1/workspaces/"+e.ws, map[string]string{"confirmName": "Acme"}, withBearer(e.people["owner"].token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	owner.ends(t)
	viewer.ends(t)
}

// The limit is per person, across instances, and a closed stream is free
// again.
func TestLive_Limit(t *testing.T) {
	e := newPermEnv(t)
	a, b := startInstance(t, 2), startInstance(t, 2)
	e.streamOn(t, a, "member")
	second := e.streamOn(t, b, "member")
	_, status := openStream(t, a, e.people["member"].token, e.ws)
	assert.Equal(t, http.StatusTooManyRequests, status)
	assert.Contains(t, scrapeMetrics(t, app.metrics.Handler()), `vaultly_rate_limit_refusals_total{scope="streams"} 1`)
	e.streamOn(t, a, "viewer")

	res := e.as(t, "member", http.MethodPost, "/auth/logout", nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	second.ends(t)
	require.Eventually(t, func() bool {
		n, err := app.redis.ZCard(t.Context(), "live:streams:"+e.people["member"].id).Result()
		return err == nil && n == 0
	}, liveWait, 50*time.Millisecond)
}

func TestLive_Refused(t *testing.T) {
	e := newSAEnv(t, "member")
	token := e.createToken(t, e.sa, map[string]any{"name": "ci"}).Token
	_, status := openStream(t, app.server.URL, token, e.ws)
	assert.Contains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, status, "service tokens have no pages")
	_, status = openStream(t, app.server.URL, "", e.ws)
	assert.Equal(t, http.StatusUnauthorized, status)
	// A body that never comes would hold up the first write, uncounted.
	res := e.as(t, "owner", http.MethodGet, "/events", map[string]string{"a": "b"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
}

// Without Redis nobody could be told to lose their stream, so none stays
// open; shutting down ends them too.
func TestLive_NoRedisNoStreams(t *testing.T) {
	user, ws := uuid.New(), uuid.New()
	down := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
	hub := live.NewHub(down, zap.NewNop())
	defer background.Start(hub.Run)()
	_, err := hub.Open(user, ws, true, time.Now())
	require.ErrorIs(t, err, live.ErrUnavailable)

	hub = live.NewHub(app.redis, zap.NewNop())
	stop := background.Start(hub.Run)
	var s *live.Stream
	require.Eventually(t, func() bool {
		s, err = hub.Open(user, ws, true, time.Now())
		return err == nil
	}, liveWait, 20*time.Millisecond)
	stop()
	select {
	case <-s.Closed():
	case <-time.After(liveWait):
		require.Fail(t, "the stream outlived its subscription")
	}
}

// Access that ends while a stream's checks run refuses the stream.
func TestLive_ClosedWhileOpening(t *testing.T) {
	user, ws := uuid.New(), uuid.New()
	hub := live.NewHub(app.redis, zap.NewNop())
	defer background.Start(hub.Run)()
	pub := live.NewPublisher(app.redis, zap.NewNop())
	defer background.Start(pub.Run)()
	started := time.Now()
	var s *live.Stream
	require.Eventually(t, func() bool {
		var err error
		s, err = hub.Open(user, ws, false, started)
		return err == nil
	}, liveWait, 20*time.Millisecond)
	pub.Publish(&service.LiveEvent{Users: []uuid.UUID{user}, Close: true})
	select {
	case <-s.Closed():
	case <-time.After(liveWait):
		require.Fail(t, "not closed")
	}
	_, err := hub.Open(user, ws, false, started)
	require.ErrorIs(t, err, live.ErrAccessChanged)
	_, err = hub.Open(user, ws, false, time.Now())
	require.NoError(t, err)
}
