package calendar_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"area/server/internal/connectors/calendar"
	"area/server/internal/node"
	"area/server/internal/secret"
)

// tokenCanary is the delegated token: it must reach Google, and no error.
const tokenCanary = "ya-token-canary"

type answer struct {
	status int
	body   string
}

// received is a request that the fake Google Calendar got.
type received struct {
	// route is the method and the path as sent, still escaped.
	route, auth, contentType, body string
	query                          url.Values
}

// fakeCalendar gives its answers in order, the last one again and again, and
// records the requests. It returns the registry of the service and the call
// of a user.
func fakeCalendar(t *testing.T, answers ...answer) (*[]received, *node.Registry, node.Call) {
	t.Helper()
	requests := &[]received{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		a := answers[min(len(*requests), len(answers)-1)]
		*requests = append(*requests, received{
			route: r.Method + " " + r.URL.EscapedPath(), auth: r.Header.Get("Authorization"),
			contentType: r.Header.Get("Content-Type"), body: string(body), query: r.URL.Query(),
		})
		w.WriteHeader(a.status)
		_, _ = io.WriteString(w, a.body)
	}))
	t.Cleanup(server.Close)
	reg, err := node.NewRegistry(calendar.NewService(server.URL))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	return requests, reg, node.Call{HTTP: calendar.UserClient(server.Client(), server.URL, secret.New(tokenCanary))}
}

func wantFailure(t *testing.T, err error, code string, retryable bool) {
	t.Helper()
	var failure *node.Error
	if !errors.As(err, &failure) || failure.Code != code || failure.Retryable != retryable {
		t.Fatalf("error = %v, want %s, retryable %t", err, code, retryable)
	}
	if strings.Contains(err.Error(), tokenCanary) {
		t.Fatalf("error %q prints the token", err)
	}
}

// Google answers 403 to a refusal and to a rate limit alike.
func TestFailuresOfGoogleCalendar(t *testing.T) {
	reason := func(r string) string {
		return `{"error": {"code": 403, "errors": [{"domain": "usageLimits", "reason": "` + r + `"}]}}`
	}
	tests := []struct {
		name      string
		answer    answer
		code      string
		retryable bool
	}{
		{"token refused", answer{http.StatusUnauthorized, `{}`}, node.CodeTokenRejected, false},
		{"permission missing", answer{http.StatusForbidden, reason("insufficientPermissions")}, node.CodeForbidden, false},
		{"refusal without a reason", answer{http.StatusForbidden, `not JSON`}, node.CodeForbidden, false},
		{"unknown calendar", answer{http.StatusNotFound, reason("notFound")}, node.CodeNotFound, false},
		{"limit of the user", answer{http.StatusForbidden, reason("userRateLimitExceeded")}, node.CodeRateLimited, true},
		{"limit of the calendar", answer{http.StatusForbidden, reason("rateLimitExceeded")}, node.CodeRateLimited, true},
		{"usage limit of the account", answer{http.StatusForbidden, reason("quotaExceeded")}, node.CodeRateLimited, false},
		{"too many requests", answer{http.StatusTooManyRequests, `{}`}, node.CodeRateLimited, true},
		{"Google down", answer{http.StatusServiceUnavailable, ``}, node.CodeServiceUnavailable, true},
		{"not JSON", answer{http.StatusOK, `<html>`}, node.CodeInvalidResponse, false},
	}
	for _, tt := range tests {
		t.Run(tt.name+", event_starting", func(t *testing.T) {
			_, reg, call := fakeCalendar(t, tt.answer)
			_, err := reg.Poll(context.Background(), eventStarting, map[string]any{"minutes": 15.0}, now(), call)
			wantFailure(t, err, tt.code, tt.retryable)
		})
		t.Run(tt.name+", create_event", func(t *testing.T) {
			_, reg, call := fakeCalendar(t, tt.answer)
			_, err := reg.Execute(context.Background(), createEvent, newEvent(nil), call)
			wantFailure(t, err, tt.code, tt.retryable)
		})
	}
}

// A calendar id goes into the path: it must stay one segment of it.
func TestCalendarIDStaysOneSegment(t *testing.T) {
	requests, reg, call := fakeCalendar(t, answer{http.StatusOK, `{}`})
	params := map[string]any{"minutes": 15.0, "calendar": "a/../b?c#fr.french@group.v.calendar.google.com"}
	if _, err := reg.Poll(context.Background(), eventStarting, params, now(), call); err != nil {
		t.Fatalf("Poll: %v", err)
	}
	want := "GET /calendars/a%2F..%2Fb%3Fc%23fr.french@group.v.calendar.google.com/events"
	if got := (*requests)[0].route; got != want {
		t.Errorf("route = %q, want %q", got, want)
	}

	for _, id := range []string{" ", ".", ".."} {
		requests, reg, call := fakeCalendar(t, answer{http.StatusOK, `{}`})
		_, err := reg.Poll(context.Background(), eventStarting, map[string]any{"minutes": 15.0, "calendar": id}, now(), call)
		wantFailure(t, err, node.CodeInvalidParams, false)
		_, err = reg.Execute(context.Background(), createEvent, newEvent(map[string]any{"calendar": id}), call)
		wantFailure(t, err, node.CodeInvalidParams, false)
		if len(*requests) != 0 {
			t.Errorf("calendar %q: %d calls, want none", id, len(*requests))
		}
	}
}
