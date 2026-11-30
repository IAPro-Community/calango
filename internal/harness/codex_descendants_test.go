package harness

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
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
	if runtime.GOOS == "windows" {
		t.Skip("the fake Codex CLI is a shell script; the Windows job object is covered by process_group_windows_test.go")
	}
	c, dir := newFakeCodex(t)
	if err := os.WriteFile(filepath.Join(dir, "FAKE_CHILD"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err := c.Complete(ctx, request("hi"), nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "child.pid"))
	if err != nil {
		t.Fatalf("the CLI did not record its child pid: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatalf("child pid = %q: %v", raw, err)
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
