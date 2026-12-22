package middleware

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/shravan-7/vaultly/internal/config"
)

// ParseTrustedProxies parses the IPs/CIDRs produced by config.parseTrustedProxies
// into validated netip.Prefixes. A bare IP is treated as a single-host prefix
// (/32 for v4, /128 for v6), matching Gin's SetTrustedProxies. An empty input
// falls back to the loopback-only config.DefaultTrustedProxies. A malformed entry
// returns an error so the caller (router.Setup) can fail fast at startup — a typo
// in TRUSTED_PROXIES is a startup error, not a silent trust-everyone or
// trust-no-one fallback (ADR-020).
//
// This replaces the validation Gin performed inside engine.SetTrustedProxies; the
// parsing now lives where the data is used (the realip middleware) rather than
// inside the framework.
func ParseTrustedProxies(entries []string) ([]netip.Prefix, error) {
	if len(entries) == 0 {
		entries = config.DefaultTrustedProxies
	}
	prefixes := make([]netip.Prefix, 0, len(entries))
	for _, e := range entries {
		p, err := parseTrustedEntry(e)
		if err != nil {
			return nil, fmt.Errorf("trusted proxies: invalid entry %q: %w", strings.TrimSpace(e), err)
		}
		prefixes = append(prefixes, p)
	}
	return prefixes, nil
}

// parseTrustedEntry parses one TRUSTED_PROXIES entry as a CIDR or a bare IP.
func parseTrustedEntry(entry string) (netip.Prefix, error) {
	entry = strings.TrimSpace(entry)
	if p, err := netip.ParsePrefix(entry); err == nil {
		return p.Masked(), nil
	}
	addr, err := netip.ParseAddr(entry)
	if err != nil {
		return netip.Prefix{}, err
	}
	// A bare IP is a single-host prefix: /32 (v4) or /128 (v6). Prefix only
	// errors on an out-of-range bit count, and BitLen() is exactly the max, so
	// the error is unreachable in practice — but the API returns one, so propagate it.
	return addr.Prefix(addr.BitLen())
}

// clientIPKey is the context.Context key for the resolved client IP. The realip
// middleware populates it high in the chain; handlers read it via
// ClientIPFromContext instead of Gin's c.ClientIP().
type clientIPKey struct{}

// WithClientIP returns a copy of ctx carrying the resolved client IP.
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey{}, ip)
}

// ClientIPFromContext returns the client IP the realip middleware resolved, or
// "" if realip did not run (e.g. a unit test that invokes a handler directly).
// Callers that persist the IP treat "" as "no address" (ADR-020 #2), so the
// absence is safe.
func ClientIPFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(clientIPKey{}).(string); ok {
		return v
	}
	return ""
}

// RealIP returns middleware that resolves the requesting client's IP using the
// trusted-proxy policy and stores it in the request context. It mirrors Gin's
// SetTrustedProxies + ClientIP:
//
//  1. Parse the immediate peer from RemoteAddr. If it is NOT trusted, ignore
//     X-Forwarded-For entirely (an untrusted client's XFF is attacker-controlled)
//     and use the peer IP.
//  2. If the peer IS trusted, walk X-Forwarded-For (all its lines) right-to-left
//     and return the first entry that is not itself a trusted proxy — that is
//     the real client. An entry that isn't an address ends the walk.
//  3. If every XFF hop is trusted (or XFF is empty), return the leftmost hop, or
//     the peer IP when there is no XFF.
//
// Chi ships middleware.RealIP, but it checks only the immediate peer and takes
// the leftmost XFF entry without walking chained proxies — so it is not a
// drop-in for the ADR-020 posture and is deliberately not used.
func RealIP(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := resolveClientIP(r, trusted)
			next.ServeHTTP(w, r.WithContext(WithClientIP(r.Context(), ip)))
		})
	}
}

// resolveClientIP implements the trusted-proxy XFF walk described above.
func resolveClientIP(r *http.Request, trusted []netip.Prefix) string {
	peer := peerIP(r.RemoteAddr)
	peerAddr, ok := parseAddrLoose(peer)
	if !ok {
		// Unparseable peer (e.g. a Unix socket or malformed RemoteAddr): record
		// nothing; callers treat "" as "no address" (ADR-020 #2).
		return ""
	}

	// Untrusted peer → XFF is spoofable and is ignored.
	if !isTrusted(peerAddr, trusted) {
		return peerAddr.String()
	}

	// Trusted peer → walk XFF right-to-left for the first untrusted hop.
	// Every header line counts: a proxy may add its own after the client's
	// (HAProxy does), and the first alone would be the client's to choose.
	hops := parseXFF(strings.Join(r.Header.Values("X-Forwarded-For"), ","))
	nearest := peerAddr
	for i := len(hops) - 1; i >= 0; i-- {
		hopAddr, ok := parseHop(hops[i])
		if !ok {
			// A trusted proxy wrote something that isn't an address. What's
			// left of it may be the client's own invention, so stop here.
			return nearest.String()
		}
		nearest = hopAddr
		if !isTrusted(hopAddr, trusted) {
			// Normalize via netip so the wire form is byte-identical to gin's
			// ClientIP (which returns ip.String()), even for pathological XFF
			// entries that netip accepts but renders differently.
			return hopAddr.String()
		}
	}

	// Every hop trusted, or XFF empty: leftmost hop, else the peer.
	return nearest.String()
}

// parseHop parses an X-Forwarded-For entry: an address, one with a port, as
// some proxies write it (Azure's Application Gateway), or IPv6 in brackets.
func parseHop(s string) (netip.Addr, bool) {
	if addr, ok := parseAddrLoose(s); ok {
		return addr, true
	}
	if inner, ok := strings.CutPrefix(s, "["); ok && strings.HasSuffix(inner, "]") {
		return parseAddrLoose(strings.TrimSuffix(inner, "]"))
	}
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap(), true
	}
	return netip.Addr{}, false
}

// peerIP extracts the IP portion of a host:port RemoteAddr. A value without a
// port (a bare IP) is returned as-is.
func peerIP(remoteAddr string) string {
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return strings.TrimSpace(host)
	}
	return strings.TrimSpace(remoteAddr)
}

// parseAddrLoose parses an IP string, tolerating surrounding whitespace and
// mapping to a comparable netip.Addr. Returns ok=false for an empty or
// unparseable value.
func parseAddrLoose(s string) (netip.Addr, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return netip.Addr{}, false
	}
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

// parseXFF splits a comma-separated X-Forwarded-For value into trimmed, non-empty
// entries, preserving left-to-right order (the leftmost entry is the original
// client).
func parseXFF(xff string) []string {
	if xff == "" {
		return nil
	}
	parts := strings.Split(xff, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// isTrusted reports whether addr falls within any trusted prefix. It indexes
// rather than ranging over the slice to avoid copying each 32-byte netip.Prefix.
func isTrusted(addr netip.Addr, trusted []netip.Prefix) bool {
	for i := range trusted {
		if trusted[i].Contains(addr) {
			return true
		}
	}
	return false
}
