package github_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"area/server/internal/connectors/github"
	"area/server/internal/secret"
)

const userCanary = "user-token-canary"

// get sends GET url with client.
func get(t *testing.T, client *http.Client, url string) {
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

func TestUserClientSendsTheTokenToTheGitHubAPI(t *testing.T) {
	var auth string
	api := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
	}))
	defer api.Close()

	get(t, github.UserClient(api.Client(), api.URL, secret.New(userCanary)), api.URL+"/repos/o/r/issues")

	if auth != "Bearer "+userCanary {
		t.Errorf("the API received Authorization %q, want the token of the user", auth)
	}
}

func TestUserClientSendsTheTokenToGitHubOnly(t *testing.T) {
	var auth string
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
	}))
	defer other.Close()

	get(t, github.UserClient(other.Client(), github.APIURL, secret.New(userCanary)), other.URL)

	if auth != "" {
		t.Errorf("another host received Authorization %q", auth)
	}
}

func TestUserClientLeavesTheGivenClientUnchanged(t *testing.T) {
	base := &http.Client{}
	user := github.UserClient(base, github.APIURL, secret.New(userCanary))

	if base.Transport != nil {
		t.Error("UserClient changed the transport of the given client")
	}
	if strings.Contains(fmt.Sprintf("%v %+v %#v", user, user.Transport, user.Transport), userCanary) {
		t.Error("the printed user client shows the token")
	}
}

// seenTransport answers every request without the network, and records the
// Authorization that each URL received. The API redirects /moved to another
// host.
type seenTransport struct{ auth map[string]string }

func (s seenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	s.auth[req.URL.String()] = req.Header.Get("Authorization")
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody, Request: req}
	if req.URL.Host == "api.github.com" && req.URL.Path == "/moved" {
		resp.StatusCode = http.StatusFound
		resp.Header.Set("Location", "https://elsewhere.example/landing")
	}
	return resp, nil
}

// A link that the API names, such as a redirect, never gets the token.
func TestUserClientKeepsTheTokenFromARedirectToAnotherHost(t *testing.T) {
	seen := seenTransport{auth: map[string]string{}}
	get(t, github.UserClient(&http.Client{Transport: seen}, github.APIURL, secret.New(userCanary)), github.APIURL+"/moved")

	if seen.auth[github.APIURL+"/moved"] != "Bearer "+userCanary {
		t.Errorf("the API received %q, want the token of the user", seen.auth[github.APIURL+"/moved"])
	}
	if auth, ok := seen.auth["https://elsewhere.example/landing"]; !ok || auth != "" {
		t.Errorf("the redirect target received %q (reached: %t), want no Authorization", auth, ok)
	}
}

// The host of the API in clear HTTP never gets the token.
func TestUserClientKeepsTheTokenFromPlainHTTP(t *testing.T) {
	seen := seenTransport{auth: map[string]string{}}
	get(t, github.UserClient(&http.Client{Transport: seen}, github.APIURL, secret.New(userCanary)), "http://api.github.com/user")

	if auth := seen.auth["http://api.github.com/user"]; auth != "" {
		t.Errorf("http://api.github.com received %q, want no Authorization", auth)
	}
}
