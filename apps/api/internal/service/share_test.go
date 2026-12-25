package service_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

type shareFixture struct {
	secretFixture
	shares *service.ShareService
	links  *mock.ShareLinkStore
	secret service.Secret
}

func newShareFixture(t *testing.T) *shareFixture {
	t.Helper()
	f := newSecretFixture(t)
	links := mock.NewShareLinkStore(f.store)
	sf := &shareFixture{secretFixture: f, links: links}
	sf.shares = service.NewShareService(&service.ShareDeps{
		Links: links, Secrets: f.store, Vaults: f.vaults, Cipher: f.cipher,
		Unlocks: mock.NewShareUnlockStore(), Throttle: mock.NewLoginThrottle(), Audit: f.audit,
		Tx: mock.NewTransactor(), BcryptCost: 4,
	})
	sf.secret = f.create(t, &service.SecretInput{
		Type: "api_key", Label: "Stripe", Fields: service.SecretFields{"key": "sk_shared_v1"},
	})
	return sf
}

func (f *shareFixture) share(t *testing.T, in *service.ShareInput) service.CreatedShareLink {
	t.Helper()
	created, err := f.shares.Create(asOwner(context.Background()), f.ref(f.secret.ID), f.user, in)
	require.NoError(t, err)
	return created
}

func intPtr(n int) *int { return &n }

func TestShare_CreateValidation(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	for name, in := range map[string]*service.ShareInput{
		"bad ttl":        {TTL: "2d"},
		"zero views":     {TTL: "1h", MaxViews: intPtr(0)},
		"too many views": {TTL: "1h", MaxViews: intPtr(1001)},
		"short password": {TTL: "1h", Password: "short"},
		"long password":  {TTL: "1h", Password: strings.Repeat("p", 73)},
		"long recipient": {TTL: "1h", Recipient: strings.Repeat("é", 101)},
		"two lines":      {TTL: "1h", Recipient: "Dana\nPassword is hunter2"},
	} {
		_, err := f.shares.Create(ctx, f.ref(f.secret.ID), f.user, in)
		require.ErrorIsf(t, err, service.ErrInvalidSecret, name)
	}

	created := f.share(t, &service.ShareInput{TTL: "24h", MaxViews: intPtr(2)})
	assert.Len(t, created.Token, 64, "32 random bytes, hex")
	assert.WithinDuration(t, time.Now().Add(24*time.Hour), created.Link.ExpiresAt, time.Minute)
	assert.Equal(t, 1, created.Link.VersionNumber)
	assert.False(t, created.Link.PasswordProtected())

	require.NoError(t, f.svc.Trash(ctx, f.ref(f.secret.ID), f.user))
	_, err := f.shares.Create(ctx, f.ref(f.secret.ID), f.user, &service.ShareInput{TTL: "1h"})
	require.ErrorIs(t, err, service.ErrSecretNotFound, "trashed secrets can't be shared")
}

// Who a link is for is kept and audited, one trimmed line of 100 characters.
func TestShare_Recipient(t *testing.T) {
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "1h", Recipient: "  Dana, contractor "})
	assert.Equal(t, "Dana, contractor", created.Link.Recipient)
	entries := f.audit.Entries()
	assert.Contains(t, string(entries[len(entries)-1].Metadata), `"recipient":"Dana, contractor"`)

	f.share(t, &service.ShareInput{TTL: "1h", Recipient: strings.Repeat("é", 100)})
	f.share(t, &service.ShareInput{TTL: "1h"})
	entries = f.audit.Entries()
	assert.NotContains(t, string(entries[len(entries)-1].Metadata), "recipient")
}

func TestShare_ExpiredSecretCantBeShared(t *testing.T) {
	f := newShareFixture(t)
	f.store.SetExpiresAt(f.secret.ID, time.Now().Add(-time.Minute))
	_, err := f.shares.Create(asOwner(context.Background()), f.ref(f.secret.ID), f.user, &service.ShareInput{TTL: "1h"})
	require.ErrorIs(t, err, service.ErrSecretExpired)
}

