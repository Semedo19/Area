-- +goose Up

-- An item found by polling a watch (ADR 0010), recorded once per watch even
-- when several polls return it: this is the deduplication of the hooks. It
-- keeps only what the deduplication needs, the id and the date of the item.
-- The data the trigger publishes goes to the run, never here.
CREATE TABLE occurrence (
  id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  -- deleted with its watch
  watch_id    uuid        NOT NULL REFERENCES watch (id) ON DELETE CASCADE,
  -- id of the item in the service (ADR 0010: id of the issue, of the message…)
  external_id text        NOT NULL CHECK (char_length(external_id) BETWEEN 1 AND 512),
  -- date of the item in the service, compared with the thresholds of the
  -- workflows and with the retention window
  occurred_at timestamptz NOT NULL,
  -- Its index starts with watch_id: it also serves the cascade.
  UNIQUE (watch_id, external_id)
);

-- Serves the purge of the occurrences older than the retention window.
CREATE INDEX occurrence_occurred_at_idx ON occurrence (occurred_at);

-- Grants (ADR 0010, ADR 0014): the scheduler records the occurrences and
-- purges the old ones. It never changes one.
GRANT SELECT, INSERT, DELETE ON occurrence TO area_scheduler;
