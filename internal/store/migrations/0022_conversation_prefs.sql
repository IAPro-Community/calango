-- Per-owner organization of conversations (issue #220): pinned, archived and the
-- last read marker used to count unread agent messages. Local to the owner;
-- archiving never cancels a run nor deletes history. Times are RFC 3339 UTC text.

CREATE TABLE conversation_prefs (
    owner_id        TEXT NOT NULL CHECK (length(owner_id) > 0),
    conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    pinned          INTEGER NOT NULL DEFAULT 0 CHECK (pinned IN (0, 1)),
    archived        INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
    last_read_at    TEXT,
    updated_at      TEXT NOT NULL,
    PRIMARY KEY (owner_id, conversation_id)
);
