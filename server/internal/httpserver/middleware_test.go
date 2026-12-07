package httpserver_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"area/server/internal/httpserver"
	"area/server/internal/logging"
)

// logLines parses the JSON lines written by the logger.
func logLines(t *testing.T, out *bytes.Buffer) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for raw := range strings.SplitSeq(strings.TrimSpace(out.String()), "\n") {
		if raw == "" {
			continue
		}
		var line map[string]any
		if err := json.Unmarshal([]byte(raw), &line); err != nil {
			t.Fatalf("log line is not JSON: %q: %v", raw, err)
		}
		lines = append(lines, line)
	}
	return lines
}

// lineWithMessage returns the only log line whose msg is message.
func lineWithMessage(t *testing.T, out *bytes.Buffer, message string) map[string]any {
	t.Helper()
	var found []map[string]any
	for _, line := range logLines(t, out) {
		if line["msg"] == message {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		t.Fatalf("got %d lines with msg %q, want 1: %s", len(found), message, out.String())
	}
	return found[0]
}

func newTestHandler(out *bytes.Buffer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /workflows/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	mux.HandleFunc("GET /ok", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /early-hints", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusEarlyHints)
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc("GET /panic", func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})
	return httpserver.Wrap(mux, logging.New(out, slog.LevelDebug))
}

func serve(t *testing.T, handler http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), method, target, nil))
	return recorder
}

func TestWrapLogsTheRoutePatternAndStatus(t *testing.T) {
	var out bytes.Buffer
	handler := newTestHandler(&out)

	response := serve(t, handler, http.MethodGet, "/workflows/one-time-token-123?code=oauth-code-456")

	if response.Code != http.StatusTeapot {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusTeapot)
	}
	line := lineWithMessage(t, &out, "request served")
	if line["method"] != "GET" || line["route"] != "GET /workflows/{id}" || line["status"] != float64(http.StatusTeapot) {
		t.Fatalf("unexpected request line: %v", line)
	}
	if _, ok := line["duration_ms"].(float64); !ok {
		t.Fatalf("request line has no numeric duration_ms: %v", line)
	}
	for _, leaked := range []string{"one-time-token-123", "oauth-code-456"} {
		if strings.Contains(out.String(), leaked) {
			t.Errorf("request log leaks %q from the path or query: %s", leaked, out.String())
		}
	}
}

func TestWrapLogsStatus200WhenTheHandlerOnlyWrites(t *testing.T) {
	var out bytes.Buffer

	response := serve(t, newTestHandler(&out), http.MethodGet, "/ok")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	line := lineWithMessage(t, &out, "request served")
	if line["status"] != float64(http.StatusOK) || line["route"] != "GET /ok" {
		t.Fatalf("unexpected request line: %v", line)
	}
}

func TestWrapLogsTheFinalStatusAfterEarlyHints(t *testing.T) {
	var out bytes.Buffer

	serve(t, newTestHandler(&out), http.MethodGet, "/early-hints")

	line := lineWithMessage(t, &out, "request served")
	if line["status"] != float64(http.StatusCreated) {
		t.Fatalf("logged status = %v, want 201", line["status"])
	}
}

func TestWrapLogsUnmatchedRoutesWithoutThePath(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		target     string
		wantStatus int
	}{
		{"unknown path", http.MethodGet, "/confirm/one-time-token-123", http.StatusNotFound},
		{"wrong method", http.MethodDelete, "/ok", http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer

			response := serve(t, newTestHandler(&out), tt.method, tt.target)

			if response.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, tt.wantStatus)
			}
			line := lineWithMessage(t, &out, "request served")
			if line["route"] != "unmatched" || line["status"] != float64(tt.wantStatus) {
				t.Fatalf("unexpected request line: %v", line)
			}
			if strings.Contains(out.String(), "one-time-token-123") {
				t.Fatalf("request log leaks the path: %s", out.String())
			}
		})
	}
}

func TestWrapNeverLogsHeaders(t *testing.T) {
	var out bytes.Buffer
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ok", nil)
	request.Header.Set("Authorization", "Bearer header-token-789")
	request.Header.Set("Cookie", "session=cookie-value-789")

	newTestHandler(&out).ServeHTTP(httptest.NewRecorder(), request)

	for _, leaked := range []string{"header-token-789", "cookie-value-789"} {
		if strings.Contains(out.String(), leaked) {
			t.Errorf("request log leaks a header: %s", out.String())
		}
	}
}

func TestWrapRecoversFromAPanic(t *testing.T) {
	var out bytes.Buffer

	response := serve(t, newTestHandler(&out), http.MethodGet, "/panic")

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	panicLine := lineWithMessage(t, &out, "panic while serving a request")
	if panicLine["level"] != "ERROR" || panicLine["panic"] != "boom" || panicLine["route"] != "GET /panic" {
		t.Fatalf("unexpected panic line: %v", panicLine)
	}
	if stack, _ := panicLine["stack"].(string); !strings.Contains(stack, "goroutine") {
		t.Fatalf("panic line has no stack trace: %v", panicLine)
	}
	requestLine := lineWithMessage(t, &out, "request served")
	if requestLine["status"] != float64(http.StatusInternalServerError) {
		t.Fatalf("request line status = %v, want 500", requestLine["status"])
	}
}

func TestWrapLetsErrAbortHandlerThrough(t *testing.T) {
	var out bytes.Buffer
	mux := http.NewServeMux()
	mux.HandleFunc("GET /abort", func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	})
	handler := httpserver.Wrap(mux, logging.New(&out, slog.LevelDebug))

	defer func() {
		if recovered := recover(); recovered != http.ErrAbortHandler {
			t.Fatalf("recovered %v, want http.ErrAbortHandler", recovered)
		}
		if strings.Contains(out.String(), "panic while serving a request") {
			t.Fatalf("an aborted request was logged as a panic: %s", out.String())
		}
	}()
	serve(t, handler, http.MethodGet, "/abort")
	t.Fatal("the panic did not reach the server")
}

func TestWrapAbortsWhenThePanicFollowsTheResponseStart(t *testing.T) {
	var out bytes.Buffer
	mux := http.NewServeMux()
	mux.HandleFunc("GET /partial", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("partial body"))
		panic("boom after write")
	})
	handler := httpserver.Wrap(mux, logging.New(&out, slog.LevelDebug))
	recorder := httptest.NewRecorder()

	defer func() {
		if recovered := recover(); recovered != http.ErrAbortHandler {
			t.Fatalf("recovered %v, want http.ErrAbortHandler", recovered)
		}
		if strings.Contains(recorder.Body.String(), http.StatusText(http.StatusInternalServerError)) {
			t.Fatalf("a 500 message was appended to a started response: %q", recorder.Body.String())
		}
		panicLine := lineWithMessage(t, &out, "panic while serving a request")
		if panicLine["panic"] != "boom after write" || panicLine["route"] != "GET /partial" {
			t.Fatalf("unexpected panic line: %v", panicLine)
		}
	}()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/partial", nil))
	t.Fatal("the connection was not aborted")
}
