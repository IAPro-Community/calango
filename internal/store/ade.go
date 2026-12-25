package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"calango/internal/core"
)

// InsertADEProject stores an authorized project. A directory already
// registered by the owner is a conflict.
func (s *Store) InsertADEProject(ctx context.Context, p core.ADEProject) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO ade_projects (id, owner_id, name, repo_path, default_base, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.OwnerID, p.Name, p.RepoPath, p.DefaultBase,
		p.CreatedAt.UTC().Format(usageTimeLayout), p.UpdatedAt.UTC().Format(usageTimeLayout))
	if err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: project path %q is already registered", core.ErrConflict, p.RepoPath)
		}
		return fmt.Errorf("insert ade project %s: %w", p.ID, err)
	}
	return nil
}

// ListADEProjects returns the owner's projects, oldest first.
func (s *Store) ListADEProjects(ctx context.Context, ownerID string) ([]core.ADEProject, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, owner_id, name, repo_path, default_base, created_at, updated_at
		FROM ade_projects WHERE owner_id = ? ORDER BY created_at, id`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list ade projects: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []core.ADEProject
	for rows.Next() {
		p, err := scanADEProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetADEProject returns one owner's project or ErrNotFound.
func (s *Store) GetADEProject(ctx context.Context, ownerID, id string) (core.ADEProject, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, owner_id, name, repo_path, default_base, created_at, updated_at
		FROM ade_projects WHERE owner_id = ? AND id = ?`, ownerID, id)
	p, err := scanADEProject(row)
	if errors.Is(err, sql.ErrNoRows) {
		return core.ADEProject{}, fmt.Errorf("%w: project %s", core.ErrNotFound, id)
	}
	return p, err
}

// DeleteADEProject removes a project only when it has no active worktrees.
func (s *Store) DeleteADEProject(ctx context.Context, ownerID, id string) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ade_worktrees
		WHERE owner_id = ? AND project_id = ? AND state = ?`, ownerID, id, core.WorktreeActive).Scan(&count); err != nil {
		return fmt.Errorf("count project worktrees: %w", err)
	}
	if count > 0 {
		return fmt.Errorf("%w: project has active worktrees", core.ErrConflict)
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM ade_projects WHERE owner_id = ? AND id = ?`, ownerID, id)
	if err != nil {
		return fmt.Errorf("delete ade project: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: project %s", core.ErrNotFound, id)
	}
	return nil
}

// InsertADEWorktree stores an active worktree record.
func (s *Store) InsertADEWorktree(ctx context.Context, w core.ADEWorktree) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO ade_worktrees
		(id, owner_id, project_id, task_id, branch, path, base_commit, state, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		w.ID, w.OwnerID, w.ProjectID, w.TaskID, w.Branch, w.Path, w.BaseCommit, w.State,
		w.CreatedAt.UTC().Format(usageTimeLayout), w.UpdatedAt.UTC().Format(usageTimeLayout))
	if err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: worktree path or branch already exists", core.ErrConflict)
		}
		return fmt.Errorf("insert ade worktree: %w", err)
	}
	return nil
}

// ListADEWorktrees returns the owner's worktrees, optionally filtered by task.
func (s *Store) ListADEWorktrees(ctx context.Context, ownerID, taskID string) ([]core.ADEWorktree, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, owner_id, project_id, task_id, branch, path, base_commit, state, created_at, updated_at
		FROM ade_worktrees WHERE owner_id = ? AND (? = '' OR task_id = ?) ORDER BY created_at DESC, id DESC`, ownerID, taskID, taskID)
	if err != nil {
		return nil, fmt.Errorf("list ade worktrees: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []core.ADEWorktree
	for rows.Next() {
		w, err := scanADEWorktree(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// GetADEWorktree returns one owner's worktree or ErrNotFound.
func (s *Store) GetADEWorktree(ctx context.Context, ownerID, id string) (core.ADEWorktree, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, owner_id, project_id, task_id, branch, path, base_commit, state, created_at, updated_at
		FROM ade_worktrees WHERE owner_id = ? AND id = ?`, ownerID, id)
	w, err := scanADEWorktree(row)
	if errors.Is(err, sql.ErrNoRows) {
		return core.ADEWorktree{}, fmt.Errorf("%w: worktree %s", core.ErrNotFound, id)
	}
	return w, err
}

// SetADEWorktreeState updates the lifecycle state of a worktree.
func (s *Store) SetADEWorktreeState(ctx context.Context, ownerID, id, state string, at time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE ade_worktrees SET state = ?, updated_at = ?
		WHERE owner_id = ? AND id = ?`, state, at.UTC().Format(usageTimeLayout), ownerID, id)
	if err != nil {
		return fmt.Errorf("update ade worktree: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: worktree %s", core.ErrNotFound, id)
	}
	return nil
}

// DeleteADEWorktree removes the record after the checkout was removed.
func (s *Store) DeleteADEWorktree(ctx context.Context, ownerID, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ade_worktrees WHERE owner_id = ? AND id = ?`, ownerID, id)
	if err != nil {
		return fmt.Errorf("delete ade worktree: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: worktree %s", core.ErrNotFound, id)
	}
	return nil
}

type adeRowScanner interface {
	Scan(dest ...any) error
}

func scanADEProject(row adeRowScanner) (core.ADEProject, error) {
	var p core.ADEProject
	var created, updated string
	if err := row.Scan(&p.ID, &p.OwnerID, &p.Name, &p.RepoPath, &p.DefaultBase, &created, &updated); err != nil {
		return core.ADEProject{}, err
	}
	var err error
	if p.CreatedAt, err = parseStoredTime(created); err != nil {
		return core.ADEProject{}, fmt.Errorf("parse project created_at: %w", err)
	}
	if p.UpdatedAt, err = parseStoredTime(updated); err != nil {
		return core.ADEProject{}, fmt.Errorf("parse project updated_at: %w", err)
	}
	return p, nil
}

func scanADEWorktree(row adeRowScanner) (core.ADEWorktree, error) {
	var w core.ADEWorktree
	var created, updated string
	if err := row.Scan(&w.ID, &w.OwnerID, &w.ProjectID, &w.TaskID, &w.Branch, &w.Path, &w.BaseCommit, &w.State, &created, &updated); err != nil {
		return core.ADEWorktree{}, err
	}
	var err error
	if w.CreatedAt, err = parseStoredTime(created); err != nil {
		return core.ADEWorktree{}, fmt.Errorf("parse worktree created_at: %w", err)
	}
	if w.UpdatedAt, err = parseStoredTime(updated); err != nil {
		return core.ADEWorktree{}, fmt.Errorf("parse worktree updated_at: %w", err)
	}
	return w, nil
}
