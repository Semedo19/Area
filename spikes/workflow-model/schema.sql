-- Schéma du modèle de workflow décrit dans docs/adr/0007-workflow-model.md.
-- Indicatif : les types d'identifiants et les colonnes hors du modèle (utilisateur, dates) viendront de la migration.

CREATE TABLE workflow (
  id            BIGINT  GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name          TEXT    NOT NULL,
  enabled       BOOLEAN NOT NULL DEFAULT false,
  -- prochain numéro de node_N : il ne redescend jamais, un identifiant n'est donc jamais réutilisé
  next_node_seq INT     NOT NULL DEFAULT 1 CHECK (next_node_seq >= 1)
);

CREATE TABLE workflow_node (
  workflow_id BIGINT NOT NULL REFERENCES workflow (id) ON DELETE CASCADE,
  node_id     TEXT   NOT NULL CHECK (node_id = 'trigger' OR node_id ~ '^node_[1-9][0-9]*$'),
  kind        TEXT   NOT NULL CHECK (kind IN ('trigger', 'reaction', 'condition')),
  branch      TEXT   NOT NULL CHECK (branch IN ('main', 'then', 'else')),
  position    INT    NOT NULL CHECK (position >= 0),
  type        TEXT,                          -- identifiant du catalogue ; NULL pour une condition
  params      JSONB  NOT NULL DEFAULT '{}',  -- validés par le serveur à partir du catalogue (ADR 0002)
  PRIMARY KEY (workflow_id, node_id),
  UNIQUE (workflow_id, branch, position),
  CONSTRAINT trigger_is_named_trigger CHECK ((kind = 'trigger') = (node_id = 'trigger')),
  CONSTRAINT trigger_comes_first      CHECK ((kind = 'trigger') = (branch = 'main' AND position = 0)),
  CONSTRAINT branches_hold_reactions  CHECK (branch = 'main' OR kind = 'reaction'),
  CONSTRAINT only_condition_untyped   CHECK ((kind = 'condition') = (type IS NULL))
);

CREATE UNIQUE INDEX one_condition_per_workflow ON workflow_node (workflow_id) WHERE kind = 'condition';
