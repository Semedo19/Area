package outbound_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"area/server/internal/node"
	"area/server/internal/outbound"
)

// Short limits keep the tests fast; slack bounds how late a cut may come.
var testTimeouts = outbound.Timeouts{
	Connect: time.Second,
	Header:  100 * time.Millisecond,
	Total:   300 * time.Millisecond,
}

const slack = 2 * time.Second

// get calls url with the client of New, reads the whole body, and returns
// the classified outcome.
func get(t *testing.T, url string) ([]byte, *node.Error) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	resp, err := outbound.New(testTimeouts).Do(req)
	if err != nil {
		return nil, outbound.Classify(nil, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, outbound.Classify(nil, err)
	}
	return body, outbound.Classify(resp, nil)
}

// assertCode checks the code and the retry flag of a classified failure.
func assertCode(t *testing.T, got *node.Error, code string, retryable bool) {
	t.Helper()
	if got == nil {
		t.Fatalf("error = nil, want %s", code)
	}
	if got.Code != code || got.Retryable != retryable {
		t.Fatalf("error = %+v, want code %s, retryable %v", got, code, retryable)
	}
}

// assertCutInTime runs call and checks that it returns well before slack.
func assertCutInTime(t *testing.T, call func()) {
	t.Helper()
	start := time.Now()
	call()
	if elapsed := time.Since(start); elapsed > slack {
		t.Fatalf("call took %s, want it cut near %s", elapsed, testTimeouts.Total)
	}
}

func TestSilentServiceIsCutAtTimeout(t *testing.T) {
	// Accepts the request and never answers, until the client gives up.
	silent := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer silent.Close()

	assertCutInTime(t, func() {
		_, got := get(t, silent.URL)
		assertCode(t, got, node.CodeTimeout, true)
	})
}

func TestServiceStalledInBodyIsCutAtTimeout(t *testing.T) {
	// Sends its headers at once, then stalls in the middle of the body.
	stalled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"partial":`))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer stalled.Close()

	assertCutInTime(t, func() {
		_, got := get(t, stalled.URL)
		assertCode(t, got, node.CodeTimeout, true)
	})
}

func TestResponseSizeLimit(t *testing.T) {
	tests := []struct {
		name string
		size int
		want string // empty when the body is read in full
	}{
		{"body at the limit is read in full", outbound.MaxResponseBytes, ""},
		{"body past the limit is refused", outbound.MaxResponseBytes + 1, node.CodeInvalidResponse},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := bytes.Repeat([]byte("a"), tt.size)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(payload)
			}))
			defer server.Close()

			body, got := get(t, server.URL)

			if tt.want != "" {
				assertCode(t, got, tt.want, false)
				return
			}
			if got != nil || len(body) != tt.size {
				t.Fatalf("got %d bytes and error %v, want %d bytes and no error", len(body), got, tt.size)
			}
		})
	}
}

func TestBodyErrorIsWrapped(t *testing.T) {
	// The limit is reported through errors.Is, as Classify expects.
	payload := bytes.Repeat([]byte("a"), outbound.MaxResponseBytes+1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer server.Close()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}

	resp, err := outbound.New(testTimeouts).Do(req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, err = io.ReadAll(resp.Body)

	if !errors.Is(err, outbound.ErrResponseTooLarge) {
		t.Fatalf("ReadAll() error = %v, want ErrResponseTooLarge", err)
	}
}

func TestRedirectStaysOnTheSameHost(t *testing.T) {
	var reached atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		reached.Store(true)
	}))
	defer other.Close()
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/moved":
			http.Redirect(w, r, "/here", http.StatusMovedPermanently)
		case "/away":
			http.Redirect(w, r, other.URL, http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			_, _ = w.Write([]byte("ok"))
		}
	}))
	defer service.Close()

	t.Run("same host is followed", func(t *testing.T) {
		body, got := get(t, service.URL+"/moved")
		if got != nil || string(body) != "ok" {
			t.Fatalf("got %q and error %v, want ok", body, got)
		}
	})
	t.Run("another host is refused", func(t *testing.T) {
		_, got := get(t, service.URL+"/away")
		assertCode(t, got, node.CodeInvalidResponse, false)
		if reached.Load() {
			t.Fatal("the other host was called")
		}
	})
	t.Run("endless redirects are cut", func(t *testing.T) {
		_, got := get(t, service.URL+"/loop")
		assertCode(t, got, node.CodeInvalidResponse, false)
	})
}

func TestCloseIdleConnectionsReachesThePool(t *testing.T) {
	closed := make(chan struct{}, 1)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			closed <- struct{}{}
		}
	}
	server.Start()
	defer server.Close()
	client := outbound.New(testTimeouts)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	client.CloseIdleConnections()

	select {
	case <-closed:
	case <-time.After(slack):
		t.Fatal("the idle connection was not closed")
	}
}
