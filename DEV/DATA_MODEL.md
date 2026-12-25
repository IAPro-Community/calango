# Data model

Database: SQLite per node (`modernc.org/sqlite`). IDs are ULID text. Dates in UTC, RFC 3339. This is the target version for phases 1–3; migrations create the tables as the modules come in.

## Tables

### Identity and devices
- `accounts(id, email, plan, created_at)` — local mirror of the account (source of truth in Calango Cloud).
- `nodes(id, account_id, kind['pc'|'vps'], name, tailnet_addr, last_seen_at, version)`
- `devices(id, account_id, name, platform['desktop'|'ios'|'android'|'web'], token_hash, scopes, created_at, last_seen_at, revoked_at)`
- `pairing_codes(code_hash, expires_at, used_at)`

### Agents
- `agents(id, owner_id, name, role, instructions, harness, model, reasoning_effort, run_on['pc'|'vps'|'auto'], token_limit_month, approval_level['always'|'sensitive'|'trusted'], paused, created_at, updated_at)`
- `agent_tools(agent_id, connector_id, tool_name, access['none'|'read'|'write'])`
- `node_state(id CHECK id = 1, global_paused 0|1, updated_at)`: node-wide switches, one row (migration 0002). Per-agent `paused` stays 0 in V1.

### Conversations
- `conversations(id, kind['dm'|'channel'], title, created_at)`
- `conversation_members(conversation_id, member_kind['person'|'agent'], member_id, joined_at)` (migration 0003; the conversation cannot be deleted while members exist)
- `messages(id, conversation_id, thread_id, author_kind, author_id, body, created_at)`
- `runs(id, agent_id, conversation_id, source_message_id, idempotency_key, trigger['message'|'routine'|'task'], node_id, status['queued'|'running'|'done'|'failed'|'stopped'|'waiting_approval'], tokens_in, tokens_out, cost_micros, cost_status['known'|'estimated'|'unknown'], started_at, ended_at, error_code, instructions, retry_of, steer_of, task_id)` — the stored run key is globally unique in the existing node schema; replay is checked against its conversation/task and authorized owner. `retry_of` and `steer_of` preserve lineage. Optional `task_id` is migration0020. Admission/FIFO order is SQLite rowid, not a lexical ULID comparison.
- `run_steps(id, run_id, seq, kind['thought'|'tool_call'|'tool_result'|'text'], payload_json, created_at)`

### Routines and tasks
- `routines(id, owner_id, agent_id, name, prompt, trigger_kind['cron'|'interval'|'event'], schedule, run_on['pc'|'vps'|'auto'], quiet_start, quiet_end, max_retries[0–5], notify_on['always'|'news'|'failure'], paused, next_run_at, created_at, updated_at)` — migration `0005`. `event` is planned for phase 3 and is not allowed by the migration yet.
- `routine_runs(id, routine_id, occurrence_id, scheduled_for, run_id, attempt, status['pending'|'running'|'done'|'failed'], had_news, last_error, next_attempt_at, created_at, updated_at)` — `UNIQUE(routine_id, occurrence_id)`; `occurrence_id` is `routine_id@<scheduled time, UTC RFC 3339>`. `attempt` counts executions; a retry reuses the row. Columns beyond the first draft: `prompt`, `next_attempt_at`, `last_error`.
- `tasks(id, owner_id, title, description, agent_id NULL, origin['manual'|'run_reference'], source_run_id NULL, state['open'|'done'|'cancelled'], revision, creation_key, created_at, updated_at, deleted_at NULL)` — migration0020. `UNIQUE(owner_id, creation_key)` makes creation replay durable. The earlier `todo/doing/done` draft mixed editorial and execution state; this implementation separates them instead of treating one successful run as a completed task.

