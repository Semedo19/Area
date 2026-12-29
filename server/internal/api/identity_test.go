package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"area/server/internal/api"
	"area/server/internal/oidc"
	"area/server/internal/oidc/oidctest"
)

// The link of an identity to an existing account (#81, ADR 0034), through the
// router, as in oidc_test.go.

const (
	authorizeLinkPath = "/api/me/identity/authorize"
	completeLinkPath  = "/api/me/identity/complete"
	webLinkReturn     = webOrigin + "/identity/callback"
)

func linkBody(client, password string) string {
	return fmt.Sprintf(`{"client":%q,"password":%q}`, client, password)
}

// startLink opens a link for the web client, in the session of headers.
func (e oidcEnv) startLink(headers ...string) {
	e.t.Helper()
	recorder := e.do(http.MethodPost, authorizeLinkPath, linkBody("web", password), headers...)
	if recorder.Code != http.StatusOK {
		e.t.Fatalf("authorize: status = %d, want 200: %s", recorder.Code, recorder.Body)
	}
	var body struct {
		AuthorizationURL string `json:"authorization_url"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil || body.AuthorizationURL[:len(oidctest.LoginPage)] != oidctest.LoginPage {
		e.t.Fatalf("authorize: body %s, want the login page of the provider (%v)", recorder.Body, err)
	}
}

func (e oidcEnv) completeLink(state, code string, headers ...string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"state": state, "code": code})
	return e.do(http.MethodPost, completeLinkPath, string(body), headers...)
}

func (e oidcEnv) identityLinked(headers ...string) bool {
	e.t.Helper()
	var me struct {
		IdentityLinked bool `json:"identity_linked"`
	}
	recorder := e.do(http.MethodGet, "/api/me", "", headers...)
	if err := json.Unmarshal(recorder.Body.Bytes(), &me); err != nil || recorder.Code != http.StatusOK {
		e.t.Fatalf("GET /me: %d %s (%v)", recorder.Code, recorder.Body, err)
	}
	return me.IdentityLinked
}

// mobileOIDC logs bob in on the mobile client, and returns the answer.
func (e oidcEnv) mobileOIDC(code string) *httptest.ResponseRecorder {
	e.t.Helper()
	binding := e.startMobile()
	state, code := e.callback(code, oidc.MobileReturnURL)
	return e.completeMobile(state, code, binding)
}

// The path the 409 of the login promises: log in with the password, link the
// provider, then log in with it.
func TestALocalAccountLinksTheProviderThenLogsInWithIt(t *testing.T) {
	e := newOIDCEnv(t)
	session := e.webSession()
	if e.identityLinked(session...) {
		t.Fatal("identity_linked before the link")
	}

	e.startLink(session...)
	state, code := e.callback("code-1", webLinkReturn)
	recorder := e.completeLink(state, code, session...)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("complete: status = %d, want 204: %s", recorder.Code, recorder.Body)
	}
	if !e.identityLinked(session...) {
		t.Fatal("identity_linked is still false")
	}
	login := e.mobileOIDC("code-2")
	var token struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &token); err != nil || login.Code != http.StatusOK {
		t.Fatalf("login: %d %s (%v)", login.Code, login.Body, err)
	}
	if got, want := e.meEmail(bearer(token.Token)...), e.meEmail(session...); got != want || got == bob.Email {
		t.Fatalf("the identity logs into %q, want %q", got, want)
	}
	// One identity at most.
	wantError(t, e.do(http.MethodPost, authorizeLinkPath, linkBody("web", password), session...),
		http.StatusConflict, "account_already_linked")
	wantError(t, e.completeLink(state, code, session...), http.StatusBadRequest, "invalid_oauth_state")
}

func TestALinkFromTheMobileClientGoesBackToIt(t *testing.T) {
	e := newOIDCEnv(t)
	e.register(email, password)
	session := bearer(e.mobileLogin(email, password))
	wantStatus(t, e.do(http.MethodPost, authorizeLinkPath, linkBody("mobile", password), session...), http.StatusOK, "authorize")

	state, code := e.callback("code-1", oidc.MobileLinkReturnURL)

	wantStatus(t, e.completeLink(state, code, session...), http.StatusNoContent, "complete")
}

// A stolen session does not add a way to log in.
func TestALinkNeedsThePassword(t *testing.T) {
	e := newOIDCEnv(t)
	session := e.webSession()

	recorder := e.do(http.MethodPost, authorizeLinkPath, linkBody("web", "a wrong password"), session...)

	wantError(t, recorder, http.StatusUnauthorized, "invalid_credentials")
	if got := recorder.Header().Get("Set-Cookie"); got != "" {
		t.Fatalf("a wrong password clears the session cookie: %q", got)
	}
	e.meEmail(session...) // the session still works
}

func TestALinkRefusesAnIdentityOfAnotherAccount(t *testing.T) {
	e := newOIDCEnv(t)
	wantStatus(t, e.mobileOIDC("code-1"), http.StatusOK, "first login of bob")
	session := e.webSession()
	e.startLink(session...)
	state, code := e.callback("code-2", webLinkReturn)

	wantError(t, e.completeLink(state, code, session...), http.StatusConflict, "identity_already_linked")

	if e.identityLinked(session...) {
		t.Fatal("identity_linked after a refusal")
	}
}

// A second link opened before the first one ended.
func TestALinkEndsOnAnAccountLinkedMeanwhile(t *testing.T) {
	e := newOIDCEnv(t)
	session := e.webSession()
	e.startLink(session...)
	first, firstCode := e.callback("code-1", webLinkReturn)
	e.startLink(session...)
	second, secondCode := e.callback("code-2", webLinkReturn)
	wantStatus(t, e.completeLink(first, firstCode, session...), http.StatusNoContent, "first")

	wantError(t, e.completeLink(second, secondCode, session...), http.StatusConflict, "account_already_linked")
}

// The state of a login never ends a link, nor the other way round.
func TestALinkAndALoginDoNotMix(t *testing.T) {
	e := newOIDCEnv(t)
	session := e.webSession()
	binding := e.startMobile()
	state, code := e.callback("code-1", oidc.MobileReturnURL)
	wantError(t, e.completeLink(state, code, session...), http.StatusBadRequest, "invalid_oauth_state")
	wantStatus(t, e.completeMobile(state, code, binding), http.StatusOK, "the login, after the try")

	e.startLink(session...)
	state, code = e.callback("code-2", webLinkReturn)
	wantError(t, e.completeMobile(state, code, binding), http.StatusBadRequest, "invalid_oauth_state")
}

func TestALinkRefusedByTheProvider(t *testing.T) {
	e := newOIDCEnv(t)
	session := e.webSession()
	e.startLink(session...)
	state := e.provider.Accept("unused", bob)
	recorder := e.do(http.MethodGet, "/api/auth/oidc/callback?"+
		url.Values{"state": {state}, "error": {"access_denied"}}.Encode(), "")
	if got := redirection(t, recorder, webLinkReturn).Get("error"); got != "access_denied" {
		t.Fatalf("error = %q, want access_denied", got)
	}

	wantError(t, e.completeLink(state, "", session...), http.StatusBadRequest, "invalid_request")
	wantError(t, e.completeLink("unknown", "c", session...), http.StatusBadRequest, "invalid_oauth_state")
	wantError(t, e.completeLink(state, "a-code-it-never-gave", session...), http.StatusBadRequest, "oauth_exchange_failed")
	wantError(t, e.do(http.MethodPost, authorizeLinkPath, linkBody("desktop", password), session...),
		http.StatusBadRequest, "invalid_request")
}

func TestALinkWhileTheProviderIsDown(t *testing.T) {
	e := newOIDCEnv(t)
	session := e.webSession()
	e.startLink(session...)
	state, code := e.callback("code-1", webLinkReturn)
	e.provider.Err = oidc.ErrUnavailable

	wantError(t, e.do(http.MethodPost, authorizeLinkPath, linkBody("web", password), session...),
		http.StatusServiceUnavailable, "identity_provider_unavailable")
	wantError(t, e.completeLink(state, code, session...), http.StatusServiceUnavailable, "identity_provider_unavailable")
}

func TestALinkWithoutAProvider(t *testing.T) {
	c := newClient(t)
	session := c.webSession()

	wantError(t, c.do(http.MethodPost, authorizeLinkPath, linkBody("web", password), session...), http.StatusNotFound, "not_found")
	wantError(t, c.do(http.MethodPost, completeLinkPath, `{"state":"s","code":"c"}`, session...), http.StatusNotFound, "not_found")
}

// The account of an address never confirmed blocks nobody (ADR 0034).
func TestOIDCLoginTakesOverAnAccountNeverConfirmed(t *testing.T) {
	e := newOIDCEnv(t)
	e.registerUnconfirmed(bob.Email, password)

	wantStatus(t, e.mobileOIDC("code-1"), http.StatusOK, "login of bob")

	wantError(t, e.do(http.MethodPost, "/api/auth/token", credentials(bob.Email, password)),
		http.StatusUnauthorized, "invalid_credentials")
}

// The passwords tried on a link spend the limits of the logins (ADR 0032): a
// stolen session gives no more tries.
func TestLinksShareTheLimitsOfTheLogins(t *testing.T) {
	e := newOIDCEnv(t)
	e.register(email, password)
	session := bearer(e.mobileLogin(email, password))
	attempt := func(peer, password string) *httptest.ResponseRecorder {
		return e.from(peer, http.MethodPost, authorizeLinkPath, linkBody("mobile", password), session...)
	}
	for range api.LoginsPerAddress {
		wantStatus(t, attempt(clientAddress, "wrong"), http.StatusUnauthorized, "wrong password")
	}
	wantTooMany(t, attempt(clientAddress, password), "link past the limit of the address")
	wantTooMany(t, e.from(clientAddress, http.MethodPost, "/api/auth/token", credentials(email, password)),
		"login past the limit of the address")

	for i := range api.LoginFailuresPerEmail - api.LoginsPerAddress {
		wantStatus(t, attempt(address(i), "wrong"), http.StatusUnauthorized, "wrong password")
	}
	wantTooMany(t, attempt(address(200), password), "link past the limit of the e-mail")
	wantTooMany(t, e.from(address(200), http.MethodPost, "/api/auth/token", credentials(email, password)),
		"login past the limit of the e-mail")
}

func TestTheEndsOfLinksAreLimited(t *testing.T) {
	e := newOIDCEnv(t)
	e.register(email, password)
	session := bearer(e.mobileLogin(email, password))
	send := func() *httptest.ResponseRecorder {
		return e.from(clientAddress, http.MethodPost, completeLinkPath, `{"state":"unknown","code":"c"}`, session...)
	}
	for range api.OIDCCallsPerAddress {
		wantStatus(t, send(), http.StatusBadRequest, "unknown state")
	}
	wantTooMany(t, send(), "past the limit")
}
