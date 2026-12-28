package config

import (
	"fmt"
	"net/netip"
	"strings"
)

// EnvTrustedProxies is read by LoadAPI only.
const EnvTrustedProxies = "TRUSTED_PROXIES"

// parseTrustedProxies reads TRUSTED_PROXIES, the networks of the proxies in
// front of the API, separated by commas. It is optional: unset, no proxy is
// trusted, and the clients behind one count as a single one (ADR 0032).
func parseTrustedProxies(lookup LookupFunc) ([]netip.Prefix, error) {
	raw, ok := read(lookup, EnvTrustedProxies)
	if !ok {
		return nil, nil
	}
	var proxies []netip.Prefix
	for field := range strings.SplitSeq(raw, ",") {
		proxy, err := netip.ParsePrefix(strings.TrimSpace(field))
		if err != nil {
			return nil, fmt.Errorf("%s must be networks separated by commas, such as 172.16.0.0/12,192.168.0.0/16, got %q",
				EnvTrustedProxies, raw)
		}
		proxies = append(proxies, proxy)
	}
	return proxies, nil
}
