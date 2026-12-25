CREATE TABLE tasks (
    id TEXT PRIMARY KEY NOT NULL CHECK (length(id) = 26),
    owner_id TEXT NOT NULL CHECK (length(owner_id) > 0),
    title TEXT NOT NULL CHECK (length(trim(title)) > 0),
    description TEXT NOT NULL DEFAULT '',
    agent_id TEXT REFERENCES agents(id) ON DELETE RESTRICT,
    origin TEXT NOT NULL CHECK (origin IN ('manual', 'run_reference')),
    source_run_id TEXT REFERENCES runs(id) ON DELETE RESTRICT,
    state TEXT NOT NULL CHECK (state IN ('open', 'done', 'cancelled')),
    revision INTEGER NOT NULL CHECK (revision > 0),
    creation_key TEXT NOT NULL CHECK (length(creation_key) BETWEEN 1 AND 200),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    deleted_at TEXT,
    UNIQUE (owner_id, creation_key),
    CHECK ((origin = 'manual' AND source_run_id IS NULL)
        OR (origin = 'run_reference' AND source_run_id IS NOT NULL))
);

CREATE INDEX tasks_owner_created_idx ON tasks(owner_id, created_at, id);

ALTER TABLE runs ADD COLUMN task_id TEXT REFERENCES tasks(id) ON DELETE RESTRICT;
CREATE INDEX runs_task_idx ON runs(task_id);
CREATE INDEX audit_log_subject_idx ON audit_log(subject);
CREATE INDEX runs_steer_idx ON runs(steer_of);
