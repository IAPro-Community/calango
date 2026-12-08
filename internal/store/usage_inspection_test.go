package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"calango/internal/gateway"
)

func TestInspectPendingUsageIsOwnerScopedAndDoesNotClearFence(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "calango.db")
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for i, owner := range []string{"owner", "foreign"} {
		id := strings.Repeat(string(rune('a'+i)), 26)
		if _, err := st.db.ExecContext(ctx, `INSERT INTO agents
			(id, owner_id, name, token_limit_month, created_at, updated_at)
			VALUES (?, ?, 'Assistant', 100, ?, ?)`, id, owner, now.Format(usageTimeLayout), now.Format(usageTimeLayout)); err != nil {
			t.Fatal(err)
		}
		a := gateway.UsageAttempt{ID: strings.Repeat(string(rune('1'+i)), 26), At: now,
			Caller: gateway.Caller{AgentID: id}, Provider: "fixture", Model: "m", EstimatedTokens: 10}
		if err := st.BeginUsageAttempt(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := InspectPendingUsage(ctx, path, "owner")
	if err != nil || len(rows) != 1 {
		t.Fatalf("inspect = %d rows, %v", len(rows), err)
	}
	got := rows[0]
	if got.AgentID != strings.Repeat("a", 26) || got.ID != strings.Repeat("1", 26) ||
		got.EstimatedTokens != 10 || got.Provider != "fixture" || got.Model != "m" ||
		!got.At.Equal(now) || got.State != "pending_or_in_flight" {
		t.Fatal("unexpected pending attempt metadata")
	}
	empty, err := InspectPendingUsage(ctx, path, "absent")
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty inspection = %v, %v", empty, err)
	}
	if _, err := InspectPendingUsage(ctx, path, ""); err == nil {
		t.Fatal("empty owner accepted")
	}
	if err := st.BeginUsageAttempt(ctx, gateway.UsageAttempt{
		ID: strings.Repeat("3", 26), At: now, Caller: gateway.Caller{AgentID: got.AgentID},
		Provider: "fixture", Model: "m", EstimatedTokens: 10,
	}); !errors.Is(err, gateway.ErrLedger) {
		t.Fatalf("inspection cleared fence: %v", err)
	}
	var count int
	if err := st.db.QueryRowContext(ctx, "SELECT count(*) FROM usage_attempts").Scan(&count); err != nil || count != 2 {
		t.Fatalf("pending attempts = %d, %v", count, err)
	}
}

func TestInspectPendingUsageDoesNotCreateDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent.db")
	if _, err := InspectPendingUsage(context.Background(), path, "owner"); err == nil {
		t.Fatal("missing database accepted")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("inspection created database or unexpected stat: %v", err)
	}
}
