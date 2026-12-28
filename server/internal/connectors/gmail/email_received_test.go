package gmail_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"area/server/internal/connectors/gmail"
	"area/server/internal/node"
	"area/server/internal/secret"
)

const (
	emailReceived = "gmail.email_received"
	// tokenCanary is the delegated token: it must reach Gmail, and no error.
	tokenCanary = "ya-token-canary"
	filter      = "subject:bug"
)

var since = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

type answer struct {
	status int
	body   string
}

// fakeGmail answers each path with a status and a body, and records the
// requests it received.
type fakeGmail struct {
	mu       sync.Mutex
	answers  map[string]answer
	requests []*http.Request
}

func (f *fakeGmail) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r)
	a, ok := f.answers[r.URL.Path]
	f.mu.Unlock()
	if !ok {
		a = answer{http.StatusNotFound, `{"error": {"code": 404}}`}
	}
	w.WriteHeader(a.status)
	_, _ = io.WriteString(w, a.body)
}

// search is the path of the search; the one of a mail adds its id.
const search = "/users/me/messages"

// listJSON is the answer of a search that found ids.
func listJSON(ids ...string) answer {
	items := make([]string, len(ids))
	for i, id := range ids {
		items[i] = fmt.Sprintf(`{"id": %q, "threadId": "t"}`, id)
	}
	return answer{http.StatusOK, `{"messages": [` + strings.Join(items, ",") + `]}`}
}

// mailJSON is a mail received at t, with labels.
func mailJSON(id string, t time.Time, labels ...string) answer {
	quoted := make([]string, len(labels))
	for i, label := range labels {
		quoted[i] = strconv.Quote(label)
	}
	return answer{http.StatusOK, fmt.Sprintf(`{"id": %q, "labelIds": [%s], "snippet": "It&#39;s broken",
		"internalDate": "%d", "payload": {"headers": [
		{"name": "from", "value": "Alice <alice@example.com>"}, {"name": "Subject", "value": "bug: login"}]}}`,
		id, strings.Join(quoted, ","), t.UnixMilli())}
}

func poll(t *testing.T, answers map[string]answer, filter string) (*fakeGmail, node.PollResult, error) {
	t.Helper()
	fake := &fakeGmail{answers: answers}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	reg, err := node.NewRegistry(gmail.NewService(server.URL))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	client := gmail.UserClient(server.Client(), server.URL, secret.New(tokenCanary))
	result, err := reg.Poll(context.Background(), emailReceived, map[string]any{"filter": filter}, since, node.Call{HTTP: client})
	return fake, result, err
}

