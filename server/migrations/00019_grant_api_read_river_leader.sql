-- +goose Up

-- GET /health tells whether the hooks run from the lease of the River leader:
-- a lease still valid means that a worker runs (ADR 0026). The API only reads
-- it. The table holds the id of the leader and the end of its lease, no user
-- data and no secret.
GRANT SELECT ON river_leader TO area_api;
