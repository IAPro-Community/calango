-- Skills proposed by an agent or by the person, approved before use (issue #124).
-- A skill is versioned and scoped to the account or to one agent. Deletion is
-- logical (deleted_at); proposals carry expires_at and expire without being approved.
-- Times are RFC 3339 UTC text, the same layout as the other tables.

CREATE TABLE skills (
    id           TEXT PRIMARY KEY CHECK (length(id) = 26),
    owner_id     TEXT NOT NULL CHECK (length(owner_id) > 0),
    scope        TEXT NOT NULL CHECK (scope IN ('account', 'agent')),
    agent_id     TEXT REFERENCES agents(id) ON DELETE CASCADE,
    name         TEXT NOT NULL CHECK (length(trim(name)) > 0),
    description  TEXT NOT NULL DEFAULT '',
    body_md      TEXT NOT NULL CHECK (length(trim(body_md)) > 0),
    source       TEXT NOT NULL CHECK (source IN ('user', 'agent', 'import')),
    status       TEXT NOT NULL CHECK (status IN ('proposed', 'active', 'inactive', 'rejected', 'expired')),
    version      INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    content_hash TEXT NOT NULL CHECK (length(content_hash) > 0),
    approved_at  TEXT,
    expires_at   TEXT,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    deleted_at   TEXT,
    CHECK ((scope = 'account') = (agent_id IS NULL))
);

CREATE INDEX skills_owner_deleted_idx ON skills (owner_id, deleted_at);
CREATE INDEX skills_owner_hash_idx ON skills (owner_id, content_hash);
