package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func answering(status int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/health" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
	}))
}

// ADR 0026: the healthcheck of the compose says that the API serves, not that
// its dependencies are fine. A 503 names a failing dependency, and the API
// that answers it is healthy for the compose.
func TestHealthcheckPassesWhenTheAPIAnswers(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		server := answering(status)
		t.Cleanup(server.Close)
		var out bytes.Buffer

		code := healthcheck(t.Context(), server.URL+"/api/health", time.Second, &out)

		if code != 0 {
			t.Errorf("status %d: exit code %d, want 0 (%s)", status, code, out.String())
		}
	}
}

func TestHealthcheckFailsOnAnyOtherAnswer(t *testing.T) {
	for _, status := range []int{http.StatusInternalServerError, http.StatusNotFound, http.StatusBadGateway} {
		server := answering(status)
		t.Cleanup(server.Close)
		var out bytes.Buffer

		code := healthcheck(t.Context(), server.URL+"/api/health", time.Second, &out)

		if code != 1 || !strings.Contains(out.String(), "answered") {
			t.Errorf("status %d: exit code %d, output %q, want 1 and the status", status, code, out.String())
		}
	}
}

func TestHealthcheckFailsWhenNothingListens(t *testing.T) {
	server := answering(http.StatusOK)
	url := server.URL + "/api/health"
	server.Close()
	var out bytes.Buffer

	if code := healthcheck(t.Context(), url, time.Second, &out); code != 1 {
		t.Fatalf("exit code %d, want 1 (%s)", code, out.String())
	}
}

// Bounded below the timeout of the compose healthcheck, so that the compose
// reads our answer and not its own timeout.
func TestHealthcheckGivesUpAtItsTimeout(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	var out bytes.Buffer

	start := time.Now()
	code := healthcheck(context.Background(), server.URL+"/api/health", 100*time.Millisecond, &out)

	if code != 1 || time.Since(start) > time.Second {
		t.Fatalf("exit code %d after %v, want 1 at the timeout (%s)", code, time.Since(start), &out)
	}
}

func TestHealthcheckURLUsesThePortOfTheAPI(t *testing.T) {
	for _, tt := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{}, "http://127.0.0.1:8080/api/health"},
		{map[string]string{"PORT": "9090"}, "http://127.0.0.1:9090/api/health"},
	} {
		got, err := healthcheckURL(func(key string) (string, bool) { v, ok := tt.env[key]; return v, ok })
		if err != nil || got != tt.want {
			t.Errorf("env %v: got %q, %v, want %q", tt.env, got, err, tt.want)
		}
	}
	if _, err := healthcheckURL(func(string) (string, bool) { return "x", true }); err == nil {
		t.Error("an invalid PORT gave no error")
	}
}