// Inspect spends nothing; each reveal spends one view; the limit holds; the
// link shows the version it was made from, not later edits.
func TestShare_ViewsAndSnapshot(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "1h", MaxViews: intPtr(2)})
	_, err := f.svc.Update(ctx, f.ref(f.secret.ID), f.user, &service.SecretUpdate{Fields: service.SecretFields{"key": "sk_v2"}})
	require.NoError(t, err)

	for range 3 {
		link, inspectErr := f.shares.Inspect(ctx, created.Token)
		require.NoError(t, inspectErr)
		assert.Equal(t, 0, link.ViewCount, "inspecting never spends a view")
		assert.Equal(t, "Stripe", link.SecretLabel)
	}

	for i := 1; i <= 2; i++ {
		link, fields, revealErr := f.shares.Reveal(ctx, created.Token, "")
		require.NoError(t, revealErr)
		assert.Equal(t, i, link.ViewCount)
		assert.Equal(t, "sk_shared_v1", fields["key"], "the link is a snapshot of v1")
	}
	_, _, err = f.shares.Reveal(ctx, created.Token, "")
	require.ErrorIs(t, err, service.ErrShareLinkExhausted)
	_, err = f.shares.Inspect(ctx, created.Token)
	require.ErrorIs(t, err, service.ErrShareLinkExhausted)
}

func TestShare_PasswordUnlock(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "1h", Password: "correct horse"})
	require.True(t, created.Link.PasswordProtected())

	_, _, err := f.shares.Reveal(ctx, created.Token, "")
	require.ErrorIs(t, err, service.ErrShareLinkNeedsUnlock)

	_, err = f.shares.Unlock(ctx, created.Token, "wrong password")
	require.ErrorIs(t, err, service.ErrShareLinkWrongPassword)
	assert.Contains(t, f.audit.Actions(), service.AuditShareLinkUnlockFailed)

	unlock, err := f.shares.Unlock(ctx, created.Token, "correct horse")
	require.NoError(t, err)
	assert.Equal(t, service.AuditShareLinkUnlocked, f.audit.Actions()[len(f.audit.Actions())-1],
		"a successful unlock is recorded too")
	_, _, err = f.shares.Reveal(ctx, created.Token, strings.Repeat("ab", 32))
	require.ErrorIs(t, err, service.ErrShareLinkNeedsUnlock, "someone else's unlock token doesn't work")
	_, fields, err := f.shares.Reveal(ctx, created.Token, unlock)
	require.NoError(t, err)
	assert.Equal(t, "sk_shared_v1", fields["key"])

	open := f.share(t, &service.ShareInput{TTL: "1h"})
	_, err = f.shares.Unlock(ctx, open.Token, "anything")
	require.ErrorIs(t, err, service.ErrShareLinkNotProtected)
}

// Too many wrong passwords lock the link, even against the right one.
func TestShare_UnlockIsThrottled(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "1h", Password: "correct horse"})
	for range 10 {
		_, err := f.shares.Unlock(ctx, created.Token, "guess guess")
		require.ErrorIs(t, err, service.ErrShareLinkWrongPassword)
	}
	_, err := f.shares.Unlock(ctx, created.Token, "correct horse")
	require.ErrorIs(t, err, service.ErrShareLinkLocked)
}

func TestShare_ExpiryRevocationAndGoneSecret(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)

	expired := f.share(t, &service.ShareInput{TTL: "1h"})
	f.links.Expire(expired.Link.ID)
	_, _, err := f.shares.Reveal(ctx, expired.Token, "")
	require.ErrorIs(t, err, service.ErrShareLinkExpired)

	revoked := f.share(t, &service.ShareInput{TTL: "1h"})
	require.NoError(t, f.shares.Revoke(ctx, f.ws, revoked.Link.ID))
	_, err = f.shares.Inspect(ctx, revoked.Token)
	require.ErrorIs(t, err, service.ErrShareLinkExpired)
	require.ErrorIs(t, f.shares.Revoke(ctx, f.ws, revoked.Link.ID), service.ErrShareLinkNotFound)
	require.ErrorIs(t, f.shares.Revoke(ctx, uuid.New(), revoked.Link.ID), service.ErrShareLinkNotFound,
		"another workspace can't revoke it")

	live := f.share(t, &service.ShareInput{TTL: "1h"})
	require.NoError(t, f.svc.Trash(ctx, f.ref(f.secret.ID), f.user))
	_, err = f.shares.Inspect(ctx, live.Token)
	require.ErrorIs(t, err, service.ErrShareLinkExpired, "trashing the secret ends its links")
	_, err = f.svc.Restore(ctx, f.ref(f.secret.ID), f.user)
	require.NoError(t, err)
	_, err = f.shares.Inspect(ctx, live.Token)
	require.ErrorIs(t, err, service.ErrShareLinkExpired, "restoring the secret doesn't revive its links")
	trashed := f.audit.Entries()
	assert.Contains(t, string(trashed[len(trashed)-2].Metadata), `"revokedShareLinks":2`,
		"the trash entry counts the links it revoked: the live one and the time-expired one")

	for _, bad := range []string{"", "nope", strings.Repeat("zz", 32), strings.Repeat("ab", 32)} {
		_, err = f.shares.Inspect(ctx, bad)
		require.ErrorIsf(t, err, service.ErrShareLinkNotFound, "token %q", bad)
	}
}

