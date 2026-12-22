package webhook

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
)

var loopback = Policy{Allowed: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}}

func TestSender_PostsAndKeepsTheStartOfTheResponse(t *testing.T) {
	var got *http.Request
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("a\x00b\xff" + strings.Repeat("x", 5000)))
	}))
	defer srv.Close()

	res := NewSender(loopback).Send(t.Context(), srv.URL+"/hook", map[string]string{"Webhook-Id": "m1"}, []byte(`{"a":1}`))
	assert.Equal(t, http.StatusTeapot, res.Status)
	assert.True(t, strings.HasPrefix(res.Body, "ab\uFFFDxxx"), res.Body[:10])
	assert.LessOrEqual(t, len(res.Body), maxResponse+2)
	assert.Empty(t, res.Error)
	assert.Positive(t, res.Duration)
	assert.Equal(t, http.MethodPost, got.Method)
	assert.Equal(t, "/hook", got.URL.Path)
	assert.Equal(t, "m1", got.Header.Get("Webhook-Id"))
	assert.Equal(t, "application/json", got.Header.Get("Content-Type"))
	assert.JSONEq(t, `{"a":1}`, string(body))
}

// The address is checked on the connection itself, so a host name that
// resolves inside is refused like the address, and nothing arrives.
func TestSender_RefusesInternalAddresses(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer srv.Close()
	byName := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	for _, u := range []string{srv.URL, byName, strings.Replace(srv.URL, "http:", "https:", 1)} {
		res := NewSender(Policy{}).Send(t.Context(), u, nil, nil)
		assert.Zero(t, res.Status, u)
		assert.Contains(t, res.Error, "Refused", u)
	}
	assert.Zero(t, hits.Load())
}

// A redirect is an answer, not somewhere to go.
func TestSender_DoesNotFollowRedirects(t *testing.T) {
	var followed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/next" {
			followed.Store(true)
			return
		}
		http.Redirect(w, r, "/next", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	res := NewSender(loopback).Send(t.Context(), srv.URL, nil, nil)
	assert.Equal(t, http.StatusTemporaryRedirect, res.Status)
	assert.False(t, followed.Load())
}

func TestSender_ErrorsDontRepeatTheURL(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	// Go's own resolver says there is no .onion name without asking anyone
	// (RFC 7686), so this needs no network.
	system := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true}
	defer func() { net.DefaultResolver = system }()
	for u, want := range map[string]string{
		closed.URL + "/T0/secret-path":        "Couldn't connect",
		"https://nope.onion/T0/secret-path": "Refused: the host name doesn't resolve to an address this webhook may reach",
	} {
		res := NewSender(loopback).Send(t.Context(), u, nil, nil)
		assert.Equal(t, want, res.Error)
	}

	// A certificate nobody vouches for.
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	assert.Equal(t, "The TLS certificate isn't valid", NewSender(loopback).Send(t.Context(), srv.URL, nil, nil).Error)
}
