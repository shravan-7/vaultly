// Package webhook sends webhook requests (Slice 10.2, ADR-074) without
// letting them reach the instance's own network.
package webhook

import "net/netip"

// Policy decides which addresses a webhook may reach. Public ones, over
// https; and the networks the operator allows (WEBHOOK_ALLOWED_NETWORKS),
// over http too.
type Policy struct {
	Allowed []netip.Prefix
}

// special are the ranges outside the public internet that netip has no
// predicate for (RFC 6890 and its registry), and the IPv6 ranges that
// embed or tunnel to an IPv4 address.
var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), // with the broadcast address
	netip.MustParsePrefix("::/96"),       // IPv4-compatible
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"), // Teredo and protocol assignments
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), // 6to4
	netip.MustParsePrefix("3fff::/20"),
	netip.MustParsePrefix("5f00::/16"),
	netip.MustParsePrefix("fec0::/10"),
}

// Permits reports whether a request may connect to addr.
func (p Policy) Permits(addr netip.Addr, https bool) bool {
	addr = addr.Unmap().WithZone("")
	for i := range p.Allowed {
		if p.Allowed[i].Contains(addr) {
			return true
		}
	}
	return https && isPublic(addr)
}

func isPublic(addr netip.Addr) bool {
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	for i := range special {
		if special[i].Contains(addr) {
			return false
		}
	}
	return true
}
