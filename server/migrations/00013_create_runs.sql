-- +goose Up

-- A run of a workflow (ADR 0007, ADR 0013), created by the scheduler for an
-- occurrence (ADR 0010). It carries the data published by the trigger, as the
-- contract's Run does: the occurrence keeps only its id and date, so the
-- personal data that came from a service are only here. The steps of the
-- other nodes come with the run executor (#48).
CREATE TABLE run (
  id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  -- the history of a workflow goes with it
  workflow_id     uuid        NOT NULL REFERENCES workflow (id) ON DELETE CASCADE,
  -- set to NULL when the occurrence is purged: the run stays in the history,
  -- and in the dead letter (ADR 0010). UNIQUE accepts several NULL.
  occurrence_id   uuid        REFERENCES occurrence (id) ON DELETE SET NULL,
  -- RunStatus of the contract (ADR 0013)
  status          text        NOT NULL CHECK (status IN ('queued', 'running', 'retrying', 'succeeded', 'failed', 'held', 'ignored')),
  -- the Action that started the run, and the keys it published
  trigger_type    text        NOT NULL CHECK (trigger_type ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$'),
  trigger_outputs jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(trigger_outputs) = 'object'),
  -- date of the item, kept after the purge of the occurrence: a held run
  -- older than the retention window is ignored (ADR 0010)
  occurred_at     timestamptz NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  -- set when the run ends; the contract leaves it out until then
  finished_at     timestamptz,
  -- One run per workflow and occurrence: a second poll of the same item
  -- creates no second run. Its index serves the history of a workflow.
  UNIQUE (workflow_id, occurrence_id),
  CONSTRAINT finished_when_over CHECK ((finished_at IS NOT NULL) = (status IN ('succeeded', 'failed', 'ignored')))
);

-- Serves the SET NULL when occurrences are purged.
CREATE INDEX run_occurrence_id_idx ON run (occurrence_id);

-- Serves the scheduler, which reads the held runs at every cycle: a partial
-- index stays as small as the runs waiting, however long the history.
CREATE INDEX run_held_idx ON run (occurred_at) WHERE status = 'held';

-- Grants (ADR 0010, ADR 0014). The API reads the history (#73). The scheduler
-- creates the runs, and changes the status of the held ones. The worker reads
-- them and writes their status (#48). The rights of a replay come with it
-- (#135).
GRANT SELECT ON run TO area_api;
GRANT SELECT, INSERT ON run TO area_scheduler;
GRANT UPDATE (status, finished_at) ON run TO area_scheduler, area_worker;
GRANT SELECT ON run TO area_worker;
