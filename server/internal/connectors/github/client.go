package github

import (
	"net/http"

	"area/server/internal/outbound"
	"area/server/internal/secret"
)

// UserClient returns a copy of client that sends the delegated token of a
// user with every request to apiURL, and to no other scheme or host
// (outbound.HostClient). The connectors service gives this client to the
// GitHub nodes, which never read the token (ADR 0008). apiURL is an absolute
// URL, such as APIURL.
func UserClient(client *http.Client, apiURL string, token secret.Value) *http.Client {
	return outbound.HostClient(client, apiURL, func(h http.Header) {
		h.Set("Authorization", "Bearer "+token.Reveal())
	})
}
