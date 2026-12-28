package api_test

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"area/server/internal/api"
	"area/server/internal/logging"
)

// The limits of the attempts (#196, ADR 0032), through the router.

// The proxy of these tests, in trustedProxies, and clients outside of it.
const (
	proxyAddress  = "172.18.0.5"
	clientAddress = "203.0.113.7"
)

var trustedProxies = []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")}

// from sends a request from the address peer; headers are name, value pairs.
func (c *client) from(peer, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	c.t.Helper()
	return (&client{t: c.t, router: c.router, address: peer}).do(method, path, body, headers...)
}

// address returns the nth address of a range of clients.
func address(n int) string { return fmt.Sprintf("198.51.100.%d", n) }

func wantStatus(t *testing.T, got *httptest.ResponseRecorder, want int, what string) {
	t.Helper()
	if got.Code != want {
		t.Fatalf("%s: status = %d, want %d: %s", what, got.Code, want, got.Body)
	}
}

func wantTooMany(t *testing.T, got *httptest.ResponseRecorder, what string) {
	t.Helper()
	wantStatus(t, got, http.StatusTooManyRequests, what)
	if !strings.Contains(got.Body.String(), `"too_many_requests"`) {
		t.Fatalf("%s: body = %s, want too_many_requests", what, got.Body)
	}
}

// A single address can never spend the budget of the e-mail of someone else,
// even with two of its own windows inside one of the e-mail.
func TestOneAddressCannotBlockAnEmail(t *testing.T) {
	if 2*api.LoginsPerAddress >= api.LoginFailuresPerEmail {
		t.Errorf("logins: %d per address, %d per e-mail", api.LoginsPerAddress, api.LoginFailuresPerEmail)
	}
	if 2*api.MailsPerAddress >= api.MailsPerEmail {
		t.Errorf("e-mails: %d per address, %d per e-mail", api.MailsPerAddress, api.MailsPerEmail)
	}
}

func TestLoginsAreLimitedPerAddress(t *testing.T) {
	c := newClient(t)
	c.register(email, password)
	login := func(peer, path, password string) *httptest.ResponseRecorder {
		return c.from(peer, http.MethodPost, path, credentials(email, password), "Origin", webOrigin)
	}

	// The two operations share the limit, and a right password counts too.
	wantStatus(t, login(clientAddress, "/api/auth/token", password), http.StatusOK, "mobile login")
	wantStatus(t, login(clientAddress, "/api/auth/session", password), http.StatusNoContent, "web login")
	for range api.LoginsPerAddress - 2 {
		wantStatus(t, login(clientAddress, "/api/auth/token", "wrong"), http.StatusUnauthorized, "wrong password")
	}

	wantTooMany(t, login(clientAddress, "/api/auth/token", password), "mobile login past the limit")
	refused := login(clientAddress, "/api/auth/session", password)
	wantTooMany(t, refused, "web login past the limit")
	if got := refused.Header().Get("Set-Cookie"); got != "" {
		t.Errorf("a refused login sets a cookie: %q", got)
	}
	wantStatus(t, login(address(1), "/api/auth/token", password), http.StatusOK, "login from another address")
}

func TestAnAddressCanLogInAgainAfterTheWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newClient(t)
		attempt := func() *httptest.ResponseRecorder {
			return c.from(clientAddress, http.MethodPost, "/api/auth/token", credentials(email, "wrong"))
		}
		for range api.LoginsPerAddress {
			wantStatus(t, attempt(), http.StatusUnauthorized, "wrong password")
		}
		wantTooMany(t, attempt(), "past the limit")

		time.Sleep(api.LoginWindow)

		wantStatus(t, attempt(), http.StatusUnauthorized, "after the window")
	})
}

