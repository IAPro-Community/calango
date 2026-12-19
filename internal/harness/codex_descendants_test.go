package harness

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestCodexCancellationStopsDescendants proves that a canceled turn takes the
// processes spawned by the CLI down with it. The native CLI may run commands
// of its own, so leaving them alive would break the execution boundary of
// issue #113.
func TestCodexCancellationStopsDescendants(t *testing.T) {
	c, dir := newFakeCodex(t)
	if err := os.WriteFile(filepath.Join(dir, "FAKE_CHILD"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	// The fake CLI is this test binary, so its startup is slower under -race than the
	// old shell script was. The test waits for the descendant to be recorded and only
	// then cancels the turn: a fixed deadline would race the startup and fail
	// without proving anything about the cleanup.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := c.Complete(ctx, request("hi"), nil)
		done <- err
	}()

	pid := waitForChildPID(t, dir)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if processGone(pid) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the descendant process %d survived the canceled turn", pid)
}

// waitForChildPID waits until the fake CLI records the pid of the descendant it
// spawned, and returns it. The wait is bounded so a CLI that never spawns fails the
// test instead of hanging.
func waitForChildPID(t *testing.T, dir string) int {
	t.Helper()
	path := filepath.Join(dir, "child.pid")
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(path)
		if err == nil {
			pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
			if err != nil {
				t.Fatalf("child pid = %q: %v", raw, err)
			}
			return pid
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the CLI did not record its child pid within the deadline")
	return 0
}