// A link stops serving once its secret expires, as it couldn't be created then.
func TestShare_ExpiredSecretEndsLinks(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "1h"})
	f.store.SetExpiresAt(f.secret.ID, time.Now().Add(-time.Minute))
	_, err := f.shares.Inspect(ctx, created.Token)
	require.ErrorIs(t, err, service.ErrShareLinkExpired)
	_, _, err = f.shares.Reveal(ctx, created.Token, "")
	require.ErrorIs(t, err, service.ErrShareLinkExpired)
	page, err := f.shares.List(ctx, f.ws, nil, service.ShareStatusAll, "", 10, 0)
	require.NoError(t, err)
	require.Len(t, page.Links, 1, "still listed for its owner")
	assert.Equal(t, service.ShareStateExpired, page.Links[0].State(time.Now()))
}

func TestShare_Audit(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "1h"})
	_, _, err := f.shares.Reveal(ctx, created.Token, "")
	require.NoError(t, err)
	require.NoError(t, f.shares.Revoke(ctx, f.ws, created.Link.ID))

	entries := f.audit.Entries()
	tail := entries[len(entries)-3:]
	assert.Equal(t, []string{service.AuditShareLinkCreated, service.AuditShareLinkViewed, service.AuditShareLinkRevoked},
		[]string{tail[0].Action, tail[1].Action, tail[2].Action})
	viewed := tail[1]
	assert.Nil(t, viewed.ActorID, "the recipient has no account")
	assert.Equal(t, "share link recipient", viewed.ActorEmail)
	assert.Equal(t, "Stripe", viewed.ResourceLabel)
	assert.NotContains(t, string(viewed.Metadata), "sk_shared")
}

// Wrong passwords lock out the visitor making them, not the link: the real
// recipient, elsewhere, can still unlock (ADR-036 §2).
func TestShare_UnlockLockoutIsPerVisitor(t *testing.T) {
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "1h", Password: "correct horse"})
	guesser := service.WithRequestInfo(asOwner(context.Background()), service.RequestInfo{IP: "203.0.113.9"})
	recipient := service.WithRequestInfo(asOwner(context.Background()), service.RequestInfo{IP: "198.51.100.7"})

	for range 10 {
		_, err := f.shares.Unlock(guesser, created.Token, "guess guess")
		require.ErrorIs(t, err, service.ErrShareLinkWrongPassword)
	}
	_, err := f.shares.Unlock(guesser, created.Token, "correct horse")
	require.ErrorIs(t, err, service.ErrShareLinkLocked, "the guesser is locked out")

	_, err = f.shares.Unlock(recipient, created.Token, "correct horse")
	require.NoError(t, err, "the recipient is not")
}

// Guesses spread over many addresses still hit a per-link cap.
func TestShare_UnlockHasALinkWideCap(t *testing.T) {
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "1h", Password: "correct horse"})
	for i := range 30 {
		ctx := service.WithRequestInfo(asOwner(context.Background()), service.RequestInfo{IP: fmt.Sprintf("10.0.%d.%d", i/250, i%250)})
		_, err := f.shares.Unlock(ctx, created.Token, "guess guess")
		require.ErrorIs(t, err, service.ErrShareLinkWrongPassword)
	}
	fresh := service.WithRequestInfo(asOwner(context.Background()), service.RequestInfo{IP: "192.0.2.1"})
	_, err := f.shares.Unlock(fresh, created.Token, "correct horse")
	require.ErrorIs(t, err, service.ErrShareLinkLocked)
}

