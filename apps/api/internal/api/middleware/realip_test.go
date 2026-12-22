package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ParseTrustedProxies must fail fast on a malformed entry, accept CIDRs and bare
// IPs, and fall back to loopback when given nothing.
func TestParseTrustedProxies(t *testing.T) {
	t.Run("empty falls back to loopback", func(t *testing.T) {
		got, err := ParseTrustedProxies(nil)
		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.Equal(t, "127.0.0.0/8", got[0].String())
		assert.Equal(t, "::1/128", got[1].String())
	})

	t.Run("CIDR entries are masked", func(t *testing.T) {
		got, err := ParseTrustedProxies([]string{"10.0.0.5/8"})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, "10.0.0.0/8", got[0].String())
	})

	t.Run("bare IP becomes a single-host prefix", func(t *testing.T) {
		got, err := ParseTrustedProxies([]string{"10.0.0.5"})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, "10.0.0.5/32", got[0].String())
	})

	t.Run("malformed entry fails fast", func(t *testing.T) {
		_, err := ParseTrustedProxies([]string{"not-an-ip"})
		require.Error(t, err)
	})

	t.Run("one bad entry among good ones still fails fast", func(t *testing.T) {
		_, err := ParseTrustedProxies([]string{"10.0.0.0/8", "nope"})
		require.Error(t, err)
	})
}

func TestResolveClientIP(t *testing.T) {
	loopback, err := ParseTrustedProxies(nil)
	require.NoError(t, err)

	// A broader trust set: loopback + a private range + an example range, used
	// to exercise multi-hop walks where some hops are themselves trusted proxies.
	broad, err := ParseTrustedProxies([]string{"127.0.0.0/8", "10.0.0.0/8", "203.0.113.0/24"})
	require.NoError(t, err)

	tests := []struct {
		name       string
		remoteAddr string
		xff        string
		trusted    []netip.Prefix
		want       string
	}{
		{
			name:       "untrusted peer ignores spoofed XFF",
			remoteAddr: "198.51.100.7:4000", // public peer, not trusted
			xff:        "10.0.0.1",
			trusted:    loopback,
			want:       "198.51.100.7",
		},
		{
			name:       "trusted peer single hop returns XFF client",
			remoteAddr: "127.0.0.1:4000",
			xff:        "203.0.113.5",
			trusted:    loopback,
			want:       "203.0.113.5",
		},
		{
			name:       "trusted peer multi-hop all trusted returns leftmost",
			remoteAddr: "127.0.0.1:4000",
			xff:        "203.0.113.5, 10.0.0.2, 10.0.0.3",
			trusted:    broad,         // all three hops are in the trusted set
			want:       "203.0.113.5", // leftmost
		},
		{
			name:       "trusted peer multi-hop stops at first untrusted hop",
			remoteAddr: "127.0.0.1:4000",
			xff:        "192.0.2.9, 10.0.0.2", // 10.0.0.2 trusted, 192.0.2.9 not
			trusted:    broad,
			want:       "192.0.2.9",
		},
		{
			name:       "trusted peer empty XFF returns peer",
			remoteAddr: "127.0.0.1:4000",
			xff:        "",
			trusted:    loopback,
			want:       "127.0.0.1",
		},
		{
			name:       "malformed peer records empty",
			remoteAddr: "not-a-socket",
			xff:        "203.0.113.5",
			trusted:    loopback,
			want:       "",
		},
		{
			name:       "IPv6 trusted peer resolves XFF client",
			remoteAddr: "[::1]:4000",
			xff:        "2001:db8::1",
			trusted:    loopback, // ::1/128 is in the loopback default
			want:       "2001:db8::1",
		},
		{
			// gin's ClientIP returns ip.String(), which normalizes pathological
			// forms. An IPv4-mapped IPv6 XFF entry must come back as its plain
			// v4 form, not the raw "::ffff:..." text — byte-identical to gin.
			name:       "XFF entry is normalized via netip.String()",
			remoteAddr: "127.0.0.1:4000",
			xff:        "::ffff:203.0.113.5",
			trusted:    loopback,
			want:       "203.0.113.5",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
			req.RemoteAddr = tt.remoteAddr
			if tt.xff != "" {
				req.Header.Set("X-Forwarded-For", tt.xff)
			}
			assert.Equal(t, tt.want, resolveClientIP(req, tt.trusted))
		})
	}
}

// What a client puts in X-Forwarded-For never decides its address, whatever
// the proxy does with it (ADR-083).
func TestResolveClientIP_ClientCantChoose(t *testing.T) {
	loopback, err := ParseTrustedProxies(nil)
	require.NoError(t, err)
	for name, c := range map[string]struct {
		lines []string
		want  string
	}{
		"the proxy adds a line of its own": {[]string{"10.0.0.1", "203.0.113.5"}, "203.0.113.5"},
		"the proxy writes ip:port":         {[]string{"10.0.0.1, 203.0.113.5:4711"}, "203.0.113.5"},
		"and with IPv6":                    {[]string{"10.0.0.1, [2001:db8::1]:4711"}, "2001:db8::1"},
		"in brackets":                      {[]string{"10.0.0.1, [2001:db8::1]"}, "2001:db8::1"},
		"the proxy writes no address":      {[]string{"10.0.0.1, unknown"}, "127.0.0.1"},
	} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
		req.RemoteAddr = "127.0.0.1:4000"
		for _, l := range c.lines {
			req.Header.Add("X-Forwarded-For", l)
		}
		assert.Equal(t, c.want, resolveClientIP(req, loopback), name)
	}
}

// The limit ADR-083 warns of: when TRUSTED_PROXIES covers a client's own
// address and the proxy keeps what the client sent, the client chooses.
func TestResolveClientIP_ClientInATrustedRange(t *testing.T) {
	trusted, err := ParseTrustedProxies([]string{"192.168.0.0/16"})
	require.NoError(t, err)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
	req.RemoteAddr = "192.168.0.2:4000"
	req.Header.Set("X-Forwarded-For", "203.0.113.7, 192.168.1.50")
	assert.Equal(t, "203.0.113.7", resolveClientIP(req, trusted))
	only, err := ParseTrustedProxies([]string{"192.168.0.2"})
	require.NoError(t, err)
	assert.Equal(t, "192.168.1.50", resolveClientIP(req, only))
}

// RealIP must store the resolved IP in the request context so handlers read one
// spoof-resistant value via ClientIPFromContext.
func TestRealIP_StoresResolvedIPInContext(t *testing.T) {
	trusted, err := ParseTrustedProxies(nil)
	require.NoError(t, err)

	var got string
	handler := RealIP(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = ClientIPFromContext(r.Context())
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
	req.RemoteAddr = "127.0.0.1:4000" // trusted peer
	req.Header.Set("X-Forwarded-For", "203.0.113.55")

	handler.ServeHTTP(httptest.NewRecorder(), req)
	assert.Equal(t, "203.0.113.55", got)
}

// Without realip in the chain, ClientIPFromContext returns "" (the safe default).
func TestClientIPFromContext_Absent(t *testing.T) {
	assert.Empty(t, ClientIPFromContext(httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody).Context()))
}
