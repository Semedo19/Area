package config

import (
	"fmt"
	"net/url"
	"strings"
)

// parseWebOrigin reads WEB_ORIGIN, which is optional: unset, the web client
// cannot log in nor change data, and the API still serves the mobile client.
// The value must be written as browsers write the Origin header,
// scheme://host[:port], with no path, not even a trailing slash: such a
// value would never match, and every web request would be refused. It is
// returned in lower case, the case of the header.
func parseWebOrigin(lookup LookupFunc) (string, error) {
	raw, ok := read(lookup, EnvWebOrigin)
	if !ok {
		return "", nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", invalidWebOrigin(raw)
	}
	// Anything else in raw (user, path, query, fragment) is lost here, and
	// the comparison fails.
	if !strings.EqualFold(parsed.Scheme+"://"+parsed.Host, raw) {
		return "", invalidWebOrigin(raw)
	}
	// Browsers leave out the default port of the scheme: with it, the value
	// would never match.
	host := parsed.Host
	if port := parsed.Port(); port == defaultPorts[parsed.Scheme] {
		// TrimSuffix rather than Hostname, which drops the brackets of IPv6.
		host = strings.TrimSuffix(host, ":"+port)
	}
	return strings.ToLower(parsed.Scheme + "://" + host), nil
}

// defaultPorts are the ports that an Origin header never writes.
var defaultPorts = map[string]string{"http": "80", "https": "443"}

func invalidWebOrigin(raw string) error {
	return fmt.Errorf("%s must be an origin such as https://area.example.com, without path nor trailing slash, got %q",
		EnvWebOrigin, raw)
}
