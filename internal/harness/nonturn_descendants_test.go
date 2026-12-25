package harness

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNonTurnHostCancellationStopsDescendants(t *testing.T) {
	for _, path := range []struct {
		name, marker string
		run          func(context.Context, *Codex) error
	}{
		{"availability", "FAKE_LOGIN_CHILD", func(ctx context.Context, c *Codex) error {
			_, err := c.Available(ctx)
			return err
		}},
		{"quota-auth", "FAKE_LOGIN_CHILD", func(ctx context.Context, c *Codex) error {
			q := QuotaAdapter{Codex: c, Now: time.Now}
			account, err := q.Identity("synthetic-owner", "synthetic-profile")
			if err != nil {
				return err
			}
			_, err = q.InspectAuth(ctx, account)
			return err
		}},
		{"quota-appserver", "FAKE_RPC_CHILD", func(ctx context.Context, c *Codex) error {
			q := QuotaAdapter{Codex: c, Now: time.Now}
			account, err := q.Identity("synthetic-owner", "synthetic-profile")
			if err != nil {
				return err
			}
			_, err = q.GetUsage(ctx, account)
			return err
		}},
	} {
		t.Run(path.name, func(t *testing.T) {
			c, dir := newFakeCodex(t)
			c.home = t.TempDir()
			if err := os.WriteFile(filepath.Join(c.home, "auth.json"),
				[]byte(`{"tokens":{"account_id":"synthetic-account","access_token":"synthetic-only"}}`), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, path.marker), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			result := make(chan error, 1)
			go func() { result <- path.run(ctx, c) }()
			pid := waitForChildPID(t, dir)
			child, err := os.FindProcess(pid)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if !processGone(pid) {
					_ = child.Kill()
				}
				_ = child.Release()
			})
			if processGone(pid) {
				t.Fatal("descendant exited before the cancellation boundary")
			}
			cancel()
			select {
			case err := <-result:
				if err == nil {
					t.Fatal("cancelled non-turn probe reported success")
				}
			case <-time.After(10 * time.Second):
				t.Fatal("cancelled non-turn probe did not return/reap")
			}
			deadline := time.Now().Add(5 * time.Second)
			for !processGone(pid) {
				if time.Now().After(deadline) {
					t.Fatalf("non-turn descendant %d survived cancellation", pid)
				}
				time.Sleep(10 * time.Millisecond)
			}
			if path.name != "availability" {
				lockCtx, done := context.WithTimeout(context.Background(), time.Second)
				defer done()
				release, err := lockQuotaHome(lockCtx, c.home)
				if err != nil {
					t.Fatalf("cancellation retained the dedicated-home lease: %v", err)
				}
				release()
			}
		})
	}
}
