-- +goose Up

-- A user's link to a service (ADR 0008): one per user and per service, so
-- that Gmail and Calendar make two. Only the columns that the API and the
-- scheduler read live here. #39 adds the token columns and #75 encrypts
-- them, each with its own migration; the column grants below keep those
-- columns out of reach of the API and the scheduler.
CREATE TABLE subscription (
  id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id        uuid        NOT NULL REFERENCES user_account (id) ON DELETE CASCADE,
  -- catalogue id of the service, same pattern as ServiceId in the contract
  service        text        NOT NULL CHECK (service ~ '^[a-z][a-z0-9_]*$'),
  -- SubscriptionState of the contract. needs_reconnect pauses every workflow
  -- that uses the service, until the user links it again (ADR 0008, ADR 0010)
  state          text        NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'needs_reconnect')),
  -- end of the last pause, written by the connectors when they set state back
  -- to active; NULL until the first reconnection. With activated_at, the
  -- latest reconnected_at of a workflow's subscriptions sets the threshold of
  -- a workflow set to ignore what came during a pause (ADR 0010)
  reconnected_at timestamptz,
  -- Its index starts with user_id: it also serves the cascade when an
  -- account is deleted, and the list of a user's subscriptions.
  UNIQUE (user_id, service)
);

-- Grants (ADR 0010, ADR 0014). The connectors record, renew and remove the
-- subscriptions. The API and the scheduler only read these columns: a grant
-- per column, so that a column added later, such as a token, stays closed to
-- them. The worker gets nothing.
GRANT SELECT, INSERT, UPDATE, DELETE ON subscription TO area_connectors;
GRANT SELECT (id, user_id, service, state, reconnected_at) ON subscription TO area_api, area_scheduler;
