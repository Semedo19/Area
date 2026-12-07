// Package logging builds the logger shared by every service: one JSON object
// per line, with sensitive attributes masked before they are written.
package logging

import (
	"io"
	"log/slog"
	"slices"
	"strings"

	"area/server/internal/secret"
)

// sensitiveKeyParts lists the fragments that mark an attribute key, or the
// name of an enclosing group, as sensitive. Matching ignores case, so
// "Authorization", "access_token" and "DB_PASSWORD" are all masked.
var sensitiveKeyParts = []string{
	"password",
	"passwd",
	"passphrase",
	"secret",
	"token",
	"authorization",
	"bearer",
	"cookie",
	"session",
	"jwt",
	"api_key",
	"apikey",
	"private_key",
	"credential",
	"signature",
	"dsn",
	"database_url",
	"connection_string",
}

// sensitiveKeys lists short keys masked only on an exact match, because as
// fragments they would mask too much ("code" in "status_code").
var sensitiveKeys = []string{
	"code", // OAuth2 authorization code
	"key",
}

// New returns a logger that writes JSON lines to out, from level upwards.
//
// Two safeguards keep secrets out of the output: a secret.Value is always
// written as secret.Redacted, and any attribute whose key or group name looks
// sensitive is masked whatever its type. The second one catches a secret
// logged as a plain string by mistake.
//
// Neither reads the message, the text of an error, or the keys of a map or
// struct logged as one attribute: a secret there is written as is. Variable
// data goes in attributes, and secrets are never put in messages or errors
// (ADR 0015).
func New(out io.Writer, level slog.Leveler) *slog.Logger {
	return slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: maskSensitiveAttr,
	}))
}

// maskSensitiveAttr is called by the handler on every attribute, after
// slog.LogValuer values are resolved.
func maskSensitiveAttr(groups []string, attr slog.Attr) slog.Attr {
	if isSensitive(attr.Key) || slices.ContainsFunc(groups, isSensitive) {
		return slog.String(attr.Key, secret.Redacted)
	}
	return attr
}

func isSensitive(key string) bool {
	lowered := strings.ToLower(key)
	if slices.Contains(sensitiveKeys, lowered) {
		return true
	}
	for _, part := range sensitiveKeyParts {
		if strings.Contains(lowered, part) {
			return true
		}
	}
	return false
}
