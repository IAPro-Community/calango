-- ADE projects (#82) and task worktrees (#83). A project is an authorized
-- repository directory owned by one owner; a worktree is an isolated branch
-- created for a task from that repository.
CREATE TABLE ade_projects (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL,
  name TEXT NOT NULL,
  repo_path TEXT NOT NULL,
  default_base TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE (owner_id, repo_path)
);

CREATE TABLE ade_worktrees (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL,
  project_id TEXT NOT NULL REFERENCES ade_projects(id) ON DELETE CASCADE,
  task_id TEXT NOT NULL DEFAULT '',
  branch TEXT NOT NULL,
  path TEXT NOT NULL,
  base_commit TEXT NOT NULL,
  state TEXT NOT NULL DEFAULT 'active',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE (owner_id, path),
  UNIQUE (owner_id, project_id, branch)
);

CREATE INDEX ade_worktrees_task ON ade_worktrees(owner_id, task_id);
