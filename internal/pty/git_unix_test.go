//go:build unix

package pty

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestObserveGitUsesSessionScope(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git unavailable")
	}
	m, root := newTestManager(t, nil)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(FilterEnv(os.Environ()), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("init", "-q")
	run("commit", "--allow-empty", "-m", "initial")
	outside := filepath.Join(t.TempDir(), "linked")
	run("worktree", "add", "-b", "outside", outside)
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("docs"), 0600); err != nil {
		t.Fatal(err)
	}
	run("add", "README.md")
	info := create(t, m, "")
	if _, err := m.ObserveGit(context.Background(), "owner", "other", info.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-device observation: %v", err)
	}
	snapshot, err := m.ObserveGit(context.Background(), "owner", "dev", info.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Changes) != 1 || len(snapshot.Worktrees) != 1 || snapshot.CommitDraft == nil || snapshot.CommitDraft.Message != "docs: update documentation" {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
}
