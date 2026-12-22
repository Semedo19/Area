package config

import (
	"errors"
	"fmt"
	"net/url"

	"area/server/internal/secret"
)

// Environment variables of the OIDC login (ADR 0029), read by LoadAPI only.
const (
	EnvOIDCIssuer       = "OIDC_ISSUER"
	EnvOIDCClientID     = "OIDC_CLIENT_ID"
	EnvOIDCClientSecret = "OIDC_CLIENT_SECRET" //nolint:gosec // the name of a variable, not a credential
)

// OIDC holds the OIDC client of the login (ADR 0008, ADR 0029). Only the API
// reads it: it leads the flow with the provider itself (ADR 0005, refined by
// ADR 0029).
type OIDC struct {
	// Issuer is the address of the provider, such as
	// https://accounts.google.com: its discovery document is under it, and
	// the ID tokens must carry it.
	Issuer       string
	ClientID     string
	ClientSecret secret.Value
}

// Configured reports whether the OIDC login is set: without it, its
// operations answer 404 and /health reports oidc as not_configured.
func (o OIDC) Configured() bool { return o.Issuer != "" }

// parseOIDC reads the OIDC client. The three variables are optional together,
// so that the API starts without a provider, but one or two of them are
// refused: a login that fails only at its first use would hide the mistake.
func parseOIDC(lookup LookupFunc) (OIDC, error) {
	issuer, hasIssuer := read(lookup, EnvOIDCIssuer)
	id, hasID := read(lookup, EnvOIDCClientID)
	clientSecret, hasSecret := read(lookup, EnvOIDCClientSecret)
	if !hasIssuer && !hasID && !hasSecret {
		return OIDC{}, nil
	}
	var errs []error
	for _, v := range []struct {
		name string
		set  bool
	}{{EnvOIDCIssuer, hasIssuer}, {EnvOIDCClientID, hasID}, {EnvOIDCClientSecret, hasSecret}} {
		if !v.set {
			errs = append(errs, fmt.Errorf("%s must be set with the other OIDC_* variables, or none of them", v.name))
		}
	}
	if hasIssuer && !validIssuer(issuer) {
		errs = append(errs, fmt.Errorf("%s must be an https address with a host, and no user, query or fragment, "+
			"such as https://accounts.google.com, got %q", EnvOIDCIssuer, issuer))
	}
	if err := errors.Join(errs...); err != nil {
		return OIDC{}, err
	}
	return OIDC{Issuer: issuer, ClientID: id, ClientSecret: secret.New(clientSecret)}, nil
}

// validIssuer reports whether raw can be an issuer (OIDC Discovery, section
// 3): https only, since the keys that sign the ID tokens are fetched from it.
func validIssuer(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" &&
		u.User == nil && u.RawQuery == "" && u.Fragment == "" && !u.ForceQuery
}
