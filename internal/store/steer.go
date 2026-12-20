package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"calango/internal/core"
)

// AdmitSteeredRun makes accepted guidance durable before its predecessor can
// finish. A queued predecessor is stopped in the same transaction; an active
// predecessor keeps its slot until the existing cancellation path settles it.
func (s *Store) AdmitSteeredRun(ctx context.Context, run core.Run, audit *core.AuditEvent, at time.Time) error {
	if run.SteerOf == "" {
		return fmt.Errorf("%w: continuation needs a predecessor", core.ErrInvalidInput)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin continuation admission: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	old, err := scanRun(tx.QueryRowContext(ctx, `SELECT `+runColumns+` FROM runs WHERE id = ?`, run.SteerOf))
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: continuation predecessor", core.ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("read continuation predecessor: %w", err)
	}
	if old.AgentID != run.AgentID || old.ConversationID != run.ConversationID || old.SourceMessageID != run.SourceMessageID || old.TaskID != run.TaskID {
		return fmt.Errorf("%w: continuation changed its predecessor scope", core.ErrInvalidInput)
	}
	switch old.Status {
	case core.RunQueued:
		if _, err := tx.ExecContext(ctx, `UPDATE runs SET status = 'stopped', ended_at = ?
			WHERE id = ? AND status = 'queued'`, at.UTC().Format(usageTimeLayout), old.ID); err != nil {
			return fmt.Errorf("stop queued predecessor: %w", err)
		}
	case core.RunRunning, core.RunWaitingApproval:
		// The conversations service cancels the active process only after commit.
	default:
		return fmt.Errorf("%w: continuation predecessor is terminal", core.ErrConflict)
	}
	if err := persistRunTx(ctx, tx, nil, run, audit); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit continuation admission: %w", err)
	}
	return nil
}
