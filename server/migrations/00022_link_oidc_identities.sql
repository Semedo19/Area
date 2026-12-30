-- +goose Up

-- One identity at most per account and issuer (ADR 0034). Until now each
-- identity came with its own account, so no row breaks this rule. The index of
-- the constraint also serves the cascade when an account is deleted, which the
-- previous index was for.
ALTER TABLE user_identity ADD CONSTRAINT user_identity_user_id_issuer_key UNIQUE (user_id, issuer);
DROP INDEX user_identity_user_id_idx;

-- Links of an identity to an existing account, in progress (ADR 0034). Apart
-- from oidc_login, so that the state of a login never ends a link, nor the
-- other way round. No binding secret: the session of user_id ends the link.
CREATE TABLE oidc_link (
  state_hash    bytea       PRIMARY KEY CHECK (octet_length(state_hash) = 32),
  user_id       uuid        NOT NULL REFERENCES user_account (id) ON DELETE CASCADE,
  -- the client to send the browser back to (contract, IdentityLinkInput)
  client        text        NOT NULL CHECK (client IN ('web', 'mobile')),
  -- compared with the nonce of the ID token, which carries it in clear
  nonce         text        NOT NULL CHECK (nonce ~ '^[A-Za-z0-9_-]{43}$'),
  -- PKCE verifier (RFC 7636), sent to the provider with the code
  code_verifier text        NOT NULL CHECK (code_verifier ~ '^[A-Za-z0-9._~-]{43,128}$'),
  expires_at    timestamptz NOT NULL
);

-- Serves the clean-up of the links of a user, done at each new one, and the
-- cascade when an account is deleted.
CREATE INDEX oidc_link_user_id_idx ON oidc_link (user_id);

-- Grants (ADR 0014): only the API links identities.
GRANT SELECT, INSERT, DELETE ON oidc_link TO area_api;
