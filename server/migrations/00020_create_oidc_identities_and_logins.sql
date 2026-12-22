-- +goose Up

-- External identities (ADR 0008, ADR 0029): an account is found by the
-- (issuer, subject) pair of its OIDC identity, never by its address, which
-- the provider may let its user change. The issuer is the one of the
-- configuration, not the claim of the token, so that one identity keeps one
-- row whatever form of the issuer the provider writes.
CREATE TABLE user_identity (
  issuer     text        NOT NULL CHECK (char_length(issuer) BETWEEN 1 AND 255),
  -- sub of the ID token: at most 255 ASCII characters (OIDC Core, section 2)
  subject    text        NOT NULL CHECK (char_length(subject) BETWEEN 1 AND 255),
  user_id    uuid        NOT NULL REFERENCES user_account (id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (issuer, subject)
);

-- Serves the cascade when an account is deleted.
CREATE INDEX user_identity_user_id_idx ON user_identity (user_id);

-- OIDC logins in progress (ADR 0029). No user yet: the row is bound to the
-- client that opened the flow by the hash of a secret only that client holds.
-- Only hashes of the state and of that secret are kept, as for the link flows
-- (oauth_state): a copy of this table ends no login.
CREATE TABLE oidc_login (
  state_hash    bytea       PRIMARY KEY CHECK (octet_length(state_hash) = 32),
  binding_hash  bytea       NOT NULL CHECK (octet_length(binding_hash) = 32),
  -- the client to send the browser back to (contract, AuthorizeInput)
  client        text        NOT NULL CHECK (client IN ('web', 'mobile')),
  -- compared with the nonce of the ID token, which carries it in clear
  nonce         text        NOT NULL CHECK (nonce ~ '^[A-Za-z0-9_-]{43}$'),
  -- PKCE verifier (RFC 7636), sent to the provider with the code
  code_verifier text        NOT NULL CHECK (code_verifier ~ '^[A-Za-z0-9._~-]{43,128}$'),
  expires_at    timestamptz NOT NULL
);

-- Serves the clean-up of the expired logins, done at each new one.
CREATE INDEX oidc_login_expires_at_idx ON oidc_login (expires_at);

-- Grants (ADR 0014): only the API logs users in. It adds identities, never
-- changes one, and creates, reads and deletes the logins in progress.
GRANT SELECT, INSERT ON user_identity TO area_api;
GRANT SELECT, INSERT, DELETE ON oidc_login TO area_api;
