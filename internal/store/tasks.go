package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"calango/internal/core"
)

const taskSelect = `SELECT t.id, t.owner_id, t.title, t.description, t.agent_id,
	t.origin, t.source_run_id, t.state, t.revision, t.created_at, t.updated_at, t.deleted_at,
	COALESCE(source.agent_id, ''), COALESCE(latest.id, ''), COALESCE(latest.status, '')
	FROM tasks t
	LEFT JOIN runs source ON source.id = t.source_run_id
	LEFT JOIN runs latest ON latest.rowid = (SELECT MAX(r.rowid) FROM runs r WHERE r.task_id = t.id)`

func (s *Store) GetTaskByKey(ctx context.Context, ownerID, key string) (core.Task, error) {
	return taskResult(s.db.QueryRowContext(ctx, taskSelect+` WHERE t.owner_id = ? AND t.creation_key = ?`, ownerID, key))
}

// InsertTask rechecks the key inside the write transaction, so concurrent
// creation requests return one task and append only one creation audit record.
func (s *Store) InsertTask(ctx context.Context, t core.Task, key string, ev core.AuditEvent) (core.Task, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return core.Task{}, fmt.Errorf("begin task creation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	previous, err := taskResult(tx.QueryRowContext(ctx, taskSelect+` WHERE t.owner_id = ? AND t.creation_key = ?`, t.OwnerID, key))
	if err == nil {
		if previous.DeletedAt != nil {
			return core.Task{}, fmt.Errorf("%w: creation key belongs to a deleted task", core.ErrConflict)
		}
		return previous, nil
	}
	if !errors.Is(err, core.ErrNotFound) {
		return core.Task{}, err
	}
	if err := validateTaskAgent(ctx, tx, t.OwnerID, t.AgentID); err != nil {
		return core.Task{}, err
	}
	if t.SourceRunID != "" {
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM runs r JOIN agents a ON a.id = r.agent_id
			WHERE r.id = ? AND a.owner_id = ?`, t.SourceRunID, t.OwnerID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return core.Task{}, fmt.Errorf("%w: source run", core.ErrNotFound)
		}
		if err != nil {
			return core.Task{}, fmt.Errorf("authorize task source run: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO tasks
		(id, owner_id, title, description, agent_id, origin, source_run_id, state,
		revision, creation_key, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.OwnerID, t.Title, t.Description, nullIfEmpty(t.AgentID), t.Origin,
		nullIfEmpty(t.SourceRunID), string(t.State), t.Revision, key,
		t.CreatedAt.UTC().Format(usageTimeLayout), t.UpdatedAt.UTC().Format(usageTimeLayout)); err != nil {
		return core.Task{}, fmt.Errorf("insert task: %w", err)
	}
	if err := insertAudit(ctx, tx, ev); err != nil {
		return core.Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return core.Task{}, fmt.Errorf("commit task creation: %w", err)
	}
	return s.GetTask(ctx, t.OwnerID, t.ID)
}

func (s *Store) GetTask(ctx context.Context, ownerID, id string) (core.Task, error) {
	return taskResult(s.db.QueryRowContext(ctx, taskSelect+` WHERE t.id = ? AND t.owner_id = ? AND t.deleted_at IS NULL`, id, ownerID))
}

func (s *Store) ListTasks(ctx context.Context, ownerID string) ([]core.Task, error) {
	rows, err := s.db.QueryContext(ctx, taskSelect+` WHERE t.owner_id = ? AND t.deleted_at IS NULL
		ORDER BY t.created_at DESC, t.id DESC`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]core.Task, 0)
	for rows.Next() {
		t, err := taskResult(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}
	return out, nil
}

func (s *Store) ReplaceTask(ctx context.Context, t core.Task, expected int64, ev core.AuditEvent) (core.Task, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return core.Task{}, fmt.Errorf("begin task update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	current, err := taskResult(tx.QueryRowContext(ctx, taskSelect+` WHERE t.id = ? AND t.owner_id = ? AND t.deleted_at IS NULL`, t.ID, t.OwnerID))
	if err != nil {
		return core.Task{}, err
	}
	if current.Revision != expected {
		return core.Task{}, fmt.Errorf("%w: task revision changed", core.ErrConflict)
	}
	if current.State != t.State || current.AgentID != t.AgentID {
		if err := requireTaskIdle(ctx, tx, t.ID); err != nil {
			return core.Task{}, err
		}
	}
	if err := validateTaskAgent(ctx, tx, t.OwnerID, t.AgentID); err != nil {
		return core.Task{}, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE tasks SET title = ?, description = ?, agent_id = ?,
		state = ?, revision = ?, updated_at = ? WHERE id = ? AND owner_id = ? AND revision = ? AND deleted_at IS NULL`,
		t.Title, t.Description, nullIfEmpty(t.AgentID), string(t.State), t.Revision,
		t.UpdatedAt.UTC().Format(usageTimeLayout), t.ID, t.OwnerID, expected)
	if err != nil {
		return core.Task{}, fmt.Errorf("update task: %w", err)
	}
	if err := requireOneRow(res, "task "+t.ID); err != nil {
		return core.Task{}, err
	}
	if err := insertAudit(ctx, tx, ev); err != nil {
		return core.Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return core.Task{}, fmt.Errorf("commit task update: %w", err)
	}
	return s.GetTask(ctx, t.OwnerID, t.ID)
}

// DeleteTask preserves the row, run references and audit history. Admission and
// deletion use the same immediate write transaction boundary.
func (s *Store) DeleteTask(ctx context.Context, ownerID, id string, expected int64, ev core.AuditEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin task deletion: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	current, err := taskResult(tx.QueryRowContext(ctx, taskSelect+` WHERE t.id = ? AND t.owner_id = ?`, id, ownerID))
	if err != nil {
		return err
	}
	if current.DeletedAt != nil {
		return nil
	}
	if current.Revision != expected {
		return fmt.Errorf("%w: task revision changed", core.ErrConflict)
	}
	if err := requireTaskIdle(ctx, tx, id); err != nil {
		return err
	}
	at := ev.At.UTC().Format(usageTimeLayout)
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET deleted_at = ?, updated_at = ?, revision = ?
		WHERE id = ? AND owner_id = ? AND revision = ?`, at, at, expected+1, id, ownerID, expected); err != nil {
		return fmt.Errorf("delete task: %w", err)
	}
	ev.Facts = map[string]any{"revision": strconv.FormatInt(expected+1, 10), "state": current.State}
	if err := insertAudit(ctx, tx, ev); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit task deletion: %w", err)
	}
	return nil
}

func validateTaskAgent(ctx context.Context, tx *sql.Tx, ownerID, agentID string) error {
	if agentID == "" {
		return nil
	}
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM agents WHERE id = ? AND owner_id = ?`, agentID, ownerID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: task agent", core.ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("authorize task agent: %w", err)
	}
	return nil
}

