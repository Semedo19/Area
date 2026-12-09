-- +goose Up

-- Owner of the workflows. Only the key lives here: the accounts task (#37)
-- adds the other columns, and the grants on them, with ALTER TABLE.
CREATE TABLE user_account (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid()
);

-- Header of a workflow (ADR 0007). Its nodes live in workflow_node.
CREATE TABLE workflow (
  id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id       uuid        NOT NULL REFERENCES user_account (id) ON DELETE CASCADE,
  name          text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
  -- raised by 1 on each change of the definition, to reject stale updates
  version       integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  active        boolean     NOT NULL DEFAULT false,
  -- threshold of the hooks: only events after it start a run (ADR 0010)
  activated_at  timestamptz,
  pause_policy  text        NOT NULL DEFAULT 'process' CHECK (pause_policy IN ('process', 'ignore')),
  -- next number of node_N. The database only checks >= 1: the API keeps it
  -- from going down, so a node id is never reused
  next_node_seq integer     NOT NULL DEFAULT 1 CHECK (next_node_seq >= 1),
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT active_has_activation_date CHECK (NOT active OR activated_at IS NOT NULL)
);

-- PostgreSQL does not index a foreign key by itself: this one serves the
-- list of a user's workflows and the cascade when an account is deleted.
CREATE INDEX workflow_user_id_idx ON workflow (user_id);

-- One row per node. A workflow is a main chain (branch 'main'), then at most
-- one condition, last of the chain, followed by its 'then' and 'else'
-- branches (ADR 0007).
CREATE TABLE workflow_node (
  workflow_id uuid    NOT NULL REFERENCES workflow (id) ON DELETE CASCADE,
  node_id     text    NOT NULL CHECK (node_id = 'trigger' OR node_id ~ '^node_[1-9][0-9]*$'),
  kind        text    NOT NULL CHECK (kind IN ('trigger', 'reaction', 'condition')),
  branch      text    NOT NULL CHECK (branch IN ('main', 'then', 'else')),
  position    integer NOT NULL CHECK (position >= 0),
  -- catalogue id of the Action or REAction; NULL for a condition
  type        text,
  -- checked by the server against the catalogue on save
  params      jsonb   NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(params) = 'object'),
  PRIMARY KEY (workflow_id, node_id),
  UNIQUE (workflow_id, branch, position),
  CONSTRAINT trigger_is_named_trigger CHECK ((kind = 'trigger') = (node_id = 'trigger')),
  CONSTRAINT trigger_comes_first      CHECK ((kind = 'trigger') = (branch = 'main' AND position = 0)),
  CONSTRAINT branches_hold_reactions  CHECK (branch = 'main' OR kind = 'reaction'),
  CONSTRAINT only_condition_untyped   CHECK ((kind = 'condition') = (type IS NULL))
);

CREATE UNIQUE INDEX one_condition_per_workflow ON workflow_node (workflow_id) WHERE kind = 'condition';

-- Grants per service (ADR 0010, ADR 0014). None on user_account: a foreign
-- key is checked with the rights of the table owner, not of the caller.
GRANT SELECT, INSERT, UPDATE, DELETE ON workflow, workflow_node TO area_api;
GRANT SELECT ON workflow, workflow_node TO area_scheduler, area_worker;
