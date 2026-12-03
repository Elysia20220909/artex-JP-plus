package server

import "net/netip"

// TrustedProxiesVar names the environment variable that lists the trusted reverse proxies.
const TrustedProxiesVar = "ARTEX_TRUSTED_PROXIES"

// TrustedProxies lists the reverse proxies whose X-Forwarded-For header the login limiter
// believes. Empty, the default, means no forwarding header is read.
var TrustedProxies []netip.Prefix

// ParseTrustedProxies reads ARTEX_TRUSTED_PROXIES.
func ParseTrustedProxies(v string) ([]netip.Prefix, error) {
	return nil, nil
}
