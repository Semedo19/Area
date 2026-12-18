-- +goose Up

-- SEC-CRYPTO (ADR 0027): from now on, the connectors store the delegated
-- tokens sealed by AES-256-GCM, with a key that only they hold.
--
-- The tokens written in clear before cannot be sealed here: this migration
-- runs as area_migrator, which never gets the key (ADR 0005). They are
-- deleted, and each subscription that held one waits for a new link
-- (needs_reconnect, ADR 0008): its workflows are paused, and the scheduler no
-- longer polls it, until the user links the service again, which writes
-- sealed tokens. A subscription without a token, such as Discord, linked
-- through its bot (ADR 0019), is left as it is.
UPDATE subscription
SET access_token = NULL,
    refresh_token = NULL,
    access_token_expires_at = NULL,
    state = 'needs_reconnect'
WHERE access_token IS NOT NULL OR refresh_token IS NOT NULL;

-- A stored token is a sealed one: the version 1 of the format, then at least
-- the key id, the nonce and the tag (33 bytes, tokencrypt.Overhead). A bug
-- that would write a token in clear fails here instead of going unnoticed: a
-- GitHub token starts with the byte 0x67, the g of gho_. substring, unlike
-- get_byte, accepts an empty value, whatever order PostgreSQL checks in.
ALTER TABLE subscription
  ADD CONSTRAINT subscription_access_token_sealed
    CHECK (octet_length(access_token) >= 33 AND substring(access_token FROM 1 FOR 1) = '\x01'::bytea),
  ADD CONSTRAINT subscription_refresh_token_sealed
    CHECK (octet_length(refresh_token) >= 33 AND substring(refresh_token FROM 1 FOR 1) = '\x01'::bytea);
