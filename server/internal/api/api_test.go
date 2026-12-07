package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"area/server/internal/api"
	"area/server/internal/config"
	"area/server/internal/httpserver"
	"area/server/internal/logging"
)

func TestNewRouterLogsEveryRequestAsJSON(t *testing.T) {
	var out bytes.Buffer
	router := api.NewRouter(logging.New(&out, slog.LevelInfo))
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/no-route-yet", nil))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 while no route is registered", recorder.Code)
	}
	var line map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &line); err != nil {
		t.Fatalf("request log is not one JSON line: %q: %v", out.String(), err)
	}
	if line["msg"] != "request served" || line["status"] != float64(http.StatusNotFound) {
		t.Fatalf("unexpected request line: %v", line)
	}
}

// runTimeout bounds api.Run in tests: a Run that starts by mistake fails the
// test instead of blocking it until the go test timeout.
const runTimeout = 5 * time.Second

func TestRunFailsWhenThePortIsTaken(t *testing.T) {
	var out bytes.Buffer
	// Hold the port the way Run opens it, on every interface: Windows lets a
	// listener on every interface share a port held on 127.0.0.1 only.
	busy, err := httpserver.Listen(t.Context(), 0)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = busy.Close() }()
	port := busy.Addr().(*net.TCPAddr).Port
	ctx, cancel := context.WithTimeout(t.Context(), runTimeout)
	defer cancel()

	err = api.Run(ctx, config.Config{Port: port}, logging.New(&out, slog.LevelInfo))

	if err == nil || !strings.Contains(err.Error(), "listen") {
		t.Fatalf("Run() = %v, want a listen error", err)
	}
}

func TestRunStopsCleanlyWhenTheContextIsCancelled(t *testing.T) {
	var out bytes.Buffer
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// Port 0 lets the system pick a free port.
	err := api.Run(ctx, config.Config{Port: 0}, logging.New(&out, slog.LevelInfo))

	if err != nil {
		t.Fatalf("Run() = %v, want nil after a graceful shutdown", err)
	}
}
