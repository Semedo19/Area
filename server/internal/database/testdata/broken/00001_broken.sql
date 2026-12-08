-- +goose Up
CREATE TABLE probe_broken (id integer PRIMARY KEY);
SELECT * FROM table_that_does_not_exist;
