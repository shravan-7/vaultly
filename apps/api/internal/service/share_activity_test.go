package service_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

type shareMailer struct {
	mu   sync.Mutex
	sent []service.ShareOpenedEmail
}

func (m *shareMailer) SendShareOpenedEmail(_ context.Context, e *service.ShareOpenedEmail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, *e)
	return nil
}

func (m *shareMailer) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

// withMailer rebuilds the fixture's service with a mailer.
func (f *shareFixture) withMailer(m service.ShareOpenedMailer) {
	f.shares = service.NewShareService(&service.ShareDeps{
		Links: f.links, Secrets: f.store, Vaults: f.vaults, Cipher: f.cipher,
		Unlocks: mock.NewShareUnlockStore(), Throttle: mock.NewLoginThrottle(), Audit: f.audit,
		Tx: mock.NewTransactor(), Mailer: m, BcryptCost: 4,
	})
}

func browserCtx(ctx context.Context) context.Context {
	return service.WithRequestInfo(ctx, service.RequestInfo{
		IP:        "203.0.113.7",
		UserAgent: "Mozilla/5.0 (X11; Linux x86_64; rv:130.0) Gecko/20100101 Firefox/130.0",
	})
}

// Each view adds one history row with the viewer's address and browser, and
// the detail shows them, newest first.
func TestShareActivity_ViewsAreRecorded(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "1h", MaxViews: intPtr(5)})

	for range 3 {
		_, _, err := f.shares.Reveal(browserCtx(ctx), created.Token, "")
		require.NoError(t, err)
	}
	detail, err := f.shares.Detail(ctx, f.ws, created.Link.ID)
	require.NoError(t, err)
	assert.Equal(t, 3, detail.Link.ViewCount)
	require.NotNil(t, detail.Link.LastViewedAt)
	require.Len(t, detail.Views.Views, 3, "the history agrees with the count")
	assert.Equal(t, "203.0.113.7", detail.Views.Views[0].IP)
	assert.Equal(t, "Firefox on Linux", detail.Views.Views[0].Browser())
	assert.Empty(t, detail.Views.NextCursor)
}

func TestShareActivity_UnlimitedLinkKeepsNewestRows(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "1h"})
	for range service.ShareViewHistoryMax + 1 {
		_, _, err := f.shares.Reveal(ctx, created.Token, "")
		require.NoError(t, err, "the 1,001st view still succeeds")
	}
	assert.Len(t, f.links.Views(created.Link.ID), service.ShareViewHistoryMax)
	detail, err := f.shares.Detail(ctx, f.ws, created.Link.ID)
	require.NoError(t, err)
	assert.Equal(t, service.ShareViewHistoryMax+1, detail.Link.ViewCount, "the counter counts every view")
}

func TestShareActivity_ViewsPageByCursor(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "1h"})
	for range service.ShareViewsPageSize + 5 {
		_, _, err := f.shares.Reveal(ctx, created.Token, "")
		require.NoError(t, err)
	}
	detail, err := f.shares.Detail(ctx, f.ws, created.Link.ID)
	require.NoError(t, err)
	require.Len(t, detail.Views.Views, service.ShareViewsPageSize)
	require.NotEmpty(t, detail.Views.NextCursor)

	older, err := f.shares.Views(ctx, f.ws, created.Link.ID, detail.Views.NextCursor, service.ShareViewsPageSize)
	require.NoError(t, err)
	assert.Len(t, older.Views, 5)
	assert.Empty(t, older.NextCursor)

	_, err = f.shares.Views(ctx, f.ws, created.Link.ID, "garbage", 10)
	require.ErrorIs(t, err, service.ErrInvalidAuditCursor)
}

// A member sees only their own links: another member's answers as not found.
func TestShareActivity_DetailVisibility(t *testing.T) {
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "1h"})
	mine := asRole(context.Background(), service.RoleMember, f.user)
	_, err := f.shares.Detail(mine, f.ws, created.Link.ID)
	require.NoError(t, err)
	_, err = f.shares.Views(mine, f.ws, created.Link.ID, "", 10)
	require.NoError(t, err)

	otherID := uuid.New()
	other := asRole(context.Background(), service.RoleMember, otherID)
	_, err = f.shares.Detail(other, f.ws, created.Link.ID)
	require.ErrorIs(t, err, service.ErrShareLinkNotFound)
	_, err = f.shares.Views(other, f.ws, created.Link.ID, "", 10)
	require.ErrorIs(t, err, service.ErrShareLinkNotFound)

	admin := asRole(context.Background(), service.RoleAdmin, otherID)
	_, err = f.shares.Detail(admin, f.ws, created.Link.ID)
	require.NoError(t, err, "admins see everyone's links")
}

