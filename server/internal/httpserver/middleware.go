package httpserver

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"
)

// unmatchedRoute is logged in place of the route when no pattern of the
// ServeMux matched the request (404, 405).
const unmatchedRoute = "unmatched"

// Wrap adds the middlewares every service needs around mux: a log line per
// request, and recovery from a panic in a handler. mux must be the
// *http.ServeMux that holds the routes, so that the logged route is its
// pattern.
func Wrap(mux *http.ServeMux, logger *slog.Logger) http.Handler {
	return logRequests(logger, recoverPanics(logger, mux))
}

// logRequests writes one line per request once it is served.
//
// The line holds the method, the route pattern matched by the ServeMux (such
// as "GET /workflows/{id}"), the status and the duration. It never holds the
// raw path, the query string, the headers or the body: a path can carry a
// one-time token, a query string an OAuth2 code, and headers carry the
// session cookie.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(recorder, r)

		logger.LogAttrs(r.Context(), slog.LevelInfo, "request served",
			slog.String("method", r.Method),
			slog.String("route", routeOf(r)),
			slog.Int("status", recorder.status),
			slog.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000),
		)
	})
}

// routeOf returns the pattern that matched r. The ServeMux sets r.Pattern on
// the request it receives, which is the one the outer middlewares hold.
func routeOf(r *http.Request) string {
	if r.Pattern == "" {
		return unmatchedRoute
	}
	return r.Pattern
}

// recoverPanics turns a panic in a handler into an error log and, when the
// response has not started yet, a 500 response. Without it, the client gets a
// closed connection and the stack trace goes outside the JSON logs.
//
// When the handler already wrote the status or part of the body, a 500 can no
// longer be sent: the connection is aborted instead, so the client sees an
// incomplete response rather than a complete 200.
func recoverPanics(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			// http.ErrAbortHandler is the documented way to abort a response
			// on purpose: the server handles it without logging.
			if err, ok := recovered.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(recovered)
			}
			logger.LogAttrs(r.Context(), slog.LevelError, "panic while serving a request",
				slog.String("method", r.Method),
				slog.String("route", routeOf(r)),
				slog.String("panic", fmt.Sprint(recovered)),
				slog.String("stack", string(debug.Stack())),
			)
			if responseStarted(w) {
				panic(http.ErrAbortHandler)
			}
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		}()
		next.ServeHTTP(w, r)
	})
}

// responseStarted reports whether the handler already wrote the status or
// part of the body. Wrap puts logRequests, hence a *statusRecorder, in front
// of recoverPanics; any other writer is taken as untouched.
func responseStarted(w http.ResponseWriter) bool {
	recorder, ok := w.(*statusRecorder)
	return ok && recorder.wroteHeader
}

// statusRecorder remembers the status code written by the handler.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
	// An informational status (103 Early Hints) precedes the final one.
	informational := code >= 100 && code < 200 && code != http.StatusSwitchingProtocols
	if !s.wroteHeader && !informational {
		s.status = code
		s.wroteHeader = true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(body []byte) (int, error) {
	s.wroteHeader = true
	return s.ResponseWriter.Write(body)
}

// Unwrap lets http.ResponseController reach the underlying writer, for
// example to flush it.
func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}
