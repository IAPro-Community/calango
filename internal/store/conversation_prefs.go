package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"calango/internal/core"
)

// ListConversationViews returns the owner's conversations with organization
// state and unread agent messages. query filters by title or agent name
// (case-insensitive, substring). Archived conversations are included. The match runs here
// because SQLite only folds the case of ASCII letters.
func (s *Store) ListConversationViews(ctx context.Context, ownerID, query string) ([]core.ConversationView, error) {
	views, err := s.conversationViews(ctx, ownerID, "")
	needle := foldSearch(strings.TrimSpace(query))
	if err != nil || needle == "" {
		return views, err
	}
	return slices.DeleteFunc(views, func(v core.ConversationView) bool {
		return !strings.Contains(foldSearch(v.Title), needle) && !strings.Contains(foldSearch(v.AgentName), needle)
	}), nil
}

// accentFolder maps the accented letters of pt-BR, es and fr to their plain letter,
// so "reuniao" finds "Reunião" as the Web search always did.
var accentFolder = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n",
)

// foldSearch lowercases (Unicode-aware) and drops accents for the search match.
func foldSearch(s string) string { return accentFolder.Replace(strings.ToLower(s)) }

// GetConversationView returns one conversation of the owner with its organization state.
func (s *Store) GetConversationView(ctx context.Context, ownerID, conversationID string) (core.ConversationView, error) {
	views, err := s.conversationViews(ctx, ownerID, conversationID)
	if err != nil {
		return core.ConversationView{}, err
	}
	if len(views) == 0 {
		return core.ConversationView{}, fmt.Errorf("conversation %s: %w", conversationID, core.ErrNotFound)
	}
	return views[0], nil
}

// conversationViews reads the owner's conversations, or only conversationID when it is set.
func (s *Store) conversationViews(ctx context.Context, ownerID, conversationID string) ([]core.ConversationView, error) {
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
		  AND (? = '' OR c.id = ?)
		ORDER BY c.created_at DESC, c.id DESC`, ownerID, conversationID, conversationID)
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
