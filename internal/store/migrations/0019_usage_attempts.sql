-- Pre-dispatch accounting evidence. An unresolved attempt is a durable fence,
-- not evidence that the model was actually contacted or of measured usage.
CREATE TABLE usage_attempts (
    id TEXT PRIMARY KEY NOT NULL CHECK (length(id) = 26),
    agent_id TEXT NOT NULL UNIQUE REFERENCES agents(id) ON DELETE RESTRICT,
    at TEXT NOT NULL,
    routine_id TEXT,
    project_id TEXT,
    node_id TEXT,
    provider TEXT NOT NULL,
    model TEXT NOT NULL CHECK (length(model) > 0),
    estimated_tokens INTEGER NOT NULL CHECK (estimated_tokens > 0)
);
