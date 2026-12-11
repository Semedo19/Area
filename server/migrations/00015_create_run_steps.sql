-- +goose Up

-- The result of one node in a run (ADR 0013), written by the run executor
-- (#48): the contract's RunStep. The trigger has none: its data are in run.
-- A step is written as soon as its node ends, in its own transaction, so
-- that a reaction that succeeded is never done again.
CREATE TABLE run_step (
  -- the steps of a run go with it
  run_id         uuid        NOT NULL REFERENCES run (id) ON DELETE CASCADE,
  -- the node of the workflow, kept when the node is deleted later: the
  -- history keeps its type, here, and needs no foreign key to it
  node_id        text        NOT NULL CHECK (node_id ~ '^node_[1-9][0-9]*$'),
  -- place of the step in the run, from 1, the order of the contract's steps:
  -- the order in which each step was first written, which a step done again
  -- keeps. The worker sets it; River runs one job per run at a time
  seq            integer     NOT NULL CHECK (seq >= 1),
  kind           text        NOT NULL CHECK (kind IN ('reaction', 'condition')),
  -- catalogue id of the REAction, as it ran; NULL for the condition
  node_type      text        CHECK (node_type ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$'),
  -- StepStatus of the contract
  status         text        NOT NULL CHECK (status IN ('succeeded', 'failed', 'skipped')),
  -- tries of this node; 0 for a skipped step (ADR 0013)
  attempts       integer     NOT NULL CHECK (attempts >= 0),
  -- dates of the last try; none for a skipped step
  started_at     timestamptz,
  finished_at    timestamptz,
  -- the keys a REAction published, as Execute returned them
  outputs        jsonb       CHECK (jsonb_typeof(outputs) = 'object'),
  -- key paths found missing, written without braces (ADR 0009)
  missing_values text[]      NOT NULL DEFAULT '{}',
  -- the branch the condition took, and whether its left value was missing
  branch         text        CHECK (branch IN ('then', 'else')),
  left_missing   boolean,
  -- StepError of the contract: a code of StepErrorCode and a message that
  -- never holds a token nor a secret
  error_code     text        CHECK (error_code ~ '^[a-z][a-z_]*$'),
  error_message  text,
  PRIMARY KEY (run_id, node_id),
  UNIQUE (run_id, seq),
  CONSTRAINT type_of_reaction_only    CHECK ((kind = 'reaction') = (node_type IS NOT NULL)),
  CONSTRAINT skipped_never_tried      CHECK (status <> 'skipped' OR attempts = 0),
  CONSTRAINT tried_has_dates          CHECK ((status = 'skipped') = (started_at IS NULL AND finished_at IS NULL)),
  CONSTRAINT dates_in_order           CHECK (finished_at >= started_at),
  CONSTRAINT error_when_failed        CHECK ((status = 'failed') = (error_code IS NOT NULL AND error_message IS NOT NULL)),
  CONSTRAINT outputs_of_succeeded_reaction CHECK ((kind = 'reaction' AND status = 'succeeded') = (outputs IS NOT NULL)),
  CONSTRAINT branch_of_succeeded_condition CHECK (
    (kind = 'condition' AND status = 'succeeded') = (branch IS NOT NULL AND left_missing IS NOT NULL))
);

-- Grants (ADR 0010, ADR 0014). The worker writes the steps; a step done
-- again is updated in place. The API reads them for the history (#73). The
-- rights of a replay come with it (#135).
GRANT SELECT, INSERT, UPDATE ON run_step TO area_worker;
GRANT SELECT ON run_step TO area_api;
