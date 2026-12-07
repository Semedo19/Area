package config_test

import (
	"log/slog"
	"strings"
	"testing"

	"area/server/internal/config"
)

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
			name: "defaults when nothing is set",
			vars: map[string]string{},
			want: config.Config{Port: 8080, LogLevel: slog.LevelInfo},
		},
		{
			name: "empty values fall back to the defaults",
			vars: map[string]string{"PORT": "", "LOG_LEVEL": ""},
			want: config.Config{Port: 8080, LogLevel: slog.LevelInfo},
		},
		{
			name: "values read from the environment",
			vars: map[string]string{"PORT": "9090", "LOG_LEVEL": "debug"},
			want: config.Config{Port: 9090, LogLevel: slog.LevelDebug},
		},
		{
			name: "log level ignores case",
			vars: map[string]string{"LOG_LEVEL": "WARN"},
			want: config.Config{Port: 8080, LogLevel: slog.LevelWarn},
		},
		{
			name: "lowest port",
			vars: map[string]string{"PORT": "1"},
			want: config.Config{Port: 1, LogLevel: slog.LevelInfo},
		},
		{
			name: "highest port",
			vars: map[string]string{"PORT": "65535", "LOG_LEVEL": "error"},
			want: config.Config{Port: 65535, LogLevel: slog.LevelError},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.Load(env(tt.vars))

			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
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
		{
			name:      "every invalid variable is reported",
			vars:      map[string]string{"PORT": "x", "LOG_LEVEL": "y"},
			wantInErr: []string{"PORT", "LOG_LEVEL"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.Load(env(tt.vars))

			if err == nil {
				t.Fatalf("Load() = %+v, want an error", got)
			}
			for _, want := range tt.wantInErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %s", err, want)
				}
			}
		})
	}
}
