// SPDX-License-Identifier: Apache-2.0

// The ranges and the rules of Allowed come from ostendorf-cloud/wishlist, internal/preview/guard.go
// (Apache-2.0).

package webhook

import "net/netip"

// refused lists the ranges that netip does not call private, loopback or multicast but that no
// public receiver answers from.
var refused = mustPrefixes(
	"0.0.0.0/8",       // this network
	"100.64.0.0/10",   // carrier grade NAT
	"192.0.0.0/24",    // IETF protocol assignments
	"192.0.2.0/24",    // documentation
	"198.18.0.0/15",   // benchmarking
	"198.51.100.0/24", // documentation
	"203.0.113.0/24",  // documentation
	"240.0.0.0/4",     // reserved, includes the broadcast address
	"64:ff9b::/96",    // NAT64
	"64:ff9b:1::/48",  // local use NAT64
	"2001::/32",       // Teredo, embeds an IPv4 address
	"2001:db8::/32",   // documentation
	"2002::/16",       // 6to4, embeds an IPv4 address
)

// globalV6 is the block that IANA hands out as global unicast. Everything else of IPv6, such as
// fe00::/9 and 100::/64, is refused without a list.
var globalV6 = netip.MustParsePrefix("2000::/3")

// metadataV6 is the metadata service of a cloud machine. It lies in fc00::/7 and stays refused
// when private networks are allowed.
var metadataV6 = netip.MustParseAddr("fd00:ec2::254")

func mustPrefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, s := range list {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

// Allowed reports whether a webhook may go to addr. Only global unicast addresses outside the
// ranges above pass. allowPrivate adds the RFC 1918 ranges and fc00::/7, and nothing else. An
// IPv4-mapped IPv6 address is judged as the IPv4 address it carries.
func Allowed(addr netip.Addr, allowPrivate bool) bool {
	if !addr.IsValid() || addr.Zone() != "" {
		return false
	}
	addr = addr.Unmap()
	// IsPrivate is exactly RFC 1918 and fc00::/7.
	if addr.IsPrivate() {
		return allowPrivate && addr != metadataV6
	}
	if !addr.IsGlobalUnicast() || addr.IsLoopback() || addr.IsMulticast() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsUnspecified() {
		return false
	}
	if addr.Is6() && !globalV6.Contains(addr) {
		return false
	}
	for _, p := range refused {
		if p.Contains(addr) {
			return false
		}
	}
	return true
}
