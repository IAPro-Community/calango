package store

import (
	"context"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"calango/internal/gateway"
)

// Stopping a run, or a client that disconnects, cancels the context of a transaction in
// progress. With modernc.org/sqlite v1.35.0 the pool could get that connection back with the
// write lock still held: later writes failed with "database is locked" or never returned.
func TestCancelledTransactionReleasesTheWriteLock(t *testing.T) {
	// On disk, as in the daemon: a memory database vanishes when its last connection is dropped.
	st, err := Open(context.Background(), filepath.Join(t.TempDir(), "calango.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	agent := strings.Repeat("a", 26)
	if _, err := st.db.Exec(`INSERT INTO agents (id, owner_id, name, token_limit_month, created_at, updated_at)
		VALUES (?, 'owner', 'Assistant', 100, 'x', 'x')`, agent); err != nil {
		t.Fatal(err)
	}
	attempt := gateway.UsageAttempt{
		ID: strings.Repeat("u", 26), At: time.Now(), Caller: gateway.Caller{AgentID: agent},
		Provider: "fake", Model: "fake", EstimatedTokens: 1,
	}
	// The instant that breaks varies, so cancel at random points of the transaction.
	cancelled := 0
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
		ctx, cancel := context.WithCancel(context.Background())
		wait := time.Duration(rand.IntN(900)) * time.Microsecond
		go func() {
			// Sleeping is too coarse for a transaction this short.
			for start := time.Now(); time.Since(start) < wait; {
			}
			cancel()
		}()
		if err := st.BeginUsageAttempt(ctx, attempt); err != nil {
			if ctx.Err() == nil {
				t.Fatalf("begin without a cancellation: %v", err)
			}
			cancelled++
		}
		cancel()
		written := make(chan error, 1)
		go func() {
			_, err := st.db.Exec(`DELETE FROM usage_attempts`)
			written <- err
		}()
		select {
		case err := <-written:
			if err != nil {
				t.Fatalf("write after %d cancelled transactions: %v", cancelled, err)
			}
		case <-time.After(15 * time.Second):
			t.Fatalf("write after %d cancelled transactions never returned", cancelled)
		}
	}
	if cancelled == 0 {
		t.Fatal("no transaction was cancelled midway")
	}
}
