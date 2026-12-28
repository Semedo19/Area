package main

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"area/server/internal/connectors"
	"area/server/internal/logging"
)

// The exit code tells whether the previous key can be withdrawn: only when
// nothing needs it any more.
func TestReportRotationExitsWithZeroOnlyWhenThePreviousKeyIsUseless(t *testing.T) {
	cases := map[string]struct {
		done connectors.Rotation
		err  error
		code int
		logs []string
	}{
		"complete": {
			done: connectors.Rotation{Resealed: 3},
			logs: []string{"key rotation complete", `"resealed":3`, `"remaining":0`},
		},
		"nothing to do": {logs: []string{"key rotation complete", `"resealed":0`}},
		"altered tokens": {
			done: connectors.Rotation{Resealed: 2, Altered: 1},
			logs: []string{"altered tokens erased", "key rotation complete", `"altered":1`},
		},
		"tokens of another key": {
			done: connectors.Rotation{Resealed: 2, Remaining: 1, RemainingKeys: "0a1b2c3d"}, code: 1,
			logs: []string{"key rotation incomplete", `"remaining":1`, `"remaining_key_ids":"0a1b2c3d"`},
		},
		"stopped": {
			done: connectors.Rotation{Resealed: 1}, err: errors.New("connection lost"), code: 1,
			logs: []string{"key rotation stopped", `"resealed":1`, "connection lost"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer

			code := reportRotation(tc.done, tc.err, logging.New(&out, slog.LevelInfo))

			if code != tc.code {
				t.Errorf("exit code %d, want %d", code, tc.code)
			}
			for _, want := range tc.logs {
				if !strings.Contains(out.String(), want) {
					t.Errorf("logs %s\ndo not hold %s", out.String(), want)
				}
			}
			if tc.code != 0 && strings.Contains(out.String(), "can be withdrawn") {
				t.Errorf("logs %s\nsay that the previous key can be withdrawn", out.String())
			}
		})
	}
}

// A mistyped command neither rotates nor starts the service.
func TestCommandRefusesUnknownArguments(t *testing.T) {
	for _, args := range [][]string{{"rotate"}, {"rotate-token-key", "now"}, {""}} {
		if code := command(args); code != exitUsage {
			t.Errorf("command(%q) = %d, want %d", args, code, exitUsage)
		}
	}
}
