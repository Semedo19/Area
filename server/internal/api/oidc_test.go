package api_test

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"area/server/internal/api"
	"area/server/internal/auth"
	"area/server/internal/auth/authtest"
	"area/server/internal/logging"
	"area/server/internal/oidc"
	"area/server/internal/oidc/oidctest"
	"area/server/internal/runs"
	"area/server/internal/runs/runstest"
	"area/server/internal/subscriptions"
	"area/server/internal/subscriptions/subscriptionstest"
	"area/server/internal/workflows"
	"area/server/internal/workflows/workflowstest"
)

// The OIDC login (#80, ADR 0029), through the router, with the login and the
// accounts of the service on in-memory stores. Only the provider is faked:
// package oidc tests the real one against a fake provider over HTTP.

// oidcEnv is a client of an API with an OIDC provider.
type oidcEnv struct {
	*client
	provider *oidctest.Provider
}

func newOIDCEnv(t *testing.T) oidcEnv {
	t.Helper()
	discard := slog.New(slog.DiscardHandler)
	accounts := auth.NewService(authtest.NewStore(), mailbox, authtest.Inline{}, discard)
	provider := oidctest.NewProvider()
	login := oidc.NewService(oidctest.NewStore(), provider, accounts, webOrigin)
	server := api.NewServer(accounts,
		subscriptions.NewService(subscriptionstest.NewStore(), &fakeLinker{}, publicURL, webOrigin),
		workflows.NewService(workflowstest.NewStore(), &fakeCatalogue{}, discard),
		runs.NewService(runstest.NewStore()), &fakeAbout{}, &fakeHealth{healthy: true}, login, webOrigin, trustedProxies, discard)
	router := api.NewRouter(logging.New(io.Discard, slog.LevelInfo), server)
	return oidcEnv{client: &client{t: t, router: router}, provider: provider}
}

// bob is the identity that the fake provider proves in these tests.
var bob = oidc.Claims{Subject: "bob-sub", Email: "bob@example.com"}

