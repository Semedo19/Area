package api_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"area/server/internal/api"
	"area/server/internal/connectorsclient"
	"area/server/internal/logging"
	"area/server/internal/subscriptions"
	"area/server/internal/subscriptions/subscriptionstest"
)

// publicURL is the address of the API in these tests.
const publicURL = "http://localhost:8080"

const consentPage = "https://provider.example/authorize?client_id=area"

// fakeLinker stands in for the connectors. Its zero value builds a consent
// address for any service, and links it.
type fakeLinker struct {
	authorizeErr, linkErr error
	// state is the last state sent to the consent page.
	state string
	// linked counts the codes exchanged.
	linked int
}

func (f *fakeLinker) AuthorizationURL(_ context.Context, _, state, _, _ string) (string, error) {
	if f.authorizeErr != nil {
		return "", f.authorizeErr
	}
	f.state = state
	return consentPage, nil
}

func (f *fakeLinker) Link(context.Context, string, uuid.UUID, string, string, string) (string, error) {
	if f.linkErr != nil {
		return "", f.linkErr
	}
	f.linked++
	return "active", nil
}

// linkClient is a client of a router whose connectors are linker.
func linkClient(t *testing.T, linker *fakeLinker, store *subscriptionstest.Store) *client {
	router := api.NewRouter(logging.New(io.Discard, slog.LevelInfo), newServerWith(webOrigin, linker, store))
	return &client{t: t, router: router}
}

// webSession returns the headers of a request of the web client of a new
// account: its cookie and its origin.
func (c *client) webSession() []string {
	c.register(email, password)
	return []string{"Cookie", cookieHeader(c.webLogin(email, password)), "Origin", webOrigin}
}

// fragmentOf returns the fragment of a redirection, after checking where it
// goes.
func fragmentOf(t *testing.T, location, base string) url.Values {
	t.Helper()
	gotBase, fragment, _ := strings.Cut(location, "#")
	if gotBase != base {
		t.Fatalf("Location = %q, want it to start with %s#", location, base)
	}
	values, err := url.ParseQuery(fragment)
	if err != nil {
		t.Fatalf("fragment %q: %v", fragment, err)
	}
	return values
}

func TestLinkAServiceFromTheWeb(t *testing.T) {
	linker := &fakeLinker{}
	c := linkClient(t, linker, subscriptionstest.NewStore())
	session := c.webSession()

	authorize := c.do(http.MethodPost, "/api/subscriptions/github/authorize", `{"client":"web"}`, session...)
	var redirect struct {
		AuthorizationURL string `json:"authorization_url"`
	}
	if authorize.Code != http.StatusOK || json.Unmarshal(authorize.Body.Bytes(), &redirect) != nil || redirect.AuthorizationURL != consentPage {
		t.Fatalf("authorize: got %d %s, want 200 with the consent page", authorize.Code, authorize.Body)
	}

	// The browser comes back from the provider, without the session.
	back := c.do(http.MethodGet, "/api/subscriptions/github/callback?state="+linker.state+"&code=the-code", "")
	if back.Code != http.StatusFound {
		t.Fatalf("callback: got %d %s, want 302", back.Code, back.Body)
	}
	fragment := fragmentOf(t, back.Header().Get("Location"), webOrigin+"/subscriptions/callback")
	if fragment.Get("service") != "github" || fragment.Get("state") != linker.state || fragment.Get("code") != "the-code" {
		t.Fatalf("fragment = %v, want the service, the state and the code", fragment)
	}

	body := `{"state":"` + fragment.Get("state") + `","code":"` + fragment.Get("code") + `"}`
	complete := c.do(http.MethodPost, "/api/subscriptions/github/complete", body, session...)
	if complete.Code != http.StatusOK || !strings.Contains(complete.Body.String(), `"state":"active"`) {
		t.Fatalf("complete: got %d %s, want 200 with an active subscription", complete.Code, complete.Body)
	}

	// The criterion of #39: a state used once is refused the second time.
	replay := c.do(http.MethodPost, "/api/subscriptions/github/complete", body, session...)
	wantAPIError(t, replay, http.StatusBadRequest, "invalid_oauth_state")
	if linker.linked != 1 {
		t.Fatalf("%d codes exchanged, want 1", linker.linked)
	}
}

