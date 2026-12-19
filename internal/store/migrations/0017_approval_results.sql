-- Sealed results of approved connector writes (issues #54 and #57).
-- A result is an envelope produced by internal/vault; no plain-text column exists.
-- The row is bound to one approval, owner, agent and run. It is written in the same
-- transaction as the approval receipt, so a receipt either has its result or is
-- explicitly recorded as completed without one. expires_at bounds retention; the
-- gateway never returns an expired row.

CREATE TABLE approval_results (
    approval_id TEXT PRIMARY KEY NOT NULL CHECK (length(approval_id) = 26)
        REFERENCES approvals(id) ON DELETE CASCADE,
    owner_id    TEXT NOT NULL CHECK (length(owner_id) > 0),
    agent_id    TEXT NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    run_id      TEXT NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    ciphertext  TEXT NOT NULL CHECK (length(ciphertext) > 0),
    key_version INTEGER NOT NULL CHECK (key_version >= 1),
    size_bytes  INTEGER NOT NULL CHECK (size_bytes > 0),
    created_at  TEXT NOT NULL,
    expires_at  TEXT NOT NULL
);

CREATE INDEX approval_results_expiry_idx ON approval_results(expires_at);
CREATE INDEX approval_results_owner_idx ON approval_results(owner_id);