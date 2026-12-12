-- +goose Up

-- The delegated tokens of a Subscription (ADR 0008), written by the
-- connectors when they link a service (ADR 0016). They are stored in clear
-- until SEC-CRYPTO encrypts them (#75): #74 keeps a dump of them before. The
-- columns are bytea already, the type of the ciphertext, so that #75 changes
-- their content, not their type. The column grants of 00010 keep them closed
-- to the API and the scheduler; the connectors reach them through their
-- rights on the whole table.
ALTER TABLE subscription
  -- NULL for a service linked without a user token, such as the Discord bot
  -- (ADR 0019)
  ADD COLUMN access_token            bytea,
  -- NULL when the service gives none, such as a GitHub OAuth App (ADR 0019)
  ADD COLUMN refresh_token           bytea,
  -- NULL when the access token does not expire
  ADD COLUMN access_token_expires_at timestamptz;

-- A link flow in progress (ADR 0016): the state that the API gave to the
-- consent page, bound to a user and a service, single-use and short-lived.
-- The callback reads it to know where to send the browser back; completing
-- the link deletes it. Only the SHA-256 of the state is kept, as for the
-- sessions: a copy of the table gives no state that a link would accept.
CREATE TABLE oauth_state (
  state_hash    bytea       PRIMARY KEY CHECK (octet_length(state_hash) = 32),
  user_id       uuid        NOT NULL REFERENCES user_account (id) ON DELETE CASCADE,
  -- catalogue id of the service, same pattern as ServiceId in the contract
  service       text        NOT NULL CHECK (service ~ '^[a-z][a-z0-9_]*$'),
  -- the client to send the browser back to (contract, AuthorizeInput)
  client        text        NOT NULL CHECK (client IN ('web', 'mobile')),
  -- PKCE verifier (RFC 7636), sent to the connectors with the code
  code_verifier text        NOT NULL CHECK (code_verifier ~ '^[A-Za-z0-9._~-]{43,128}$'),
  expires_at    timestamptz NOT NULL
);

-- Serves the cascade when an account is deleted, and the clean-up of the
-- expired states of a user.
CREATE INDEX oauth_state_user_id_idx ON oauth_state (user_id);

-- Grants (ADR 0014): the API creates, reads and deletes the states. No other
-- service sees them.
GRANT SELECT, INSERT, DELETE ON oauth_state TO area_api;
