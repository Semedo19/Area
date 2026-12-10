// Package worker executes workflow runs: condition, key paths and
// REActions (ADR 0005, ADR 0010).
package worker

import (
	"log/slog"

	"github.com/riverqueue/river"
)

// RiverConfig returns the River configuration of the worker. cmd/worker
// builds its client with it (#46), and so do the tests that run River as
// area_worker: they check the configuration that is deployed.
//
// The reindexer is off: REINDEX needs the table owner or the MAINTAIN
// privilege on river_job, and area_worker has neither
// (docs/architecture/persistence-model.md, §6).
func RiverConfig(workers *river.Workers, maxWorkers int, logger *slog.Logger) *river.Config {
	return &river.Config{
		Logger:            logger,
		Queues:            map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: maxWorkers}},
		ReindexerSchedule: river.NeverSchedule(),
		Workers:           workers,
	}
}
