package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"calango/internal/core"
)

// ListConversationViews returns the owner's conversations with organization
// state and unread agent messages. query filters by title or agent name
// (case-insensitive, substring). Archived conversations are included.
func (s *Store) ListConversationViews(ctx context.Context, ownerID, query string) ([]core.ConversationView, error) {
	like := "%" + escapeLike(strings.ToLower(strings.TrimSpace(query))) + "%"
	rows, err := s.db.QueryContext(ctx, `SELECT c.id, c.kind, c.title, c.created_at, a.id, a.name,
		COALESCE(p.pinned, 0), COALESCE(p.archived, 0), p.last_read_at,
		(SELECT COUNT(*) FROM messages m
		   WHERE m.conversation_id = c.id AND m.author_kind = 'agent'
		     AND (p.last_read_at IS NULL OR m.created_at > p.last_read_at))
		FROM conversations c
		JOIN conversation_members m ON m.conversation_id = c.id AND m.member_kind = 'agent'
		JOIN agents a ON a.id = m.member_id
		LEFT JOIN conversation_prefs p ON p.conversation_id = c.id AND p.owner_id = a.owner_id
		WHERE a.owner_id = ?
		  AND (? = '' OR lower(c.title) LIKE ? ESCAPE '\' OR lower(a.name) LIKE ? ESCAPE '\')
		ORDER BY c.created_at DESC, c.id DESC`, ownerID, strings.TrimSpace(query), like, like)
	if err != nil {
		return nil, fmt.Errorf("list conversation views: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []core.ConversationView
	for rows.Next() {
		var (
			v          core.ConversationView
			at         string
			pinned     int
			archived   int
			lastReadAt sql.NullString
		)
		if err := rows.Scan(&v.ID, &v.Kind, &v.Title, &at, &v.AgentID, &v.AgentName,
			&pinned, &archived, &lastReadAt, &v.Unread); err != nil {
			return nil, fmt.Errorf("scan conversation view: %w", err)
		}
		if v.CreatedAt, err = parseStoredTime(at); err != nil {
			return nil, err
		}
		if v.LastReadAt, err = optionalTime(lastReadAt); err != nil {
			return nil, fmt.Errorf("parse last_read_at: %w", err)
		}
		v.Pinned = pinned == 1
		v.Archived = archived == 1
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate conversation views: %w", err)
	}
	return out, nil
}

// UpsertConversationPrefs stores the organization state of one conversation for
// the owner. A nil field keeps its previous value. The read marker only moves
// forward, so marks stored out of order never make read messages unread again.
func (s *Store) UpsertConversationPrefs(ctx context.Context, ownerID, conversationID string, pinned, archived *bool, lastReadAt *time.Time, at time.Time) error {
	now := at.UTC().Format(usageTimeLayout)
	var read sql.NullString
	if lastReadAt != nil {
		read = sql.NullString{String: lastReadAt.UTC().Format(usageTimeLayout), Valid: true}
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO conversation_prefs (owner_id, conversation_id, pinned, archived, last_read_at, updated_at)
		VALUES (?, ?, COALESCE(?, 0), COALESCE(?, 0), ?, ?)
		ON CONFLICT(owner_id, conversation_id) DO UPDATE SET
			pinned = COALESCE(?, conversation_prefs.pinned),
			archived = COALESCE(?, conversation_prefs.archived),
			last_read_at = CASE
				WHEN conversation_prefs.last_read_at IS NULL OR excluded.last_read_at > conversation_prefs.last_read_at
				THEN COALESCE(excluded.last_read_at, conversation_prefs.last_read_at)
				ELSE conversation_prefs.last_read_at END,
			updated_at = excluded.updated_at`,
		ownerID, conversationID, nullableInt(pinned), nullableInt(archived), read, now,
		nullableInt(pinned), nullableInt(archived))
	if err != nil {
		return fmt.Errorf("upsert conversation prefs: %w", err)
	}
	return nil
}

func nullableInt(v *bool) any {
	if v == nil {
		return nil
	}
	if *v {
		return 1
	}
	return 0
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
