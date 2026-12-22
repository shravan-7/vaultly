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

// globalIPv6 is the IPv6 space addresses are given out from. The rest holds
// the forms that embed an IPv4 address (mapped, translated, NAT64) and what
// has no use yet.
var globalIPv6 = netip.MustParsePrefix("2000::/3")

// special are the ranges outside the public internet that netip has no
// predicate for (RFC 6890 and its registry), and those that tunnel to an
// IPv4 address.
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
	netip.MustParsePrefix("2001::/23"),   // Teredo and protocol assignments
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), // 6to4
	netip.MustParsePrefix("3fff::/20"),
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
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || (addr.Is6() && !globalIPv6.Contains(addr)) {
		return false
	}
	for i := range special {
		if special[i].Contains(addr) {
			return false
		}
	}
	return true
}
