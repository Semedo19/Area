// Package jobs holds the River jobs, the contract between the services that
// queue work (scheduler, API) and the worker that executes it (ADR 0010).
// It depends on none of them, so that each can import it.
package jobs

import (
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
)

// MaxAttempts is the budget of tries of a run (ADR 0013): its job is tried
// at most this many times, with River's growing delays (attempt⁴ seconds),
// before the run goes to the dead letter. Five tries take about 6 minutes.
// #135 turns it into a setting.
const MaxAttempts = 5

// RunTimeout bounds one try of a run: River cancels its context after it,
// instead of its default minute. A workflow of 4 reactions or more, each
// bounded by the call of the worker to the connectors (30 s), fits in it.
// #135 turns it into a setting.
const RunTimeout = 5 * time.Minute

// RunArgs is the job of a workflow run. It carries the run id and nothing
// else, never a token nor personal data (ADR 0010): the worker reads the rest
// from the run.
type RunArgs struct {
	RunID uuid.UUID `json:"run_id"`
}

// Kind names the job in river_job. Renaming it would leave the jobs already
// queued under the old name without a worker.
func (RunArgs) Kind() string { return "run" }

// InsertOpts gives every run job the same budget, whichever service queues
// it: the scheduler, or the API for a replay.
func (RunArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: MaxAttempts}
}
