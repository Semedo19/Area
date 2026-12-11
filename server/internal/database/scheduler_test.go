package database

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	areanode "area/server/internal/node"
	"area/server/internal/scheduler"
)

// These tests run scheduler.Cycle as area_scheduler, on workflows and
// subscriptions written by the migrator, with a fake Action (ADR 0010).

// defaultSettings are the timings of ADR 0010. Interval is unused by Cycle.
var defaultSettings = scheduler.Settings{Interval: time.Minute, PollMargin: time.Minute, Retention: 30 * 24 * time.Hour}

type schedulerEnv struct {
	t        *testing.T
	ctx      context.Context
	migrator *pgx.Conn
	pool     *pgxpool.Pool
}

func newSchedulerEnv(t *testing.T) *schedulerEnv {
	t.Helper()
	ctx, migratorConfig, migrator := migratedSchema(t)
	pool := rolePool(t, ctx, migrator, migratorConfig, envSchedulerURL, "area_scheduler")
	return &schedulerEnv{t: t, ctx: ctx, migrator: migrator, pool: pool}
}

// subscription links the test account to service.
func (e *schedulerEnv) subscription(service string) string {
	e.t.Helper()
	var id string
	err := e.migrator.QueryRow(e.ctx, "INSERT INTO subscription (user_id, service) VALUES ($1, $2) RETURNING id",
		ownerID, service).Scan(&id)
	if err != nil {
		e.t.Fatalf("subscribe to %s: %v", service, err)
	}
	return id
}

// workflow creates an active AREA: a new GitHub issue in repo, then a
// Discord message, activated at activatedAt with the given pause policy.
func (e *schedulerEnv) workflow(repo, policy string, activatedAt time.Time) string {
	e.t.Helper()
	id, err := insertWorkflow(e.ctx, e.migrator, []node{trigger(), reaction("node_1", "main", 1)})
	if err != nil {
		e.t.Fatal(err)
	}
	e.exec(`UPDATE workflow_node SET params = jsonb_build_object('repo', $2::text)
		WHERE workflow_id = $1 AND node_id = 'trigger'`, id, repo)
	e.exec("UPDATE workflow SET active = true, activated_at = $2, pause_policy = $3 WHERE id = $1", id, activatedAt, policy)
	return id
}

