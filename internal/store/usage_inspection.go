package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"time"
)

// PendingUsage is a deliberately narrow operational view of an unresolved
// attempt. Neither its existence nor its age proves that dispatch occurred
// or that the executor has stopped.
type PendingUsage struct {
	ID              string    `json:"id"`
	AgentID         string    `json:"agent_id"`
	At              time.Time `json:"at"`
	Provider        string    `json:"provider"`
	Model           string    `json:"model"`
	EstimatedTokens int64     `json:"estimated_tokens"`
	State           string    `json:"state"`
}

// InspectPendingUsage opens an existing SQLite database in read-only mode.
// It never creates a database, runs migrations or changes a pending attempt.
// ownerID is the configured node owner, not a caller-supplied account selector.
func InspectPendingUsage(ctx context.Context, path, ownerID string) ([]PendingUsage, error) {
	if path == "" || ownerID == "" {
		return nil, errors.New("database path and owner are required")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve usage database: %w", err)
	}
	dsn, err := url.Parse(fileDSN(abs))
	if err != nil {
		return nil, err
	}
	q := dsn.Query()
	q.Set("mode", "ro")
	q.Add("_pragma", "query_only(ON)")
	q.Add("_pragma", "busy_timeout("+sqliteBusyTimeout+")")
	dsn.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, fmt.Errorf("open usage database: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.QueryContext(ctx, `SELECT u.id, u.agent_id, u.at, u.provider, u.model, u.estimated_tokens
		FROM usage_attempts u JOIN agents a ON a.id = u.agent_id
		WHERE a.owner_id = ? ORDER BY u.at, u.id`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("inspect usage attempts (requires migration 0019): %w", err)
	}
	defer rows.Close()
	out := make([]PendingUsage, 0)
	for rows.Next() {
		var p PendingUsage
		var at string
		if err := rows.Scan(&p.ID, &p.AgentID, &at, &p.Provider, &p.Model, &p.EstimatedTokens); err != nil {
			return nil, fmt.Errorf("scan pending usage: %w", err)
		}
		p.At, err = time.Parse(usageTimeLayout, at)
		if err != nil {
			return nil, fmt.Errorf("parse pending usage time: %w", err)
		}
		p.State = "pending_or_in_flight"
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending usage: %w", err)
	}
	return out, nil
}
