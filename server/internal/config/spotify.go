package config

import "area/server/internal/secret"

// Environment variables of the Spotify app (#89), read by LoadConnectors
// only.
const (
	EnvSpotifyClientID     = "SPOTIFY_CLIENT_ID"
	EnvSpotifyClientSecret = "SPOTIFY_CLIENT_SECRET" //nolint:gosec // the name of a variable, not a credential
)

// Spotify holds the credentials of the Spotify app through which users link
// Spotify. Only the connectors service reads them: it builds the consent
// address with the id, then exchanges the code of the link, and renews the
// tokens, with the secret (ADR 0005, ADR 0016).
type Spotify struct {
	ClientID     string
	ClientSecret secret.Value
}

// parseSpotify reads the app. Both variables are optional, so that the
// services start without Spotify, but one without the other is refused.
func parseSpotify(lookup LookupFunc) (Spotify, error) {
	id, clientSecret, err := parseClientPair(lookup, EnvSpotifyClientID, EnvSpotifyClientSecret)
	return Spotify{ClientID: id, ClientSecret: clientSecret}, err
}