func ids(result node.PollResult) []string {
	out := []string{}
	for _, occ := range result.Occurrences {
		out = append(out, occ.ID)
	}
	return out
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

func TestEmailReceivedPublishesTheMail(t *testing.T) {
	at := since.Add(time.Minute)

	fake, result, err := poll(t, map[string]answer{
		search: listJSON("m1"), search + "/m1": mailJSON("m1", at, "INBOX", "UNREAD"),
	}, filter)

	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	want := []node.Occurrence{{ID: "m1", At: at, Outputs: node.Values{
		"from": "Alice <alice@example.com>", "subject": "bug: login", "snippet": "It's broken",
		"date": at, "message_id": "m1",
	}}}
	if !reflect.DeepEqual(result.Occurrences, want) || len(result.Rejected) != 0 {
		t.Fatalf("Poll() = %+v, want %+v", result, want)
	}
	wantQueries := []url.Values{
		{"q": {fmt.Sprintf("after:%d -in:sent (subject:bug)", since.Unix()-1)}, "maxResults": {"50"}},
		{"format": {"metadata"}, "metadataHeaders": {"From", "Subject", "X-AREA-Reaction"}},
	}
	for i, r := range fake.requests {
		if got := r.URL.Query(); !reflect.DeepEqual(got, wantQueries[i]) {
			t.Errorf("query %d = %v, want %v", i, got, wantQueries[i])
		}
		if auth := r.Header.Get("Authorization"); auth != "Bearer "+tokenCanary {
			t.Errorf("Authorization = %q, want the token of the user", auth)
		}
	}
}

// The date and the labels decide, whatever the search returned: a mail of the
// user, even to oneself, never starts a workflow.
func TestEmailReceivedLeavesOutWhatWasNotReceived(t *testing.T) {
	at := since.Add(time.Minute)

	_, result, err := poll(t, map[string]answer{
		search:               listJSON("old", "edge", "self", "draft", "chat", "spam", "trash", "archived"),
		search + "/old":      mailJSON("old", since.Add(-time.Millisecond), "INBOX"),
		search + "/edge":     mailJSON("edge", since, "INBOX"),
		search + "/self":     mailJSON("self", at, "SENT", "INBOX"),
		search + "/draft":    mailJSON("draft", at, "DRAFT"),
		search + "/chat":     mailJSON("chat", at, "CHAT"),
		search + "/spam":     mailJSON("spam", at, "SPAM"),
		search + "/trash":    mailJSON("trash", at, "TRASH"),
		search + "/archived": mailJSON("archived", at),
	}, filter)

	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	if got := ids(result); !reflect.DeepEqual(got, []string{"edge", "archived"}) {
		t.Fatalf("found %v, want edge and archived", got)
	}
}

// Two accounts whose workflows answer each other would otherwise never stop:
// the filter subject:bug finds Re: bug too.
func TestEmailReceivedLeavesOutTheMailsOfAREA(t *testing.T) {
	requests, _, err := send(t, sent, mailTo("bob@example.com", "Re: bug", "text"))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	header, _, _ := delivered(t, requests)
	mark := header.Get("X-AREA-Reaction")
	if mark == "" {
		t.Fatalf("headers = %v, want the mark of AREA", header)
	}

	// Gmail gives the names of the headers as they were written.
	_, result, err := poll(t, map[string]answer{
		search: listJSON("area", "human"),
		search + "/area": {http.StatusOK, fmt.Sprintf(`{"id": "area", "labelIds": ["INBOX"], "internalDate": "%d",
			"payload": {"headers": [{"name": "From", "value": "alice@example.com"}, {"name": "Subject", "value": "Re: bug"},
			{"name": "X-AREA-Reaction", "value": %q}]}}`, since.UnixMilli(), mark)},
		search + "/human": mailJSON("human", since, "INBOX"),
	}, filter)

	if err != nil || !reflect.DeepEqual(ids(result), []string{"human"}) || len(result.Rejected) != 0 {
		t.Fatalf("Poll() = %+v, %v, want the mail of the human alone", result, err)
	}
}

func TestEmailReceivedFindsNothing(t *testing.T) {
	_, result, err := poll(t, map[string]answer{search: {http.StatusOK, `{"resultSizeEstimate": 0}`}}, filter)

	if err != nil || len(result.Occurrences) != 0 {
		t.Fatalf("Poll() = %+v, %v, want nothing", result, err)
	}
}

func TestEmailReceivedSkipsAMailDeletedSinceTheSearch(t *testing.T) {
	_, result, err := poll(t, map[string]answer{
		search: listJSON("gone", "m1"), search + "/m1": mailJSON("m1", since, "INBOX"),
	}, filter)

	if err != nil || !reflect.DeepEqual(ids(result), []string{"m1"}) {
		t.Fatalf("Poll() = %+v, %v, want m1 alone", result, err)
	}
}

// A mail without a subject nor a text is a usual one: the optional keys are
// then missing, not empty (ADR 0009).
func TestEmailReceivedWithoutASubject(t *testing.T) {
	_, result, err := poll(t, map[string]answer{
		search: listJSON("m1"),
		search + "/m1": {http.StatusOK, fmt.Sprintf(`{"id": "m1", "internalDate": "%d",
			"payload": {"headers": [{"name": "From", "value": "alice@example.com"}]}}`, since.UnixMilli())},
	}, filter)

	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	want := []node.Occurrence{{ID: "m1", At: since, Outputs: node.Values{
		"from": "alice@example.com", "date": since, "message_id": "m1",
	}}}
	if !reflect.DeepEqual(result.Occurrences, want) || len(result.Rejected) != 0 {
		t.Fatalf("Poll() = %+v, want %+v", result, want)
	}
}

// Without a sender, the answer of Gmail is incomplete: the mail is rejected,
// which the scheduler logs, rather than published with an empty key.
func TestEmailReceivedRejectsAMailWithoutASender(t *testing.T) {
	_, result, err := poll(t, map[string]answer{
		search: listJSON("m1"),
		search + "/m1": {http.StatusOK, fmt.Sprintf(`{"id": "m1", "internalDate": "%d",
			"payload": {"headers": [{"name": "Subject", "value": "bug: login"}]}}`, since.UnixMilli())},
	}, filter)

	if err != nil || len(result.Occurrences) != 0 || len(result.Rejected) != 1 {
		t.Fatalf("Poll() = %+v, %v, want m1 rejected", result, err)
	}
	if reason := result.Rejected[0].Reason; !strings.Contains(reason, "from") {
		t.Errorf("reason = %q, want the missing key from", reason)
	}
}

// Without a date, the mail is rejected, which the scheduler logs, rather than
// lost in silence.
func TestEmailReceivedRejectsAMailWithoutADate(t *testing.T) {
	_, result, err := poll(t, map[string]answer{
		search: listJSON("m1"), search + "/m1": {http.StatusOK, `{"id": "m1"}`},
	}, filter)

	if err != nil || len(result.Occurrences) != 0 || len(result.Rejected) != 1 {
		t.Fatalf("Poll() = %+v, %v, want m1 rejected", result, err)
	}
}

func TestEmailReceivedFailures(t *testing.T) {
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
		{"limit of the user", answer{http.StatusForbidden, reason("userRateLimitExceeded")}, node.CodeRateLimited, true},
		{"limit of the minute", answer{http.StatusForbidden, reason("rateLimitExceeded")}, node.CodeRateLimited, true},
		{"limit of the day", answer{http.StatusForbidden, reason("dailyLimitExceeded")}, node.CodeRateLimited, false},
		{"too many requests", answer{http.StatusTooManyRequests, `{}`}, node.CodeRateLimited, true},
		{"Gmail down", answer{http.StatusServiceUnavailable, ``}, node.CodeServiceUnavailable, true},
		{"not JSON", answer{http.StatusOK, `<html>`}, node.CodeInvalidResponse, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := poll(t, map[string]answer{search: tt.answer}, filter)
			wantFailure(t, err, tt.code, tt.retryable)
		})
		t.Run(tt.name+", on a mail", func(t *testing.T) {
			_, _, err := poll(t, map[string]answer{search: listJSON("m1"), search + "/m1": tt.answer}, filter)
			wantFailure(t, err, tt.code, tt.retryable)
		})
	}
}

func TestEmailReceivedRefusesAnEmptyFilter(t *testing.T) {
	fake, _, err := poll(t, nil, "  ")

	wantFailure(t, err, node.CodeInvalidParams, false)
	if len(fake.requests) != 0 {
		t.Errorf("%d calls, want none", len(fake.requests))
	}
}
