-- +goose Up

-- Local accounts (#37). The table is empty until now: no service could write
-- to it, so the NOT NULL column needs no default.
ALTER TABLE user_account
  -- kept as typed; the unique index below ignores the case
  ADD COLUMN email         text        NOT NULL CHECK (char_length(email) BETWEEN 3 AND 254),
  -- Argon2id in the PHC string format (ADR 0020). NULL for an account created
  -- through OIDC, which has no password (ADR 0008)
  ADD COLUMN password_hash text        CHECK (password_hash LIKE '$argon2id$%'),
  ADD COLUMN created_at    timestamptz NOT NULL DEFAULT now();

-- One account per address, whatever its case: Alice@example.com and
-- alice@example.com reach the same mailbox. It also serves the login lookup.
CREATE UNIQUE INDEX user_account_email_key ON user_account (lower(email));

-- Sessions of the clients (ADR 0008). Only the SHA-256 of the token is kept:
-- a copy of this table opens no session.
CREATE TABLE user_session (
  token_hash   bytea       PRIMARY KEY CHECK (octet_length(token_hash) = 32),
  user_id      uuid        NOT NULL REFERENCES user_account (id) ON DELETE CASCADE,
  created_at   timestamptz NOT NULL DEFAULT now(),
  -- rewritten at most once an hour, not on every request
  last_seen_at timestamptz NOT NULL DEFAULT now()
);

-- Serves the cascade when an account is deleted, and the removal of all the
-- sessions of a disabled account (ENG-ADMIN).
CREATE INDEX user_session_user_id_idx ON user_session (user_id);

-- Grants (ADR 0014). Only the API reads accounts and sessions; the other
-- services get nothing.
GRANT SELECT, INSERT ON user_account TO area_api;
GRANT SELECT, INSERT, DELETE ON user_session TO area_api;
GRANT UPDATE (last_seen_at) ON user_session TO area_api;
