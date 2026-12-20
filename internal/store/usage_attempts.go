package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"calango/internal/gateway"
)

var _ gateway.AttemptJournal = (*Store)(nil)

// CheckUsageAttempt is a read-only early refusal before account admission.
// It is not itself an admission or proof of quiescence.
func (s *Store) CheckUsageAttempt(ctx context.Context, agentID string) error {
	var pending bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM usage_attempts WHERE agent_id = ?)`, agentID).Scan(&pending); err != nil {
		return fmt.Errorf("read pending usage attempt: %w", err)
	}
	if pending {
		return fmt.Errorf("%w: unresolved usage attempt", gateway.ErrLedger)
	}
	return nil
}

// BeginUsageAttempt is the last durable gate before model dispatch. The
// transaction serializes writers, rechecks the current budget and prevents
// another unsettled attempt for the same agent, even in another process.
func (s *Store) BeginUsageAttempt(ctx context.Context, a gateway.UsageAttempt) error {
	if a.EstimatedTokens <= 0 || a.At.IsZero() {
		return errors.New("invalid usage attempt")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin usage attempt: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	from := time.Date(a.At.UTC().Year(), a.At.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	var limit, used int64
	err = tx.QueryRowContext(ctx, `SELECT token_limit_month,
		COALESCE((SELECT SUM(tokens_in + tokens_out) FROM usage
			WHERE agent_id = agents.id AND at >= ? AND at < ?), 0)
		FROM agents WHERE id = ?`, from.Format(usageTimeLayout),
		from.AddDate(0, 1, 0).Format(usageTimeLayout), a.Caller.AgentID).Scan(&limit, &used)
	if errors.Is(err, sql.ErrNoRows) {
		return gateway.ErrUnknownAgent
	}
	if err != nil {
		return fmt.Errorf("read usage attempt budget: %w", err)
	}
	if used < 0 || limit <= 0 || used > limit || a.EstimatedTokens > limit-used {
		return gateway.ErrBudgetExceeded
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO usage_attempts
		(id, agent_id, at, routine_id, project_id, node_id, provider, model, estimated_tokens)
		SELECT ?, ?, ?, ?, ?, ?, ?, ?, ?
		WHERE NOT EXISTS (SELECT 1 FROM usage_attempts WHERE agent_id = ? OR id = ?)
		AND NOT EXISTS (SELECT 1 FROM usage WHERE id = ?)`,
		a.ID, a.Caller.AgentID, a.At.UTC().Format(usageTimeLayout),
		nullIfEmpty(a.Caller.RoutineID), nullIfEmpty(a.Caller.ProjectID), nullIfEmpty(a.Caller.NodeID),
		a.Provider, a.Model, a.EstimatedTokens, a.Caller.AgentID, a.ID, a.ID)
	if err != nil {
		return fmt.Errorf("insert usage attempt: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil || n != 1 {
		return fmt.Errorf("%w: unresolved usage attempt or duplicate usage identity", gateway.ErrLedger)
	}
	return tx.Commit()
}

// SettleUsageAttempt writes usage and removes the same pending attempt in one
// transaction. A mismatched identity, duplicate settlement or write failure
// must not erase the durable fence.
func (s *Store) SettleUsageAttempt(ctx context.Context, rec gateway.Record) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin usage settlement: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `DELETE FROM usage_attempts
		WHERE id = ? AND agent_id = ? AND at = ? AND provider = ? AND model = ?
		AND COALESCE(routine_id, '') = ? AND COALESCE(project_id, '') = ? AND COALESCE(node_id, '') = ?`,
		rec.ID, rec.Caller.AgentID, rec.At.UTC().Format(usageTimeLayout), rec.Provider, rec.Model,
		rec.Caller.RoutineID, rec.Caller.ProjectID, rec.Caller.NodeID)
	if err != nil {
		return fmt.Errorf("match usage attempt: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil || n != 1 {
		return fmt.Errorf("%w: usage settlement has no matching pending attempt", gateway.ErrLedger)
	}
	if err := insertUsage(ctx, tx, rec); err != nil {
		return err
	}
	return tx.Commit()
}
