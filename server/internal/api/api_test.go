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

	"area/server/internal/api"
	"area/server/internal/config"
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

func TestRunFailsWhenThePortIsTaken(t *testing.T) {
	var out bytes.Buffer
	busy := httptest.NewServer(http.NotFoundHandler())
	defer busy.Close()
	port := busy.Listener.Addr().(*net.TCPAddr).Port

	err := api.Run(t.Context(), config.Config{Port: port}, logging.New(&out, slog.LevelInfo))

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
