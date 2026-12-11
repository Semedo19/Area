package config_test

import (
	"log/slog"
	"strings"
	"testing"

	"area/server/internal/config"
	"area/server/internal/secret"
)

func TestLoadWorkerReadsItsCapacity(t *testing.T) {
	tests := []struct {
		raw  string
		want int
	}{
		{"1", 1},
		{"10", 10},
		{"10000", 10000},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			got, err := config.LoadWorker(env(withConnectorsClient(map[string]string{"WORKER_MAX_RUNS": tt.raw})))
			if err != nil {
				t.Fatalf("LoadWorker: %v", err)
			}
			want := config.Worker{
				Config: config.Config{
					Port: 8080, LogLevel: slog.LevelInfo, Database: testDB(5432),
					// The shared settings, outbound timeouts included, come
					// from the same code as Load.
					Outbound: outboundDefaults,
				},
				MaxRuns:    tt.want,
				Connectors: config.ConnectorsClient{URL: "http://connectors:8080/internal", Token: secret.New(callerCanary)},
			}
			if got != want {
				t.Fatalf("LoadWorker() = %+v, want %+v", got, want)
			}
		})
	}
}

func TestLoadWorkerInvalidEnvironment(t *testing.T) {
	tests := []struct {
		name      string
		vars      map[string]string
		wantInErr []string
	}{
		{"capacity is unset", map[string]string{}, []string{"WORKER_MAX_RUNS must be set"}},
		{"capacity is empty", map[string]string{"WORKER_MAX_RUNS": ""}, []string{"WORKER_MAX_RUNS must be set"}},
		{"capacity is not a number", map[string]string{"WORKER_MAX_RUNS": "many"}, []string{"WORKER_MAX_RUNS", `"many"`}},
		{"capacity is zero", map[string]string{"WORKER_MAX_RUNS": "0"}, []string{"WORKER_MAX_RUNS", `"0"`}},
		{"capacity is negative", map[string]string{"WORKER_MAX_RUNS": "-1"}, []string{"WORKER_MAX_RUNS"}},
		{"capacity is above the limit of River", map[string]string{"WORKER_MAX_RUNS": "10001"}, []string{"WORKER_MAX_RUNS", "10000"}},
		{
			name:      "shared and worker variables are reported together",
			vars:      map[string]string{"DB_HOST": "", "WORKER_MAX_RUNS": "x"},
			wantInErr: []string{"DB_HOST", "WORKER_MAX_RUNS"},
		},
		// The worker reaches the connectors to execute the REActions (#48).
		{"connectors URL is unset", map[string]string{"WORKER_MAX_RUNS": "1", "CONNECTORS_URL": ""}, []string{"CONNECTORS_URL must be set"}},
		{"connectors token is too short", map[string]string{"WORKER_MAX_RUNS": "1", "CONNECTORS_TOKEN": "short"}, []string{"CONNECTORS_TOKEN", "32"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.LoadWorker(env(withConnectorsClient(tt.vars)))

			if err == nil {
				t.Fatalf("LoadWorker() = %+v, want an error", got)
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

// The API does not read WORKER_MAX_RUNS: only the worker needs it.
func TestLoadIgnoresTheWorkerCapacity(t *testing.T) {
	if _, err := config.Load(env(withDB(map[string]string{}))); err != nil {
		t.Fatalf("Load without WORKER_MAX_RUNS: %v", err)
	}
}
