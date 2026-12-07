package httpserver_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"area/server/internal/httpserver"
	"area/server/internal/logging"
)

// syncBuffer is a bytes.Buffer safe for the server goroutine and the test.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) snapshot() *bytes.Buffer {
	b.mu.Lock()
	defer b.mu.Unlock()
	return bytes.NewBuffer(bytes.Clone(b.buf.Bytes()))
}

const testTimeout = 5 * time.Second

func TestServeAnswersThenShutsDownCleanly(t *testing.T) {
	var out syncBuffer
	logger := logging.New(&out, slog.LevelInfo)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ok", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	served := make(chan error, 1)
	go func() {
		served <- httpserver.Serve(ctx, listener, httpserver.Wrap(mux, logger), logger)
	}()

	body := get(t, "http://"+listener.Addr().String()+"/ok")
	cancel()

	if body != "ok" {
		t.Fatalf("body = %q, want %q", body, "ok")
	}
	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("Serve() = %v, want nil after shutdown", err)
		}
	case <-time.After(testTimeout):
		t.Fatal("Serve did not return after the context was cancelled")
	}
	logs := out.snapshot()
	listening := lineWithMessage(t, logs, "server listening")
	if listening["addr"] != listener.Addr().String() {
		t.Errorf("listening line addr = %v, want %s", listening["addr"], listener.Addr())
	}
	lineWithMessage(t, logs, "request served")
	lineWithMessage(t, logs, "server stopped")
}

func TestServeReturnsAnErrorWhenTheListenerFails(t *testing.T) {
	var out syncBuffer
	logger := logging.New(&out, slog.LevelInfo)
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	_ = listener.Close()

	err = httpserver.Serve(t.Context(), listener, http.NewServeMux(), logger)

	if err == nil {
		t.Fatal("Serve() = nil, want an error on a closed listener")
	}
}

func TestListenOpensThePort(t *testing.T) {
	listener, err := httpserver.Listen(t.Context(), freePort(t))
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer func() { _ = listener.Close() }()

	if listener.Addr().Network() != "tcp" {
		t.Fatalf("network = %s, want tcp", listener.Addr().Network())
	}
}

func TestListenFailsOnAPortInUse(t *testing.T) {
	port := freePort(t)
	first, err := httpserver.Listen(t.Context(), port)
	if err != nil {
		t.Fatalf("first Listen() error = %v", err)
	}
	defer func() { _ = first.Close() }()

	second, err := httpserver.Listen(t.Context(), port)

	if err == nil {
		_ = second.Close()
		t.Fatal("second Listen() on the same port succeeded")
	}
}

// freePort asks the system for a port that is free right now.
func freePort(t *testing.T) int {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = listener.Close() }()
	return listener.Addr().(*net.TCPAddr).Port
}

func get(t *testing.T, url string) string {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(body)
}
