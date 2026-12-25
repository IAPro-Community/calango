-- Idempotent agent creation (issue #123): an optional caller key scoped to the
-- owner. Repeating the same key returns the agent already created instead of
-- creating a second one. NULL keys are not compared (multiple NULLs allowed).

ALTER TABLE agents ADD COLUMN creation_key TEXT;
CREATE UNIQUE INDEX agents_owner_creation_key_idx ON agents(owner_id, creation_key) WHERE creation_key IS NOT NULL;
