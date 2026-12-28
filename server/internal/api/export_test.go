package api

import (
	"maps"
	"net/http"
	"net/netip"
)

// The limits of the attempts, for the tests of package api_test.
const (
	LoginWindow           = loginWindow
	LoginsPerAddress      = loginsPerAddress
	LoginFailuresPerEmail = loginFailuresPerEmail
	MailsPerAddress       = mailsPerAddress
	MailsPerEmail         = mailsPerEmail
	OIDCCallsPerAddress   = oidcCallsPerAddress
)

// ClientNetwork is clientNetwork, for the tests of package api_test.
func ClientNetwork(r *http.Request, trustedProxies []netip.Prefix) netip.Prefix {
	return clientNetwork(r, trustedProxies)
}

// PublicOperations returns a copy of publicOperations, for the tests of
// package api_test.
func PublicOperations() map[string]bool {
	return maps.Clone(publicOperations)
}
