-- +goose Up

-- Confirmation of the local accounts (#79, ADR 0030). NULL until the user
-- opens the link sent to the address; until then the account cannot log in.
-- An account created through OIDC is confirmed at once: the provider has
-- verified its address (ADR 0029).
ALTER TABLE user_account ADD COLUMN confirmed_at timestamptz;

-- The accounts created before this migration already log in: they stay
-- usable. Their creation date is the only one known.
UPDATE user_account SET confirmed_at = created_at;

-- The confirmation link of an account, one at most: a new link replaces the
-- previous one, which no longer works. The row is deleted when the link is
-- used. Only the SHA-256 of the token is kept: a copy of this table confirms
-- no account.
CREATE TABLE account_confirmation (
  user_id    uuid        PRIMARY KEY REFERENCES user_account (id) ON DELETE CASCADE,
  token_hash bytea       NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
  expires_at timestamptz NOT NULL
);

-- Grants (ADR 0014): only the API registers and confirms accounts. It
-- rewrites the address, the password hash and the creation date of an account
-- only when a new registration replaces an unconfirmed one.
GRANT UPDATE (email, password_hash, created_at, confirmed_at) ON user_account TO area_api;
GRANT SELECT, INSERT, UPDATE, DELETE ON account_confirmation TO area_api;
