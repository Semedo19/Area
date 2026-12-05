-- Une ligne par run mis en file. Les compteurs servent aux mesures du PoC (voir cmd/worker).
CREATE TABLE runs (
    id            bigserial   PRIMARY KEY,
    created_at    timestamptz NOT NULL DEFAULT now(),
    started_count integer     NOT NULL DEFAULT 0,
    executions    integer     NOT NULL DEFAULT 0,
    finished_at   timestamptz
);