func TestWrongPasswordsAreLimitedPerEmail(t *testing.T) {
	c := newClient(t)
	c.register(email, password)
	// Too short to be hashed: the test stays fast, the failure is the same.
	attempt := func(n int, email, password string) *httptest.ResponseRecorder {
		return c.from(address(n), http.MethodPost, "/api/auth/token", credentials(email, password))
	}

	// From many addresses, in any case: the accounts ignore it.
	spellings := []string{email, strings.ToUpper(email)}
	for i := range api.LoginFailuresPerEmail {
		wantStatus(t, attempt(i, spellings[i%2], "wrong"), http.StatusUnauthorized, "wrong password")
	}

	wantTooMany(t, attempt(0, email, "wrong"), "wrong password past the limit")
	wantTooMany(t, attempt(0, email, password), "right password past the limit")
	wantStatus(t, attempt(0, "bob@example.com", "wrong"), http.StatusUnauthorized, "another e-mail")
}

// An address without account is limited like the others: the answers do not
// tell the two apart.
func TestAnUnknownEmailIsLimitedToo(t *testing.T) {
	c := newClient(t)
	attempt := func(i int) *httptest.ResponseRecorder {
		return c.from(address(i), http.MethodPost, "/api/auth/token", credentials("nobody@example.com", "wrong"))
	}
	for i := range api.LoginFailuresPerEmail {
		wantStatus(t, attempt(i), http.StatusUnauthorized, "wrong password")
	}
	wantTooMany(t, attempt(0), "past the limit")
}

func TestARightPasswordDoesNotCountAgainstTheEmail(t *testing.T) {
	c := newClient(t)
	c.register(email, password)
	c.registerUnconfirmed("carol@example.com", password)
	for _, tt := range []struct {
		name, email string
		right       int // the answer to the right password
	}{
		{"confirmed account", email, http.StatusOK},
		{"account not confirmed", "carol@example.com", http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sent := 0
			attempt := func(password string) *httptest.ResponseRecorder {
				sent++
				return c.from(address(sent), http.MethodPost, "/api/auth/token", credentials(tt.email, password))
			}
			for range api.LoginFailuresPerEmail - 1 {
				wantStatus(t, attempt("wrong"), http.StatusUnauthorized, "wrong password")
			}

			// One failure is left, whatever the number of right passwords.
			for range 3 {
				wantStatus(t, attempt(password), tt.right, "right password")
			}
			wantStatus(t, attempt("wrong"), http.StatusUnauthorized, "last failure")
			wantTooMany(t, attempt(password), "past the limit")
		})
	}
}

func TestMailsAreLimitedPerAddress(t *testing.T) {
	c := newClient(t)
	resend := func(peer, email string) *httptest.ResponseRecorder {
		return c.from(peer, http.MethodPost, "/api/auth/confirm/resend", fmt.Sprintf(`{"email":%q}`, email))
	}
	register := func(peer, email string) *httptest.ResponseRecorder {
		return c.from(peer, http.MethodPost, "/api/auth/register", credentials(email, password))
	}

	// The two operations share the limit.
	for i := range api.MailsPerAddress {
		if i%2 == 0 {
			wantStatus(t, register(clientAddress, fmt.Sprintf("user%d@example.com", i)), http.StatusCreated, "register")
		} else {
			wantStatus(t, resend(clientAddress, fmt.Sprintf("user%d@example.com", i)), http.StatusNoContent, "resend")
		}
	}

	wantTooMany(t, register(clientAddress, "late@example.com"), "register past the limit")
	wantTooMany(t, resend(clientAddress, "late@example.com"), "resend past the limit")
	wantStatus(t, register(address(1), "late@example.com"), http.StatusCreated, "register from another address")
}

func TestMailsAreLimitedPerEmail(t *testing.T) {
	c := newClient(t)
	c.registerUnconfirmed(email, password)
	resend := func(i int, email string) *httptest.ResponseRecorder {
		return c.from(address(i), http.MethodPost, "/api/auth/confirm/resend", fmt.Sprintf(`{"email":%q}`, email))
	}

	// The registration sent the first one.
	for i := range api.MailsPerEmail - 1 {
		wantStatus(t, resend(i, email), http.StatusNoContent, "resend")
	}

	wantTooMany(t, resend(100, email), "resend past the limit")
	wantTooMany(t, c.from(address(101), http.MethodPost, "/api/auth/register", credentials(email, password)), "register past the limit")
	wantStatus(t, resend(102, "bob@example.com"), http.StatusNoContent, "resend to another e-mail")
}

