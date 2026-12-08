-- +goose Up
-- Holds its transaction long enough for concurrent runs to overlap.
SELECT pg_sleep(1);
CREATE TABLE probe_slow (id integer PRIMARY KEY);

-- +goose Down
DROP TABLE probe_slow;