func (e *schedulerEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.migrator.Exec(e.ctx, sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *schedulerEnv) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.migrator.QueryRow(e.ctx, sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// cycle runs one cycle of a scheduler built with poll and settings.
func (e *schedulerEnv) cycle(poll scheduler.Poller, settings scheduler.Settings) {
	e.t.Helper()
	s, err := scheduler.New(e.pool, poll, settings, slog.New(slog.DiscardHandler))
	if err != nil {
		e.t.Fatalf("new scheduler: %v", err)
	}
	if err := s.Cycle(e.ctx); err != nil {
		e.t.Fatalf("cycle: %v", err)
	}
}

// fakeAction returns, to every poll of the repos it knows, the items at or
// after since, as a real Action does, and records the polls.
type fakeAction struct {
	mu    sync.Mutex
	items map[string][]areanode.Occurrence // by repo
	fail  map[string]bool                  // repos whose poll fails
	polls []poll
}

type poll struct {
	repo  string
	since time.Time
}

func (f *fakeAction) poll(_ context.Context, w scheduler.Watch, since time.Time) (areanode.PollResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	repo, _ := w.Params["repo"].(string)
	f.polls = append(f.polls, poll{repo, since})
	if f.fail[repo] {
		return areanode.PollResult{}, &areanode.Error{Code: areanode.CodeServiceUnavailable, Message: "down"}
	}
	var found []areanode.Occurrence
	for _, item := range f.items[repo] {
		if !item.At.Before(since) {
			found = append(found, item)
		}
	}
	return areanode.PollResult{Occurrences: found}, nil
}

func issue(id string, at time.Time) areanode.Occurrence {
	return areanode.Occurrence{ID: id, At: at, Outputs: areanode.Values{"title": "issue " + id}}
}

// TestSchedulerRunsAnItemSeenTwiceOnce is the criterion of #49: the same
// issue seen by two polls starts a single run, with a single job.
func TestSchedulerRunsAnItemSeenTwiceOnce(t *testing.T) {
	e := newSchedulerEnv(t)
	e.subscription("github")
	e.subscription("discord")
	workflow := e.workflow("a/b", "process", time.Now().Add(-time.Hour))
	// Within the margin: the second poll reads it again.
	action := &fakeAction{items: map[string][]areanode.Occurrence{"a/b": {issue("42", time.Now().Add(-30*time.Second))}}}

	e.cycle(action.poll, defaultSettings)
	e.cycle(action.poll, defaultSettings)

	if n := e.count("SELECT count(*) FROM watch"); n != 1 {
		t.Fatalf("%d watches, want 1", n)
	}
	if n := e.count("SELECT count(*) FROM occurrence WHERE external_id = '42'"); n != 1 {
		t.Fatalf("%d occurrences, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM run WHERE workflow_id = $1 AND status = 'queued'
		AND trigger_type = 'github.issue_opened' AND trigger_outputs = '{"title": "issue 42"}'`, workflow); n != 1 {
		t.Fatalf("%d queued runs with the trigger outputs, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM river_job j JOIN run r ON j.args->>'run_id' = r.id::text
		WHERE j.kind = 'run'`); n != 1 {
		t.Fatalf("%d run jobs, want 1", n)
	}
	// The second poll starts from the cursor of the first, minus the margin.
	if len(action.polls) != 2 || !action.polls[1].since.After(action.polls[0].since) {
		t.Fatalf("polls %+v: the second must start after the first", action.polls)
	}
}

// TestSchedulerSharesAWatchAndFollowsActivations: two workflows on the same
// repo share one watch, and an item only starts the workflows activated
// before it.
func TestSchedulerSharesAWatchAndFollowsActivations(t *testing.T) {
	e := newSchedulerEnv(t)
	e.subscription("github")
	e.subscription("discord")
	now := time.Now()
	early := e.workflow("a/b", "process", now.Add(-2*time.Hour))
	late := e.workflow("a/b", "process", now.Add(-30*time.Minute))
	action := &fakeAction{items: map[string][]areanode.Occurrence{"a/b": {
		issue("1", now.Add(-time.Hour)), issue("2", now.Add(-10*time.Minute)),
	}}}

	e.cycle(action.poll, defaultSettings)

	if n := e.count("SELECT count(*) FROM watch"); n != 1 {
		t.Fatalf("%d watches, want 1", n)
	}
	if n := e.count("SELECT count(*) FROM run WHERE workflow_id = $1", early); n != 2 {
		t.Fatalf("workflow activated first: %d runs, want 2", n)
	}
	if n := e.count("SELECT count(*) FROM run WHERE workflow_id = $1", late); n != 1 {
		t.Fatalf("workflow activated later: %d runs, want 1, the item after its activation", n)
	}
	// The cursor of a new watch covers the earliest activation.
	if since := action.polls[0].since; since.After(now.Add(-2 * time.Hour)) {
		t.Fatalf("first poll since %s, want before the earliest activation", since)
	}
}

// TestSchedulerKeepsAccountsApart: two accounts with the same trigger and
// the same parameters get one watch each, and an item of one account's
// watch never starts the workflow of the other.
func TestSchedulerKeepsAccountsApart(t *testing.T) {
	e := newSchedulerEnv(t)
	const otherID = "00000000-0000-0000-0000-000000000002"
	e.exec("INSERT INTO user_account (id, email) VALUES ($1, 'other@example.com')", otherID)
	e.subscription("github")
	e.subscription("discord")
	for _, service := range []string{"github", "discord"} {
		e.exec("INSERT INTO subscription (user_id, service) VALUES ($1, $2)", otherID, service)
	}
	mine := e.workflow("a/b", "process", time.Now().Add(-time.Hour))
	theirs := e.workflow("a/b", "process", time.Now().Add(-time.Hour))
	e.exec("UPDATE workflow SET user_id = $2 WHERE id = $1", theirs, otherID)
	action := &fakeAction{items: map[string][]areanode.Occurrence{"a/b": {issue("42", time.Now().Add(-10*time.Minute))}}}

	e.cycle(action.poll, defaultSettings)

	if n := e.count("SELECT count(*) FROM watch"); n != 2 {
		t.Fatalf("%d watches, want one per account", n)
	}
	for _, workflow := range []string{mine, theirs} {
		// The run's occurrence comes from the watch of its own account.
		n := e.count(`SELECT count(*) FROM run r
			JOIN workflow w ON w.id = r.workflow_id
			JOIN occurrence o ON o.id = r.occurrence_id
			JOIN watch wa ON wa.id = o.watch_id
			JOIN subscription s ON s.id = wa.subscription_id
			WHERE r.workflow_id = $1 AND s.user_id = w.user_id`, workflow)
		if n != 1 {
			t.Fatalf("workflow %s: %d runs from its own account, want 1", workflow, n)
		}
		if total := e.count("SELECT count(*) FROM run WHERE workflow_id = $1", workflow); total != 1 {
			t.Fatalf("workflow %s: %d runs, want 1: an item of the other account started it", workflow, total)
		}
	}
}

// TestSchedulerCatchesUpAWorkflowActivatedAroundAPoll: a workflow whose
// activation was validated just after a poll that saw an item still gets its
// run at the next poll, thanks to the margin. Without a margin, it misses it.
func TestSchedulerCatchesUpAWorkflowActivatedAroundAPoll(t *testing.T) {
	for margin, want := range map[time.Duration]int{time.Minute: 1, 0: 0} {
		t.Run("margin "+margin.String(), func(t *testing.T) {
			e := newSchedulerEnv(t)
			e.subscription("github")
			e.subscription("discord")
			now := time.Now()
			e.workflow("a/b", "process", now.Add(-time.Hour))
			action := &fakeAction{items: map[string][]areanode.Occurrence{"a/b": {issue("42", now.Add(-20*time.Second))}}}
			settings := defaultSettings
			settings.PollMargin = margin
			e.cycle(action.poll, settings)

			// Activated before the item, but validated after the poll.
			late := e.workflow("a/b", "process", now.Add(-30*time.Second))
			e.cycle(action.poll, settings)

			if n := e.count("SELECT count(*) FROM run WHERE workflow_id = $1", late); n != want {
				t.Fatalf("%d runs for the workflow activated around the poll, want %d", n, want)
			}
		})
	}
}

func TestSchedulerDeletesTheWatchOfAnInactiveWorkflow(t *testing.T) {
	e := newSchedulerEnv(t)
	e.subscription("github")
	e.subscription("discord")
	workflow := e.workflow("a/b", "process", time.Now().Add(-time.Hour))
	action := &fakeAction{}
	e.cycle(action.poll, defaultSettings)

	e.exec("UPDATE workflow SET active = false WHERE id = $1", workflow)
	e.cycle(action.poll, defaultSettings)

	if n := e.count("SELECT count(*) FROM watch"); n != 0 {
		t.Fatalf("%d watches left, want none", n)
	}
	if len(action.polls) != 1 {
		t.Fatalf("%d polls, want 1: the inactive workflow is not polled", len(action.polls))
	}
}

// TestSchedulerKeepsTheCursorWhileTheTriggerIsPaused: a subscription to
// reconnect stops the polling of its watches, and their cursor stays.
func TestSchedulerKeepsTheCursorWhileTheTriggerIsPaused(t *testing.T) {
	e := newSchedulerEnv(t)
	github := e.subscription("github")
	e.subscription("discord")
	e.workflow("a/b", "process", time.Now().Add(-time.Hour))
	action := &fakeAction{}
	e.cycle(action.poll, defaultSettings)
	var cursor time.Time
	if err := e.migrator.QueryRow(e.ctx, "SELECT cursor FROM watch").Scan(&cursor); err != nil {
		t.Fatal(err)
	}

	e.exec("UPDATE subscription SET state = 'needs_reconnect' WHERE id = $1", github)
	e.cycle(action.poll, defaultSettings)

	if len(action.polls) != 1 {
		t.Fatalf("%d polls, want 1: the paused watch is not polled", len(action.polls))
	}
	if n := e.count("SELECT count(*) FROM watch WHERE cursor = $1", cursor); n != 1 {
		t.Fatal("the cursor of the paused watch moved")
	}
}

// TestSchedulerHoldsRunsDuringAPause: while the subscription of a reaction is
// to reconnect, an item creates a held run without a job. At the
// reconnection, the pause setting decides.
func TestSchedulerHoldsRunsDuringAPause(t *testing.T) {
	for policy, want := range map[string]string{"process": "queued", "ignore": "ignored"} {
		t.Run(policy, func(t *testing.T) {
			e := newSchedulerEnv(t)
			e.subscription("github")
			discord := e.subscription("discord")
			workflow := e.workflow("a/b", policy, time.Now().Add(-time.Hour))
			e.exec("UPDATE subscription SET state = 'needs_reconnect' WHERE id = $1", discord)
			action := &fakeAction{items: map[string][]areanode.Occurrence{"a/b": {issue("42", time.Now().Add(-10*time.Minute))}}}

			e.cycle(action.poll, defaultSettings)
			if n := e.count("SELECT count(*) FROM run WHERE workflow_id = $1 AND status = 'held'", workflow); n != 1 {
				t.Fatalf("%d held runs, want 1", n)
			}
			if n := e.count("SELECT count(*) FROM river_job WHERE kind = 'run'"); n != 0 {
				t.Fatalf("%d run jobs during the pause, want none", n)
			}

			e.exec("UPDATE subscription SET state = 'active', reconnected_at = now() WHERE id = $1", discord)
			e.cycle(action.poll, defaultSettings)

			if n := e.count("SELECT count(*) FROM run WHERE workflow_id = $1 AND status = $2", workflow, want); n != 1 {
				t.Fatalf("after the reconnection: no run %s", want)
			}
			jobs := 0
			if want == "queued" {
				jobs = 1
			}
			if n := e.count("SELECT count(*) FROM river_job WHERE kind = 'run'"); n != jobs {
				t.Fatalf("%d run jobs after the reconnection, want %d", n, jobs)
			}
		})
	}
}

// TestSchedulerSettlesHeldRunsByTheStateAtTheReconnection: a held run is
// ignored if its workflow is inactive when the pause ends, whatever its pause
// setting; a workflow deactivated then activated again during the pause goes
// on (ADR 0013).
func TestSchedulerSettlesHeldRunsByTheStateAtTheReconnection(t *testing.T) {
	for name, tc := range map[string]struct {
		reactivate bool
		want       string
		jobs       int
	}{
		"inactive at the reconnection":     {false, "ignored", 0},
		"activated again during the pause": {true, "queued", 1},
	} {
		t.Run(name, func(t *testing.T) {
			e := newSchedulerEnv(t)
			e.subscription("github")
			discord := e.subscription("discord")
			workflow := e.workflow("a/b", "process", time.Now().Add(-time.Hour))
			e.exec("UPDATE subscription SET state = 'needs_reconnect' WHERE id = $1", discord)
			action := &fakeAction{items: map[string][]areanode.Occurrence{"a/b": {issue("42", time.Now().Add(-10*time.Minute))}}}
			e.cycle(action.poll, defaultSettings)

			e.exec("UPDATE workflow SET active = false WHERE id = $1", workflow)
			e.cycle(action.poll, defaultSettings)
			if n := e.count("SELECT count(*) FROM run WHERE workflow_id = $1 AND status = 'held'", workflow); n != 1 {
				t.Fatal("the held run did not wait for the end of the pause")
			}

			if tc.reactivate {
				// As the API does: a new activation moves the threshold.
				e.exec("UPDATE workflow SET active = true, activated_at = now() WHERE id = $1", workflow)
			}
			e.exec("UPDATE subscription SET state = 'active', reconnected_at = now() WHERE id = $1", discord)
			e.cycle(action.poll, defaultSettings)

			if n := e.count("SELECT count(*) FROM run WHERE workflow_id = $1 AND status = $2", workflow, tc.want); n != 1 {
				t.Fatalf("after the reconnection: no run %s", tc.want)
			}
			if n := e.count("SELECT count(*) FROM river_job WHERE kind = 'run'"); n != tc.jobs {
				t.Fatalf("%d run jobs, want %d", n, tc.jobs)
			}
		})
	}
}

// TestSchedulerIgnoresWhatCameDuringAPause: set to ignore, a workflow whose
// trigger was reconnected after an item does not run it.
func TestSchedulerIgnoresWhatCameDuringAPause(t *testing.T) {
	e := newSchedulerEnv(t)
	github := e.subscription("github")
	e.subscription("discord")
	now := time.Now()
	ignoring := e.workflow("a/b", "ignore", now.Add(-2*time.Hour))
	processing := e.workflow("a/b", "process", now.Add(-2*time.Hour))
	e.exec("UPDATE subscription SET reconnected_at = $2 WHERE id = $1", github, now.Add(-30*time.Minute))
	action := &fakeAction{items: map[string][]areanode.Occurrence{"a/b": {
		issue("during", now.Add(-time.Hour)), issue("after", now.Add(-10*time.Minute)),
	}}}

	e.cycle(action.poll, defaultSettings)

	if n := e.count("SELECT count(*) FROM run WHERE workflow_id = $1", ignoring); n != 1 {
		t.Fatalf("set to ignore: %d runs, want 1, the item after the reconnection", n)
	}
	if n := e.count("SELECT count(*) FROM run WHERE workflow_id = $1", processing); n != 2 {
		t.Fatalf("set to process: %d runs, want 2", n)
	}
}

// TestSchedulerAppliesTheRetention: an item older than the window is not
// recorded, an old occurrence is purged without its run, and a held run past
// the window is ignored even when set to process.
func TestSchedulerAppliesTheRetention(t *testing.T) {
	e := newSchedulerEnv(t)
	e.subscription("github")
	discord := e.subscription("discord")
	now := time.Now()
	workflow := e.workflow("a/b", "process", now.Add(-5*time.Hour))
	e.exec("UPDATE subscription SET state = 'needs_reconnect' WHERE id = $1", discord)
	settings := defaultSettings
	settings.Retention = time.Hour
	action := &fakeAction{items: map[string][]areanode.Occurrence{"a/b": {
		issue("old", now.Add(-2*time.Hour)), issue("recent", now.Add(-10*time.Minute)),
	}}}

	e.cycle(action.poll, settings)
	if n := e.count("SELECT count(*) FROM occurrence WHERE external_id = 'old'"); n != 0 {
		t.Fatal("an item older than the retention was recorded")
	}
	if since := action.polls[0].since; since.Before(now.Add(-time.Hour - time.Minute)) {
		t.Fatalf("poll since %s, want within the retention window", since)
	}

	// Age the recent item past the window, as time goes by.
	e.exec("UPDATE occurrence SET occurred_at = now() - interval '2 hours'")
	e.exec("UPDATE run SET occurred_at = now() - interval '2 hours'")
	e.cycle(action.poll, settings)

	if n := e.count("SELECT count(*) FROM occurrence WHERE external_id = 'recent'"); n != 0 {
		t.Fatal("the old occurrence was not purged")
	}
	if n := e.count(`SELECT count(*) FROM run WHERE workflow_id = $1 AND status = 'ignored'
		AND occurrence_id IS NULL AND finished_at IS NOT NULL`, workflow); n != 1 {
		t.Fatal("the held run past the retention is not ignored, or lost its history")
	}
}

// TestSchedulerKeepsTheCursorWhenAPollFails: a failing watch keeps its
// cursor and does not stop the others.
func TestSchedulerKeepsTheCursorWhenAPollFails(t *testing.T) {
	e := newSchedulerEnv(t)
	e.subscription("github")
	e.subscription("discord")
	e.workflow("down/repo", "process", time.Now().Add(-time.Hour))
	working := e.workflow("up/repo", "process", time.Now().Add(-time.Hour))
	action := &fakeAction{
		items: map[string][]areanode.Occurrence{"up/repo": {issue("1", time.Now().Add(-time.Minute))}},
		fail:  map[string]bool{"down/repo": true},
	}

	e.cycle(action.poll, defaultSettings)

	if n := e.count("SELECT count(*) FROM watch WHERE params->>'repo' = 'down/repo' AND cursor < now() - interval '59 minutes'"); n != 1 {
		t.Fatal("the cursor of the failing watch moved")
	}
	if n := e.count("SELECT count(*) FROM run WHERE workflow_id = $1", working); n != 1 {
		t.Fatal("the failing watch stopped the others")
	}
}

// TestSchedulerWithoutConnectorsLosesNothing: until the connectors are wired,
// every poll fails and the cursors stay.
func TestSchedulerWithoutConnectorsLosesNothing(t *testing.T) {
	e := newSchedulerEnv(t)
	e.subscription("github")
	e.subscription("discord")
	e.workflow("a/b", "process", time.Now().Add(-time.Hour))

	e.cycle(scheduler.MissingPoller(), defaultSettings)

	if n := e.count("SELECT count(*) FROM watch WHERE cursor < now() - interval '59 minutes'"); n != 1 {
		t.Fatal("the cursor moved without a poll")
	}
	if n := e.count("SELECT count(*) FROM run"); n != 0 {
		t.Fatalf("%d runs without a poll, want none", n)
	}
}