// Discord adds guild_id and permissions to its return. The callback accepts
// them, and never relays them: only the answer of the exchange names the
// server of the bot (ADR 0019).
func TestCallbackIgnoresTheServerThatDiscordAdds(t *testing.T) {
	linker := &fakeLinker{}
	c := linkClient(t, linker, subscriptionstest.NewStore())
	session := c.webSession()
	if authorize := c.do(http.MethodPost, "/api/subscriptions/discord/authorize", `{"client":"web"}`, session...); authorize.Code != http.StatusOK {
		t.Fatalf("authorize: got %d %s, want 200", authorize.Code, authorize.Body)
	}

	back := c.do(http.MethodGet, "/api/subscriptions/discord/callback?state="+linker.state+"&code=the-code&guild_id=1572660253781262407&permissions=68608", "")

	if back.Code != http.StatusFound {
		t.Fatalf("callback: got %d %s, want 302", back.Code, back.Body)
	}
	fragment := fragmentOf(t, back.Header().Get("Location"), webOrigin+"/subscriptions/callback")
	if fragment.Get("service") != "discord" || fragment.Get("code") != "the-code" || fragment.Has("guild_id") || fragment.Has("permissions") {
		t.Fatalf("fragment = %v, want the service, the state and the code alone", fragment)
	}
}

func TestLinkAServiceFromTheMobile(t *testing.T) {
	linker := &fakeLinker{}
	c := linkClient(t, linker, subscriptionstest.NewStore())
	c.register(email, password)
	session := bearer(c.mobileLogin(email, password))

	authorize := c.do(http.MethodPost, "/api/subscriptions/github/authorize", `{"client":"mobile"}`, session...)
	if authorize.Code != http.StatusOK {
		t.Fatalf("authorize: got %d %s, want 200", authorize.Code, authorize.Body)
	}
	back := c.do(http.MethodGet, "/api/subscriptions/github/callback?state="+linker.state+"&error=access_denied", "")
	if back.Code != http.StatusFound {
		t.Fatalf("callback: got %d %s, want 302", back.Code, back.Body)
	}

	fragment := fragmentOf(t, back.Header().Get("Location"), subscriptions.MobileReturnURL)
	if fragment.Get("error") != "access_denied" || fragment.Has("code") {
		t.Fatalf("fragment = %v, want access_denied and no code", fragment)
	}
}

func TestAuthorizeAnswersTheErrorsOfTheContract(t *testing.T) {
	tests := []struct {
		name, body string
		err        error
		status     int
		code       string
	}{
		{"an unknown client", `{"client":"desktop"}`, nil, http.StatusBadRequest, "invalid_request"},
		{"an unknown service", `{"client":"web"}`, connectorsclient.ErrUnknownService, http.StatusNotFound, "not_found"},
		{"a service without its OAuth2 client", `{"client":"web"}`, connectorsclient.ErrServiceNotConfigured, http.StatusNotFound, "not_found"},
		{"unreachable connectors", `{"client":"web"}`, connectorsclient.ErrUnreachable, http.StatusServiceUnavailable, "connectors_unavailable"},
		{"connectors that refuse the API", `{"client":"web"}`, connectorsclient.ErrRefused, http.StatusServiceUnavailable, "connectors_unavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := subscriptionstest.NewStore()
			c := linkClient(t, &fakeLinker{authorizeErr: tt.err}, store)

			recorder := c.do(http.MethodPost, "/api/subscriptions/github/authorize", tt.body, c.webSession()...)

			wantAPIError(t, recorder, tt.status, tt.code)
			if store.States() != 0 {
				t.Fatalf("%d states kept, want none", store.States())
			}
		})
	}
}

