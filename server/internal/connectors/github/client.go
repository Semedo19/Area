package github

import (
	"net/http"
	"net/url"

	"area/server/internal/secret"
)

// UserClient returns a copy of client that sends the delegated token of a
// user with every request to apiURL, and to no other scheme or host: the
// token never leaves for another service, even through a link that a
// response names. The connectors service gives this client to the GitHub
// nodes, which never read the token (ADR 0008). apiURL is an absolute URL,
// such as APIURL.
func UserClient(client *http.Client, apiURL string, token secret.Value) *http.Client {
	api, err := url.Parse(apiURL)
	if err != nil {
		// A host never matches: the token is sent nowhere.
		api = &url.URL{}
	}
	next := client.Transport
	if next == nil {
		next = http.DefaultTransport //nolint:forbidigo // only when the caller's client has none; its timeouts stay
	}
	user := *client
	user.Transport = userTransport{next: next, scheme: api.Scheme, host: api.Host, Token: token}
	return &user
}

// userTransport adds the token of the user to the requests to the GitHub
// API.
type userTransport struct {
	next         http.RoundTripper
	scheme, host string
	// Token is exported so that fmt prints it through secret.Value, hidden:
	// it cannot call the methods of an unexported field.
	Token secret.Value
}

func (u userTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme == u.scheme && req.URL.Host == u.host {
		// A RoundTripper must not change the request it was given.
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", "Bearer "+u.Token.Reveal())
	}
	return u.next.RoundTrip(req)
}

// CloseIdleConnections lets Client.CloseIdleConnections reach the pool, at
// shutdown.
func (u userTransport) CloseIdleConnections() {
	type idleCloser interface{ CloseIdleConnections() }
	if c, ok := u.next.(idleCloser); ok {
		c.CloseIdleConnections()
	}
}
