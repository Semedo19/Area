// Package mail sends plain text e-mails through an SMTP server, with the
// standard library only (ADR 0030).
package mail

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"time"
)

// Message is an e-mail in plain text, to one recipient.
type Message struct {
	// To is a bare address, such as alice@example.com.
	To      string
	Subject string
	Body    string
}

// messageIDBytes is the size of the random part of a Message-ID.
const messageIDBytes = 16

// encode writes m as an RFC 5322 message, sent by from at date. The header
// values cannot hold a line break: the addresses are parsed ones, and the
// subject is encoded.
func (m Message) encode(from, to *mail.Address, date time.Time) ([]byte, error) {
	id := make([]byte, messageIDBytes)
	if _, err := rand.Read(id); err != nil {
		return nil, fmt.Errorf("draw a message id: %w", err)
	}
	_, domain, _ := strings.Cut(from.Address, "@")

	var out bytes.Buffer
	for _, header := range [][2]string{
		{"From", from.String()},
		{"To", to.String()},
		{"Subject", mime.QEncoding.Encode("utf-8", m.Subject)},
		{"Date", date.Format(time.RFC1123Z)},
		{"Message-ID", "<" + hex.EncodeToString(id) + "@" + domain + ">"},
		// No vacation responder answers it (RFC 3834).
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		out.WriteString(header[0] + ": " + header[1] + "\r\n")
	}
	out.WriteString("\r\n")
	body := quotedprintable.NewWriter(&out)
	if _, err := body.Write([]byte(m.Body)); err != nil {
		return nil, fmt.Errorf("encode the body: %w", err)
	}
	if err := body.Close(); err != nil {
		return nil, fmt.Errorf("encode the body: %w", err)
	}
	return out.Bytes(), nil
}
