package config_test

import (
	"log/slog"
	"strings"
	"testing"

	"area/server/internal/config"
	"area/server/internal/secret"
)

// leakCanary is the database password of the test environment, named so
// that gosec does not take it for a real one. It must never appear
// in an error.
const leakCanary = "pw-7c1e9a-do-not-print"

// withDB adds the required database variables to vars, without overwriting
// the ones a test sets.
func withDB(vars map[string]string) map[string]string {
	all := map[string]string{
		"DB_HOST":     "db",
		"DB_NAME":     "area",
		"DB_USER":     "area_api",
		"DB_PASSWORD": leakCanary,
	}
	for key, value := range vars {
		all[key] = value
	}
	return all
}

// testDB is the database configuration read from withDB, with port as the
// database port.
func testDB(port int) config.Database {
	return config.Database{Host: "db", Port: port, Name: "area", User: "area_api", Password: secret.New(leakCanary)}
}

// env turns a map into a lookup function, so that tests never read the real
// environment.
func env(vars map[string]string) config.LookupFunc {
	return func(key string) (string, bool) {
		value, ok := vars[key]
		return value, ok
	}
}

func TestLoadValidEnvironment(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want config.Config
	}{
		{
			name: "defaults when only the database is set",
			vars: map[string]string{},
			want: config.Config{Port: 8080, LogLevel: slog.LevelInfo, Database: testDB(5432)},
		},
		{
			name: "empty values fall back to the defaults",
			vars: map[string]string{"PORT": "", "LOG_LEVEL": "", "DB_PORT": ""},
			want: config.Config{Port: 8080, LogLevel: slog.LevelInfo, Database: testDB(5432)},
		},
		{
			name: "values read from the environment",
			vars: map[string]string{"PORT": "9090", "LOG_LEVEL": "debug"},
			want: config.Config{Port: 9090, LogLevel: slog.LevelDebug, Database: testDB(5432)},
		},
		{
			name: "log level ignores case",
			vars: map[string]string{"LOG_LEVEL": "WARN"},
			want: config.Config{Port: 8080, LogLevel: slog.LevelWarn, Database: testDB(5432)},
		},
		{
			name: "lowest port",
			vars: map[string]string{"PORT": "1"},
			want: config.Config{Port: 1, LogLevel: slog.LevelInfo, Database: testDB(5432)},
		},
		{
			name: "database port read from the environment",
			vars: map[string]string{"DB_PORT": "6543"},
			want: config.Config{Port: 8080, LogLevel: slog.LevelInfo, Database: testDB(6543)},
		},
		{
			name: "highest port",
			vars: map[string]string{"PORT": "65535", "LOG_LEVEL": "error"},
			want: config.Config{Port: 65535, LogLevel: slog.LevelError, Database: testDB(5432)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.Load(env(withDB(tt.vars)))

			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			// No case sets an OUTBOUND_* variable: outbound_test.go covers them.
			tt.want.Outbound = outboundDefaults
			if got != tt.want {
				t.Fatalf("Load() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadInvalidEnvironment(t *testing.T) {
	tests := []struct {
		name      string
		vars      map[string]string
		wantInErr []string
	}{
		{"port is not a number", map[string]string{"PORT": "http"}, []string{"PORT", `"http"`}},
		{"port is zero", map[string]string{"PORT": "0"}, []string{"PORT"}},
		{"port is too high", map[string]string{"PORT": "65536"}, []string{"PORT"}},
		{"port is negative", map[string]string{"PORT": "-80"}, []string{"PORT"}},
		{"unknown log level", map[string]string{"LOG_LEVEL": "verbose"}, []string{"LOG_LEVEL", `"verbose"`}},
		{"database host is missing", map[string]string{"DB_HOST": ""}, []string{"DB_HOST"}},
		{"database name is missing", map[string]string{"DB_NAME": ""}, []string{"DB_NAME"}},
		{"database role is missing", map[string]string{"DB_USER": ""}, []string{"DB_USER"}},
		{"database password is missing", map[string]string{"DB_PASSWORD": ""}, []string{"DB_PASSWORD"}},
		{"database port is not a number", map[string]string{"DB_PORT": "pg"}, []string{"DB_PORT", `"pg"`}},
		{
			name:      "every invalid variable is reported",
			vars:      map[string]string{"PORT": "x", "LOG_LEVEL": "y", "DB_HOST": "", "DB_PORT": "z"},
			wantInErr: []string{"PORT", "LOG_LEVEL", "DB_HOST", "DB_PORT"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.Load(env(withDB(tt.vars)))

			if err == nil {
				t.Fatalf("Load() = %+v, want an error", got)
			}
			if strings.Contains(err.Error(), leakCanary) {
				t.Errorf("error %q contains the database password", err)
			}
			for _, want := range tt.wantInErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %s", err, want)
				}
			}
		})
	}
}
