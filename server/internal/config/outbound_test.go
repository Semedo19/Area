package config_test

import (
	"strings"
	"testing"
	"time"

	"area/server/internal/config"
	"area/server/internal/outbound"
)

// outboundDefaults are the timeouts when no OUTBOUND_* variable is set.
var outboundDefaults = outbound.Timeouts{Connect: 5 * time.Second, Header: 10 * time.Second, Total: 15 * time.Second}

func TestLoadOutboundValidEnvironment(t *testing.T) {
	defaults := outboundDefaults
	tests := []struct {
		name string
		vars map[string]string
		want outbound.Timeouts
	}{
		{"defaults when nothing is set", map[string]string{}, defaults},
		{
			name: "empty values fall back to the defaults",
			vars: map[string]string{"OUTBOUND_CONNECT_TIMEOUT": "", "OUTBOUND_HEADER_TIMEOUT": "", "OUTBOUND_TIMEOUT": ""},
			want: defaults,
		},
		{
			name: "values read from the environment",
			vars: map[string]string{"OUTBOUND_CONNECT_TIMEOUT": "2s", "OUTBOUND_HEADER_TIMEOUT": "1500ms", "OUTBOUND_TIMEOUT": "12s"},
			want: outbound.Timeouts{Connect: 2 * time.Second, Header: 1500 * time.Millisecond, Total: 12 * time.Second},
		},
		{
			name: "every value equal to the total",
			vars: map[string]string{"OUTBOUND_CONNECT_TIMEOUT": "15s", "OUTBOUND_HEADER_TIMEOUT": "15s", "OUTBOUND_TIMEOUT": "15s"},
			want: outbound.Timeouts{Connect: 15 * time.Second, Header: 15 * time.Second, Total: 15 * time.Second},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.Load(env(withDB(tt.vars)))

			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if got.Outbound != tt.want {
				t.Fatalf("Load().Outbound = %+v, want %+v", got.Outbound, tt.want)
			}
		})
	}
}

func TestLoadOutboundInvalidEnvironment(t *testing.T) {
	tests := []struct {
		name      string
		vars      map[string]string
		wantInErr []string
	}{
		{"not a duration", map[string]string{"OUTBOUND_TIMEOUT": "15"}, []string{"OUTBOUND_TIMEOUT", `"15"`}},
		{"zero", map[string]string{"OUTBOUND_HEADER_TIMEOUT": "0s"}, []string{"OUTBOUND_HEADER_TIMEOUT"}},
		{"negative", map[string]string{"OUTBOUND_CONNECT_TIMEOUT": "-1s"}, []string{"OUTBOUND_CONNECT_TIMEOUT"}},
		{"above the write timeout of our server", map[string]string{"OUTBOUND_TIMEOUT": "16s"}, []string{"OUTBOUND_TIMEOUT", "15s"}},
		{
			name:      "header above the total",
			vars:      map[string]string{"OUTBOUND_HEADER_TIMEOUT": "12s", "OUTBOUND_TIMEOUT": "10s"},
			wantInErr: []string{"OUTBOUND_HEADER_TIMEOUT", "OUTBOUND_TIMEOUT"},
		},
		{
			name:      "connect above the total",
			vars:      map[string]string{"OUTBOUND_CONNECT_TIMEOUT": "4s", "OUTBOUND_HEADER_TIMEOUT": "1s", "OUTBOUND_TIMEOUT": "2s"},
			wantInErr: []string{"OUTBOUND_CONNECT_TIMEOUT"},
		},
		{
			name:      "every invalid variable is reported",
			vars:      map[string]string{"OUTBOUND_CONNECT_TIMEOUT": "x", "OUTBOUND_HEADER_TIMEOUT": "y", "OUTBOUND_TIMEOUT": "z"},
			wantInErr: []string{"OUTBOUND_CONNECT_TIMEOUT", "OUTBOUND_HEADER_TIMEOUT", "OUTBOUND_TIMEOUT"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.Load(env(withDB(tt.vars)))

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
