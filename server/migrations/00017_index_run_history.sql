-- +goose Up

-- Serves the history of the runs of one workflow (#73): GET /runs?workflow_id=
-- reads them the latest first, page by page, and starts each page after the
-- (created_at, id) of the last run of the previous one. The index of UNIQUE
-- (workflow_id, occurrence_id) finds the runs of a workflow, but not in that
-- order: without this one, PostgreSQL would read and sort every run of the
-- workflow for each page. id breaks the ties of the runs that the scheduler
-- creates in one transaction, which share created_at (now()). GET /runs
-- without workflow_id sorts the runs of all the workflows of the user: this
-- index does not give that order, and each page reads all their runs.
CREATE INDEX run_history_idx ON run (workflow_id, created_at DESC, id DESC);
