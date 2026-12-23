package config_test

import (
	"strings"
	"testing"

	"area/server/internal/config"
)

// smtpCanary is the SMTP password of the test environment. It must never
// appear in an error.
const smtpCanary = "smtp-password-51d2-do-not-print"

func TestLoadAPIReadsTheSMTPServer(t *testing.T) {
	got, err := config.LoadAPI(env(withConnectorsClient(map[string]string{
		"SMTP_PORT": "465", "SMTP_TLS": "implicit", "SMTP_USERNAME": "area", "SMTP_PASSWORD": smtpCanary,
		"SMTP_FROM": "no-reply@example.com",
	})))

	if err != nil {
		t.Fatalf("LoadAPI() error = %v", err)
	}
	s := got.SMTP
	if s.Host != "mail.example.com" || s.Port != 465 || s.TLS != config.SMTPImplicitTLS || s.Username != "area" ||
		s.Password.Reveal() != smtpCanary || s.From.Address != "no-reply@example.com" {
		t.Fatalf("LoadAPI().SMTP = %+v, want the values of the environment", s)
	}
}

func TestLoadAPIRefusesAnInvalidSMTPServer(t *testing.T) {
	for _, tt := range []struct {
		name string
		vars map[string]string
		want string
	}{
		{"no host", map[string]string{"SMTP_HOST": ""}, "SMTP_HOST must be set"},
		{"no sender", map[string]string{"SMTP_FROM": ""}, "SMTP_FROM must be set"},
		{"sender that is not an address", map[string]string{"SMTP_FROM": "AREA"}, "SMTP_FROM"},
		{"port out of range", map[string]string{"SMTP_PORT": "0"}, "SMTP_PORT"},
		{"unknown encryption", map[string]string{"SMTP_TLS": "ssl"}, "SMTP_TLS"},
		{"user without password", map[string]string{"SMTP_USERNAME": "area"}, "SMTP_PASSWORD"},
		{"password without user", map[string]string{"SMTP_PASSWORD": smtpCanary}, "SMTP_USERNAME"},
		{"password sent in clear", map[string]string{
			"SMTP_TLS": "none", "SMTP_USERNAME": "area", "SMTP_PASSWORD": smtpCanary,
		}, "in clear"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.LoadAPI(env(withConnectorsClient(tt.vars)))

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("LoadAPI() error = %v, want it to mention %q", err, tt.want)
			}
			if strings.Contains(err.Error(), smtpCanary) {
				t.Fatalf("LoadAPI() error holds the password: %v", err)
			}
		})
	}
}
