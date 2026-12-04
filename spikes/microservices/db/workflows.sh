#!/bin/sh
set -e
psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v p="$APP_PASSWORD" <<'SQL'
CREATE TABLE workflows (id BIGSERIAL PRIMARY KEY, user_id BIGINT NOT NULL);
CREATE ROLE workflows LOGIN PASSWORD :'p';
GRANT SELECT, INSERT, DELETE ON workflows TO workflows;
GRANT USAGE ON SEQUENCE workflows_id_seq TO workflows;
SQL
