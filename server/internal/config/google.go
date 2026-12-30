package config

import "area/server/internal/secret"

// Environment variables of the Google client of Gmail (#86) and
// Google Calendar (#88), read by LoadConnectors only.
const (
	EnvGoogleClientID     = "GOOGLE_CLIENT_ID"
	EnvGoogleClientSecret = "GOOGLE_CLIENT_SECRET"
)

// Google holds the credentials of the OAuth2 client through which users link
// Gmail and Google Calendar, each with its own Subscription
// (ADR 0008). It is not the client of the OIDC login, in another Google Cloud
// project, which only the API reads (OIDC). Only the connectors service reads
// this one: it builds the consent address with the id, then exchanges the
// code of the link, and renews the tokens, with the secret (ADR 0005,
// ADR 0016).
type Google struct {
	ClientID     string
	ClientSecret secret.Value
}

// parseGoogle reads the client. Both variables are optional, so that the
// services start without Google, but one without the other is refused.
func parseGoogle(lookup LookupFunc) (Google, error) {
	id, clientSecret, err := parseClientPair(lookup, EnvGoogleClientID, EnvGoogleClientSecret)
	return Google{ClientID: id, ClientSecret: clientSecret}, err
}
