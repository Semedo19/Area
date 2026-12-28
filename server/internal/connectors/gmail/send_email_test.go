package gmail_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/http"
	"net/http/httptest"
	netmail "net/mail"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"area/server/internal/connectors/gmail"
	"area/server/internal/node"
	"area/server/internal/secret"
)

const sendEmail = "gmail.send_email"

// sentRequest is what the fake Gmail received.
type sentRequest struct {
	route, auth, contentType, body string
}

// send runs gmail.send_email against a fake Gmail that gives answer.
func send(t *testing.T, a answer, params map[string]any) ([]sentRequest, node.Values, error) {
	t.Helper()
	var requests []sentRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, sentRequest{
			r.Method + " " + r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Content-Type"), string(body),
		})
		w.WriteHeader(a.status)
		_, _ = io.WriteString(w, a.body)
	}))
	t.Cleanup(server.Close)
	reg, err := node.NewRegistry(gmail.NewService(server.URL))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	client := gmail.UserClient(server.Client(), server.URL, secret.New(tokenCanary))
	out, err := reg.Execute(context.Background(), sendEmail, params, node.Call{HTTP: client})
	return requests, out, err
}

func mailTo(to, subject, body string) map[string]any {
	return map[string]any{"to": to, "subject": subject, "body": body}
}

var sent = answer{http.StatusOK, `{"id": "m9", "threadId": "t9", "labelIds": ["SENT"]}`}

// delivered reads the message of the only request, as Gmail would.
func delivered(t *testing.T, requests []sentRequest) (header netmail.Header, subject, body string) {
	t.Helper()
	if len(requests) != 1 {
		t.Fatalf("%d calls, want 1", len(requests))
	}
	var payload struct{ Raw string }
	if err := json.Unmarshal([]byte(requests[0].body), &payload); err != nil {
		t.Fatalf("body %q: %v", requests[0].body, err)
	}
	raw, err := base64.URLEncoding.DecodeString(payload.Raw)
	if err != nil {
		t.Fatalf("raw is not base64url: %v", err)
	}
	message, err := netmail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("not an RFC 5322 message: %v\n%s", err, raw)
	}
	subject, err = new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	if err != nil {
		t.Fatalf("subject: %v", err)
	}
	text, err := io.ReadAll(quotedprintable.NewReader(message.Body))
	if err != nil {
		t.Fatalf("body: %v", err)
	}
	return message.Header, subject, string(text)
}

func TestSendEmailSendsAReadableMail(t *testing.T) {
	// The recipient is written as {{ trigger.from }} publishes it.
	requests, out, err := send(t, sent, mailTo("Alice Éluard <alice@example.com>", "Re: Problème de connexion", "L'issue est créée :\nhttps://example.com/1"))

	if err != nil || !reflect.DeepEqual(out, node.Values{"message_id": "m9"}) {
		t.Fatalf("Execute() = %v, %v, want the id of the mail", out, err)
	}
	header, subject, body := delivered(t, requests)
	if got := requests[0]; got.route != "POST /users/me/messages/send" || got.auth != "Bearer "+tokenCanary || got.contentType != "application/json" {
		t.Errorf("request = %+v, want a JSON POST with the token of the user", got)
	}
	if to := header.Get("To"); to != "<alice@example.com>" {
		t.Errorf("To = %q, want the bare address", to)
	}
	if subject != "Re: Problème de connexion" {
		t.Errorf("Subject = %q", subject)
	}
	if strings.ReplaceAll(body, "\r\n", "\n") != "L'issue est créée :\nhttps://example.com/1" {
		t.Errorf("body = %q", body)
	}
	if got := header.Get("Auto-Submitted"); got != "auto-generated" {
		t.Errorf("Auto-Submitted = %q, want auto-generated: a vacation responder would answer", got)
	}
}

// Senders write their name as they like, even against RFC 5322, and
// {{ trigger.from }} gives it as it is: the name must not stop the mail.
func TestSendEmailAcceptsAnyNameWithTheAddress(t *testing.T) {
	for _, to := range []string{
		"alice@example.com",
		"<alice@example.com>",
		`"Dupont, Alice" <alice@example.com>`,
		"Dupont, Alice <alice@example.com>",
		"Alice [Support] <alice@example.com>",
		"GitHub: bot <alice@example.com>",
		"alice@corp.com <alice@example.com>",
		"=?windows-1252?Q?Jos=E9?= <alice@example.com>",
		"I <3 mails <alice@example.com> ",
	} {
		t.Run(to, func(t *testing.T) {
			requests, _, err := send(t, sent, mailTo(to, "bug", "text"))
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if header, _, _ := delivered(t, requests); header.Get("To") != "<alice@example.com>" {
				t.Errorf("To = %q, want the address alone", header.Get("To"))
			}
		})
	}
}

