package logging_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"area/server/internal/logging"
	"area/server/internal/secret"
)

const sensitive = "hunter2-do-not-print"

// decodeLines parses every JSON line written by the logger.
func decodeLines(t *testing.T, out *bytes.Buffer) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for raw := range strings.SplitSeq(strings.TrimSpace(out.String()), "\n") {
		if raw == "" {
			continue
		}
		var line map[string]any
		if err := json.Unmarshal([]byte(raw), &line); err != nil {
			t.Fatalf("log line is not JSON: %q: %v", raw, err)
		}
		lines = append(lines, line)
	}
	return lines
}

func TestNewWritesOneJSONObjectPerLine(t *testing.T) {
	var out bytes.Buffer
	logger := logging.New(&out, slog.LevelInfo)

	logger.Info("server listening", "port", 8080)

	lines := decodeLines(t, &out)
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1: %s", len(lines), out.String())
	}
	line := lines[0]
	if line["msg"] != "server listening" || line["level"] != "INFO" || line["port"] != float64(8080) {
		t.Fatalf("unexpected line: %v", line)
	}
	if _, ok := line["time"]; !ok {
		t.Fatalf("line has no time: %v", line)
	}
}

func TestNewDropsRecordsBelowTheLevel(t *testing.T) {
	var out bytes.Buffer
	logger := logging.New(&out, slog.LevelWarn)

	logger.Info("dropped")
	logger.Warn("kept")

	lines := decodeLines(t, &out)
	if len(lines) != 1 || lines[0]["msg"] != "kept" {
		t.Fatalf("got %v, want only the warning", lines)
	}
}

func TestNewMasksSensitiveKeys(t *testing.T) {
	tests := []struct {
		name string
		log  func(*slog.Logger)
	}{
		{"password", func(l *slog.Logger) { l.Info("m", "password", sensitive) }},
		{"upper case", func(l *slog.Logger) { l.Info("m", "DB_PASSWORD", sensitive) }},
		{"token suffix", func(l *slog.Logger) { l.Info("m", "access_token", sensitive) }},
		{"authorization header", func(l *slog.Logger) { l.Info("m", "Authorization", "Bearer "+sensitive) }},
		{"cookie", func(l *slog.Logger) { l.Info("m", "Cookie", "session="+sensitive) }},
		{"client secret", func(l *slog.Logger) { l.Info("m", "client_secret", sensitive) }},
		{"api key", func(l *slog.Logger) { l.Info("m", "apiKey", sensitive) }},
		{"session id", func(l *slog.Logger) { l.Info("m", "session_id", sensitive) }},
		{"database url", func(l *slog.Logger) { l.Info("m", "DATABASE_URL", "postgres://u:"+sensitive+"@db/area") }},
		{"oauth code, exact key", func(l *slog.Logger) { l.Info("m", "code", sensitive) }},
		{"bare key, exact key", func(l *slog.Logger) { l.Info("m", "Key", sensitive) }},
		{"non-string value", func(l *slog.Logger) { l.Info("m", "token", []byte(sensitive)) }},
		{"inside a sensitive group", func(l *slog.Logger) {
			l.Info("m", slog.Group("token", "value", sensitive))
		}},
		{"logger With", func(l *slog.Logger) { l.With("refresh_token", sensitive).Info("m") }},
		{"logger WithGroup", func(l *slog.Logger) { l.WithGroup("credentials").Info("m", "value", sensitive) }},
		{"secret value under a harmless key", func(l *slog.Logger) { l.Info("m", "value", secret.New(sensitive)) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer

			tt.log(logging.New(&out, slog.LevelInfo))

			if strings.Contains(out.String(), sensitive) {
				t.Fatalf("log output leaks the secret: %s", out.String())
			}
			if !strings.Contains(out.String(), secret.Redacted) {
				t.Fatalf("log output %s does not show %q", out.String(), secret.Redacted)
			}
		})
	}
}

func TestNewKeepsOrdinaryKeys(t *testing.T) {
	var out bytes.Buffer
	logger := logging.New(&out, slog.LevelInfo)

	logger.Info("request served", "method", "GET", "route", "GET /workflows/{id}", "status", 200, "status_code", 200)

	line := decodeLines(t, &out)[0]
	if line["method"] != "GET" || line["route"] != "GET /workflows/{id}" || line["status"] != float64(200) ||
		line["status_code"] != float64(200) {
		t.Fatalf("ordinary attributes were altered: %v", line)
	}
}
