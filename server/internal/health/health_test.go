package health_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"area/server/internal/health"
)

// quiet drops the logs of the checks that do not test them.
var quiet = slog.New(slog.DiscardHandler)

func ok(context.Context) error { return nil }

func failing(err error) health.Probe {
	return func(context.Context) error { return err }
}

// stuck answers long after its context is done, as a probe that ignores it
// would, but ends: no goroutine outlives the tests.
func stuck(ctx context.Context) error {
	<-ctx.Done()
	time.Sleep(2 * health.CheckTimeout)
	return nil
}

func TestRunReportsEveryDependencyInTheOrderOfTheChecks(t *testing.T) {
	checker := health.NewChecker(quiet,
		health.Check{Name: health.Database, Required: true, Probe: ok},
		health.Check{Name: health.Connectors, Required: true, Probe: ok},
		health.Check{Name: health.Hooks, Required: true, Probe: ok},
		health.Check{Name: health.OIDC},
	)

	results, healthy := checker.Run(t.Context())

	if !healthy {
		t.Fatal("healthy = false, want true when every required dependency is fine")
	}
	want := []struct {
		name  health.Name
		state health.State
	}{
		{health.Database, health.StateOK},
		{health.Connectors, health.StateOK},
		{health.Hooks, health.StateOK},
		{health.OIDC, health.StateNotConfigured},
	}
	if len(results) != len(want) {
		t.Fatalf("got %d results, want %d", len(results), len(want))
	}
	for i, w := range want {
		if results[i].Name != w.name || results[i].State != w.state || results[i].Failure != "" {
			t.Errorf("results[%d] = %+v, want %s %s without failure", i, results[i], w.name, w.state)
		}
	}
	if results[3].Required {
		t.Error("oidc not configured is required, want not required")
	}
}

func TestRunGivesTheFailureCodeOfEachError(t *testing.T) {
	tests := []struct {
		name  string
		probe health.Probe
		want  health.Failure
	}{
		{"database stopped", failing(errors.New("dial tcp 172.18.0.2:5432: connect: connection refused")), health.FailureUnreachable},
		{"no worker", failing(health.ErrNoWorker), health.FailureNoWorker},
		{"wrapped no worker", failing(errors.Join(errors.New("hooks"), health.ErrNoWorker)), health.FailureNoWorker},
		{"no answer", stuck, health.FailureTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checker := health.NewChecker(quiet, health.Check{Name: health.Database, Required: true, Probe: tt.probe})

			results, healthy := checker.Run(t.Context())

			if healthy {
				t.Fatal("healthy = true, want false when a required dependency fails")
			}
			got := results[0]
			if got.State != health.StateFailing || got.Failure != tt.want || got.Err == nil {
				t.Fatalf("result = %+v, want failing with %s and its cause", got, tt.want)
			}
		})
	}
}

func TestRunIgnoresTheFailureOfADependencyThatIsNotRequired(t *testing.T) {
	checker := health.NewChecker(quiet,
		health.Check{Name: health.Database, Required: true, Probe: ok},
		health.Check{Name: health.OIDC, Probe: failing(errors.New("down"))},
	)

	results, healthy := checker.Run(t.Context())

	if !healthy || results[1].State != health.StateFailing {
		t.Fatalf("healthy = %t, oidc = %+v, want healthy with oidc failing", healthy, results[1])
	}
}

// SYS-HEALTH: the answer comes in less than a second, even when every
// dependency hangs. The checks run in parallel, each within CheckTimeout.
func TestRunIsBoundedWhenEveryDependencyHangs(t *testing.T) {
	checker := health.NewChecker(quiet,
		health.Check{Name: health.Database, Required: true, Probe: stuck},
		health.Check{Name: health.Connectors, Required: true, Probe: stuck},
		health.Check{Name: health.Hooks, Required: true, Probe: stuck},
		health.Check{Name: health.OIDC, Required: true, Probe: stuck},
	)

	start := time.Now()
	results, healthy := checker.Run(t.Context())
	elapsed := time.Since(start)

	if healthy {
		t.Fatal("healthy = true, want false")
	}
	if elapsed >= 2*health.CheckTimeout {
		t.Fatalf("Run took %v, want about %v: the checks did not run in parallel", elapsed, health.CheckTimeout)
	}
	for _, result := range results {
		if result.Failure != health.FailureTimeout || result.Duration < health.CheckTimeout {
			t.Errorf("%s = %+v, want a timeout after %v", result.Name, result, health.CheckTimeout)
		}
	}
}

// counting is a probe that counts its calls.
type counting struct{ calls atomic.Int32 }

