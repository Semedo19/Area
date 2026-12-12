package subscriptions_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"area/server/internal/connectorsclient"
	"area/server/internal/subscriptions"
	"area/server/internal/subscriptions/subscriptionstest"
)

const (
	publicURL = "http://localhost:8080"
	webOrigin = "http://localhost:4200"
	consent   = "https://provider.example/authorize?client_id=area"
	callback  = "http://localhost:8080/api/subscriptions/github/callback"
)

var (
	alice = uuid.MustParse("00000000-0000-0000-0000-00000000000a")
	bob   = uuid.MustParse("00000000-0000-0000-0000-00000000000b")
)

// fakeLinker stands in for the connectors: it records what the link flow
// sends them.
type fakeLinker struct {
	authorizeErr error
	linkErr      error
	// What the last calls received.
	state, challenge, redirectURI string
	linked                        []linkCall
}

type linkCall struct {
	service                     string
	userID                      uuid.UUID
	code, verifier, redirectURI string
}

func (f *fakeLinker) AuthorizationURL(_ context.Context, _, state, challenge, redirectURI string) (string, error) {
	f.state, f.challenge, f.redirectURI = state, challenge, redirectURI
	if f.authorizeErr != nil {
		return "", f.authorizeErr
	}
	return consent, nil
}

func (f *fakeLinker) Link(_ context.Context, service string, userID uuid.UUID, code, verifier, redirectURI string) (string, error) {
	if f.linkErr != nil {
		return "", f.linkErr
	}
	f.linked = append(f.linked, linkCall{service, userID, code, verifier, redirectURI})
	return "active", nil
}

func newService(origin string) (*subscriptions.Service, *fakeLinker, *subscriptionstest.Store) {
	linker := &fakeLinker{}
	store := subscriptionstest.NewStore()
	return subscriptions.NewService(store, linker, publicURL, origin), linker, store
}

// authorize opens a flow of alice to GitHub, back to client, and returns its
// state.
func authorize(t *testing.T, service *subscriptions.Service, linker *fakeLinker, client subscriptions.Client) string {
	t.Helper()
	address, err := service.Authorize(t.Context(), alice, "github", client)
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if address != consent {
		t.Fatalf("Authorize() = %q, want the address of the connectors", address)
	}
	return linker.state
}

func TestAuthorizeSendsAStateAChallengeAndTheCallback(t *testing.T) {
	service, linker, store := newService(webOrigin)

	state := authorize(t, service, linker, subscriptions.ClientWeb)

	if len(state) != 43 || len(linker.challenge) != 43 {
		t.Fatalf("state %q and challenge %q, want 43 base64url characters each", state, linker.challenge)
	}
	if linker.redirectURI != callback {
		t.Fatalf("redirect URI = %q, want %q", linker.redirectURI, callback)
	}
	if store.States() != 1 {
		t.Fatalf("%d states kept, want 1", store.States())
	}
}

func TestAuthorizeKeepsNoStateForAServiceTheConnectorsRefuse(t *testing.T) {
	service, linker, store := newService(webOrigin)
	linker.authorizeErr = connectorsclient.ErrUnknownService

	_, err := service.Authorize(t.Context(), alice, "nope", subscriptions.ClientMobile)

	if !errors.Is(err, connectorsclient.ErrUnknownService) || store.States() != 0 {
		t.Fatalf("got %v and %d states, want ErrUnknownService and none", err, store.States())
	}
}

func TestAuthorizeRefusesTheWebClientWithoutItsOrigin(t *testing.T) {
	service, _, store := newService("")

	_, err := service.Authorize(t.Context(), alice, "github", subscriptions.ClientWeb)

	if !errors.Is(err, subscriptions.ErrWebClientNotConfigured) || store.States() != 0 {
		t.Fatalf("got %v and %d states, want ErrWebClientNotConfigured and none", err, store.States())
	}
}

func TestCallbackSendsTheBrowserBackToItsClient(t *testing.T) {
	tests := []struct {
		client subscriptions.Client
		base   string
	}{
		{subscriptions.ClientWeb, webOrigin + "/subscriptions/callback"},
		{subscriptions.ClientMobile, subscriptions.MobileReturnURL},
	}
	for _, tt := range tests {
		t.Run(string(tt.client), func(t *testing.T) {
			service, linker, _ := newService(webOrigin)
			state := authorize(t, service, linker, tt.client)

			location, err := service.Callback(t.Context(), "github", state, "the-code", "")
			if err != nil {
				t.Fatalf("Callback: %v", err)
			}

			base, fragment, _ := strings.Cut(location, "#")
			values, _ := url.ParseQuery(fragment)
			if base != tt.base || values.Get("service") != "github" || values.Get("state") != state || values.Get("code") != "the-code" {
				t.Fatalf("location = %q, want %s with the service, the state and the code in the fragment", location, tt.base)
			}
		})
	}
}

