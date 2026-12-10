-- River v0.51.2, main migration 003 (ADR 0017): the output of
-- `river migrate-get --version 3 --up`, unchanged. Only the goose
-- annotations are ours: this version creates no table, so no grant.

-- +goose Up

-- River main migration 003 [up]
ALTER TABLE river_job ALTER COLUMN tags SET DEFAULT '{}';
UPDATE river_job SET tags = '{}' WHERE tags IS NULL;
ALTER TABLE river_job ALTER COLUMN tags SET NOT NULL;