func (c *counting) probe(context.Context) error { c.calls.Add(1); return nil }

// ADR 0026: a flood of anonymous calls costs at most one round of checks
// every CacheFor.
func TestRunKeepsTheResultForCacheFor(t *testing.T) {
	probe := &counting{}
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	checker := health.NewChecker(quiet, health.Check{Name: health.Database, Required: true, Probe: probe.probe})
	checker.SetClock(func() time.Time { return now })

	checker.Run(t.Context())
	now = now.Add(health.CacheFor - time.Millisecond)
	checker.Run(t.Context())
	if got := probe.calls.Load(); got != 1 {
		t.Fatalf("probe called %d times within CacheFor, want 1", got)
	}

	now = now.Add(time.Millisecond)
	checker.Run(t.Context())
	if got := probe.calls.Load(); got != 2 {
		t.Fatalf("probe called %d times after CacheFor, want 2", got)
	}
}

func TestConcurrentRunsShareOneRoundOfChecks(t *testing.T) {
	probe := &counting{}
	slow := func(ctx context.Context) error { time.Sleep(50 * time.Millisecond); return probe.probe(ctx) }
	checker := health.NewChecker(quiet, health.Check{Name: health.Database, Required: true, Probe: slow})

	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() { defer wg.Done(); checker.Run(t.Context()) }()
	}
	wg.Wait()

	if got := probe.calls.Load(); got != 1 {
		t.Fatalf("probe called %d times by 10 concurrent calls, want 1", got)
	}
}

// A caller that hangs up does not leave a timeout in the result that the
// next callers receive.
func TestRunChecksWithoutTheCancellationOfTheCaller(t *testing.T) {
	slowOK := func(context.Context) error { time.Sleep(20 * time.Millisecond); return nil }
	checker := health.NewChecker(quiet, health.Check{Name: health.Database, Required: true, Probe: slowOK})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	results, healthy := checker.Run(ctx)

	if !healthy || results[0].State != health.StateOK {
		t.Fatalf("result = %+v, want ok even though the caller left", results[0])
	}
}

func TestRunGivesEachCallerItsOwnCopyOfTheResults(t *testing.T) {
	checker := health.NewChecker(quiet, health.Check{Name: health.Database, Required: true, Probe: ok})

	first, _ := checker.Run(t.Context())
	first[0].State = health.StateFailing
	second, _ := checker.Run(t.Context())

	if second[0].State != health.StateOK {
		t.Fatal("a caller changed the result kept for the others")
	}
}

// logLines returns the log lines written to buf, one JSON object each.
func logLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for _, raw := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		if len(raw) == 0 {
			continue
		}
		var line map[string]any
		if err := json.Unmarshal(raw, &line); err != nil {
			t.Fatalf("log line %q: %v", raw, err)
		}
		lines = append(lines, line)
	}
	return lines
}

// ADR 0026: the cause of a failure is logged when the state of a dependency
// changes, not at each round of checks: a stopped database writes one line
// when it fails and one when it is back.
func TestRunLogsOnlyWhenTheStateOfADependencyChanges(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	down := true
	probe := func(context.Context) error {
		if down {
			return errors.New("connection refused")
		}
		return nil
	}
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	checker := health.NewChecker(logger, health.Check{Name: health.Database, Required: true, Probe: probe})
	checker.SetClock(func() time.Time { return now })

	for range 3 {
		checker.Run(t.Context())
		now = now.Add(health.CacheFor)
	}
	lines := logLines(t, &buf)
	if len(lines) != 1 || lines[0]["level"] != "WARN" || lines[0]["dependency"] != "database" || lines[0]["error"] != "connection refused" {
		t.Fatalf("logs after three failing rounds = %v, want one warning with the cause", lines)
	}

	down = false
	checker.Run(t.Context())
	now = now.Add(health.CacheFor)
	checker.Run(t.Context())
	lines = logLines(t, &buf)
	if len(lines) != 2 || lines[1]["level"] != "INFO" || lines[1]["dependency"] != "database" {
		t.Fatalf("logs after the recovery = %v, want one more line, at info", lines)
	}
}

func TestRunLogsNothingWhileEveryDependencyIsFine(t *testing.T) {
	var buf bytes.Buffer
	checker := health.NewChecker(slog.New(slog.NewJSONHandler(&buf, nil)), health.Check{Name: health.Database, Required: true, Probe: ok})

	checker.Run(t.Context())

	if buf.Len() != 0 {
		t.Fatalf("logs = %s, want none", buf.String())
	}
}