func TestCallbackPassesOnOnlyStandardErrors(t *testing.T) {
	tests := []struct{ code, oauthError, want string }{
		{"", "access_denied", "access_denied"},
		{"", "<script>", "server_error"},
		{"the-code", "temporarily_unavailable", "temporarily_unavailable"},
		{"", "", "server_error"},
	}
	for _, tt := range tests {
		t.Run(tt.oauthError, func(t *testing.T) {
			service, linker, _ := newService(webOrigin)
			state := authorize(t, service, linker, subscriptions.ClientWeb)

			location, err := service.Callback(t.Context(), "github", state, tt.code, tt.oauthError)
			if err != nil {
				t.Fatalf("Callback: %v", err)
			}

			_, fragment, _ := strings.Cut(location, "#")
			values, _ := url.ParseQuery(fragment)
			if values.Get("error") != tt.want || values.Has("code") || values.Has("state") {
				t.Fatalf("fragment = %q, want error=%s and neither code nor state", fragment, tt.want)
			}
		})
	}
}

func TestCallbackRefusesAStateItCannotSendBack(t *testing.T) {
	service, linker, _ := newService(webOrigin)
	state := authorize(t, service, linker, subscriptions.ClientWeb)
	other, _, _ := newService(webOrigin)

	tests := []struct {
		name, service, state string
		at                   time.Duration
	}{
		{"a malformed state", "github", "not-a-state", 0},
		{"a state of another server", "github", state, 0},
		{"a state of another service", "discord", state, 0},
		{"an expired state", "github", state, subscriptions.StateTTL + time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := service
			if tt.name == "a state of another server" {
				target = other
			}
			subscriptions.SetNow(target, func() time.Time { return time.Now().Add(tt.at) })

			_, err := target.Callback(t.Context(), tt.service, tt.state, "the-code", "")

			if !errors.Is(err, subscriptions.ErrInvalidState) {
				t.Fatalf("got %v, want ErrInvalidState", err)
			}
		})
	}
}

// The criterion of #39: a state used once is refused the second time.
func TestCompleteUsesAStateOnce(t *testing.T) {
	service, linker, _ := newService(webOrigin)
	state := authorize(t, service, linker, subscriptions.ClientWeb)

	got, err := service.Complete(t.Context(), alice, "github", state, "the-code")
	if err != nil || got != "active" {
		t.Fatalf("Complete() = %q, %v, want active", got, err)
	}
	call := linker.linked[0]
	if call.service != "github" || call.userID != alice || call.code != "the-code" || call.redirectURI != callback {
		t.Fatalf("connectors got %+v, want the service, the user, the code and the callback", call)
	}
	if sum := sha256.Sum256([]byte(call.verifier)); base64.RawURLEncoding.EncodeToString(sum[:]) != linker.challenge {
		t.Fatal("the verifier sent with the code does not match the challenge sent to the consent page")
	}

	_, err = service.Complete(t.Context(), alice, "github", state, "the-code")

	if !errors.Is(err, subscriptions.ErrInvalidState) || len(linker.linked) != 1 {
		t.Fatalf("second Complete: got %v and %d exchanges, want ErrInvalidState and one", err, len(linker.linked))
	}
}

// ADR 0016: a consent link sent to someone else never links their account
// into the account of the sender.
func TestCompleteRefusesTheStateOfAnotherUser(t *testing.T) {
	service, linker, _ := newService(webOrigin)
	state := authorize(t, service, linker, subscriptions.ClientWeb)

	_, err := service.Complete(t.Context(), bob, "github", state, "the-code")
	if !errors.Is(err, subscriptions.ErrInvalidState) || len(linker.linked) != 0 {
		t.Fatalf("got %v and %d exchanges, want ErrInvalidState and none", err, len(linker.linked))
	}

	// The state of alice is still hers.
	if _, err := service.Complete(t.Context(), alice, "github", state, "the-code"); err != nil {
		t.Fatalf("Complete by its owner: %v", err)
	}
}

func TestCompleteRefusesAnExpiredStateOrAnotherService(t *testing.T) {
	tests := []struct {
		name, service string
		at            time.Duration
	}{
		{"an expired state", "github", subscriptions.StateTTL + time.Second},
		{"another service", "discord", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, linker, _ := newService(webOrigin)
			state := authorize(t, service, linker, subscriptions.ClientWeb)
			subscriptions.SetNow(service, func() time.Time { return time.Now().Add(tt.at) })

			_, err := service.Complete(t.Context(), alice, tt.service, state, "the-code")

			if !errors.Is(err, subscriptions.ErrInvalidState) {
				t.Fatalf("got %v, want ErrInvalidState", err)
			}
		})
	}
}

func TestCompletePassesOnTheErrorsOfTheConnectors(t *testing.T) {
	service, linker, _ := newService(webOrigin)
	state := authorize(t, service, linker, subscriptions.ClientWeb)
	linker.linkErr = connectorsclient.ErrCodeRejected

	_, err := service.Complete(t.Context(), alice, "github", state, "the-code")

	if !errors.Is(err, connectorsclient.ErrCodeRejected) {
		t.Fatalf("got %v, want ErrCodeRejected", err)
	}
}

func TestListReturnsTheSubscriptionsOfTheUser(t *testing.T) {
	service, _, store := newService(webOrigin)
	store.AddSubscription(alice, subscriptions.Subscription{Service: "github", State: "active"})
	store.AddSubscription(alice, subscriptions.Subscription{Service: "discord", State: "needs_reconnect"})
	store.AddSubscription(bob, subscriptions.Subscription{Service: "gmail", State: "active"})

	got, err := service.List(t.Context(), alice)

	want := []subscriptions.Subscription{{Service: "discord", State: "needs_reconnect"}, {Service: "github", State: "active"}}
	if err != nil || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("List() = %v, %v, want %v", got, err, want)
	}
}
