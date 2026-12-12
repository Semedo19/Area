package worker

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"area/server/internal/jobs"
)

// The executor is told that a try is the last one only when River gives the
// job its last attempt: a temporary failure then sends the run to the dead
// letter instead of retrying (ADR 0013).
func TestRunWorkerTellsTheLastTry(t *testing.T) {
	runID := uuid.New()
	tests := []struct {
		attempt, maxAttempts int
		last                 bool
	}{
		{1, jobs.MaxAttempts, false},
		{jobs.MaxAttempts - 1, jobs.MaxAttempts, false},
		{jobs.MaxAttempts, jobs.MaxAttempts, true},
		// A job queued with another budget, or tried once more by hand.
		{3, 3, true},
		{jobs.MaxAttempts + 1, jobs.MaxAttempts, true},
	}
	for _, tt := range tests {
		var got Job
		w := &runWorker{execute: func(_ context.Context, job Job) error {
			got = job
			return nil
		}}
		job := &river.Job[jobs.RunArgs]{
			JobRow: &rivertype.JobRow{Attempt: tt.attempt, MaxAttempts: tt.maxAttempts},
			Args:   jobs.RunArgs{RunID: runID},
		}
		if err := w.Work(t.Context(), job); err != nil {
			t.Fatalf("Work: %v", err)
		}
		if got.RunID != runID || got.Last != tt.last {
			t.Errorf("attempt %d of %d: executor got %+v, want last %t", tt.attempt, tt.maxAttempts, got, tt.last)
		}
	}
}

// A run job gets jobs.RunTimeout, not the default minute of River, which a
// workflow of 4 reactions could exceed.
func TestRunWorkerTimeout(t *testing.T) {
	if got := (&runWorker{}).Timeout(nil); got != jobs.RunTimeout {
		t.Errorf("Timeout = %v, want %v", got, jobs.RunTimeout)
	}
}
