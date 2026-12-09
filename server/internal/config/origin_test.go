package config_test

import (
	"strings"
	"testing"

	"area/server/internal/config"
)

func TestLoadReadsTheWebOrigin(t *testing.T) {
	tests := map[string]struct {
		value string
		want  string
	}{
		"unset, no web origin":        {"", ""},
		"local web client":            {"http://localhost:4200", "http://localhost:4200"},
		"https without port":          {"https://area.example.com", "https://area.example.com"},
		"lowered as browsers send it": {"HTTPS://Area.Example.com", "https://area.example.com"},
		"default https port dropped":  {"https://area.example.com:443", "https://area.example.com"},
		"default http port dropped":   {"http://localhost:80", "http://localhost"},
		"other port kept":             {"https://area.example.com:8443", "https://area.example.com:8443"},
		"IPv6 keeps its brackets":     {"http://[::1]:80", "http://[::1]"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			cfg, err := config.Load(env(withDB(map[string]string{"WEB_ORIGIN": tc.value})))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.WebOrigin != tc.want {
				t.Fatalf("WebOrigin = %q, want %q", cfg.WebOrigin, tc.want)
			}
		})
	}
}

func TestLoadRejectsAWebOriginThatIsNotAnOrigin(t *testing.T) {
	for _, value := range []string{
		"localhost:4200",                // no scheme
		"ftp://area.example.com",        // not a web scheme
		"https://",                      // no host
		"https://area.example.com/",     // trailing slash: never in an Origin header
		"https://area.example.com/app",  // path
		"https://area.example.com?x=1",  // query
		"https://user@area.example.com", // user
	} {
		t.Run(value, func(t *testing.T) {
			_, err := config.Load(env(withDB(map[string]string{"WEB_ORIGIN": value})))
			if err == nil {
				t.Fatalf("Load accepted WEB_ORIGIN=%q", value)
			}
			if !strings.Contains(err.Error(), "WEB_ORIGIN") {
				t.Fatalf("the error does not name the variable: %v", err)
			}
		})
	}
}