// startMobile opens a mobile login, and returns its binding secret.
func (e oidcEnv) startMobile() string {
	e.t.Helper()
	recorder := e.do(http.MethodPost, "/api/auth/oidc/authorize", `{"client":"mobile"}`)
	if recorder.Code != http.StatusOK {
		e.t.Fatalf("authorize: status = %d, want 200: %s", recorder.Code, recorder.Body)
	}
	var body struct {
		AuthorizationURL string `json:"authorization_url"`
		Binding          string `json:"binding"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil || body.Binding == "" {
		e.t.Fatalf("authorize: body %s, want an address and a binding (%v)", recorder.Body, err)
	}
	if !strings.HasPrefix(body.AuthorizationURL, oidctest.LoginPage) {
		e.t.Fatalf("authorization_url = %q, want the login page of the provider", body.AuthorizationURL)
	}
	if got := recorder.Header().Get("Set-Cookie"); got != "" {
		e.t.Fatalf("mobile authorize sets a cookie: %q", got)
	}
	return body.Binding
}

// startWeb opens a web login, and returns its binding cookie.
func (e oidcEnv) startWeb() *http.Cookie {
	e.t.Helper()
	recorder := e.do(http.MethodPost, "/api/auth/oidc/authorize", `{"client":"web"}`, "Origin", webOrigin)
	if recorder.Code != http.StatusOK {
		e.t.Fatalf("authorize: status = %d, want 200: %s", recorder.Code, recorder.Body)
	}
	if strings.Contains(recorder.Body.String(), "binding") {
		e.t.Fatalf("web authorize gives the binding in the body: %s", recorder.Body)
	}
	cookie := cookieNamed(e.t, recorder, "area_oidc")
	if cookie.Path != "/api/auth/oidc" || cookie.MaxAge != 600 || !cookie.HttpOnly || !cookie.Secure ||
		cookie.SameSite != http.SameSiteStrictMode {
		e.t.Fatalf("binding cookie = %+v, want Path=/api/auth/oidc; Max-Age=600; HttpOnly; Secure; SameSite=Strict", cookie)
	}
	return cookie
}

// callback comes back from the login page with code, and returns the state
// and the code that the client reads in the fragment of the redirection.
func (e oidcEnv) callback(code string, wantReturn string) (state, gotCode string) {
	e.t.Helper()
	state = e.provider.Accept(code, bob)
	recorder := e.do(http.MethodGet, "/api/auth/oidc/callback?"+url.Values{"state": {state}, "code": {code}}.Encode(), "")
	fragment := redirection(e.t, recorder, wantReturn)
	return fragment.Get("state"), fragment.Get("code")
}

// redirection checks that recorder sends the browser back to wantReturn, and
// returns its fragment.
func redirection(t *testing.T, recorder *httptest.ResponseRecorder, wantReturn string) url.Values {
	t.Helper()
	if recorder.Code != http.StatusFound {
		t.Fatalf("callback: status = %d, want 302: %s", recorder.Code, recorder.Body)
	}
	return fragmentOf(t, recorder.Header().Get("Location"), wantReturn)
}

func (e oidcEnv) completeMobile(state, code, binding string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"state": state, "code": code, "binding": binding})
	return e.do(http.MethodPost, "/api/auth/oidc/token", string(body))
}

func (e oidcEnv) completeWeb(state, code string, headers ...string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"state": state, "code": code})
	return e.do(http.MethodPost, "/api/auth/oidc/session", string(body), headers...)
}

// meEmail returns the address of the account of a session, sent in headers.
func (e oidcEnv) meEmail(headers ...string) string {
	e.t.Helper()
	recorder := e.do(http.MethodGet, "/api/me", "", headers...)
	if recorder.Code != http.StatusOK {
		e.t.Fatalf("GET /me: status = %d, want 200: %s", recorder.Code, recorder.Body)
	}
	var me struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &me); err != nil {
		e.t.Fatalf("GET /me: %v", err)
	}
	return me.Email
}

func cookieNamed(t *testing.T, recorder *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("no cookie %s in %q", name, recorder.Header().Values("Set-Cookie"))
	return nil
}

func wantError(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if got, _ := apiError(t, recorder); recorder.Code != status || got != code {
		t.Fatalf("status = %d %s, want %d %s: %s", recorder.Code, got, status, code, recorder.Body)
	}
}

func TestOIDCMobileLoginOpensASession(t *testing.T) {
	e := newOIDCEnv(t)
	binding := e.startMobile()
	state, code := e.callback("code-1", oidc.MobileReturnURL)

	recorder := e.completeMobile(state, code, binding)

	if recorder.Code != http.StatusOK {
		t.Fatalf("token: status = %d, want 200: %s", recorder.Code, recorder.Body)
	}
	var session struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &session); err != nil || session.Token == "" {
		t.Fatalf("token: body %s, want a token (%v)", recorder.Body, err)
	}
	if got := e.meEmail("Authorization", "Bearer "+session.Token); got != bob.Email {
		t.Fatalf("session of %q, want %q", got, bob.Email)
	}
}

func TestOIDCWebLoginOpensASessionInTheCookie(t *testing.T) {
	e := newOIDCEnv(t)
	binding := e.startWeb()
	state, code := e.callback("code-1", webOrigin+"/login/callback")

	recorder := e.completeWeb(state, code, "Origin", webOrigin, "Cookie", binding.String())

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("session: status = %d, want 204: %s", recorder.Code, recorder.Body)
	}
	session := cookieNamed(t, recorder, "area_session")
	if session.Path != "/api" || !session.HttpOnly || session.SameSite != http.SameSiteStrictMode {
		t.Fatalf("session cookie = %+v, want the one of POST /auth/session", session)
	}
	if got := e.meEmail("Cookie", session.String()); got != bob.Email {
		t.Fatalf("session of %q, want %q", got, bob.Email)
	}
}

// A web login replaces the session the browser had, as a login by password.
func TestOIDCWebLoginEndsThePreviousSession(t *testing.T) {
	e := newOIDCEnv(t)
	previous := e.webSession()
	binding := e.startWeb()
	state, code := e.callback("code-1", webOrigin+"/login/callback")

	// previous holds the Cookie header of the session, then the Origin.
	recorder := e.completeWeb(state, code, "Origin", webOrigin, "Cookie", binding.String()+"; "+previous[1])

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("session: status = %d, want 204: %s", recorder.Code, recorder.Body)
	}
	wantError(t, e.do(http.MethodGet, "/api/me", "", previous...), http.StatusUnauthorized, "unauthenticated")
}

// The login CSRF of ADR 0029: a victim who opens the return address of an
// attacker has neither the cookie nor the binding of that state. Nothing is
// opened for her, and the state stays usable by the client that opened it.
func TestOIDCLoginRefusesAStateWithoutItsBinding(t *testing.T) {
	t.Run("mobile", func(t *testing.T) {
		e := newOIDCEnv(t)
		binding := e.startMobile()
		state, code := e.callback("code-1", oidc.MobileReturnURL)
		other := e.startMobile()

		wantError(t, e.completeMobile(state, code, other), http.StatusBadRequest, "invalid_oauth_state")
		wantError(t, e.completeMobile(state, code, "not-a-binding"), http.StatusBadRequest, "invalid_oauth_state")

		if recorder := e.completeMobile(state, code, binding); recorder.Code != http.StatusOK {
			t.Fatalf("the opener: status = %d, want 200: %s", recorder.Code, recorder.Body)
		}
	})
	t.Run("web", func(t *testing.T) {
		e := newOIDCEnv(t)
		binding := e.startWeb()
		state, code := e.callback("code-1", webOrigin+"/login/callback")
		other := e.startWeb()

		wantError(t, e.completeWeb(state, code, "Origin", webOrigin), http.StatusBadRequest, "invalid_oauth_state")
		wantError(t, e.completeWeb(state, code, "Origin", webOrigin, "Cookie", other.String()),
			http.StatusBadRequest, "invalid_oauth_state")

		recorder := e.completeWeb(state, code, "Origin", webOrigin, "Cookie", binding.String())
		if recorder.Code != http.StatusNoContent {
			t.Fatalf("the opener: status = %d, want 204: %s", recorder.Code, recorder.Body)
		}
	})
}

// A state opened for one client never ends through the other, even with its
// binding.
func TestOIDCLoginRefusesTheOtherClient(t *testing.T) {
	e := newOIDCEnv(t)
	binding := e.startMobile()
	state, code := e.callback("code-1", oidc.MobileReturnURL)

	recorder := e.completeWeb(state, code, "Origin", webOrigin, "Cookie", "area_oidc="+binding)

	wantError(t, recorder, http.StatusBadRequest, "invalid_oauth_state")
}

func TestOIDCLoginUsesAStateOnce(t *testing.T) {
	e := newOIDCEnv(t)
	binding := e.startMobile()
	state, code := e.callback("code-1", oidc.MobileReturnURL)
	if recorder := e.completeMobile(state, code, binding); recorder.Code != http.StatusOK {
		t.Fatalf("first: status = %d, want 200: %s", recorder.Code, recorder.Body)
	}

	wantError(t, e.completeMobile(state, code, binding), http.StatusBadRequest, "invalid_oauth_state")
}

func TestOIDCWebOperationsNeedTheOriginOfTheWebClient(t *testing.T) {
	e := newOIDCEnv(t)
	for _, origin := range []string{"", "https://evil.example"} {
		headers := []string{}
		if origin != "" {
			headers = []string{"Origin", origin}
		}
		wantError(t, e.do(http.MethodPost, "/api/auth/oidc/authorize", `{"client":"web"}`, headers...),
			http.StatusForbidden, "origin_not_allowed")
		wantError(t, e.completeWeb("state", "code", headers...), http.StatusForbidden, "origin_not_allowed")
	}
}

func TestOIDCAuthorizeRefusesAnUnknownClient(t *testing.T) {
	e := newOIDCEnv(t)

	wantError(t, e.do(http.MethodPost, "/api/auth/oidc/authorize", `{"client":"desktop"}`),
		http.StatusBadRequest, "invalid_request")
}

func TestOIDCCallbackRefusesAnUnknownState(t *testing.T) {
	e := newOIDCEnv(t)
	for _, state := range []string{"unknown", strings.Repeat("A", 43)} {
		wantError(t, e.do(http.MethodGet, "/api/auth/oidc/callback?state="+state+"&code=c", ""),
			http.StatusBadRequest, "invalid_oauth_state")
	}
}

// A refusal at the provider goes back to the client as a standard code only.
func TestOIDCCallbackPassesOnAStandardErrorOnly(t *testing.T) {
	for providerError, want := range map[string]string{
		"access_denied": "access_denied", "<b>bold</b>": "server_error",
	} {
		e := newOIDCEnv(t)
		e.startMobile()
		state := e.provider.Accept("unused", bob)

		recorder := e.do(http.MethodGet, "/api/auth/oidc/callback?"+
			url.Values{"state": {state}, "error": {providerError}}.Encode(), "")

		fragment := redirection(t, recorder, oidc.MobileReturnURL)
		if fragment.Get("error") != want || fragment.Has("state") || fragment.Has("code") {
			t.Fatalf("error %q: fragment %v, want only error=%s", providerError, fragment, want)
		}
	}
}

func TestOIDCLoginRefusedByTheProvider(t *testing.T) {
	e := newOIDCEnv(t)
	binding := e.startMobile()
	state, _ := e.callback("code-1", oidc.MobileReturnURL)

	wantError(t, e.completeMobile(state, "a-code-it-never-gave", binding), http.StatusBadRequest, "oauth_exchange_failed")
}

func TestOIDCLoginWithoutCode(t *testing.T) {
	e := newOIDCEnv(t)

	wantError(t, e.completeMobile("state", "", "binding"), http.StatusBadRequest, "invalid_request")
	wantError(t, e.completeWeb("state", "", "Origin", webOrigin), http.StatusBadRequest, "invalid_request")
}

func TestOIDCLoginWhileTheProviderIsDown(t *testing.T) {
	e := newOIDCEnv(t)
	binding := e.startMobile()
	webBinding := e.startWeb()
	state, code := e.callback("code-1", webOrigin+"/login/callback")
	e.provider.Err = errors.Join(oidc.ErrUnavailable, errors.New("connection refused"))

	wantError(t, e.do(http.MethodPost, "/api/auth/oidc/authorize", `{"client":"mobile"}`),
		http.StatusServiceUnavailable, "identity_provider_unavailable")
	wantError(t, e.completeWeb(state, code, "Origin", webOrigin, "Cookie", webBinding.String()),
		http.StatusServiceUnavailable, "identity_provider_unavailable")
	wantError(t, e.completeMobile(state, code, binding), http.StatusBadRequest, "invalid_oauth_state")
}

// An address never links an identity (ADR 0008): the owner of the local
// account logs in with its password, then links the provider (identity_test.go).
func TestOIDCLoginRefusesTheAddressOfALocalAccount(t *testing.T) {
	e := newOIDCEnv(t)
	e.register(bob.Email, password)
	binding := e.startMobile()
	state, code := e.callback("code-1", oidc.MobileReturnURL)

	wantError(t, e.completeMobile(state, code, binding), http.StatusConflict, "email_already_registered")

	webBinding := e.startWeb()
	state, code = e.callback("code-2", webOrigin+"/login/callback")
	wantError(t, e.completeWeb(state, code, "Origin", webOrigin, "Cookie", webBinding.String()),
		http.StatusConflict, "email_already_registered")
}

func TestOIDCOperationsWithoutAProvider(t *testing.T) {
	c := newClient(t)
	for _, op := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/auth/oidc/authorize", `{"client":"mobile"}`},
		{http.MethodGet, "/api/auth/oidc/callback?state=s&code=c", ""},
		{http.MethodPost, "/api/auth/oidc/session", `{"state":"s","code":"c"}`},
		{http.MethodPost, "/api/auth/oidc/token", `{"state":"s","code":"c","binding":"b"}`},
	} {
		wantError(t, c.do(op.method, op.path, op.body, "Origin", webOrigin), http.StatusNotFound, "not_found")
	}
}
