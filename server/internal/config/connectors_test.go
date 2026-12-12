package config_test

import (
	"fmt"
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

// botCanary is the token of the Discord bot in the tests: no error and no
// printed configuration may quote it.
const botCanary = "bot-token-canary"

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

func TestLoadConnectorsReadsTheBotToken(t *testing.T) {
	got, err := config.LoadConnectors(env(withCallerTokens(map[string]string{config.EnvDiscordBotToken: botCanary})))

	if err != nil {
		t.Fatalf("LoadConnectors: %v", err)
	}
	if got.DiscordBotToken.Reveal() != botCanary || !got.DiscordConfigured() {
		t.Error("the bot token was not read")
	}
	want := config.Config{Port: 8080, LogLevel: slog.LevelInfo, Database: testDB(5432), Outbound: outboundDefaults}
	if got.Config != want {
		t.Errorf("shared settings = %+v, want %+v", got.Config, want)
	}
	if printed := fmt.Sprintf("%v %+v %#v", got, got, got); strings.Contains(printed, botCanary) {
		t.Errorf("the printed configuration shows the bot token: %s", printed)
	}
}

// A token pasted with its scheme or a line break is read as the bare token:
// the bot client adds "Bot " itself.
func TestLoadConnectorsCleansTheBotToken(t *testing.T) {
	for name, raw := range map[string]string{
		"line break":     botCanary + "\n",
		"spaces":         "  " + botCanary + " ",
		"scheme":         "Bot " + botCanary,
		"lower scheme":   "bot " + botCanary,
		"scheme, spaces": " Bot  " + botCanary + "\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			got, err := config.LoadConnectors(env(withCallerTokens(map[string]string{config.EnvDiscordBotToken: raw})))
			if err != nil {
				t.Fatalf("LoadConnectors: %v", err)
			}
			if got.DiscordBotToken.Reveal() != botCanary {
				t.Error("the bot token was not cleaned")
			}
		})
	}
}

// Without a bot, the service still starts: only the Discord nodes fail.
func TestLoadConnectorsWithoutTheBotToken(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"unset": {},
		"empty": {config.EnvDiscordBotToken: ""},
		"blank": {config.EnvDiscordBotToken: " \n"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := config.LoadConnectors(env(withCallerTokens(vars)))
			if err != nil {
				t.Fatalf("LoadConnectors: %v", err)
			}
			if got.DiscordConfigured() {
				t.Error("DiscordConfigured() = true, want false")
			}
		})
	}
}

func TestLoadConnectorsReportsTheSharedVariables(t *testing.T) {
	got, err := config.LoadConnectors(env(withCallerTokens(map[string]string{"DB_HOST": "", config.EnvDiscordBotToken: botCanary})))

	if err == nil {
		t.Fatalf("LoadConnectors() = %+v, want an error", got)
	}
	if !strings.Contains(err.Error(), "DB_HOST") {
		t.Errorf("error %q does not mention DB_HOST", err)
	}
	if strings.Contains(err.Error(), leakCanary) || strings.Contains(err.Error(), botCanary) {
		t.Errorf("error %q contains a secret", err)
	}
}
