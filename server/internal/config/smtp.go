package config

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"area/server/internal/secret"
)

// Environment variables of the e-mails (ADR 0030), read by LoadAPI only.
const (
	EnvSMTPHost     = "SMTP_HOST"
	EnvSMTPPort     = "SMTP_PORT"
	EnvSMTPTLS      = "SMTP_TLS"
	EnvSMTPUsername = "SMTP_USERNAME"
	EnvSMTPPassword = "SMTP_PASSWORD"
	EnvSMTPFrom     = "SMTP_FROM"
)

// defaultSMTPPort is the submission port of RFC 6409, used with STARTTLS.
const defaultSMTPPort = 587

// SMTPTLS says how the connection to the SMTP server is encrypted.
type SMTPTLS string

const (
	// SMTPStartTLS, the default, connects in clear, then requires STARTTLS: a
	// server that does not offer it gets no message.
	SMTPStartTLS SMTPTLS = "starttls"
	// SMTPImplicitTLS connects in TLS from the start, on port 465 in general.
	SMTPImplicitTLS SMTPTLS = "implicit"
	// SMTPNoTLS sends in clear: the development server of the compose.
	SMTPNoTLS SMTPTLS = "none"
)

// SMTP is the server that sends the e-mails of the accounts. Only the API
// reads it.
type SMTP struct {
	Host string
	Port int
	TLS  SMTPTLS
	// Username and Password are both empty for a server without login.
	Username string
	Password secret.Value
	// From is the sender of the e-mails.
	From mail.Address
}

// parseSMTP reads the SMTP server. SMTP_HOST and SMTP_FROM are required: an
// API that sends no e-mail would create accounts that nobody can confirm.
func parseSMTP(lookup LookupFunc) (SMTP, error) {
	host, hasHost := read(lookup, EnvSMTPHost)
	var hostErr error
	if !hasHost {
		hostErr = fmt.Errorf("%s must be set", EnvSMTPHost)
	}
	port, portErr := parsePort(lookup, EnvSMTPPort, defaultSMTPPort)
	encryption, tlsErr := parseSMTPTLS(lookup)
	from, fromErr := parseSMTPFrom(lookup)

	username, hasUsername := read(lookup, EnvSMTPUsername)
	password, hasPassword := read(lookup, EnvSMTPPassword)
	var loginErr error
	switch {
	case hasUsername != hasPassword:
		loginErr = fmt.Errorf("%s and %s must be set together, or neither", EnvSMTPUsername, EnvSMTPPassword)
	case hasUsername && encryption == SMTPNoTLS:
		loginErr = fmt.Errorf("%s=%s would send %s in clear: use %s or %s, or no login",
			EnvSMTPTLS, SMTPNoTLS, EnvSMTPPassword, SMTPStartTLS, SMTPImplicitTLS)
	}
	if err := errors.Join(hostErr, portErr, tlsErr, fromErr, loginErr); err != nil {
		return SMTP{}, err
	}
	return SMTP{
		Host: host, Port: port, TLS: encryption, Username: username, Password: secret.New(password), From: from,
	}, nil
}

func parseSMTPTLS(lookup LookupFunc) (SMTPTLS, error) {
	raw, ok := read(lookup, EnvSMTPTLS)
	if !ok {
		return SMTPStartTLS, nil
	}
	switch encryption := SMTPTLS(raw); encryption {
	case SMTPStartTLS, SMTPImplicitTLS, SMTPNoTLS:
		return encryption, nil
	default:
		return "", fmt.Errorf("%s must be one of %s, %s, %s, got %q",
			EnvSMTPTLS, SMTPStartTLS, SMTPImplicitTLS, SMTPNoTLS, raw)
	}
}

func parseSMTPFrom(lookup LookupFunc) (mail.Address, error) {
	raw, ok := read(lookup, EnvSMTPFrom)
	if !ok {
		return mail.Address{}, fmt.Errorf("%s must be set", EnvSMTPFrom)
	}
	address, err := mail.ParseAddress(raw)
	if err != nil || strings.ContainsAny(raw, "\r\n") {
		return mail.Address{}, fmt.Errorf("%s must be an address such as AREA <no-reply@example.com>, got %q", EnvSMTPFrom, raw)
	}
	return *address, nil
}
