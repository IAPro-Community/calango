package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"calango/internal/core"
)

// InsertTemplate writes a whole template in one transaction: new agents (with
// their provider chain), routines and skills. Routines already present with the
// same owner/agent/name are skipped, as are skills whose content the account or the
// same agent already has.
// Any failure rolls the whole import back.
func (s *Store) InsertTemplate(ctx context.Context, ownerID string, agents []core.TemplateAgent, routines []core.Routine, skills []core.Skill) (core.InsertedTemplate, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return core.InsertedTemplate{}, fmt.Errorf("begin template import: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, ta := range agents {
		if !ta.Create {
			continue
		}
		a := ta.Agent
		if a.OwnerID != ownerID {
			return core.InsertedTemplate{}, fmt.Errorf("%w: agent %q belongs to another owner", core.ErrInvalidInput, a.Name)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO agents (`+agentColumns+`)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			a.ID, a.OwnerID, a.Name, a.Role, a.Instructions,
			effortValue(a.ReasoningEffort), string(a.RunOn), a.TokenLimitMonth, string(a.ApprovalLevel), a.MaestroEnabled, a.CapacityRouting,
			a.CreatedAt.UTC().Format(usageTimeLayout), a.UpdatedAt.UTC().Format(usageTimeLayout), nullIfEmpty(a.CreationKey)); err != nil {
			return core.InsertedTemplate{}, fmt.Errorf("insert agent %s: %w", a.ID, err)
		}
		if err := writeProviderChain(ctx, tx, a); err != nil {
			return core.InsertedTemplate{}, err
		}
	}

	var out core.InsertedTemplate
	for _, r := range routines {
		var existing int
		err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM routines WHERE owner_id = ? AND agent_id = ? AND lower(name) = lower(?) AND ended_at IS NULL`,
			ownerID, r.AgentID, r.Name).Scan(&existing)
		if err != nil {
			return core.InsertedTemplate{}, fmt.Errorf("check routine %s: %w", r.Name, err)
		}
		if existing > 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO routines (`+routineColumns+`)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.ID, r.OwnerID, r.AgentID, r.Name, r.Prompt, string(r.TriggerKind), r.Schedule, string(r.RunOn),
			intPtrValue(r.QuietStart), intPtrValue(r.QuietEnd), r.MaxRetries, string(r.NotifyOn), boolInt(r.Paused),
			r.NextRunAt.UTC().Format(usageTimeLayout), r.CreatedAt.UTC().Format(usageTimeLayout),
			r.UpdatedAt.UTC().Format(usageTimeLayout), nullIfEmpty(r.ConversationID), timeValue(r.EndedAt)); err != nil {
			return core.InsertedTemplate{}, fmt.Errorf("insert routine %s: %w", r.ID, err)
		}
		out.CreatedRoutines++
	}

	for _, sk := range skills {
		var existing string
		err := tx.QueryRowContext(ctx,
			`SELECT id FROM skills WHERE owner_id = ? AND content_hash = ? AND deleted_at IS NULL
				AND (scope = 'account' OR agent_id = ?) LIMIT 1`,
			ownerID, sk.ContentHash, nullIfEmpty(sk.AgentID)).Scan(&existing)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return core.InsertedTemplate{}, fmt.Errorf("check skill %s: %w", sk.ID, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO skills (`+skillColumns+`)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL)`,
			sk.ID, sk.OwnerID, string(sk.Scope), nullIfEmpty(sk.AgentID), sk.Name, sk.Description, sk.BodyMD,
			string(sk.Source), string(sk.Status), sk.Version, sk.ContentHash,
			nullableTime(sk.ApprovedAt), nullableTime(sk.ExpiresAt),
			sk.CreatedAt.UTC().Format(usageTimeLayout), sk.UpdatedAt.UTC().Format(usageTimeLayout)); err != nil {
			return core.InsertedTemplate{}, fmt.Errorf("insert skill %s: %w", sk.ID, err)
		}
		out.CreatedSkills++
	}

	if err := tx.Commit(); err != nil {
		return core.InsertedTemplate{}, fmt.Errorf("commit template import: %w", err)
	}
	return out, nil
}