Task backend invariants:
- The authenticated owner controls the scope. An assigned agent, source run, conversation and every associated execution must agree with that owner. A source run identifies provenance; arbitrary submitted text is not thereby certified as agent-authored.
- Editorial `open/done/cancelled` is independent from the actual `queued/running/waiting_approval/done/failed/stopped` status of each run. Task reads project the latest persisted run; history contains all runs, not one overwritten pointer.
- `POST /v1/tasks` never dispatches. Sending a conversation message with `task_id` commits message, run association and audit together before using the existing gateway/queue. No new scheduler or SDK execution engine is introduced.
- Metadata replacement uses an expected positive int64 revision, encoded as a decimal string over JSON to avoid JavaScript precision loss. Closing, reassigning or deleting while queued/active/approval-waiting work exists is rejected in the same database write boundary as admission.
- Deletion is a tombstone. Historical runs/audit remain owner-readable; the original creation key cannot revive the task. Audit facts contain revisions, state and identifiers, never free-form title/description.
- Accepted steer is persisted before cancelling its active predecessor; stopping a queued predecessor and admitting its continuation are atomic. Restart marks queued descendants of an interrupted ancestor as failed/interrupted, including chains through stopped intermediate runs, rather than dispatching uncertain work again.
- Task endpoints and task-run mutations require bearer/device authorization. The Web pilot cookie allowlist is not expanded. This does not make conversation text or existing owner events a separate confidentiality domain.
- The backend contract does not approve a new Board interface. Frame/product validation under `design.md` and the visual acceptance criteria of207 remain separate.

### Approvals and audit
- `approvals(id, run_id, agent_id, seq, action, target, args_json, action_digest, expires_at, status['pending'|'approved'|'denied'|'expired'], outcome['completed'|'failed'|'not_run'|null], outcome_reason, decided_by_device_id, decided_at, created_at)` — snapshot columns (`run_id`, `agent_id`, `seq`, `action`, `target`, `args_json`, `action_digest`, `expires_at`, `created_at`) are immutable; `status` and `outcome` change once. `action_digest` is the SHA-256 of the canonical payload that was approved.
- `approval_rules(agent_id, action, decision['always_allow'], created_at)`
- `audit_log(id, at, actor_kind, actor_id, action, subject, facts_json)` — append-only.

### Memory, skills, connectors, vault
- `memories(id, owner_id, scope['account'|'agent'], agent_id NULL, kind['fact'|'preference'|'decision'], text, created_at, updated_at, deleted_at)` — migration `0006`. `agent_id` is set only for agent scope (`CHECK`) and cascades on agent delete. Deletion is logical; `PurgeMemories` removes rows deleted before the retention cutoff. The `project` scope, `scope_id` and `source_run_id` from the first draft are pending (no `projects` table yet).
- `skills(id, name, description, body_md, source['user'|'agent'|'import'], approved)` — not created yet (issue #124). Skills imported from Claude Code and Codex are not rows: their metadata is in `<data-dir>/skills/index.json` and their files in `<data-dir>/skills/store/` (ADR 0022, `SPECS/modules/skills.md`).
- `connectors(id, kind['mcp_stdio'|'mcp_http'], name, config_json, secret_ref)`
- `vault_items(id, name, secret_ref, created_at)` — the value stays in the OS vault; only the reference is here.

### Usage
- `usage(id, at, agent_id, routine_id, project_id, node_id, provider, model, tokens_in, tokens_out, cost_micros NULL, cost_status['known'|'estimated'|'unknown'], pricing_version)` — unknown pricing is not zero cost.

### ADE
- `projects(id, name, repo_path, remote_url, run_on, created_at)`
- `worktrees(id, project_id, task_id, branch, path, node_id, status)`

### Replication
- `events(id, node_id, seq, at, type, entity, entity_id, payload_json)` — append-only log; `(node_id, seq)` is unique.
- `peers(node_id, last_applied_seq)`

## Real-time events (`/v1/events`, WebSocket)

Target vocabulary: `message.created`, `run.started`, `run.step`, `run.finished`, `approval.requested`, `approval.decided`, `routine.fired`, `routine.failed`, `task.updated`, `node.online`, `node.offline`, `usage.threshold`. This is not a claim that every target event is emitted. Task metadata/history are read from their durable REST endpoints; actual run events carry TaskID and remain the execution source of truth.

Format: `{ "type": "...", "at": "...", "node_id": "...", "data": { ... } }`. The client may reconnect and read again, because the sequence of steps and the persisted transitions are the source of truth.
