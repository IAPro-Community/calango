package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"calango/internal/core"
)

const approvalResultColumns = `approval_id, owner_id, agent_id, run_id, ciphertext, key_version,
	size_bytes, created_at, expires_at`

// ApprovalResult is the sealed payload of one completed approval. The payload is an
// envelope from internal/vault; the store never sees plain text.
type ApprovalResult struct {
	ApprovalID string
	OwnerID    string
	AgentID    string
	RunID      string
	Ciphertext string
	KeyVersion int
	SizeBytes  int64
	CreatedAt  time.Time
	ExpiresAt  time.Time
}

// GetApprovalResult returns the result only when it belongs to an approval of the
// owner, and the stored scope still matches the approval's agent and run. Expiry is
// left to the caller, which owns the clock.
func (s *Store) GetApprovalResult(ctx context.Context, ownerID, approvalID string) (ApprovalResult, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+approvalResultColumns+` FROM approval_results
		WHERE approval_id = ? AND owner_id = ?
		AND EXISTS (
			SELECT 1 FROM approvals a JOIN agents ag ON ag.id = a.agent_id
			WHERE a.id = approval_results.approval_id
			AND ag.owner_id = approval_results.owner_id
			AND approval_results.agent_id = a.agent_id
			AND approval_results.run_id = a.run_id
		)`, approvalID, ownerID)
	res, err := scanApprovalResult(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ApprovalResult{}, fmt.Errorf("%w: approval result %s", core.ErrNotFound, approvalID)
	}
	if err != nil {
		return ApprovalResult{}, fmt.Errorf("read approval result %s: %w", approvalID, err)
	}
	return res, nil
}

// ListApprovalResults returns every stored result of the owner, for rotation.
func (s *Store) ListApprovalResults(ctx context.Context, ownerID string) ([]ApprovalResult, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+approvalResultColumns+` FROM approval_results
		WHERE owner_id = ? ORDER BY created_at, approval_id`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list approval results: %w", err)
	}
	defer rows.Close()
	var out []ApprovalResult
	for rows.Next() {
		res, err := scanApprovalResult(rows)
		if err != nil {
			return nil, fmt.Errorf("scan approval result: %w", err)
		}
		out = append(out, res)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate approval results: %w", err)
	}
	return out, nil
}

// ReplaceApprovalResultCiphertext moves one stored result to a new envelope. The
// update is a compare-and-set on the version that was read, so two rotations cannot
// overwrite each other; zero rows means the row changed and the caller must re-read.
func (s *Store) ReplaceApprovalResultCiphertext(ctx context.Context, approvalID, ciphertext string, fromVersion, toVersion int) error {
	res, err := s.db.ExecContext(ctx, `UPDATE approval_results SET ciphertext = ?, key_version = ?
		WHERE approval_id = ? AND key_version = ?`, ciphertext, toVersion, approvalID, fromVersion)
	if err != nil {
		return fmt.Errorf("rotate approval result %s: %w", approvalID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("count rotated approval result %s: %w", approvalID, err)
	}
	if n == 0 {
		return fmt.Errorf("%w: approval result %s is no longer at key version %d", core.ErrConflict, approvalID, fromVersion)
	}
	return nil
}

// ConsumeApprovalResult removes one stored result when it is still the same envelope
// the reader opened: the ciphertext and the key version must match. The delete is the
// single consumption point of the result, so two readers racing for the same approval
// never both receive the payload. Zero rows means another reader consumed it first or
// the row was rotated in between, and the caller must not return the payload.
func (s *Store) ConsumeApprovalResult(ctx context.Context, approvalID, ciphertext string, keyVersion int) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM approval_results
		WHERE approval_id = ? AND ciphertext = ? AND key_version = ?`, approvalID, ciphertext, keyVersion)
	if err != nil {
		return false, fmt.Errorf("consume approval result %s: %w", approvalID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("count consumed approval result %s: %w", approvalID, err)
	}
	return n == 1, nil
}

// DeleteExpiredApprovalResults removes results whose retention ended at or before now.
// A result that cannot be opened still expires; its receipt remains.
func (s *Store) DeleteExpiredApprovalResults(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM approval_results WHERE expires_at <= ?`,
		now.UTC().Format(usageTimeLayout))
	if err != nil {
		return 0, fmt.Errorf("delete expired approval results: %w", err)
	}
	return res.RowsAffected()
}

// insertApprovalResult writes the sealed result inside the receipt transaction.
func insertApprovalResult(ctx context.Context, tx *sql.Tx, r ApprovalResult) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO approval_results (`+approvalResultColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ApprovalID, r.OwnerID, r.AgentID, r.RunID, r.Ciphertext, r.KeyVersion, r.SizeBytes,
		r.CreatedAt.UTC().Format(usageTimeLayout), r.ExpiresAt.UTC().Format(usageTimeLayout)); err != nil {
		return fmt.Errorf("insert approval result %s: %w", r.ApprovalID, err)
	}
	return nil
}

func scanApprovalResult(row rowScanner) (ApprovalResult, error) {
	var (
		r                ApprovalResult
		created, expires string
	)
	if err := row.Scan(&r.ApprovalID, &r.OwnerID, &r.AgentID, &r.RunID, &r.Ciphertext,
		&r.KeyVersion, &r.SizeBytes, &created, &expires); err != nil {
		return ApprovalResult{}, err
	}
	var err error
	if r.CreatedAt, err = time.Parse(usageTimeLayout, created); err != nil {
		return ApprovalResult{}, fmt.Errorf("parse approval result creation: %w", err)
	}
	if r.ExpiresAt, err = time.Parse(usageTimeLayout, expires); err != nil {
		return ApprovalResult{}, fmt.Errorf("parse approval result expiry: %w", err)
	}
	return r, nil
}
