// Package outbound builds the HTTP client of every call from the server to a
// third-party service, and classifies the failures of those calls (ADR 0013).
//
// Go's default client has no timeout: a service that accepts the connection
// and never answers would hold a worker, and the row lock of a token refresh
// (ADR 0008), forever. Every connector therefore uses the client from New,
// never http.DefaultClient nor a client of its own. Its limits:
//   - Timeouts.Connect bounds the TCP connection and the TLS handshake;
//   - Timeouts.Header bounds the wait for the response headers, once the
//     request is sent;
//   - Timeouts.Total bounds the whole call, body read included;
//   - a response body longer than MaxResponseBytes fails with
//     ErrResponseTooLarge, so that a service cannot exhaust our memory;
//   - a redirect is followed only on the same scheme and host, at most
//     maxRedirects times: the token a connector adds to each request must
//     never reach another host.
//
// The values come from the environment (config.LoadOutbound).
package outbound

import (
	"errors"
	"io"
	"net"
	"net/http"
	"time"
)

// MaxResponseBytes is the largest response body a service may send: 5 MiB,
// far above a page of GitHub issues or a Discord message.
const MaxResponseBytes = 5 << 20

// maxRedirects bounds the redirects of one call, as Go's default client does.
const maxRedirects = 10

// keepAlive is the TCP keep-alive period of Go's default transport.
const keepAlive = 30 * time.Second

// ErrResponseTooLarge is returned by the body of a response that goes past
// MaxResponseBytes.
var ErrResponseTooLarge = errors.New("response body larger than the limit")

// ErrRedirectRefused is returned for a redirect to another scheme or host, or
// past maxRedirects.
var ErrRedirectRefused = errors.New("redirect refused")

// Timeouts are the limits of an outgoing call. Each one must be positive.
type Timeouts struct {
	Connect time.Duration
	Header  time.Duration
	Total   time.Duration
}

// New returns the client to give to the node types. Each call gets its own
// connection pool: the connectors service builds one client at start-up and
// shares it.
func New(t Timeouts) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: t.Connect, KeepAlive: keepAlive}).DialContext
	transport.TLSHandshakeTimeout = t.Connect
	transport.ResponseHeaderTimeout = t.Header
	return &http.Client{
		Transport:     limitedTransport{next: transport, limit: MaxResponseBytes},
		CheckRedirect: sameHostRedirect,
		Timeout:       t.Total,
	}
}

// sameHostRedirect follows a redirect only to the scheme and host of the
// first request. Go drops the Authorization header it was given on a redirect
// to another host, but not a header added by a RoundTripper, as a connector
// adding the user's token would do; https to http would send it in clear.
func sameHostRedirect(req *http.Request, via []*http.Request) error {
	first := via[0].URL
	if len(via) >= maxRedirects || req.URL.Scheme != first.Scheme || req.URL.Host != first.Host {
		return ErrRedirectRefused
	}
	return nil
}

// limitedTransport caps the size of every response body.
type limitedTransport struct {
	next  http.RoundTripper
	limit int64
}

// CloseIdleConnections lets Client.CloseIdleConnections reach the pool, at
// shutdown.
func (l limitedTransport) CloseIdleConnections() {
	type idleCloser interface{ CloseIdleConnections() }
	if c, ok := l.next.(idleCloser); ok {
		c.CloseIdleConnections()
	}
}

func (l limitedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := l.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	resp.Body = &limitedBody{body: resp.Body, left: l.limit}
	return resp, nil
}

// limitedBody reads at most left bytes, then fails with ErrResponseTooLarge
// if the body goes on. A body of exactly the limit is read in full.
type limitedBody struct {
	body io.ReadCloser
	left int64
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.left <= 0 {
		// One byte more tells a body that stops at the limit from a longer one.
		n, err := b.body.Read(make([]byte, 1))
		if n > 0 {
			return 0, ErrResponseTooLarge
		}
		return 0, err
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.body.Read(p)
	b.left -= int64(n)
	return n, err
}

func (b *limitedBody) Close() error { return b.body.Close() }
