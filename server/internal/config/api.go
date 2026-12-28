package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"

	"area/server/internal/secret"
)

// EnvAPIPublicURL is read by LoadAPI only.
const EnvAPIPublicURL = "API_PUBLIC_URL"

// ConnectorsClient tells a calling service where the internal API of the
// connectors is, and which token to present (ADR 0022).
type ConnectorsClient struct {
	// URL is the base URL of the internal API, such as
	// http://connectors:8080/internal.
	URL string
	// Token is the token of this calling service.
	Token secret.Value
}

// API holds the settings of the API service: the shared ones, its public
// address, how it reaches the connectors, the e-mails it sends, and the
// proxies in front of it.
type API struct {
	Config
	// PublicURL is the address of the API as browsers and services reach it,
	// such as http://localhost:8080, without a trailing slash. The callback of
	// a link flow is <PublicURL>/api/subscriptions/<service>/callback
	// (ADR 0016).
	PublicURL  string
	Connectors ConnectorsClient
	// OIDC is the client of the OIDC login, empty when none is configured.
	OIDC OIDC
	// SMTP is the server that sends the e-mails of the accounts.
	SMTP SMTP
	// TrustedProxies are the networks of the proxies in front of the API,
	// whose X-Forwarded-For gives the address of the client (ADR 0032).
	TrustedProxies []netip.Prefix
}

// LoadAPI reads the configuration of the API service through lookup. Like
// Load, it reports every invalid variable at once.
func LoadAPI(lookup LookupFunc) (API, error) {
	cfg, sharedErr := parseShared(lookup)
	publicURL, publicURLErr := parsePublicURL(lookup)
	client, clientErr := parseConnectorsClient(lookup)
	oidc, oidcErr := parseOIDC(lookup)
	smtp, smtpErr := parseSMTP(lookup)
	proxies, proxiesErr := parseTrustedProxies(lookup)
	if err := errors.Join(sharedErr, publicURLErr, clientErr, oidcErr, smtpErr, proxiesErr); err != nil {
		return API{}, invalid(err)
	}
	return API{
		Config: cfg, PublicURL: publicURL, Connectors: client, OIDC: oidc, SMTP: smtp, TrustedProxies: proxies,
	}, nil
}

// parsePublicURL reads API_PUBLIC_URL, required: the services send the
// browser back to it after their consent page. It is an origin, with no path:
// the API is always served under /api.
func parsePublicURL(lookup LookupFunc) (string, error) {
	raw, ok := read(lookup, EnvAPIPublicURL)
	if !ok {
		return "", fmt.Errorf("%s must be set", EnvAPIPublicURL)
	}
	u, err := url.Parse(raw)
	if err != nil || !validConnectorsURL(raw) || strings.TrimSuffix(u.Path, "/") != "" {
		return "", fmt.Errorf("%s must be an http or https address with a host, and no path, user, query or fragment, "+
			"such as http://localhost:8080", EnvAPIPublicURL)
	}
	return strings.TrimSuffix(raw, "/"), nil
}

// parseConnectorsClient reads CONNECTORS_URL and CONNECTORS_TOKEN, both
// required: without them, the service could not link an account nor reach
// the third-party services.
func parseConnectorsClient(lookup LookupFunc) (ConnectorsClient, error) {
	var urlErr error
	raw, ok := read(lookup, EnvConnectorsURL)
	switch {
	case !ok:
		urlErr = fmt.Errorf("%s must be set", EnvConnectorsURL)
	case !validConnectorsURL(raw):
		// The value is not quoted: a URL with a user part could hold a
		// password.
		urlErr = fmt.Errorf("%s must be an http or https URL with a host, and no user, query or fragment, "+
			"such as http://connectors:8080/internal", EnvConnectorsURL)
	}
	token, tokenErr := parseToken(lookup, EnvConnectorsToken)
	if err := errors.Join(urlErr, tokenErr); err != nil {
		return ConnectorsClient{}, err
	}
	return ConnectorsClient{URL: raw, Token: secret.New(token)}, nil
}

// validConnectorsURL reports whether raw is an absolute http or https URL,
// with a host and no user, query or fragment.
func validConnectorsURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" &&
		u.User == nil && u.RawQuery == "" && u.Fragment == "" && !u.ForceQuery
}