// A registration that sends no e-mail leaves the budget of the address whole.
func TestARefusedRegistrationDoesNotCountAgainstTheEmail(t *testing.T) {
	c := newClient(t)
	for i := range api.MailsPerEmail + 1 {
		wantStatus(t, c.from(address(i), http.MethodPost, "/api/auth/register", credentials(email, "short")),
			http.StatusUnprocessableEntity, "password too short")
	}
	wantStatus(t, c.from(address(200), http.MethodPost, "/api/auth/register", credentials(email, password)),
		http.StatusCreated, "register")
}

func TestOIDCCallsAreLimitedPerAddress(t *testing.T) {
	e := newOIDCEnv(t)
	calls := []struct{ path, body string }{
		{"/api/auth/oidc/authorize", `{"client":"mobile"}`},
		{"/api/auth/oidc/session", `{"state":"unknown","code":"c"}`},
		{"/api/auth/oidc/token", `{"state":"unknown","code":"c","binding":"b"}`},
	}
	send := func(peer string, i int) *httptest.ResponseRecorder {
		call := calls[i%len(calls)]
		return e.from(peer, http.MethodPost, call.path, call.body, "Origin", webOrigin)
	}

	// The three operations share the limit.
	for i := range api.OIDCCallsPerAddress {
		if got := send(clientAddress, i); got.Code == http.StatusTooManyRequests {
			t.Fatalf("call %d: refused before the limit", i)
		}
	}

	for i := range calls {
		wantTooMany(t, send(clientAddress, i), calls[i].path)
	}
	wantStatus(t, send(address(1), 0), http.StatusOK, "authorize from another address")
}

// Another site can make the browser of a visitor send a form or plain text,
// but not JSON, which needs a preflight that this API never grants. Such a
// request is refused before it counts: the site cannot spend the limits of its
// visitors, nor those of an e-mail through them.
func TestARequestThatAnotherSiteCanForgeDoesNotCount(t *testing.T) {
	e := newOIDCEnv(t)
	for _, tt := range []struct {
		path, body string
		limit      int
		accepted   int
	}{
		{"/api/auth/token", credentials(email, "wrong"), api.LoginsPerAddress, http.StatusUnauthorized},
		{"/api/auth/register", credentials(email, password), api.MailsPerAddress, http.StatusCreated},
		{"/api/auth/oidc/authorize", `{"client":"mobile"}`, api.OIDCCallsPerAddress, http.StatusOK},
	} {
		t.Run(tt.path, func(t *testing.T) {
			for i := range tt.limit + 1 {
				kind := []string{"text/plain", "application/x-www-form-urlencoded", ""}[i%3]
				got := e.from(clientAddress, http.MethodPost, tt.path, tt.body, "Content-Type", kind, "Origin", "https://evil.example")
				wantAPIError(t, got, http.StatusBadRequest, "invalid_request")
			}

			wantStatus(t, e.from(clientAddress, http.MethodPost, tt.path, tt.body, "Content-Type", "application/json; charset=utf-8"),
				tt.accepted, "JSON")
		})
	}
}

// A web login refused for its origin opens nothing and costs nothing.
func TestARefusedOriginDoesNotCount(t *testing.T) {
	c := newClient(t)
	c.register(email, password)
	for range api.LoginsPerAddress {
		wantStatus(t, c.from(clientAddress, http.MethodPost, "/api/auth/session", credentials(email, password), "Origin", "https://evil.example"),
			http.StatusForbidden, "another origin")
	}
	wantStatus(t, c.from(clientAddress, http.MethodPost, "/api/auth/session", credentials(email, password), "Origin", webOrigin),
		http.StatusNoContent, "login")
}

func TestTheOtherOperationsAreNotLimited(t *testing.T) {
	c := newClient(t)
	for range api.OIDCCallsPerAddress + 1 {
		wantStatus(t, c.from(clientAddress, http.MethodGet, "/api/about.json", ""), http.StatusOK, "about.json")
	}
}