func TestShareActivity_NotifiesOnceInTheWindow(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	mailer := &shareMailer{}
	f.withMailer(mailer)

	quiet := f.share(t, &service.ShareInput{TTL: "1h"})
	f.links.SetCreatorEmail(quiet.Link.ID, "creator@example.com")
	_, _, err := f.shares.Reveal(ctx, quiet.Token, "")
	require.NoError(t, err)
	assert.Zero(t, mailer.count(), "notifications are opt-in")

	loud := f.share(t, &service.ShareInput{TTL: "1h", NotifyOnView: true})
	f.links.SetCreatorEmail(loud.Link.ID, "creator@example.com")
	for range 3 {
		_, _, err = f.shares.Reveal(browserCtx(ctx), loud.Token, "")
		require.NoError(t, err)
	}
	require.Equal(t, 1, mailer.count(), "three views within 5 minutes send one email")
	assert.Equal(t, "creator@example.com", mailer.sent[0].To)
	assert.Equal(t, "Stripe", mailer.sent[0].SecretLabel)
	assert.Equal(t, "Firefox on Linux", mailer.sent[0].Browser)
}

func TestParseShareStatus(t *testing.T) {
	got, err := service.ParseShareStatus("")
	require.NoError(t, err)
	assert.Equal(t, service.ShareStatusActive, got, "active unless asked otherwise")
	for _, ok := range []string{"active", "expired", "revoked", "exhausted", "locked", "all"} {
		_, err = service.ParseShareStatus(ok)
		require.NoError(t, err, ok)
	}
	_, err = service.ParseShareStatus("bogus")
	require.ErrorIs(t, err, service.ErrInvalidSecret)
}

func TestBrowserSummary(t *testing.T) {
	for ua, want := range map[string]string{
		"":           "Unknown browser",
		"curl/8.5.0": "curl",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36 Edg/130.0":                   "Edge on Windows",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15":                   "Safari on macOS",
		"Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Mobile Safari/537.36":                       "Chrome on Android",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1": "Safari on iOS",
		strings.Repeat("x", 600): "Unknown browser",
	} {
		assert.Equal(t, want, service.BrowserSummary(ua))
	}
}

func TestShareOptions_CustomExpiryAndLifetimeState(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	at := func(d time.Duration) *time.Time { t := time.Now().Add(d); return &t }

	for name, in := range map[string]*service.ShareInput{
		"too soon":      {ExpiresAt: at(4 * time.Minute)},
		"too far":       {ExpiresAt: at(31 * 24 * time.Hour)},
		"both":          {TTL: "1h", ExpiresAt: at(time.Hour)},
		"neither":       {},
		"bad version":   {TTL: "1h", VersionID: ptr(uuid.New())},
		"short preset":  {TTL: "5m"},
		"past":          {ExpiresAt: at(-time.Minute)},
		"preset passes": {TTL: "1h"},
	} {
		_, err := f.shares.Create(ctx, f.ref(f.secret.ID), f.user, in)
		if name == "preset passes" {
			require.NoError(t, err, name)
			continue
		}
		require.Errorf(t, err, name)
	}
	created, err := f.shares.Create(ctx, f.ref(f.secret.ID), f.user, &service.ShareInput{ExpiresAt: at(29 * 24 * time.Hour)})
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(29*24*time.Hour), created.Link.ExpiresAt, time.Second)
}

func ptr[T any](v T) *T { return &v }

func TestShareOptions_LifetimeCapLocksTheLink(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "7d", Password: "correct horse"})
	for range service.ShareUnlockLifetimeMax - 1 {
		_, err := f.links.RecordFailedUnlock(ctx, created.Link.ID)
		require.NoError(t, err)
	}
	_, err := f.shares.Unlock(ctx, created.Token, "wrong password")
	require.ErrorIs(t, err, service.ErrShareLinkWrongPassword, "the 700th is still a wrong password")
	_, err = f.shares.Unlock(ctx, created.Token, "correct horse")
	require.ErrorIs(t, err, service.ErrShareLinkLifetimeLocked, "then nothing unlocks")
	_, err = f.shares.Inspect(ctx, created.Token)
	require.ErrorIs(t, err, service.ErrShareLinkLifetimeLocked)

	page, err := f.shares.List(ctx, f.ws, nil, service.ShareStatusLocked, "", 10, 0)
	require.NoError(t, err)
	require.Len(t, page.Links, 1)
	assert.Equal(t, service.ShareStateLocked, page.Links[0].State(time.Now()))
}