func TestAuthorizeRefusesTheWebClientWithoutAConfiguredOrigin(t *testing.T) {
	router := api.NewRouter(logging.New(io.Discard, slog.LevelInfo), newServerWith("", &fakeLinker{}, subscriptionstest.NewStore()))
	c := &client{t: t, router: router}
	c.register(email, password)

	recorder := c.do(http.MethodPost, "/api/subscriptions/github/authorize", `{"client":"web"}`, bearer(c.mobileLogin(email, password))...)

	wantAPIError(t, recorder, http.StatusBadRequest, "invalid_request")
}

func TestCallbackDoesNotRedirectAnUnknownState(t *testing.T) {
	c := linkClient(t, &fakeLinker{}, subscriptionstest.NewStore())

	recorder := c.do(http.MethodGet, "/api/subscriptions/github/callback?state=unknown&code=the-code", "")

	wantAPIError(t, recorder, http.StatusBadRequest, "invalid_oauth_state")
	if location := recorder.Header().Get("Location"); location != "" {
		t.Fatalf("Location = %q, want none", location)
	}
}

func TestCompleteAnswersTheErrorsOfTheContract(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"a code that the service refuses", connectorsclient.ErrCodeRejected, http.StatusBadRequest, "oauth_exchange_failed"},
		{"a service that does not answer", connectorsclient.ErrProviderUnavailable, http.StatusServiceUnavailable, "connectors_unavailable"},
		{"unreachable connectors", connectorsclient.ErrUnreachable, http.StatusServiceUnavailable, "connectors_unavailable"},
		{"an unknown service", connectorsclient.ErrUnknownService, http.StatusNotFound, "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			linker := &fakeLinker{linkErr: tt.err}
			c := linkClient(t, linker, subscriptionstest.NewStore())
			session := c.webSession()
			c.do(http.MethodPost, "/api/subscriptions/github/authorize", `{"client":"web"}`, session...)

			recorder := c.do(http.MethodPost, "/api/subscriptions/github/complete",
				`{"state":"`+linker.state+`","code":"the-code"}`, session...)

			wantAPIError(t, recorder, tt.status, tt.code)
		})
	}
}

func TestCompleteRefusesAMissingCodeOrTheStateOfAnotherUser(t *testing.T) {
	linker := &fakeLinker{}
	c := linkClient(t, linker, subscriptionstest.NewStore())
	session := c.webSession()
	c.do(http.MethodPost, "/api/subscriptions/github/authorize", `{"client":"web"}`, session...)

	missing := c.do(http.MethodPost, "/api/subscriptions/github/complete", `{"state":"`+linker.state+`","code":""}`, session...)
	wantAPIError(t, missing, http.StatusBadRequest, "invalid_request")

	c.register("bob@example.com", password)
	other := bearer(c.mobileLogin("bob@example.com", password))
	stolen := c.do(http.MethodPost, "/api/subscriptions/github/complete", `{"state":"`+linker.state+`","code":"the-code"}`, other...)
	wantAPIError(t, stolen, http.StatusBadRequest, "invalid_oauth_state")
	if linker.linked != 0 {
		t.Fatalf("%d codes exchanged, want none", linker.linked)
	}
}

func TestListSubscriptionsShowsOnlyThoseOfTheSession(t *testing.T) {
	store := subscriptionstest.NewStore()
	c := linkClient(t, &fakeLinker{}, store)
	c.register(email, password)
	session := bearer(c.mobileLogin(email, password))
	var me struct {
		ID uuid.UUID `json:"id"`
	}
	if err := json.Unmarshal(c.do(http.MethodGet, "/api/me", "", session...).Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	store.AddSubscription(me.ID, subscriptions.Subscription{Service: "github", State: "needs_reconnect"})
	store.AddSubscription(uuid.New(), subscriptions.Subscription{Service: "gmail", State: "active"})

	recorder := c.do(http.MethodGet, "/api/subscriptions", "", session...)

	want := `[{"service":"github","state":"needs_reconnect"}]`
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != want {
		t.Fatalf("got %d %s, want 200 %s", recorder.Code, recorder.Body, want)
	}
}