func requireTaskIdle(ctx context.Context, tx *sql.Tx, id string) error {
	var active bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM runs WHERE task_id = ?
		AND status IN ('queued', 'running', 'waiting_approval'))`, id).Scan(&active); err != nil {
		return fmt.Errorf("read task executions: %w", err)
	}
	if active {
		return fmt.Errorf("%w: stop active task runs before closing, deleting or changing the assignee", core.ErrConflict)
	}
	return nil
}

func (s *Store) ListTaskRuns(ctx context.Context, ownerID, id string) ([]core.Run, error) {
	if err := s.authorizeTaskHistory(ctx, ownerID, id); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+runColumns+` FROM runs WHERE task_id = ? ORDER BY rowid`, id)
	if err != nil {
		return nil, fmt.Errorf("list task runs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]core.Run, 0)
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, fmt.Errorf("read task run: %w", err)
		}
		out = append(out, run)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task runs: %w", err)
	}
	return out, nil
}

func (s *Store) TaskHistory(ctx context.Context, ownerID, id string) ([]core.AuditEvent, error) {
	if err := s.authorizeTaskHistory(ctx, ownerID, id); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, at, actor_kind, COALESCE(actor_id, ''), action, subject, facts_json
		FROM audit_log WHERE subject = ? ORDER BY rowid`, "task:"+id)
	if err != nil {
		return nil, fmt.Errorf("list task history: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]core.AuditEvent, 0)
	for rows.Next() {
		var ev core.AuditEvent
		var at, facts string
		if err := rows.Scan(&ev.ID, &at, &ev.ActorKind, &ev.ActorID, &ev.Action, &ev.Subject, &facts); err != nil {
			return nil, fmt.Errorf("read task history: %w", err)
		}
		if ev.At, err = parseStoredTime(at); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(facts), &ev.Facts); err != nil {
			return nil, fmt.Errorf("decode task audit facts: %w", err)
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task history: %w", err)
	}
	return out, nil
}

func (s *Store) authorizeTaskHistory(ctx context.Context, ownerID, id string) error {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM tasks WHERE id = ? AND owner_id = ?`, id, ownerID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: task", core.ErrNotFound)
	}
	return err
}

// validateTaskAdmission runs before inserting the source message or run, while
// deletion/reassignment cannot pass their own write boundary concurrently.
func validateTaskAdmission(ctx context.Context, tx *sql.Tx, run core.Run, ev *core.AuditEvent) error {
	t, err := taskResult(tx.QueryRowContext(ctx, taskSelect+` WHERE t.id = ? AND t.deleted_at IS NULL`, run.TaskID))
	if err != nil {
		return err
	}
	var one int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM agents a
		JOIN conversation_members m ON m.member_id = a.id AND m.member_kind = 'agent'
		WHERE a.id = ? AND a.owner_id = ? AND m.conversation_id = ?`,
		run.AgentID, t.OwnerID, run.ConversationID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: task run agent or conversation", core.ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("authorize task run: %w", err)
	}
	if t.State != core.TaskOpen || (t.AgentID != "" && t.AgentID != run.AgentID) {
		return fmt.Errorf("%w: task is closed or assigned to another agent", core.ErrConflict)
	}
	ev.ActorKind, ev.ActorID = core.AuthorPerson, t.OwnerID
	ev.Action, ev.Subject = "task.run_admitted", "task:"+t.ID
	ev.Facts = map[string]any{"revision": strconv.FormatInt(t.Revision, 10), "run_id": run.ID, "agent_id": run.AgentID}
	return nil
}

func taskResult(row rowScanner) (core.Task, error) {
	var t core.Task
	var agent, source, deleted sql.NullString
	var state, created, updated, latest string
	err := row.Scan(&t.ID, &t.OwnerID, &t.Title, &t.Description, &agent, &t.Origin, &source,
		&state, &t.Revision, &created, &updated, &deleted, &t.SourceAgentID, &t.LatestRunID, &latest)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Task{}, fmt.Errorf("%w: task", core.ErrNotFound)
	}
	if err != nil {
		return core.Task{}, fmt.Errorf("read task: %w", err)
	}
	t.AgentID, t.SourceRunID, t.State, t.LatestStatus = agent.String, source.String, core.TaskState(state), core.RunStatus(latest)
	if t.CreatedAt, err = parseStoredTime(created); err != nil {
		return core.Task{}, err
	}
	if t.UpdatedAt, err = parseStoredTime(updated); err != nil {
		return core.Task{}, err
	}
	if t.DeletedAt, err = optionalTime(deleted); err != nil {
		return core.Task{}, err
	}
	return t, nil
}
