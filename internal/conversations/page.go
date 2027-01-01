package conversations

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"calango/internal/core"
)

// Page size limits of the conversation list (#431).
const (
	DefaultConversationPage = 50
	MaxConversationPage     = 200
)

// ListConversationPage returns one page of the owner's conversations, newest first
// (created_at, then id). The filter is the same as ListConversationViews. cursor is the
// opaque value of a previous page's next cursor; the position is the (created_at, id)
// pair of its last item, so a conversation created or removed between two requests
// never repeats or skips another one. next is empty on the last page. Only the owner's
// own rows are ever read, whatever the cursor says.
func (s *Service) ListConversationPage(ctx context.Context, ownerID, query string, limit int, cursor string) (page []core.ConversationView, next string, err error) {
	if limit < 1 || limit > MaxConversationPage {
		return nil, "", fmt.Errorf("%w: limit must be between 1 and %d", core.ErrInvalidInput, MaxConversationPage)
	}
	var after *conversationPosition
	if cursor != "" {
		pos, perr := decodeConversationCursor(cursor)
		if perr != nil {
			return nil, "", perr
		}
		after = &pos
	}
	all, err := s.ListConversationViews(ctx, ownerID, query)
	if err != nil {
		return nil, "", err
	}
	start := 0
	if after != nil {
		for start < len(all) && !after.before(all[start]) {
			start++
		}
	}
	rest := all[start:]
	if len(rest) <= limit {
		return rest, "", nil
	}
	page = rest[:limit]
	return page, encodeConversationCursor(page[limit-1]), nil
}

type conversationPosition struct {
	createdAt time.Time
	id        string
}

// before reports whether v comes after the cursor position in the newest-first order.
func (p conversationPosition) before(v core.ConversationView) bool {
	if !v.CreatedAt.Equal(p.createdAt) {
		return v.CreatedAt.Before(p.createdAt)
	}
	return v.ID < p.id
}

func encodeConversationCursor(v core.ConversationView) string {
	raw := v.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + v.ID
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeConversationCursor(cursor string) (conversationPosition, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return conversationPosition{}, fmt.Errorf("%w: invalid cursor", core.ErrInvalidInput)
	}
	at, id, ok := strings.Cut(string(raw), "|")
	if !ok || id == "" {
		return conversationPosition{}, fmt.Errorf("%w: invalid cursor", core.ErrInvalidInput)
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return conversationPosition{}, fmt.Errorf("%w: invalid cursor", core.ErrInvalidInput)
	}
	return conversationPosition{createdAt: t, id: id}, nil
}
