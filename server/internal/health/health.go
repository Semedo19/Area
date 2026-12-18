// Package health checks the dependencies of the API for GET /health
// (ADR 0026, SYS-HEALTH): one result per dependency, each check bounded in
// time, all of them in parallel.
package health

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// CheckTimeout bounds each check: with all of them in parallel, the answer
// comes well within the second that SYS-HEALTH allows, even when a dependency
// does not answer.
const CheckTimeout = 300 * time.Millisecond

// CacheFor is how long the result of a round of checks is kept (ADR 0026):
// a flood of anonymous calls costs at most one round of checks in that time.
const CacheFor = 2 * time.Second

// Name is a dependency of the API, as the contract names it.
type Name string

const (
	Database   Name = "database"
	Connectors Name = "connectors"
	Hooks      Name = "hooks"
	OIDC       Name = "oidc"
)

// State is the outcome of a check.
type State string

const (
	StateOK            State = "ok"
	StateFailing       State = "failing"
	StateNotConfigured State = "not_configured"
)

// Failure says why a check failed. It is a fixed code, never the text of an
// error: that text may hold an address or a database user.
type Failure string

const (
	// FailureUnreachable: the dependency could not be reached, or it answered
	// with an error. A token of the API that the connectors refuse is one of
	// these: the logs tell them apart.
	FailureUnreachable Failure = "unreachable"
	FailureTimeout     Failure = "timeout"
	FailureNoWorker    Failure = "no_worker"
)

// ErrNoWorker is the error of the hooks check when no worker runs.
var ErrNoWorker = errors.New("no worker holds a valid River leader lease")

// Probe checks one dependency. It returns nil when the dependency is fine.
//
// A probe must return soon after ctx is done. The Checker answers at the
// timeout either way, but nothing stops a probe that ignores its context: it
// would leave one more goroutine behind at each round.
type Probe func(ctx context.Context) error

// Check is a dependency and how to check it. A nil Probe means that the
// dependency is not configured yet: it is reported, never checked, and never
// fails the answer.
type Check struct {
	Name     Name
	Required bool
	Probe    Probe
}

// Result is the outcome of one check. Err is the cause of a failure, for the
// logs of the server only.
type Result struct {
	Name     Name
	State    State
	Required bool
	Duration time.Duration
	Failure  Failure
	Err      error
}

// Checker runs the checks of the API and keeps their result for CacheFor.
type Checker struct {
	checks  []Check
	timeout time.Duration
	now     func() time.Time
	logger  *slog.Logger

	// mu is held during a round of checks: callers that arrive meanwhile
	// wait for it, then share its result.
	mu      sync.Mutex
	last    []Result
	healthy bool
	at      time.Time
	// states is the last state of each dependency, to log its changes.
	states map[Name]State
}

// NewChecker returns a Checker that runs checks, in this order, each within
// CheckTimeout, and logs to logger when the state of a dependency changes.
func NewChecker(logger *slog.Logger, checks ...Check) *Checker {
	return &Checker{
		checks: append([]Check(nil), checks...), timeout: CheckTimeout, now: time.Now,
		logger: logger, states: map[Name]State{},
	}
}

// Run returns the result of every check, in the order of the checks, and
// whether every required dependency is fine. It runs the checks when the
// last result is older than CacheFor, otherwise it returns that result. Each
// caller gets its own copy.
func (c *Checker) Run(ctx context.Context) ([]Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil || c.now().Sub(c.at) >= CacheFor {
		// A caller that hangs up must not leave a timeout in the result
		// that the next callers receive.
		c.last, c.healthy = c.runAll(context.WithoutCancel(ctx))
		c.at = c.now()
		c.logChanges(ctx, c.last)
	}
	return append([]Result(nil), c.last...), c.healthy
}

// logChanges logs the dependencies whose state changed since the last round
// (ADR 0026): the cause of a failure when one starts failing, a line when one
// is back. A dependency that is fine from the start logs nothing. The logger
// filters the sensitive keys (ADR 0015).
func (c *Checker) logChanges(ctx context.Context, results []Result) {
	for _, result := range results {
		before, seen := c.states[result.Name]
		c.states[result.Name] = result.State
		switch {
		case result.State == StateFailing && before != StateFailing:
			c.logger.WarnContext(ctx, "health check failing",
				slog.String("dependency", string(result.Name)), slog.String("failure", string(result.Failure)),
				slog.Any("error", result.Err))
		case result.State == StateOK && seen && before == StateFailing:
			c.logger.InfoContext(ctx, "health check back", slog.String("dependency", string(result.Name)))
		}
	}
}

// runAll runs every check in parallel.
func (c *Checker) runAll(ctx context.Context) ([]Result, bool) {
	results := make([]Result, len(c.checks))
	var wg sync.WaitGroup
	for i, check := range c.checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = c.run(ctx, check)
		}()
	}
	wg.Wait()

	healthy := true
	for _, result := range results {
		if result.Required && result.State == StateFailing {
			healthy = false
		}
	}
	return results, healthy
}

// run runs one check. It returns at the timeout even when the probe ignores
// its context: the answer stays bounded whatever the dependency does.
func (c *Checker) run(ctx context.Context, check Check) Result {
	if check.Probe == nil {
		return Result{Name: check.Name, State: StateNotConfigured}
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	start := time.Now()
	done := make(chan error, 1)
	go func() { done <- check.Probe(ctx) }()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		err = ctx.Err()
	}
	result := Result{Name: check.Name, Required: check.Required, Duration: time.Since(start), State: StateOK}
	if err != nil {
		result.State, result.Failure, result.Err = StateFailing, failure(ctx, err), err
	}
	return result
}

// failure is the code of err.
func failure(ctx context.Context, err error) Failure {
	switch {
	case errors.Is(err, ErrNoWorker):
		return FailureNoWorker
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return FailureTimeout
	default:
		return FailureUnreachable
	}
}