// A password-protected link says nothing about its secret until unlocked;
// an open link shows the label and type up front.
func TestShare_InspectHidesProtectedSecretsIdentity(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	protected := f.share(t, &service.ShareInput{TTL: "1h", Password: "correct horse"})
	got, err := f.shares.Inspect(ctx, protected.Token)
	require.NoError(t, err)
	assert.Empty(t, got.SecretLabel)
	assert.Empty(t, got.SecretType)
	assert.True(t, got.PasswordProtected())

	unlock, err := f.shares.Unlock(ctx, protected.Token, "correct horse")
	require.NoError(t, err)
	opened, _, err := f.shares.Reveal(ctx, protected.Token, unlock)
	require.NoError(t, err)
	assert.Equal(t, "Stripe", opened.SecretLabel, "revealed once unlocked")

	open := f.share(t, &service.ShareInput{TTL: "1h"})
	got, err = f.shares.Inspect(ctx, open.Token)
	require.NoError(t, err)
	assert.Equal(t, "Stripe", got.SecretLabel)
	assert.Equal(t, service.SecretTypeAPIKey, got.SecretType)
}

// Rotating through one IPv6 /64 doesn't reset a visitor's count.
func TestShare_UnlockGroupsIPv6ByPrefix(t *testing.T) {
	f := newShareFixture(t)
	created := f.share(t, &service.ShareInput{TTL: "1h", Password: "correct horse"})
	for i := range 10 {
		ctx := service.WithRequestInfo(asOwner(context.Background()), service.RequestInfo{IP: fmt.Sprintf("2001:db8:1:2::%x", i+1)})
		_, err := f.shares.Unlock(ctx, created.Token, "guess guess")
		require.ErrorIs(t, err, service.ErrShareLinkWrongPassword)
	}
	same64 := service.WithRequestInfo(asOwner(context.Background()), service.RequestInfo{IP: "2001:db8:1:2:ffff::1"})
	_, err := f.shares.Unlock(same64, created.Token, "correct horse")
	require.ErrorIs(t, err, service.ErrShareLinkLocked, "the same /64 is the same visitor")

	other64 := service.WithRequestInfo(asOwner(context.Background()), service.RequestInfo{IP: "2001:db8:1:3::1"})
	_, err = f.shares.Unlock(other64, created.Token, "correct horse")
	require.NoError(t, err)
}

// SHARE_LINKS_ENABLED=false: no new links, and the ones already out don't
// open, spend a view or say why. They can still be listed and revoked.
func TestShare_DisabledForTheInstance(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newShareFixture(t)
	open := f.share(t, &service.ShareInput{TTL: "1h"})
	protected := f.share(t, &service.ShareInput{TTL: "1h", Password: "correct horse"})
	off := service.NewShareService(&service.ShareDeps{
		Links: f.links, Secrets: f.store, Vaults: f.vaults, Cipher: f.cipher,
		Unlocks: mock.NewShareUnlockStore(), Throttle: mock.NewLoginThrottle(), Audit: f.audit,
		Tx: mock.NewTransactor(), BcryptCost: 4, Disabled: true,
	})

	_, err := off.Create(ctx, f.ref(f.secret.ID), f.user, &service.ShareInput{TTL: "1h"})
	require.ErrorIs(t, err, service.ErrSharingDisabled)
	_, err = off.Inspect(ctx, open.Token)
	require.ErrorIs(t, err, service.ErrShareLinkExpired)
	_, _, err = off.Reveal(ctx, open.Token, "")
	require.ErrorIs(t, err, service.ErrShareLinkExpired)
	_, err = off.Unlock(ctx, protected.Token, "correct horse")
	require.ErrorIs(t, err, service.ErrShareLinkExpired)

	page, err := off.List(ctx, f.ref(f.secret.ID).WorkspaceID, nil, service.ShareStatusActive, "", 10, 0)
	require.NoError(t, err)
	require.Len(t, page.Links, 2)
	for i := range page.Links {
		assert.Zero(t, page.Links[i].ViewCount)
	}
	require.NoError(t, off.Revoke(ctx, f.ref(f.secret.ID).WorkspaceID, open.Link.ID))
}
