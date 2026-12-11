package config

import (
	"errors"
	"fmt"
	"net/url"

	"area/server/internal/secret"
)

// ConnectorsClient tells a calling service where the internal API of the
// connectors is, and which token to present (ADR 0022).
type ConnectorsClient struct {
	// URL is the base URL of the internal API, such as
	// http://connectors:8080/internal.
	URL string
	// Token is the token of this calling service.
	Token secret.Value
}

// API holds the settings of the API service: the shared ones, and how it
// reaches the connectors.
type API struct {
	Config
	Connectors ConnectorsClient
}

// LoadAPI reads the configuration of the API service through lookup. Like
// Load, it reports every invalid variable at once.
func LoadAPI(lookup LookupFunc) (API, error) {
	cfg, sharedErr := parseShared(lookup)
	client, clientErr := parseConnectorsClient(lookup)
	if err := errors.Join(sharedErr, clientErr); err != nil {
		return API{}, invalid(err)
	}
	return API{Config: cfg, Connectors: client}, nil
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

func validConnectorsURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" &&
		u.User == nil && u.RawQuery == "" && u.Fragment == "" && !u.ForceQuery
}