func TestClientsBehindTheProxyAreToldApart(t *testing.T) {
	c := newClient(t)
	attempt := func(peer, forwarded string) *httptest.ResponseRecorder {
		return c.from(peer, http.MethodPost, "/api/auth/token", credentials("nobody@example.com", "wrong"), "X-Forwarded-For", forwarded)
	}

	// The client chooses what it sends; the proxy adds the address it sees on
	// the right.
	for i := range api.LoginsPerAddress {
		wantStatus(t, attempt(proxyAddress, address(i)+", "+clientAddress), http.StatusUnauthorized, "through the proxy")
	}

	wantTooMany(t, attempt(proxyAddress, clientAddress), "same client through the proxy")
	wantStatus(t, attempt(proxyAddress, address(1)), http.StatusUnauthorized, "another client through the proxy")
	wantTooMany(t, attempt(clientAddress, address(2)), "same client, straight to the API with a forged header")
}

func TestClientAddress(t *testing.T) {
	for _, tt := range []struct {
		name      string
		peer      string
		forwarded []string
		want      string
	}{
		{"straight to the API", "203.0.113.7:1", nil, "203.0.113.7/32"},
		{"header from an untrusted peer", "203.0.113.7:1", []string{"198.51.100.1"}, "203.0.113.7/32"},
		{"through one proxy", "172.18.0.5:1", []string{"203.0.113.7"}, "203.0.113.7/32"},
		{"through two proxies", "172.18.0.5:1", []string{"203.0.113.7, 172.18.0.6"}, "203.0.113.7/32"},
		{"address forged by the client", "172.18.0.5:1", []string{"198.51.100.1, 203.0.113.7"}, "203.0.113.7/32"},
		{"header sent twice", "172.18.0.5:1", []string{"198.51.100.1", "203.0.113.7"}, "203.0.113.7/32"},
		{"proxy without header", "172.18.0.5:1", nil, "172.18.0.5/32"},
		{"only proxies", "172.18.0.5:1", []string{"172.18.0.1"}, "172.18.0.1/32"},
		{"empty header", "172.18.0.5:1", []string{""}, "172.18.0.5/32"},
		{"unreadable hop", "172.18.0.5:1", []string{"203.0.113.7, unknown"}, "172.18.0.5/32"},
		{"IPv4 written in IPv6", "[::ffff:172.18.0.5]:1", []string{"::ffff:203.0.113.7"}, "203.0.113.7/32"},
		// A client usually gets a whole /64, and may change address in it.
		{"IPv6", "[2001:db8:1:2:3:4:5:6]:1", nil, "2001:db8:1:2::/64"},
		{"IPv6 with a zone", "[fe80::1%eth0]:1", nil, "fe80::/64"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			request.RemoteAddr = tt.peer
			for _, value := range tt.forwarded {
				request.Header.Add("X-Forwarded-For", value)
			}

			if got := api.ClientNetwork(request, trustedProxies).String(); got != tt.want {
				t.Fatalf("client = %s, want %s", got, tt.want)
			}
		})
	}
}

// The header is read from the right, only as far as needed: a long one does
// not make the API allocate.
func TestALongHeaderCostsNothing(t *testing.T) {
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
	request.Header.Set("X-Forwarded-For", strings.Repeat(",", 1<<20))
	for _, peer := range []string{clientAddress, proxyAddress} {
		request.RemoteAddr = peer + ":1"
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		api.ClientNetwork(request, trustedProxies)
		runtime.ReadMemStats(&after)
		if got := after.TotalAlloc - before.TotalAlloc; got > 64<<10 {
			t.Errorf("from %s: %d bytes allocated", peer, got)
		}
	}
}

// The refused attempts stay out of the logs, but for their status: neither
// the e-mail nor the address of the client is written.
func TestARefusedAttemptLogsNeitherEmailNorAddress(t *testing.T) {
	var logs strings.Builder
	c := &client{t: t, router: api.NewRouter(logging.New(&logs, slog.LevelDebug), newServer())}
	for range api.LoginsPerAddress + 1 {
		c.from(clientAddress, http.MethodPost, "/api/auth/token", credentials(email, "wrong"))
	}

	if !strings.Contains(logs.String(), `"status":429`) {
		t.Fatalf("no refused attempt in the logs:\n%s", logs.String())
	}
	for _, private := range []string{email, clientAddress} {
		if strings.Contains(logs.String(), private) {
			t.Errorf("the logs hold %q", private)
		}
	}
}
