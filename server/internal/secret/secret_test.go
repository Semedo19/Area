package secret_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"area/server/internal/secret"
)

const sensitive = "hunter2-do-not-print"

func TestRevealReturnsTheValue(t *testing.T) {
	got := secret.New(sensitive).Reveal()

	if got != sensitive {
		t.Fatalf("Reveal() = %q, want %q", got, sensitive)
	}
}

func TestStringNeverReturnsTheValue(t *testing.T) {
	var stringer fmt.Stringer = secret.New(sensitive)

	if got := stringer.String(); got != secret.Redacted {
		t.Fatalf("String() = %q, want %q", got, secret.Redacted)
	}
}

func TestFmtNeverPrintsTheValue(t *testing.T) {
	value := secret.New(sensitive)
	holder := struct{ Password secret.Value }{Password: value}

	verbs := []string{"%v", "%+v", "%#v", "%s", "%q", "%d", "%x"}
	for _, verb := range verbs {
		for _, arg := range []any{value, &value, holder, &holder} {
			got := fmt.Sprintf(verb, arg)
			if strings.Contains(got, sensitive) {
				t.Errorf("fmt.Sprintf(%q, %T) = %q, leaks the secret", verb, arg, got)
			}
		}
	}
	if got := fmt.Sprint(value); got != secret.Redacted {
		t.Errorf("fmt.Sprint() = %q, want %q", got, secret.Redacted)
	}
}

func TestErrorWrappingNeverPrintsTheValue(t *testing.T) {
	err := fmt.Errorf("connect with password %v: %w", secret.New(sensitive), fmt.Errorf("refused"))

	if strings.Contains(err.Error(), sensitive) {
		t.Fatalf("error %q leaks the secret", err)
	}
}

func TestJSONNeverPrintsTheValue(t *testing.T) {
	holder := struct {
		Password secret.Value `json:"password"`
	}{Password: secret.New(sensitive)}

	got, err := json.Marshal(holder)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	want := `{"password":"[REDACTED]"}`
	if string(got) != want {
		t.Fatalf("json.Marshal() = %s, want %s", got, want)
	}
}

func TestSlogNeverPrintsTheValue(t *testing.T) {
	handlers := map[string]func(*bytes.Buffer) slog.Handler{
		"json": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
		"text": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
	}
	for name, newHandler := range handlers {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			logger := slog.New(newHandler(&out))

			logger.Info("connecting", "harmless_key", secret.New(sensitive))
			logger.Info("config", "cfg", struct{ Key secret.Value }{Key: secret.New(sensitive)})

			if strings.Contains(out.String(), sensitive) {
				t.Fatalf("log output leaks the secret: %s", out.String())
			}
			if !strings.Contains(out.String(), secret.Redacted) {
				t.Fatalf("log output %q does not show %q", out.String(), secret.Redacted)
			}
		})
	}
}
