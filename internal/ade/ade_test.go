package ade

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"calango/internal/core"
	"calango/internal/store"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_NOSYSTEM=1", "HOME="+t.TempDir(),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "README.md")
	git(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func newService(t *testing.T, root string) (*Service, *store.Store) {
	t.Helper()
	st, err := store.OpenMemory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	now := func() time.Time { return time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC) }
	svc, err := NewService(Config{
		Repo: st, Now: now, NewID: core.NewID, Root: root,
		WorktreesDir: filepath.Join(t.TempDir(), "worktrees"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, st
}

func TestProjectRegistrationAuthorizesDirectoryAndRejectsDuplicatesAndNonRepos(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	repo := newRepo(t)
	svc, _ := newService(t, base)

	// Outside the configured root is refused.
	if _, err := svc.CreateProject(ctx, "owner", "fora", repo, ""); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("outside root err = %v, want invalid input", err)
	}
	// Inside root but not a git repo is refused.
	inside := filepath.Join(base, "plain")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateProject(ctx, "owner", "plain", inside, ""); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("non-repo err = %v, want invalid input", err)
	}
	// Symlink escaping root is refused (Windows runners may lack the privilege
	// to create symlinks; the confinement logic is the same).
	link := filepath.Join(base, "escape")
	if err := os.Symlink(repo, link); err == nil {
		if _, err := svc.CreateProject(ctx, "owner", "escape", link, ""); !errors.Is(err, core.ErrInvalidInput) {
			t.Fatalf("symlink escape err = %v, want invalid input", err)
		}
	}

	// A real repo inside root is accepted and default branch detected.
	inRoot := filepath.Join(base, "repo")
	git(t, base, "clone", "-q", repo, inRoot)
	p, err := svc.CreateProject(ctx, "owner", "Meu repo", inRoot, "")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if p.DefaultBase != "main" || p.Name != "Meu repo" {
		t.Fatalf("project = %+v, want default branch main", p)
	}
	// Duplicate path conflicts (including via symlink since resolved).
	if _, err := svc.CreateProject(ctx, "owner", "dup", p.RepoPath, ""); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("duplicate err = %v, want conflict", err)
	}
	// Other owner does not see it.
	if _, err := svc.GetProject(ctx, "other", p.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("other owner err = %v, want not found", err)
	}
}

func TestWorktreeCreateDiffDiscardAndOwnerIsolation(t *testing.T) {
	// Reproduce a CI runner with no configured git identity: merge must still
	// commit with the deterministic fallback author.
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	ctx := context.Background()
	base := t.TempDir()
	origin := newRepo(t)
	repo := filepath.Join(base, "repo")
	git(t, base, "clone", "-q", origin, repo)
	svc, _ := newService(t, base)
	p, err := svc.CreateProject(ctx, "owner", "Projeto", repo, "")
	if err != nil {
		t.Fatal(err)
	}

	w, err := svc.CreateWorktree(ctx, "owner", p.ID, "task-1", "Minha Tarefa", "")
	if err != nil {
		t.Fatalf("create worktree: %v", err)
	}
	if w.Branch != "calango/task-1/minha-tarefa" || w.State != core.WorktreeActive {
		t.Fatalf("worktree = %+v", w)
	}
	if info, err := os.Stat(w.Path); err != nil || !info.IsDir() {
		t.Fatalf("worktree checkout missing: %v", err)
	}
	// Same branch again conflicts; another owner cannot read it.
	if _, err := svc.CreateWorktree(ctx, "owner", p.ID, "task-1", "Minha Tarefa", ""); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("duplicate branch err = %v, want conflict", err)
	}
	if _, err := svc.Diff(ctx, "other", w.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("other owner diff err = %v, want not found", err)
	}
	// Project with active worktree cannot be deleted.
	if err := svc.DeleteProject(ctx, "owner", p.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("delete busy project err = %v, want conflict", err)
	}
	// Diff reports a new working-tree change.
	if err := os.WriteFile(filepath.Join(w.Path, "novo.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	changes, err := svc.Diff(ctx, "owner", w.ID)
	if err != nil || len(changes) != 1 || changes[0].Path != "novo.txt" {
		t.Fatalf("diff = %+v %v", changes, err)
	}
	// Dirty worktree is refused on discard even with confirmation.
	if err := svc.Discard(ctx, "owner", w.ID, true); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("dirty discard err = %v, want conflict", err)
	}
	// Discard requires confirm=true.
	if err := svc.Discard(ctx, "owner", w.ID, false); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("unconfirmed discard err = %v, want invalid input", err)
	}
	if err := os.Remove(filepath.Join(w.Path, "novo.txt")); err != nil {
		t.Fatal(err)
	}
	// Commit on the branch: unmerged branch, discard still allowed via fallback
	// only when clean; the branch is retained.
	git(t, w.Path, "add", "README.md")
	if err := os.WriteFile(filepath.Join(w.Path, "README.md"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, w.Path, "add", "README.md")
	git(t, w.Path, "commit", "-q", "-m", "branch change")
	// Merge into main uses the SDK merge preview and refuses conflicts only.
	merged, err := svc.Merge(ctx, "owner", w.ID)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if merged.State != core.WorktreeDiscarded {
		t.Fatalf("merged state = %q", merged.State)
	}
	got, err := os.ReadFile(filepath.Join(repo, "README.md"))
	if err != nil || string(got) != "changed\n" {
		t.Fatalf("main checkout after merge = %q %v", got, err)
	}
	// Discarding an already merged worktree conflicts.
	if err := svc.Discard(ctx, "owner", w.ID, true); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("discard non-active err = %v, want conflict", err)
	}
}

func TestResolveTaskDirConfinesTerminalToAuthorizedProject(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	origin := newRepo(t)
	repo := filepath.Join(base, "repo")
	git(t, base, "clone", "-q", origin, repo)
	svc, _ := newService(t, base)
	p, err := svc.CreateProject(ctx, "owner", "Projeto", repo, "")
	if err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	resolver := &Resolver{Service: svc}
	if got, err := resolver.ResolveDir(ctx, "owner", repo); err != nil || got != p.RepoPath {
		t.Fatalf("resolve project dir = %q %v", got, err)
	}
	if _, err := resolver.ResolveDir(ctx, "owner", other); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("directory outside projects err = %v, want invalid input", err)
	}
	w, err := svc.CreateWorktree(ctx, "owner", p.ID, "", "tarefa", "")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := resolver.ResolveDir(ctx, "owner", w.ID); err != nil || got != w.Path {
		t.Fatalf("resolve worktree by id = %q %v", got, err)
	}
	if _, err := resolver.ResolveDir(ctx, "other", w.ID); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("foreign worktree err = %v, want invalid input", err)
	}
}
