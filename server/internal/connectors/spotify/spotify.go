// Package spotify holds the Spotify service and its node types (#89). Users
// link it through the Spotify app of the team, which only its owner and 5
// other accounts may use (README). The token reads the saved tracks of the
// user and changes the playlists the user may change; it lasts 1 h, and the
// connectors renew it (ADR 0008).
package spotify

import (
	"net/http"
	"strings"

	"area/server/internal/node"
	"area/server/internal/outbound"
	"area/server/internal/secret"
)

// APIURL is the address of the Spotify Web API. Tests give a fake one to
// NewService.
const APIURL = "https://api.spotify.com/v1"

// The app, for the link flow of the Subscriptions (ADR 0016). Its client id
// and secret come from the environment (config.Spotify).
const (
	AuthorizeURL = "https://accounts.spotify.com/authorize"
	TokenURL     = "https://accounts.spotify.com/api/token" //nolint:gosec // a public endpoint, not a credential
)

// Scopes are what the app asks for, and nothing more: the saved tracks, for
// spotify.track_saved, and the public and private playlists of the user, for
// spotify.add_to_playlist.
func Scopes() []string {
	return []string{"user-library-read", "playlist-modify-public", "playlist-modify-private"}
}

// UserClient returns a copy of client that sends the delegated token of a
// user with every request to apiURL, and to no other scheme or host
// (outbound.HostClient). The connectors service gives this client to the
// Spotify nodes, which never read the token (ADR 0008). apiURL is an
// absolute URL, such as APIURL.
func UserClient(client *http.Client, apiURL string, token secret.Value) *http.Client {
	return outbound.HostClient(client, apiURL, func(h http.Header) {
		h.Set("Authorization", "Bearer "+token.Reveal())
	})
}

// NewService declares Spotify and its node types, calling the API at apiURL.
func NewService(apiURL string) node.Service {
	apiURL = strings.TrimSuffix(apiURL, "/")
	return node.Service{
		Spec: node.ServiceSpec{
			ID:           "spotify",
			Name:         node.Text{"en": "Spotify", "fr": "Spotify"},
			Description:  node.Text{"en": "Your liked songs and your playlists", "fr": "Vos titres likés et vos playlists"},
			Subscription: node.SubscriptionOAuth2,
		},
		Actions:   []node.Action{trackSaved{apiURL: apiURL}},
		Reactions: []node.Reaction{addToPlaylist{apiURL: apiURL}},
	}
}
