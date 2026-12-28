package api_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/getkin/kin-openapi/openapi3"

	"area/server/internal/api"
	"area/server/internal/auth"
	"area/server/internal/auth/authtest"
	"area/server/internal/logging"
	"area/server/internal/runs"
	"area/server/internal/runs/runstest"
	"area/server/internal/subscriptions"
	"area/server/internal/subscriptions/subscriptionstest"
	"area/server/internal/workflows"
	"area/server/internal/workflows/workflowstest"
)

// webOrigin is the origin of the web client in these tests.
const webOrigin = "http://localhost:4200"

const (
	email    = "alice@example.com"
	password = "correct horse battery"
)

// mailbox receives the confirmation e-mails of every server of this package,
// whose tests run one at a time.
var mailbox = &authtest.Mailer{}

// newServer returns the operations of the API on empty in-memory stores.
func newServer() *api.Server {
	return newServerWith(webOrigin, &fakeLinker{}, subscriptionstest.NewStore())
}

// newServerWith returns the operations of the API for the web client at
// origin, with linker standing in for the connectors.
func newServerWith(origin string, linker subscriptions.Linker, store *subscriptionstest.Store) *api.Server {
	flows := workflows.NewService(workflowstest.NewStore(), &fakeCatalogue{}, slog.New(slog.DiscardHandler))
	return newServerWithWorkflows(origin, linker, store, flows)
}

// newServerWithWorkflows is newServerWith, with the workflows of flows.
func newServerWithWorkflows(origin string, linker subscriptions.Linker, store *subscriptionstest.Store, flows *workflows.Service) *api.Server {
	return newServerWithCatalogue(origin, linker, store, flows, &fakeAbout{})
}

// newServerWithCatalogue is newServerWithWorkflows, with catalogue standing
// in for the catalogue of the connectors.
func newServerWithCatalogue(origin string, linker subscriptions.Linker, store *subscriptionstest.Store, flows *workflows.Service, catalogue api.Catalogue) *api.Server {
	return newServerWithRuns(origin, linker, store, flows, catalogue, runstest.NewStore())
}

// newServerWithRuns is newServerWithCatalogue, with the history of the runs
// kept in history.
func newServerWithRuns(origin string, linker subscriptions.Linker, store *subscriptionstest.Store, flows *workflows.Service, catalogue api.Catalogue, history *runstest.Store) *api.Server {
	discard := slog.New(slog.DiscardHandler)
	accounts := auth.NewService(authtest.NewStore(), mailbox, authtest.Inline{}, discard)
	links := subscriptions.NewService(store, linker, publicURL, origin)
	return api.NewServer(accounts, links, flows, runs.NewService(history), catalogue, &fakeHealth{healthy: true}, nil, origin, trustedProxies, discard)
}

// client sends requests to one router, so that they share its accounts and
// sessions.
type client struct {
	t      *testing.T
	router http.Handler
	// address is where do sends its requests from, httptest's when empty: the
	// attempts are limited per address (limits_test.go).
	address string
}

func newClient(t *testing.T) *client {
	return &client{t: t, router: api.NewRouter(logging.New(io.Discard, slog.LevelInfo), newServer())}
}

