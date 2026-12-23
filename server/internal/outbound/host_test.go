package outbound_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"area/server/internal/outbound"
)

const hostCanary = "token-canary-4d2a"

func bearer(h http.Header) { h.Set("Authorization", "Bearer "+hostCanary) }

// send sends GET url with client.
func send(t *testing.T, client *http.Client, url string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	_ = resp.Body.Close()
}

// recorder is a server that records the Authorization header it received.
func recorder(received *string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		*received = r.Header.Get("Authorization")
	}))
}

func TestHostClientAddsTheHeadersToTheAPIHost(t *testing.T) {
	var auth string
	api := recorder(&auth)
	defer api.Close()

	send(t, outbound.HostClient(api.Client(), api.URL, bearer), api.URL+"/v1/me")

	if auth != "Bearer "+hostCanary {
		t.Fatalf("the API received Authorization %q, want the token", auth)
	}
}

func TestHostClientAddsNoHeaderToAnotherHost(t *testing.T) {
	var auth string
	other := recorder(&auth)
	defer other.Close()

	send(t, outbound.HostClient(other.Client(), "https://api.example.com", bearer), other.URL)

	if auth != "" {
		t.Fatalf("another host received Authorization %q", auth)
	}
}

// An address that does not parse matches no request: the token goes nowhere.
func TestHostClientWithAnInvalidAPIURLAddsNothing(t *testing.T) {
	var auth string
	server := recorder(&auth)
	defer server.Close()

	send(t, outbound.HostClient(server.Client(), "://not a url", bearer), server.URL)

	if auth != "" {
		t.Fatalf("the server received Authorization %q", auth)
	}
}

// The given client is copied, never changed, and printing the copy never
// shows the token.
func TestHostClientKeepsTheGivenClientAndHidesTheToken(t *testing.T) {
	base := &http.Client{}

	scoped := outbound.HostClient(base, "https://api.example.com", bearer)

	if base.Transport != nil {
		t.Fatal("the given client was changed")
	}
	if printed := fmt.Sprintf("%+v %#v", scoped, scoped.Transport); strings.Contains(printed, hostCanary) {
		t.Fatalf("the client prints the token: %s", printed)
	}
	scoped.CloseIdleConnections()
}
