-- River v0.51.2, main migration 008 (ADR 0017): the output of
-- `river migrate-get --version 8 --up`, unchanged. Only the goose
-- annotations are ours, and the grants at the end (ADR 0014).

-- +goose Up

-- River main migration 008 [up]
-- No-op. Postgres sequences already prevent automatically generated job IDs
-- from being reused.
SELECT 1;
