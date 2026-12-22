package service

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The Standard Webhooks specification's own example, so any of its
// libraries verifies what we send.
func TestSignWebhook_StandardWebhooksExample(t *testing.T) {
	sig, err := SignWebhook("whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw", "msg_p5jXN8AQM9LWM0D4loKWxJek", "1614265330", []byte(`{"test": 2432232314}`))
	require.NoError(t, err)
	assert.Equal(t, "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=", sig)
	_, err = SignWebhook("whsec_not base64!", "id", "1", nil)
	require.Error(t, err)
}

func TestNewWebhookSecret(t *testing.T) {
	a, err := newWebhookSecret()
	require.NoError(t, err)
	b, err := newWebhookSecret()
	require.NoError(t, err)
	assert.Regexp(t, `^whsec_[A-Za-z0-9+/]{43}=$`, a)
	assert.NotEqual(t, a, b)
}

type permit func(netip.Addr, bool) bool

func (p permit) Permits(a netip.Addr, https bool) bool { return p(a, https) }

func TestWebhookURL(t *testing.T) {
	strict := NewWebhookService(&WebhookDeps{Policy: permit(func(a netip.Addr, _ bool) bool { return !a.IsLoopback() })})
	host, err := strict.checkURL("https://hooks.example.com:8443/services/T0/B0?x=1")
	require.NoError(t, err)
	assert.Equal(t, "hooks.example.com:8443", host)
	for _, bad := range []string{
		"", "hooks.example.com", "/path", "http://example.com", "ftp://example.com", "https://", "https:///x",
		"https://user:pw@example.com", "https://example.com/#frag", " https://example.com", "https://exa mple.com",
		"https://example.com/" + strings.Repeat("a", WebhookURLMax),
	} {
		_, err = strict.checkURL(bad)
		require.ErrorIs(t, err, ErrWebhookURL, bad)
	}
	for _, inside := range []string{"https://127.0.0.1/x", "https://[::1]/x"} {
		_, err = strict.checkURL(inside)
		require.ErrorIs(t, err, ErrWebhookAddress, inside)
	}
	open := NewWebhookService(&WebhookDeps{Policy: permit(func(netip.Addr, bool) bool { return true }), AllowHTTP: true})
	_, err = open.checkURL("http://10.0.0.5/hook")
	require.NoError(t, err)
}

func TestWebhookEvents(t *testing.T) {
	got, err := checkWebhookEvents([]string{AuditVaultCreated, AuditSecretViewed, AuditVaultCreated})
	require.NoError(t, err)
	assert.Equal(t, []string{AuditSecretViewed, AuditVaultCreated}, got, "in the viewer's order, once each")
	for _, bad := range [][]string{nil, {}, {"made.up"}, {AuditVaultCreated, WebhookTestEvent}} {
		_, err = checkWebhookEvents(bad)
		require.ErrorIs(t, err, ErrWebhookEvents)
	}
}

func TestWebhookPayload(t *testing.T) {
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	d := &ClaimedDelivery{Event: AuditShareLinkViewed, WorkspaceID: uuid.New(), WorkspaceName: "Acme", CreatedAt: at}
	d.Entry = AuditEntry{ID: uuid.New(), ActorEmail: "system", ResourceType: "share_link", CreatedAt: at, Metadata: []byte(`{"a":1}`)}
	assert.Nil(t, webhookPayload(d).Data.Actor, "the system is no actor")
	d.Entry.ActorEmail = "guest@example.com"
	assert.Equal(t, &WebhookActor{Email: "guest@example.com"}, webhookPayload(d).Data.Actor)

	d.Test = true
	p := webhookPayload(d)
	assert.Empty(t, p.Data.ID)
	assert.Nil(t, p.Data.Resource)
	assert.Equal(t, "Acme", p.Data.Workspace.Name)
}

func TestJitter(t *testing.T) {
	for range 200 {
		got := jitter(time.Minute)
		assert.GreaterOrEqual(t, got, 48*time.Second)
		assert.LessOrEqual(t, got, 72*time.Second)
	}
}
