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
