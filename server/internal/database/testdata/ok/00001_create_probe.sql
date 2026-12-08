-- +goose Up
CREATE TABLE probe (id integer PRIMARY KEY);
-- {{ trigger.subject }} must reach PostgreSQL untouched (ADR 0017).

-- +goose Down
DROP TABLE probe;
