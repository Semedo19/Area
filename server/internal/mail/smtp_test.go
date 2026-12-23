package mail_test

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"strings"
	"testing"
	"time"

	"area/server/internal/config"
	"area/server/internal/mail"
	"area/server/internal/secret"
)

const recipient = "alice@example.com"

var message = mail.Message{
	To:      recipient,
	Subject: "Confirmez votre compte, s'il vous plaît",
	Body:    "Un compte vient d'être créé :\n\nhttps://area.example.com/confirm#token=" + strings.Repeat("a", 43) + "\n",
}

func settings(port int, encryption config.SMTPTLS) config.SMTP {
	return config.SMTP{
		Host: "127.0.0.1", Port: port, TLS: encryption,
		From: netmail.Address{Name: "AREA", Address: "no-reply@example.com"},
	}
}

// newClient returns a client that waits almost nothing between two attempts.
func newClient(cfg config.SMTP) *mail.Client {
	client := mail.NewClient(cfg)
	client.SetDelays(time.Millisecond, time.Millisecond)
	return client
}

func TestSendDeliversAReadableMessage(t *testing.T) {
	server := &smtpServer{}
	client := newClient(settings(server.start(t, nil), config.SMTPNoTLS))

	if err := client.Send(t.Context(), message); err != nil {
		t.Fatalf("Send: %v", err)
	}

	got, err := netmail.ReadMessage(strings.NewReader(server.received()))
	if err != nil {
		t.Fatalf("read the message: %v", err)
	}
	if subject, err := new(mime.WordDecoder).DecodeHeader(got.Header.Get("Subject")); err != nil || subject != message.Subject {
		t.Errorf("subject = %q, %v, want %q", subject, err, message.Subject)
	}
	if from := got.Header.Get("From"); from != `"AREA" <no-reply@example.com>` {
		t.Errorf("From = %q", from)
	}
	if to := got.Header.Get("To"); to != "<"+recipient+">" {
		t.Errorf("To = %q", to)
	}
	if _, err := got.Header.Date(); err != nil {
		t.Errorf("Date: %v", err)
	}
	if id := got.Header.Get("Message-Id"); !strings.HasSuffix(id, "@example.com>") {
		t.Errorf("Message-ID = %q", id)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(got.Body))
	if text := strings.ReplaceAll(string(body), "\r\n", "\n"); err != nil || strings.TrimSpace(text) != strings.TrimSpace(message.Body) {
		t.Errorf("body = %q, %v, want %q", text, err, message.Body)
	}
}

func TestSendTriesATemporaryRefusalAgain(t *testing.T) {
	server := &smtpServer{replies: []string{"451 try later", "451 try later"}}
	client := newClient(settings(server.start(t, nil), config.SMTPNoTLS))

	if err := client.Send(t.Context(), message); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if got := server.count("RCPT"); got != 3 {
		t.Fatalf("%d attempts, want 3", got)
	}
}

func TestSendGivesUpAfterThreeAttempts(t *testing.T) {
	server := &smtpServer{replies: []string{"451 no", "451 no", "451 no", "451 no"}}
	client := newClient(settings(server.start(t, nil), config.SMTPNoTLS))

	var refusal *mail.ReplyError
	if err := client.Send(t.Context(), message); !errors.As(err, &refusal) || refusal.Code != 451 {
		t.Fatalf("Send: got %v, want a refusal with code 451", err)
	}
	if got := server.count("RCPT"); got != 3 {
		t.Fatalf("%d attempts, want 3", got)
	}
}

// The text of a refusal often quotes the recipient: it must not reach the logs.
func TestSendStopsAtADefinitiveRefusalWithoutQuotingIt(t *testing.T) {
	server := &smtpServer{replies: []string{"550 no such user " + recipient}}
	client := newClient(settings(server.start(t, nil), config.SMTPNoTLS))

	err := client.Send(t.Context(), message)

	var refusal *mail.ReplyError
	if !errors.As(err, &refusal) || refusal.Code != 550 {
		t.Fatalf("Send: got %v, want a refusal with code 550", err)
	}
	if strings.Contains(err.Error(), recipient) {
		t.Fatalf("the error quotes the recipient: %v", err)
	}
	if got := server.count("RCPT"); got != 1 {
		t.Fatalf("%d attempts, want 1", got)
	}
}

func TestSendRequiresSTARTTLS(t *testing.T) {
	server := &smtpServer{}
	client := newClient(settings(server.start(t, nil), config.SMTPStartTLS))

	if err := client.Send(t.Context(), message); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("Send: got %v, want a refusal for lack of STARTTLS", err)
	}
	if got := server.count("MAIL"); got != 0 {
		t.Fatal("the message started in clear")
	}
}

func TestSendLogsInOverTLS(t *testing.T) {
	cert, roots := certificate(t)
	for _, encryption := range []config.SMTPTLS{config.SMTPStartTLS, config.SMTPImplicitTLS} {
		t.Run(string(encryption), func(t *testing.T) {
			server := &smtpServer{cert: cert}
			var implicit *tls.Config
			if encryption == config.SMTPImplicitTLS {
				server.cert, implicit = nil, cert
			}
			cfg := settings(server.start(t, implicit), encryption)
			cfg.Username, cfg.Password = "area", secret.New("smtp-password")
			client := newClient(cfg)
			client.Trust(roots)

			if err := client.Send(t.Context(), message); err != nil {
				t.Fatalf("Send: %v", err)
			}
			if server.count("AUTH PLAIN") != 1 || server.received() == "" {
				t.Fatal("want a login, then the message")
			}
		})
	}
}

func TestSendRefusesAnUntrustedCertificate(t *testing.T) {
	cert, _ := certificate(t)
	server := &smtpServer{cert: cert}
	client := newClient(settings(server.start(t, nil), config.SMTPStartTLS))

	if err := client.Send(t.Context(), message); err == nil {
		t.Fatal("Send: want an error for an unknown authority")
	}
	if server.count("MAIL") != 0 {
		t.Fatal("the message was sent to an untrusted server")
	}
}

// A server that accepts the connection and never answers holds nothing once
// the context ends.
func TestSendEndsWithItsContext(t *testing.T) {
	silent, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = silent.Close() }()
	client := newClient(settings(silent.Addr().(*net.TCPAddr).Port, config.SMTPNoTLS))
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	if err := client.Send(ctx, message); err == nil {
		t.Fatal("Send: want an error")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("Send took %v after its context ended", elapsed)
	}
}