// The subject and the text often come from a mail that anyone can send: they
// must add neither a recipient nor any other header.
func TestSendEmailAddsNoHeaderFromItsParameters(t *testing.T) {
	requests, _, err := send(t, sent, mailTo("alice@example.com",
		"bug\r\nBcc: mallory@example.com\r\n\r\nhidden", "text\r\nBcc: mallory@example.com"))

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	header, subject, body := delivered(t, requests)
	if len(header) != 6 || header.Get("Bcc") != "" {
		t.Errorf("headers = %v, want the 6 of the node", header)
	}
	if subject != "bug Bcc: mallory@example.com hidden" {
		t.Errorf("Subject = %q, want it on one line", subject)
	}
	if !strings.HasPrefix(body, "text") {
		t.Errorf("body = %q, want the text alone", body)
	}
}

func TestSendEmailCutsALongSubject(t *testing.T) {
	for _, length := range []int{250, 251} {
		requests, _, err := send(t, sent, mailTo("alice@example.com", strings.Repeat("é", length), "text"))
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		_, subject, _ := delivered(t, requests)
		if got := utf8.RuneCountInString(subject); got != 250 || strings.HasSuffix(subject, "…") != (length > 250) {
			t.Errorf("subject of %d characters: %d sent, ending with %q", length, got, subject[len(subject)-3:])
		}
	}
}

// RFC 5322 bounds a line to 998 bytes, line break left out.
func TestSendEmailFoldsALongSubject(t *testing.T) {
	for _, letter := range []string{"a", "é", "🎉"} {
		want := strings.Repeat(letter, 250)
		requests, _, err := send(t, sent, mailTo("alice@example.com", want, "text"))
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if _, subject, _ := delivered(t, requests); subject != want {
			t.Errorf("250 %s: subject changed to %q", letter, subject)
		}
		var payload struct{ Raw string }
		if err := json.Unmarshal([]byte(requests[0].body), &payload); err != nil {
			t.Fatal(err)
		}
		raw, err := base64.URLEncoding.DecodeString(payload.Raw)
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.SplitSeq(string(raw), "\r\n") {
			if len(line) > 998 {
				t.Errorf("250 %s: line of %d bytes, want at most 998", letter, len(line))
			}
		}
	}
}

func TestSendEmailRefusesItsParameters(t *testing.T) {
	tests := []struct {
		name   string
		params map[string]any
	}{
		{"no address", mailTo("Alice", "bug", "text")},
		{"empty recipient", mailTo("", "bug", "text")},
		{"two addresses", mailTo("alice@example.com, bob@example.com", "bug", "text")},
		{"two addresses, the last one named", mailTo("alice@example.com, Bob <bob@example.com>", "bug", "text")},
		{"two addresses, a name against the rules", mailTo("Alice <alice@example.com>, Bob [Support] <bob@example.com>", "bug", "text")},
		{"two addresses, separated by a semicolon", mailTo("alice@example.com; Bob <bob@example.com>", "bug", "text")},
		{"two addresses, not separated", mailTo("<alice@example.com> <bob@example.com>", "bug", "text")},
		{"a header after the address", mailTo("alice@example.com\r\nBcc: mallory@example.com", "bug", "text")},
		{"a header with an address in brackets", mailTo("alice@example.com\r\nBcc: <mallory@example.com>", "bug", "text")},
		{"brackets without address", mailTo("Alice [Support] <alice>", "bug", "text")},
		{"text after the brackets", mailTo("Alice [Support] <alice@example.com> bob", "bug", "text")},
		{"an address out of ASCII", mailTo("élise@example.com", "bug", "text")},
		{"empty subject", mailTo("alice@example.com", " \n", "text")},
		{"empty text", mailTo("alice@example.com", "bug", "  ")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests, _, err := send(t, sent, tt.params)

			wantFailure(t, err, node.CodeInvalidParams, false)
			if len(requests) != 0 {
				t.Errorf("%d calls, want none", len(requests))
			}
		})
	}
}

func TestSendEmailFailures(t *testing.T) {
	reason := func(r string) string { return `{"error": {"code": 403, "errors": [{"reason": "` + r + `"}]}}` }
	tests := []struct {
		name      string
		answer    answer
		code      string
		retryable bool
	}{
		{"token refused", answer{http.StatusUnauthorized, `{}`}, node.CodeTokenRejected, false},
		// An account linked before gmail.send was asked for.
		{"permission missing", answer{http.StatusForbidden, reason("insufficientPermissions")}, node.CodeForbidden, false},
		{"limit of the user", answer{http.StatusForbidden, reason("userRateLimitExceeded")}, node.CodeRateLimited, true},
		{"recipient refused", answer{http.StatusBadRequest, reason("invalidArgument")}, node.CodeBadRequest, false},
		{"Gmail down", answer{http.StatusServiceUnavailable, ``}, node.CodeServiceUnavailable, true},
		{"not JSON", answer{http.StatusOK, `<html>`}, node.CodeInvalidResponse, false},
		{"no id", answer{http.StatusOK, `{}`}, node.CodeInvalidResponse, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := send(t, tt.answer, mailTo("alice@example.com", "bug", "text"))
			wantFailure(t, err, tt.code, tt.retryable)
		})
	}
}
