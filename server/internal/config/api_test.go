package config_test

import (
	"log/slog"
	"net/mail"
	"reflect"
	"strings"
	"testing"

	"area/server/internal/config"
	"area/server/internal/secret"
)

func withConnectorsClient(vars map[string]string) map[string]string {
	all := withDB(map[string]string{
		"CONNECTORS_URL":   "http://connectors:8080/internal",
		"CONNECTORS_TOKEN": callerCanary,
		"API_PUBLIC_URL":   "http://localhost:8080/",
		"SMTP_HOST":        "mail.example.com",
		"SMTP_FROM":        "AREA <no-reply@example.com>",
	})
	for key, value := range vars {
		all[key] = value
	}
	return all
}

func TestLoadAPIReadsTheConnectorsClient(t *testing.T) {
	got, err := config.LoadAPI(env(withConnectorsClient(nil)))
	if err != nil {
		t.Fatalf("LoadAPI: %v", err)
	}
	want := config.API{
		Config: config.Config{
			Port: 8080, LogLevel: slog.LevelInfo, Database: testDB(5432), Outbound: outboundDefaults,
		},
		PublicURL:  "http://localhost:8080",
		Connectors: config.ConnectorsClient{URL: "http://connectors:8080/internal", Token: secret.New(callerCanary)},
		SMTP: config.SMTP{
			Host: "mail.example.com", Port: 587, TLS: config.SMTPStartTLS,
			From: mail.Address{Name: "AREA", Address: "no-reply@example.com"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadAPI() = %+v, want %+v", got, want)
	}
}

func TestLoadAPIInvalidEnvironment(t *testing.T) {
	tests := []struct {
		name      string
		vars      map[string]string
		wantInErr []string
	}{
		{"URL is unset", map[string]string{"CONNECTORS_URL": ""}, []string{"CONNECTORS_URL must be set"}},
		{"URL is relative", map[string]string{"CONNECTORS_URL": "/internal"}, []string{"CONNECTORS_URL"}},
		{"URL has another scheme", map[string]string{"CONNECTORS_URL": "ftp://connectors/internal"}, []string{"CONNECTORS_URL"}},
		{"URL has a query", map[string]string{"CONNECTORS_URL": "http://connectors:8080/internal?x=1"}, []string{"CONNECTORS_URL"}},
		{
			name:      "URL holds a password",
			vars:      map[string]string{"CONNECTORS_URL": "http://user:" + callerCanary + "@connectors:8080/internal"},
			wantInErr: []string{"CONNECTORS_URL"},
		},
		{"token is unset", map[string]string{"CONNECTORS_TOKEN": ""}, []string{"CONNECTORS_TOKEN must be set"}},
		{"public URL is unset", map[string]string{"API_PUBLIC_URL": ""}, []string{"API_PUBLIC_URL must be set"}},
		{"public URL has a path", map[string]string{"API_PUBLIC_URL": "http://localhost:8080/api"}, []string{"API_PUBLIC_URL"}},
		{"public URL is relative", map[string]string{"API_PUBLIC_URL": "localhost:8080"}, []string{"API_PUBLIC_URL"}},
		{"token is too short", map[string]string{"CONNECTORS_TOKEN": "short"}, []string{"CONNECTORS_TOKEN", "32"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.LoadAPI(env(withConnectorsClient(tt.vars)))

			if err == nil {
				t.Fatalf("LoadAPI() = %+v, want an error", got)
			}
			for _, canary := range []string{callerCanary, leakCanary} {
				if strings.Contains(err.Error(), canary) {
					t.Errorf("error %q quotes a secret", err)
				}
			}
			for _, want := range tt.wantInErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %s", err, want)
				}
			}
		})
	}
}

// The connectors service and the services that do not call them yet read
// no client settings.
func TestLoadIgnoresTheConnectorsClient(t *testing.T) {
	if _, err := config.Load(env(withDB(map[string]string{}))); err != nil {
		t.Fatalf("Load without CONNECTORS_URL: %v", err)
	}
}
