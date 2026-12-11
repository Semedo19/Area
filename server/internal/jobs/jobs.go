// Package jobs holds the River jobs, the contract between the services that
// queue work (scheduler, API) and the worker that executes it (ADR 0010).
// It depends on none of them, so that each can import it.
package jobs

import "github.com/google/uuid"

// RunArgs is the job of a workflow run. It carries the run id and nothing
// else, never a token nor personal data (ADR 0010): the worker reads the rest
// from the run.
type RunArgs struct {
	RunID uuid.UUID `json:"run_id"`
}

// Kind names the job in river_job. Renaming it would leave the jobs already
// queued under the old name without a worker.
func (RunArgs) Kind() string { return "run" }
