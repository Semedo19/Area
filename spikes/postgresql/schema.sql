CREATE TABLE users (
    id    SERIAL PRIMARY KEY,
    email TEXT NOT NULL
);

CREATE TABLE workflows (
    id      SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users (id),
    name    TEXT NOT NULL
);

CREATE TABLE nodes (
    id          SERIAL PRIMARY KEY,
    workflow_id INTEGER NOT NULL REFERENCES workflows (id),
    position    INTEGER NOT NULL,
    kind        TEXT NOT NULL,
    type        TEXT NOT NULL
);

CREATE TABLE events (
    id          SERIAL PRIMARY KEY,
    service     TEXT NOT NULL,
    external_id TEXT NOT NULL,
    UNIQUE (service, external_id)
);
