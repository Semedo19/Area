package outbound

import (
	"net/http"
	"net/url"
)

// HostClient returns a copy of client that calls setHeaders on every request
// to the scheme and host of apiURL, and on no other: a token that it adds
// never leaves for another service, even through a link that a response
// names. Each connector gives it the token of the user or of its bot, which
// the nodes then never read (ADR 0008). apiURL is an absolute URL; one that
// does not parse matches no request.
func HostClient(client *http.Client, apiURL string, setHeaders func(http.Header)) *http.Client {
	api, err := url.Parse(apiURL)
	if err != nil {
		// A host never matches: the headers are sent nowhere.
		api = &url.URL{}
	}
	next := client.Transport
	if next == nil {
		next = http.DefaultTransport //nolint:forbidigo // only when the caller's client has none; its timeouts stay
	}
	scoped := *client
	scoped.Transport = hostTransport{next: next, scheme: api.Scheme, host: api.Host, setHeaders: setHeaders}
	return &scoped
}

// hostTransport adds headers to the requests to one scheme and host. The
// headers come from a function, so that fmt never prints the token they hold.
type hostTransport struct {
	next         http.RoundTripper
	scheme, host string
	setHeaders   func(http.Header)
}

func (h hostTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme == h.scheme && req.URL.Host == h.host {
		// A RoundTripper must not change the request it was given.
		req = req.Clone(req.Context())
		h.setHeaders(req.Header)
	}
	return h.next.RoundTrip(req)
}

// CloseIdleConnections lets Client.CloseIdleConnections reach the pool, at
// shutdown.
func (h hostTransport) CloseIdleConnections() {
	type idleCloser interface{ CloseIdleConnections() }
	if c, ok := h.next.(idleCloser); ok {
		c.CloseIdleConnections()
	}
}
