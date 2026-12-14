package config_test

import (
	"strings"
	"testing"
	"time"

	"area/server/internal/config"
	"area/server/internal/secret"
)

func TestLoadSchedulerReadsItsSettings(t *testing.T) {
	tests := []struct {
		name                        string
		vars                        map[string]string
		interval, margin, retention time.Duration
	}{
		{"defaults of ADR 0010", map[string]string{"SCHEDULER_INTERVAL": "1m"}, time.Minute, time.Minute, 30 * 24 * time.Hour},
		{"every value set", map[string]string{
			"SCHEDULER_INTERVAL": "30s", "SCHEDULER_POLL_MARGIN": "2m", "OCCURRENCE_RETENTION": "168h",
		}, 30 * time.Second, 2 * time.Minute, 168 * time.Hour},
		{"no margin", map[string]string{"SCHEDULER_INTERVAL": "1s", "SCHEDULER_POLL_MARGIN": "0s"}, time.Second, 0, 30 * 24 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.LoadScheduler(env(withConnectorsClient(tt.vars)))
			if err != nil {
				t.Fatalf("LoadScheduler: %v", err)
			}
			if got.Interval != tt.interval || got.PollMargin != tt.margin || got.Retention != tt.retention {
				t.Fatalf("got interval %s, margin %s, retention %s; want %s, %s, %s",
					got.Interval, got.PollMargin, got.Retention, tt.interval, tt.margin, tt.retention)
			}
			if got.Database != testDB(5432) {
				t.Fatalf("database settings not read: %+v", got.Database)
			}
			wantClient := config.ConnectorsClient{URL: "http://connectors:8080/internal", Token: secret.New(callerCanary)}
			if got.Connectors != wantClient {
				t.Fatalf("connectors client not read: %+v", got.Connectors)
			}
		})
	}
}

func TestLoadSchedulerInvalidEnvironment(t *testing.T) {
	tests := []struct {
		name      string
		vars      map[string]string
		wantInErr []string
	}{
		{"interval is unset", map[string]string{}, []string{"SCHEDULER_INTERVAL must be set"}},
		{"interval is not a duration", map[string]string{"SCHEDULER_INTERVAL": "60"}, []string{"SCHEDULER_INTERVAL", `"60"`}},
		{"interval is too short", map[string]string{"SCHEDULER_INTERVAL": "500ms"}, []string{"SCHEDULER_INTERVAL"}},
		{"interval is too long", map[string]string{"SCHEDULER_INTERVAL": "25h"}, []string{"SCHEDULER_INTERVAL"}},
		{"margin is negative", map[string]string{"SCHEDULER_INTERVAL": "1m", "SCHEDULER_POLL_MARGIN": "-1s"}, []string{"SCHEDULER_POLL_MARGIN"}},
		{"margin is too long", map[string]string{"SCHEDULER_INTERVAL": "1m", "SCHEDULER_POLL_MARGIN": "2h"}, []string{"SCHEDULER_POLL_MARGIN"}},
		{"retention is too short", map[string]string{"SCHEDULER_INTERVAL": "1m", "OCCURRENCE_RETENTION": "30m"}, []string{"OCCURRENCE_RETENTION"}},
		{"retention is in days", map[string]string{"SCHEDULER_INTERVAL": "1m", "OCCURRENCE_RETENTION": "30d"}, []string{"OCCURRENCE_RETENTION", `"30d"`}},
		{
			name:      "shared and scheduler variables are reported together",
			vars:      map[string]string{"DB_HOST": "", "OCCURRENCE_RETENTION": "x"},
			wantInErr: []string{"DB_HOST", "SCHEDULER_INTERVAL", "OCCURRENCE_RETENTION"},
		},
		// The scheduler reaches the connectors to poll the Actions (#230).
		{"connectors URL is unset", map[string]string{"SCHEDULER_INTERVAL": "1m", "CONNECTORS_URL": ""}, []string{"CONNECTORS_URL must be set"}},
		{"connectors token is too short", map[string]string{"SCHEDULER_INTERVAL": "1m", "CONNECTORS_TOKEN": "short"}, []string{"CONNECTORS_TOKEN", "32"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.LoadScheduler(env(withConnectorsClient(tt.vars)))
			if err == nil {
				t.Fatalf("LoadScheduler() = %+v, want an error", got)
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
