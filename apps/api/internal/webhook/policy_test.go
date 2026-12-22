package webhook

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Only public addresses pass, and only over https; every way of writing an
// internal one is refused.
func TestPolicy_PublicInternetOnly(t *testing.T) {
	var p Policy
	for _, a := range []string{"1.1.1.1", "140.82.112.3", "2606:4700:4700::1111", "::ffff:1.1.1.1"} {
		assert.True(t, p.Permits(netip.MustParseAddr(a), true), a)
		assert.False(t, p.Permits(netip.MustParseAddr(a), false), "%s over http", a)
	}
	for _, a := range []string{
		"127.0.0.1", "127.9.9.9", "0.0.0.0", "10.1.2.3", "172.16.0.1", "172.31.255.255", "192.168.1.1",
		"169.254.169.254", "100.64.0.1", "192.0.0.1", "192.0.2.1", "198.18.0.1", "198.51.100.1", "203.0.113.1",
		"224.0.0.1", "240.0.0.1", "255.255.255.255",
		"::", "::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1", "::127.0.0.1", "64:ff9b::7f00:1", "64:ff9b:1::1",
		"2002:7f00:1::", "2001::1", "2001:db8::1", "fc00::1", "fd12:3456::1", "fe80::1", "fe80::1%eth0", "ff02::1", "fec0::1", "100::1",
		"::ffff:0:7f00:1", "::ffff:0:a9fe:a9fe", "1000::1", "4000::1", "5f00::1", "3fff::1",
	} {
		assert.False(t, p.Permits(netip.MustParseAddr(a), true), a)
	}
}

func TestPolicy_AllowedNetworks(t *testing.T) {
	p := Policy{Allowed: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}
	for _, https := range []bool{true, false} {
		assert.True(t, p.Permits(netip.MustParseAddr("10.1.2.3"), https))
		assert.True(t, p.Permits(netip.MustParseAddr("::ffff:10.1.2.3"), https))
		assert.False(t, p.Permits(netip.MustParseAddr("192.168.1.1"), https))
	}
	assert.False(t, p.Permits(netip.MustParseAddr("1.1.1.1"), false), "http stays inside the allowed networks")
}
