package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"calango/internal/core"
)

const skillColumns = `id, owner_id, scope, agent_id, name, description, body_md, source, status, version, content_hash, approved_at, expires_at, created_at, updated_at, deleted_at`

// InsertSkill stores a new skill row. The caller validates it first.
func (s *Store) InsertSkill(ctx context.Context, sk core.Skill) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO skills (`+skillColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL)`,
		sk.ID, sk.OwnerID, string(sk.Scope), nullIfEmpty(sk.AgentID), sk.Name, sk.Description, sk.BodyMD,
		string(sk.Source), string(sk.Status), sk.Version, sk.ContentHash,
		nullableTime(sk.ApprovedAt), nullableTime(sk.ExpiresAt),
		sk.CreatedAt.UTC().Format(usageTimeLayout), sk.UpdatedAt.UTC().Format(usageTimeLayout))
	if err != nil {
		return fmt.Errorf("insert skill %s: %w", sk.ID, err)
	}
	return nil
}

// GetSkill returns an active (not deleted) skill owned by ownerID.
func (s *Store) GetSkill(ctx context.Context, ownerID, id string) (core.Skill, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+skillColumns+` FROM skills WHERE id = ? AND owner_id = ? AND deleted_at IS NULL`,
		id, ownerID)
	sk, err := scanSkill(row)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Skill{}, fmt.Errorf("skill %s: %w", id, core.ErrNotFound)
	}
	if err != nil {
		return core.Skill{}, fmt.Errorf("get skill %s: %w", id, err)
	}
	return sk, nil
}

// ListSkills returns the owner's non-deleted skills, newest first, optionally
// filtered by status and scope.
func (s *Store) ListSkills(ctx context.Context, ownerID string, status core.SkillStatus, scope core.SkillScope) ([]core.Skill, error) {
	query := `SELECT ` + skillColumns + ` FROM skills WHERE owner_id = ? AND deleted_at IS NULL`
	args := []any{ownerID}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, string(status))
	}
	if scope != "" {
		query += ` AND scope = ?`
		args = append(args, string(scope))
	}
	query += ` ORDER BY updated_at DESC, id DESC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list skills: %w", err)
	}
	defer rows.Close()

	var out []core.Skill
	for rows.Next() {
		sk, err := scanSkill(rows)
		if err != nil {
			return nil, fmt.Errorf("scan skill: %w", err)
		}
		out = append(out, sk)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list skills: %w", err)
	}
	return out, nil
}

// FindSkillByHash returns a non-deleted skill of ownerID with the same content
// hash, if any. It backs deduplication across proposals, sources and scopes.
func (s *Store) FindSkillByHash(ctx context.Context, ownerID, contentHash string) (core.Skill, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+skillColumns+` FROM skills
		WHERE owner_id = ? AND content_hash = ? AND deleted_at IS NULL ORDER BY created_at ASC, id ASC LIMIT 1`,
		ownerID, contentHash)
	sk, err := scanSkill(row)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Skill{}, core.ErrNotFound
	}
	if err != nil {
		return core.Skill{}, fmt.Errorf("find skill by hash: %w", err)
	}
	return sk, nil
}

// UpdateSkill replaces the mutable fields of a skill if it is still at fromVersion and in
// the store; otherwise it changes nothing and returns ErrConflict.
func (s *Store) UpdateSkill(ctx context.Context, sk core.Skill, fromVersion int) error {
	res, err := s.db.ExecContext(ctx, `UPDATE skills SET
		name = ?, description = ?, body_md = ?, scope = ?, agent_id = ?, status = ?, version = ?,
		content_hash = ?, approved_at = ?, expires_at = ?, updated_at = ?
		WHERE id = ? AND owner_id = ? AND version = ? AND deleted_at IS NULL`,
		sk.Name, sk.Description, sk.BodyMD, string(sk.Scope), nullIfEmpty(sk.AgentID), string(sk.Status), sk.Version,
		sk.ContentHash, nullableTime(sk.ApprovedAt), nullableTime(sk.ExpiresAt),
		sk.UpdatedAt.UTC().Format(usageTimeLayout),
		sk.ID, sk.OwnerID, fromVersion)
	if err != nil {
		return fmt.Errorf("update skill %s: %w", sk.ID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update skill %s: %w", sk.ID, err)
	}
	if n == 0 {
		return fmt.Errorf("%w: skill %s changed since version %d", core.ErrConflict, sk.ID, fromVersion)
	}
	return nil
}

// DeleteSkill marks a skill as deleted (logical deletion).
func (s *Store) DeleteSkill(ctx context.Context, ownerID, id string, at time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE skills SET deleted_at = ?, updated_at = ?
		WHERE id = ? AND owner_id = ? AND deleted_at IS NULL`,
		at.UTC().Format(usageTimeLayout), at.UTC().Format(usageTimeLayout), id, ownerID)
	if err != nil {
		return fmt.Errorf("delete skill %s: %w", id, err)
	}
	return requireOneRow(res, "skill "+id)
}

// ExpireSkills marks proposed skills past their expires_at as expired and returns how many.
func (s *Store) ExpireSkills(ctx context.Context, now time.Time) (int64, error) {
	at := now.UTC().Format(usageTimeLayout)
	res, err := s.db.ExecContext(ctx, `UPDATE skills SET status = 'expired', version = version + 1, updated_at = ?
		WHERE status = 'proposed' AND expires_at IS NOT NULL AND expires_at <= ? AND deleted_at IS NULL`,
		at, at)
	if err != nil {
		return 0, fmt.Errorf("expire skills: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("expire skills: %w", err)
	}
	return n, nil
}

func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(usageTimeLayout)
}

func scanSkill(row rowScanner) (core.Skill, error) {
	var (
		sk                    core.Skill
		scope, source, status string
		version               int
		agentID               sql.NullString
		approvedAt, expiresAt sql.NullString
		createdAt, updatedAt  string
		deletedAt             sql.NullString
	)
	if err := row.Scan(&sk.ID, &sk.OwnerID, &scope, &agentID, &sk.Name, &sk.Description, &sk.BodyMD,
		&source, &status, &version, &sk.ContentHash, &approvedAt, &expiresAt,
		&createdAt, &updatedAt, &deletedAt); err != nil {
		return core.Skill{}, err
	}
	sk.Scope = core.SkillScope(scope)
	sk.Source = core.SkillSource(source)
	sk.Status = core.SkillStatus(status)
	sk.Version = version
	sk.AgentID = agentID.String

	var err error
	if sk.CreatedAt, err = time.Parse(usageTimeLayout, createdAt); err != nil {
		return core.Skill{}, fmt.Errorf("parse created_at: %w", err)
	}
	if sk.UpdatedAt, err = time.Parse(usageTimeLayout, updatedAt); err != nil {
		return core.Skill{}, fmt.Errorf("parse updated_at: %w", err)
	}
	if sk.ApprovedAt, err = optionalTime(approvedAt); err != nil {
		return core.Skill{}, fmt.Errorf("parse approved_at: %w", err)
	}
	if sk.ExpiresAt, err = optionalTime(expiresAt); err != nil {
		return core.Skill{}, fmt.Errorf("parse expires_at: %w", err)
	}
	if sk.DeletedAt, err = optionalTime(deletedAt); err != nil {
		return core.Skill{}, fmt.Errorf("parse deleted_at: %w", err)
	}
	return sk, nil
}
