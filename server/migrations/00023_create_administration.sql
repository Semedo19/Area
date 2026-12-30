-- +goose Up

-- The administration area (ENG-ADMIN, #130 to #132, ADR 0035).
ALTER TABLE user_account
  ADD COLUMN is_admin    boolean     NOT NULL DEFAULT false,
  -- NULL while the account is active
  ADD COLUMN disabled_at timestamptz,
  -- last time the account was enabled again, NULL if it never was. As
  -- reconnected_at of a subscription, it is a threshold for the scheduler:
  -- what happened while the account was disabled starts no workflow
  ADD COLUMN enabled_at  timestamptz;

-- The services an administrator disabled, for every user. A service without a
-- row was never disabled. The row stays once the service is enabled again, for
-- its enabled_at.
CREATE TABLE service_state (
  service     text        PRIMARY KEY CHECK (service ~ '^[a-z][a-z0-9_]*$'),
  -- NULL while the service is active
  disabled_at timestamptz,
  -- the administrator; NULL while the service is active, or once their
  -- account is deleted
  disabled_by uuid        REFERENCES user_account (id) ON DELETE SET NULL,
  -- same threshold as user_account.enabled_at
  enabled_at  timestamptz,
  CONSTRAINT service_state_disabled_by_active_check CHECK (disabled_by IS NULL OR disabled_at IS NOT NULL)
);

-- The administrative actions that changed something. The addresses are copied:
-- an entry stays readable after its account is deleted.
CREATE TABLE admin_audit (
  id       uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  at       timestamptz NOT NULL DEFAULT now(),
  -- NULL for the command of the operator, or once the account is deleted
  actor_id uuid        REFERENCES user_account (id) ON DELETE SET NULL,
  -- the address of the administrator, or 'operator'
  actor    text        NOT NULL CHECK (char_length(actor) BETWEEN 1 AND 254),
  action   text        NOT NULL CHECK (action IN (
    'admin.grant', 'admin.revoke', 'user.disable', 'user.enable', 'service.disable', 'service.enable')),
  -- the address of the account, or the id of the service
  target   text        NOT NULL CHECK (char_length(target) BETWEEN 1 AND 254)
);

-- Serves the audit page, latest first.
CREATE INDEX admin_audit_at_idx ON admin_audit (at DESC, id);

-- Grants (ADR 0014). Only `migrate admin`, with area_migrator, gives the role
-- of administrator. 00009 let the API insert any column of an account, so
-- is_admin too: it keeps the three it writes.
REVOKE INSERT ON user_account FROM area_api;
GRANT INSERT (email, password_hash, confirmed_at) ON user_account TO area_api;
GRANT UPDATE (disabled_at, enabled_at) ON user_account TO area_api;
-- The scheduler skips the disabled accounts. It learns nothing else of them.
GRANT SELECT (id, disabled_at, enabled_at) ON user_account TO area_scheduler;

GRANT SELECT, INSERT ON service_state TO area_api;
GRANT UPDATE (disabled_at, disabled_by, enabled_at) ON service_state TO area_api;
GRANT SELECT ON service_state TO area_scheduler, area_worker;

-- No UPDATE nor DELETE: no service rewrites the audit.
GRANT SELECT, INSERT ON admin_audit TO area_api;
