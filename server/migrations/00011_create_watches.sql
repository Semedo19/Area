-- +goose Up

-- What the scheduler polls (ADR 0010): one Action of one subscription, with
-- the trigger's parameters. The workflows that watch the same thing share it,
-- so the service is polled once for all of them. Only the scheduler reads and
-- writes it: each cycle, it creates a watch for every active trigger that has
-- none, and deletes the watches left without an active workflow.
CREATE TABLE watch (
  id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  -- deleted with its subscription: nothing is left to poll
  subscription_id uuid        NOT NULL REFERENCES subscription (id) ON DELETE CASCADE,
  -- catalogue id of the Action, of the form service.name (contract, NodeType)
  action          text        NOT NULL CHECK (action ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$'),
  -- parameters of the trigger, in the canonical form that the API stores
  -- (ADR 0010): a workflow matches its watch by plain equality
  params          jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(params) = 'object'),
  -- the next poll asks for the items from cursor minus the margin; it does
  -- not move while the subscription is to reconnect
  cursor          timestamptz NOT NULL,
  -- Its index starts with subscription_id: it also serves the cascade.
  UNIQUE (subscription_id, action, params)
);

-- Grants (ADR 0010, ADR 0014): the scheduler only.
GRANT SELECT, INSERT, UPDATE, DELETE ON watch TO area_scheduler;