// do sends a request; headers are name, value pairs.
func (c *client) do(method, path, body string, headers ...string) *httptest.ResponseRecorder {
	c.t.Helper()
	request := httptest.NewRequestWithContext(c.t.Context(), method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if c.address != "" {
		request.RemoteAddr = c.address + ":40000"
	}
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	return serveChecked(c.t, c.router, request)
}

func credentials(email, password string) string {
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	return string(body)
}

// register creates the account of email and opens its confirmation link, or
// fails the test.
func (c *client) register(email, password string) {
	c.t.Helper()
	c.registerUnconfirmed(email, password)
	if got := c.confirm(mailbox.LastTo(c.t, email).Token, password); got.Code != http.StatusNoContent {
		c.t.Fatalf("confirm: status = %d, want 204: %s", got.Code, got.Body)
	}
}

// confirm opens the confirmation link that carries token and gives the
// password, as the web does.
func (c *client) confirm(token, password string) *httptest.ResponseRecorder {
	c.t.Helper()
	body, _ := json.Marshal(map[string]string{"token": token, "password": password})
	return c.do(http.MethodPost, "/api/auth/confirm", string(body))
}

// registerUnconfirmed creates the account of email, or fails the test.
func (c *client) registerUnconfirmed(email, password string) {
	c.t.Helper()
	if got := c.do(http.MethodPost, "/api/auth/register", credentials(email, password)); got.Code != http.StatusCreated {
		c.t.Fatalf("register: status = %d, want 201: %s", got.Code, got.Body)
	}
}

// mobileLogin returns the token of a new session, or fails the test.
func (c *client) mobileLogin(email, password string) string {
	c.t.Helper()
	recorder := c.do(http.MethodPost, "/api/auth/token", credentials(email, password))
	if recorder.Code != http.StatusOK {
		c.t.Fatalf("token: status = %d, want 200: %s", recorder.Code, recorder.Body)
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil || body.Token == "" {
		c.t.Fatalf("token: body %q: %v", recorder.Body, err)
	}
	return body.Token
}

// webLogin returns the session cookie of a new session, or fails the test.
func (c *client) webLogin(email, password string) *http.Cookie {
	c.t.Helper()
	recorder := c.do(http.MethodPost, "/api/auth/session", credentials(email, password), "Origin", webOrigin)
	if recorder.Code != http.StatusNoContent {
		c.t.Fatalf("session: status = %d, want 204: %s", recorder.Code, recorder.Body)
	}
	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "area_session" {
		c.t.Fatalf("session: cookies = %v, want area_session", cookies)
	}
	return cookies[0]
}

func bearer(token string) []string            { return []string{"Authorization", "Bearer " + token} }
func cookieHeader(cookie *http.Cookie) string { return cookie.Name + "=" + cookie.Value }

// wantContractCookie fails unless setCookie has the attributes, in any order,
// of the cookie that the contract gives for the status answer of method on
// path, with token in place of its `<jeton>`. The expected value is read from
// the contract, never copied here, so that the server and its description
// cannot diverge.
func wantContractCookie(t *testing.T, setCookie, method, path string, status int, token string) {
	t.Helper()
	want := cookieAttributes(strings.Replace(contractSetCookie(t, method, path, status), "<jeton>", token, 1))
	if got := cookieAttributes(setCookie); !slices.Equal(got, want) {
		t.Fatalf("Set-Cookie = %q, want the attributes of the contract %q", setCookie, want)
	}
}

// contractSetCookie is the Set-Cookie value of the status answer of method on
// path in the contract, a shared response included: by its convention, the
// first code span of the description of the header.
func contractSetCookie(t *testing.T, method, path string, status int) string {
	t.Helper()
	contract, err := openapi3.NewLoader().LoadFromFile("../../../contracts/openapi.yaml")
	if err != nil {
		t.Fatalf("load the contract: %v", err)
	}
	item := contract.Paths.Find(path)
	if item == nil || item.GetOperation(method) == nil {
		t.Fatalf("no %s %s in the contract", method, path)
	}
	answer := item.GetOperation(method).Responses.Status(status)
	if answer == nil || answer.Value == nil || answer.Value.Headers["Set-Cookie"] == nil {
		t.Fatalf("no Set-Cookie on the %d answer of %s %s in the contract", status, method, path)
	}
	_, rest, opened := strings.Cut(answer.Value.Headers["Set-Cookie"].Value.Description, "`")
	value, _, closed := strings.Cut(rest, "`")
	if !opened || !closed {
		t.Fatalf("no code span in the Set-Cookie description of %s %s in the contract", method, path)
	}
	return value
}

// cookieAttributes is a Set-Cookie value split into its attributes, sorted.
func cookieAttributes(setCookie string) []string {
	return slices.Sorted(slices.Values(strings.Split(setCookie, "; ")))
}

// wantAPIError checks the status and the code of an ApiError answer.
func wantAPIError(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status = %d, want %d: %s", recorder.Code, status, recorder.Body)
	}
	if got, _ := apiError(t, recorder); got != code {
		t.Fatalf("code = %q, want %q", got, code)
	}
}

func TestRegisterThenLoginOnMobile(t *testing.T) {
	c := newClient(t)
	c.register(email, password)

	token := c.mobileLogin(email, password)
	recorder := c.do(http.MethodGet, "/api/me", "", bearer(token)...)

	if recorder.Code != http.StatusOK {
		t.Fatalf("me: status = %d, want 200: %s", recorder.Code, recorder.Body)
	}
	var me struct {
		ID        string `json:"id"`
		Email     string `json:"email"`
		CreatedAt string `json:"created_at"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &me); err != nil {
		t.Fatalf("me: %v", err)
	}
	if me.Email != email || me.ID == "" {
		t.Fatalf("me = %+v, want the account of %s", me, email)
	}
	if created, err := time.Parse(time.RFC3339, me.CreatedAt); err != nil || created.Location() != time.UTC {
		t.Fatalf("created_at = %q, want an RFC 3339 date in UTC", me.CreatedAt)
	}
}

func TestLoginRefusesAWrongPassword(t *testing.T) {
	c := newClient(t)
	c.register(email, password)

	for _, path := range []string{"/api/auth/token", "/api/auth/session"} {
		recorder := c.do(http.MethodPost, path, credentials(email, "wrong horse battery"), "Origin", webOrigin)

		wantAPIError(t, recorder, http.StatusUnauthorized, "invalid_credentials")
		if cookies := recorder.Result().Cookies(); len(cookies) != 0 {
			t.Fatalf("%s: cookies %v set on a failed login", path, cookies)
		}
	}
}

func TestLoginRefusesAnUnknownAccountLikeAWrongPassword(t *testing.T) {
	c := newClient(t)
	c.register(email, password)

	wrongPassword := c.do(http.MethodPost, "/api/auth/token", credentials(email, "wrong horse battery"))
	unknownAccount := c.do(http.MethodPost, "/api/auth/token", credentials("bob@example.com", password))

	wantAPIError(t, unknownAccount, http.StatusUnauthorized, "invalid_credentials")
	if unknownAccount.Body.String() != wrongPassword.Body.String() {
		t.Fatalf("the answers differ: %q for an unknown account, %q for a wrong password",
			unknownAccount.Body, wrongPassword.Body)
	}
}

func TestLoginRefusesAnAddressThatCannotBeAnAccount(t *testing.T) {
	c := newClient(t)

	// A NUL byte, which PostgreSQL rejects in text: invalid_credentials, not 500.
	recorder := c.do(http.MethodPost, "/api/auth/token", `{"email": "alice\u0000@example.com", "password": "`+password+`"}`)

	wantAPIError(t, recorder, http.StatusUnauthorized, "invalid_credentials")
}

func TestRegisterReportsEveryInvalidField(t *testing.T) {
	c := newClient(t)

	recorder := c.do(http.MethodPost, "/api/auth/register", credentials("alice", "short"))

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body)
	}
	const want = `{"errors":[{"code":"invalid_email","path":"email"},` +
		`{"args":{"min":"8"},"code":"password_too_short","path":"password"}]}`
	if got := strings.TrimSpace(recorder.Body.String()); got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
}

func TestRegisterRefusesATakenAddress(t *testing.T) {
	c := newClient(t)
	c.register(email, password)

	recorder := c.do(http.MethodPost, "/api/auth/register", credentials("Alice@Example.com", "another password"))

	wantAPIError(t, recorder, http.StatusConflict, "email_already_registered")
}

func TestWebLoginSetsAnHTTPOnlyCookieAndNoBody(t *testing.T) {
	c := newClient(t)
	c.register(email, password)

	recorder := c.do(http.MethodPost, "/api/auth/session", credentials(email, password), "Origin", webOrigin)

	if recorder.Code != http.StatusNoContent || recorder.Body.Len() != 0 {
		t.Fatalf("status = %d, body %q, want 204 without body", recorder.Code, recorder.Body)
	}
	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("Set-Cookie = %q, want one cookie", recorder.Header().Values("Set-Cookie"))
	}
	cookie := cookies[0]
	wantContractCookie(t, recorder.Header().Get("Set-Cookie"), http.MethodPost, "/auth/session", http.StatusNoContent, cookie.Value)
	// A read needs no Origin: the mobile client sends none, and SameSite
	// already keeps the cookie from other sites.
	if got := c.do(http.MethodGet, "/api/me", "", "Cookie", cookieHeader(cookie)); got.Code != http.StatusOK {
		t.Fatalf("me with the cookie: status = %d, want 200: %s", got.Code, got.Body)
	}
}

func TestWebLoginNeedsTheOriginOfTheWebClient(t *testing.T) {
	c := newClient(t)
	c.register(email, password)

	for name, headers := range map[string][]string{
		"no Origin":      nil,
		"another site":   {"Origin", "https://evil.example.com"},
		"another port":   {"Origin", "http://localhost:4201"},
		"Origin is null": {"Origin", "null"},
	} {
		t.Run(name, func(t *testing.T) {
			recorder := c.do(http.MethodPost, "/api/auth/session", credentials(email, password), headers...)

			wantAPIError(t, recorder, http.StatusForbidden, "origin_not_allowed")
			if cookies := recorder.Result().Cookies(); len(cookies) != 0 {
				t.Fatalf("cookies %v set for another origin", cookies)
			}
		})
	}
}

func TestWebLoginIsRefusedWithoutAConfiguredWebOrigin(t *testing.T) {
	router := api.NewRouter(logging.New(io.Discard, slog.LevelInfo),
		newServerWith("", &fakeLinker{}, subscriptionstest.NewStore()))
	c := &client{t: t, router: router}
	c.register(email, password)

	recorder := c.do(http.MethodPost, "/api/auth/session", credentials(email, password), "Origin", webOrigin)

	wantAPIError(t, recorder, http.StatusForbidden, "origin_not_allowed")
}

func TestWebLoginEndsTheSessionOfThePreviousCookie(t *testing.T) {
	c := newClient(t)
	c.register(email, password)
	previous := c.webLogin(email, password)

	recorder := c.do(http.MethodPost, "/api/auth/session", credentials(email, password),
		"Origin", webOrigin, "Cookie", cookieHeader(previous))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("second login: status = %d, want 204: %s", recorder.Code, recorder.Body)
	}
	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Value == previous.Value {
		t.Fatalf("second login: cookies = %v, want a new area_session", cookies)
	}

	wantAPIError(t, c.do(http.MethodGet, "/api/me", "", "Cookie", cookieHeader(previous)),
		http.StatusUnauthorized, "unauthenticated")
	if got := c.do(http.MethodGet, "/api/me", "", "Cookie", cookieHeader(cookies[0])); got.Code != http.StatusOK {
		t.Fatalf("me with the new cookie: status = %d, want 200: %s", got.Code, got.Body)
	}
}

func TestWebLoginWithAWrongPasswordKeepsThePreviousCookie(t *testing.T) {
	c := newClient(t)
	c.register(email, password)
	previous := c.webLogin(email, password)

	wantAPIError(t, c.do(http.MethodPost, "/api/auth/session", credentials(email, "wrong password"),
		"Origin", webOrigin, "Cookie", cookieHeader(previous)), http.StatusUnauthorized, "invalid_credentials")
	if got := c.do(http.MethodGet, "/api/me", "", "Cookie", cookieHeader(previous)); got.Code != http.StatusOK {
		t.Fatalf("me with the previous cookie: status = %d, want 200: %s", got.Code, got.Body)
	}
}

func TestProtectedOperationsNeedAValidSession(t *testing.T) {
	c := newClient(t)

	for name, headers := range map[string][]string{
		"no session":             nil,
		"unknown bearer token":   bearer("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"),
		"malformed token":        bearer("not-a-token"),
		"not a bearer scheme":    {"Authorization", "Basic YWxpY2U6c2VjcmV0"},
		"unknown session cookie": {"Cookie", "area_session=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
	} {
		t.Run(name, func(t *testing.T) {
			wantAPIError(t, c.do(http.MethodGet, "/api/me", "", headers...), http.StatusUnauthorized, "unauthenticated")
		})
	}
}

func TestARefusedCookieIsCleared(t *testing.T) {
	c := newClient(t)
	c.register(email, password)
	cookie := c.webLogin(email, password)
	// Ending the session by the header leaves the cookie in the browser.
	if got := c.do(http.MethodDelete, "/api/auth/session", "", bearer(cookie.Value)...); got.Code != http.StatusNoContent {
		t.Fatalf("logout: status = %d, want 204: %s", got.Code, got.Body)
	}

	recorder := c.do(http.MethodGet, "/api/me", "", "Cookie", cookieHeader(cookie))

	wantAPIError(t, recorder, http.StatusUnauthorized, "unauthenticated")
	wantContractCookie(t, recorder.Header().Get("Set-Cookie"), http.MethodGet, "/me", http.StatusUnauthorized, "")
}

func TestARefusalWithoutCookieSetsNone(t *testing.T) {
	c := newClient(t)
	c.register(email, password)
	token := c.mobileLogin(email, password)
	if got := c.do(http.MethodDelete, "/api/auth/session", "", bearer(token)...); got.Code != http.StatusNoContent {
		t.Fatalf("logout: status = %d, want 204: %s", got.Code, got.Body)
	}

	for name, headers := range map[string][]string{
		"refused bearer token": bearer(token),
		"no session":           nil,
	} {
		t.Run(name, func(t *testing.T) {
			recorder := c.do(http.MethodGet, "/api/me", "", headers...)

			wantAPIError(t, recorder, http.StatusUnauthorized, "unauthenticated")
			if got := recorder.Header().Values("Set-Cookie"); len(got) != 0 {
				t.Fatalf("Set-Cookie = %q, want none", got)
			}
		})
	}
}

func TestARequestNeverCarriesTwoSessions(t *testing.T) {
	c := newClient(t)
	c.register(email, password)
	cookie := c.webLogin(email, password)
	token := c.mobileLogin(email, password)

	recorder := c.do(http.MethodGet, "/api/me", "",
		"Cookie", cookieHeader(cookie), "Authorization", "Bearer "+token)

	wantAPIError(t, recorder, http.StatusBadRequest, "invalid_request")
}

func TestWebLogoutNeedsTheOriginThenClearsTheCookie(t *testing.T) {
	c := newClient(t)
	c.register(email, password)
	cookie := c.webLogin(email, password)

	withoutOrigin := c.do(http.MethodDelete, "/api/auth/session", "", "Cookie", cookieHeader(cookie))
	wantAPIError(t, withoutOrigin, http.StatusForbidden, "origin_not_allowed")

	recorder := c.do(http.MethodDelete, "/api/auth/session", "", "Cookie", cookieHeader(cookie), "Origin", webOrigin)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204: %s", recorder.Code, recorder.Body)
	}
	wantContractCookie(t, recorder.Header().Get("Set-Cookie"), http.MethodDelete, "/auth/session", http.StatusNoContent, "")
	wantAPIError(t, c.do(http.MethodGet, "/api/me", "", "Cookie", cookieHeader(cookie)),
		http.StatusUnauthorized, "unauthenticated")
}

func TestMobileLogoutEndsOnlyItsSession(t *testing.T) {
	c := newClient(t)
	c.register(email, password)
	phone := c.mobileLogin(email, password)
	tablet := c.mobileLogin(email, password)

	recorder := c.do(http.MethodDelete, "/api/auth/session", "", bearer(phone)...)

	if recorder.Code != http.StatusNoContent || recorder.Header().Get("Set-Cookie") != "" {
		t.Fatalf("status = %d, Set-Cookie %q, want 204 without cookie",
			recorder.Code, recorder.Header().Get("Set-Cookie"))
	}
	wantAPIError(t, c.do(http.MethodGet, "/api/me", "", bearer(phone)...), http.StatusUnauthorized, "unauthenticated")
	if got := c.do(http.MethodGet, "/api/me", "", bearer(tablet)...); got.Code != http.StatusOK {
		t.Fatalf("the other session: status = %d, want 200", got.Code)
	}
}

// TestPublicOperationsAreTheContractOnes checks that exactly the operations
// declared with `security: []` in the contract answer without a session.
func TestPublicOperationsAreTheContractOnes(t *testing.T) {
	contract, err := openapi3.NewLoader().LoadFromFile("../../../contracts/openapi.yaml")
	if err != nil {
		t.Fatalf("load the contract: %v", err)
	}
	var want []string
	for _, path := range contract.Paths.Map() {
		for _, operation := range path.Operations() {
			if operation.Security != nil && len(*operation.Security) == 0 {
				want = append(want, goName(operation.OperationID))
			}
		}
	}
	slices.Sort(want)

	got := slices.Sorted(maps.Keys(api.PublicOperations()))

	if !slices.Equal(got, want) {
		t.Fatalf("public operations = %v, want those of the contract %v", got, want)
	}
}

// goName is the name that oapi-codegen gives to an operationId.
func goName(operationID string) string {
	return string(unicode.ToUpper(rune(operationID[0]))) + operationID[1:]
}
