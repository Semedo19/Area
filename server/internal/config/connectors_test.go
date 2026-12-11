package config_test

import (
	"log/slog"
	"strings"
	"testing"

	"area/server/internal/config"
	"area/server/internal/secret"
)

// Tokens of the test environment, each one long enough. callerCanary is
// named so that a test can check that no error quotes a token.
const (
	callerCanary   = "token-canary-5f0e2c8d7b1a-do-not-print"
	schedulerToken = "scheduler-token-1111111111111111111111"
	workerToken    = "worker-token-22222222222222222222222222"
)

func withCallerTokens(vars map[string]string) map[string]string {
	all := withDB(map[string]string{
		"CONNECTORS_TOKEN_API":       callerCanary,
		"CONNECTORS_TOKEN_SCHEDULER": schedulerToken,
		"CONNECTORS_TOKEN_WORKER":    workerToken,
	})
	for key, value := range vars {
		all[key] = value
	}
	return all
}

func TestLoadConnectorsReadsTheCallerTokens(t *testing.T) {
	got, err := config.LoadConnectors(env(withCallerTokens(nil)))
	if err != nil {
		t.Fatalf("LoadConnectors: %v", err)
	}
	want := config.Connectors{
		Config: config.Config{
			Port: 8080, LogLevel: slog.LevelInfo, Database: testDB(5432), Outbound: outboundDefaults,
		},
		CallerTokens: config.CallerTokens{
			API: secret.New(callerCanary), Scheduler: secret.New(schedulerToken), Worker: secret.New(workerToken),
		},
	}
	if got != want {
		t.Fatalf("LoadConnectors() = %+v, want %+v", got, want)
	}
}

func TestLoadConnectorsInvalidEnvironment(t *testing.T) {
	short := strings.Repeat("x", 31)
	tests := []struct {
		name      string
		vars      map[string]string
		wantInErr []string
	}{
		{"a token is unset", map[string]string{"CONNECTORS_TOKEN_WORKER": ""}, []string{"CONNECTORS_TOKEN_WORKER must be set"}},
		{"a token is too short", map[string]string{"CONNECTORS_TOKEN_SCHEDULER": short}, []string{"CONNECTORS_TOKEN_SCHEDULER", "32"}},
		{
			name:      "two callers share a token",
			vars:      map[string]string{"CONNECTORS_TOKEN_WORKER": callerCanary},
			wantInErr: []string{"CONNECTORS_TOKEN_API and CONNECTORS_TOKEN_WORKER must differ"},
		},
		{
			name:      "shared and connectors variables are reported together",
			vars:      map[string]string{"DB_HOST": "", "CONNECTORS_TOKEN_API": ""},
			wantInErr: []string{"DB_HOST", "CONNECTORS_TOKEN_API"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.LoadConnectors(env(withCallerTokens(tt.vars)))

			if err == nil {
				t.Fatalf("LoadConnectors() = %+v, want an error", got)
			}
			for _, canary := range []string{callerCanary, leakCanary, short} {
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
