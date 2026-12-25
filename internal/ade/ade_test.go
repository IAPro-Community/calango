package ade

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

// adeFixture is one owned project cloned into the authorized root.
type adeFixture struct {
	svc  *Service
	st   *store.Store
	repo string
	p    core.ADEProject
}

func newADEFixture(t *testing.T) adeFixture {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	git(t, base, "clone", "-q", newRepo(t), repo)
	svc, st := newService(t, base)
	p, err := svc.CreateProject(context.Background(), "owner", "Projeto", repo, "main")
	if err != nil {
		t.Fatal(err)
	}
	return adeFixture{svc: svc, st: st, repo: p.RepoPath, p: p}
}

func (f adeFixture) worktree(t *testing.T, name string) core.ADEWorktree {
	t.Helper()
	w, err := f.svc.CreateWorktree(context.Background(), "owner", f.p.ID, "", name, "")
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func commitFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", name)
	git(t, dir, "commit", "-q", "-m", "change "+name)
}

func (f adeFixture) state(t *testing.T, id string) string {
	t.Helper()
	w, err := f.st.GetADEWorktree(context.Background(), "owner", id)
	if err != nil {
		t.Fatal(err)
	}
	return w.State
}

// O merge altera a branch aberta no checkout principal: se não for a branch prevista,
// recusa sem tocar em nenhuma das duas nem trocar a branch da pessoa.
func TestMergeRefusesWhenTheProjectIsOnAnotherBranch(t *testing.T) {
	f := newADEFixture(t)
	w := f.worktree(t, "tarefa")
	commitFile(t, w.Path, "novo.txt", "x\n")
	git(t, f.repo, "checkout", "-q", "-b", "outra")
	main, other := git(t, f.repo, "rev-parse", "main"), git(t, f.repo, "rev-parse", "outra")

	if _, err := f.svc.Merge(context.Background(), "owner", w.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("merge on another branch: err=%v, want conflict", err)
	}
	if git(t, f.repo, "rev-parse", "main") != main || git(t, f.repo, "rev-parse", "outra") != other {
		t.Fatal("a refused merge moved a branch")
	}
	if got := git(t, f.repo, "symbolic-ref", "--short", "HEAD"); got != "outra" {
		t.Fatalf("checkout switched to %q", got)
	}
	git(t, f.repo, "checkout", "-q", "--detach", "main")
	if _, err := f.svc.Merge(context.Background(), "owner", w.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("merge on a detached HEAD: err=%v, want conflict", err)
	}
	if f.state(t, w.ID) != core.WorktreeActive {
		t.Fatal("a refused merge closed the worktree")
	}
}

func TestMergeRefusesUncommittedWorkAndRemovesTheCheckoutAfterwards(t *testing.T) {
	f := newADEFixture(t)
	w := f.worktree(t, "tarefa")
	commitFile(t, w.Path, "pronto.txt", "x\n")
	pending := filepath.Join(w.Path, "pendente.txt")
	if err := os.WriteFile(pending, []byte("y\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Merge(context.Background(), "owner", w.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("merge with uncommitted work: err=%v, want conflict", err)
	}
	git(t, w.Path, "add", "pendente.txt")
	git(t, w.Path, "commit", "-q", "-m", "pendente")
	merged, err := f.svc.Merge(context.Background(), "owner", w.ID)
	if err != nil || merged.State != core.WorktreeDiscarded {
		t.Fatalf("merge: %+v err=%v", merged, err)
	}
	if _, err := os.Stat(w.Path); !os.IsNotExist(err) {
		t.Fatalf("checkout still on disk after merge: %v", err)
	}
	if out := git(t, f.repo, "worktree", "list", "--porcelain"); strings.Contains(out, w.Branch) {
		t.Fatalf("git still registers the worktree:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(f.repo, "pendente.txt")); err != nil {
		t.Fatalf("merged file missing: %v", err)
	}
}

// Arquivo ignorado não é apagado sem a pessoa saber: o merge vale e o worktree segue ativo.
func TestMergeKeepsTheWorktreeWhenIgnoredFilesRemain(t *testing.T) {
	f := newADEFixture(t)
	w := f.worktree(t, "tarefa")
	commitFile(t, w.Path, ".gitignore", "local.env\n")
	local := filepath.Join(w.Path, "local.env")
	if err := os.WriteFile(local, []byte("valor\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	merged, err := f.svc.Merge(context.Background(), "owner", w.ID)
	if err != nil || merged.State != core.WorktreeActive {
		t.Fatalf("merge: %+v err=%v", merged, err)
	}
	if _, err := os.Stat(local); err != nil {
		t.Fatalf("ignored file was deleted: %v", err)
	}
	if err := os.Remove(local); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Discard(context.Background(), "owner", w.ID, true); err != nil {
		t.Fatalf("discard after merge: %v", err)
	}
}

type failingInsert struct{ Repository }

func (failingInsert) InsertADEWorktree(context.Context, core.ADEWorktree) error {
	return errors.New("disk full")
}

func TestFailedWorktreeRecordLeavesNoGitMetadata(t *testing.T) {
	f := newADEFixture(t)
	f.svc.cfg.Repo = failingInsert{f.st}
	if _, err := f.svc.CreateWorktree(context.Background(), "owner", f.p.ID, "", "tarefa", ""); err == nil {
		t.Fatal("expected the insert failure")
	}
	if out := git(t, f.repo, "worktree", "list", "--porcelain"); strings.Count(out, "worktree ") != 1 {
		t.Fatalf("orphan worktree metadata:\n%s", out)
	}
	if out := git(t, f.repo, "branch", "--list", "calango/*"); out != "" {
		t.Fatalf("orphan branch: %s", out)
	}
	f.svc.cfg.Repo = f.st
	f.worktree(t, "tarefa") // the same name works again
}

func TestDiscardClosesAWorktreeWhoseCheckoutIsGone(t *testing.T) {
	f := newADEFixture(t)
	w := f.worktree(t, "tarefa")
	if err := os.RemoveAll(w.Path); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Discard(context.Background(), "owner", w.ID, true); err != nil {
		t.Fatalf("discard: %v", err)
	}
	if f.state(t, w.ID) != core.WorktreeDiscarded {
		t.Fatal("worktree still active")
	}
	if out := git(t, f.repo, "worktree", "list", "--porcelain"); strings.Contains(out, w.Branch) {
		t.Fatalf("git still registers the worktree:\n%s", out)
	}
}

// Ter um projeto não dá acesso ao worktree de outro titular pelo caminho em disco.
func TestResolveTaskDirRefusesAnotherOwnersWorktreePath(t *testing.T) {
	f := newADEFixture(t)
	ctx := context.Background()
	w := f.worktree(t, "tarefa")
	own := filepath.Join(filepath.Dir(f.repo), "outro")
	git(t, filepath.Dir(f.repo), "clone", "-q", f.repo, own)
	if _, err := f.svc.CreateProject(ctx, "other", "Outro", own, "main"); err != nil {
		t.Fatal(err)
	}
	if got, err := f.svc.ResolveTaskDir(ctx, "other", w.Path); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("foreign worktree path resolved to %q err=%v", got, err)
	}
	if _, err := f.svc.ResolveTaskDir(ctx, "owner", w.Path); err != nil {
		t.Fatalf("own worktree path: %v", err)
	}
	if err := f.svc.Discard(ctx, "owner", w.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ResolveTaskDir(ctx, "owner", w.ID); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("discarded worktree still resolves: err=%v", err)
	}
}

// Entre a prévia e o merge, outro processo pode mexer no checkout principal. O resultado
// revisado não vale mais: recusa sem tocar em nada nem trocar a branch da pessoa.
func TestMergeRefusesATargetChangedAfterThePreview(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, f adeFixture, w core.ADEWorktree){
		"target moved":     func(t *testing.T, f adeFixture, _ core.ADEWorktree) { commitFile(t, f.repo, "externo.txt", "x\n") },
		"branch switched":  func(t *testing.T, f adeFixture, _ core.ADEWorktree) { git(t, f.repo, "checkout", "-q", "-b", "outra") },
		"worktree moved":   func(t *testing.T, _ adeFixture, w core.ADEWorktree) { commitFile(t, w.Path, "depois.txt", "x\n") },
		"worktree changed": func(t *testing.T, _ adeFixture, w core.ADEWorktree) { writeFile(t, w.Path, "depois.txt") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newADEFixture(t)
			w := f.worktree(t, "tarefa")
			commitFile(t, w.Path, "novo.txt", "x\n")
			var head, branch string
			f.svc.beforeMerge = func() {
				change(t, f, w)
				head, branch = git(t, f.repo, "rev-parse", "HEAD"), git(t, f.repo, "symbolic-ref", "HEAD")
			}
			if _, err := f.svc.Merge(context.Background(), "owner", w.ID); !errors.Is(err, core.ErrConflict) {
				t.Fatalf("err=%v, want conflict", err)
			}
			if git(t, f.repo, "rev-parse", "HEAD") != head || git(t, f.repo, "symbolic-ref", "HEAD") != branch {
				t.Fatal("a refused merge changed the project checkout")
			}
			if f.state(t, w.ID) != core.WorktreeActive {
				t.Fatal("a refused merge closed the worktree")
			}
		})
	}
}

func writeFile(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("canário\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

type insertAfter struct {
	Repository
	change func(core.ADEWorktree)
}

func (r insertAfter) InsertADEWorktree(_ context.Context, w core.ADEWorktree) error {
	r.change(w)
	return errors.New("disk full")
}

// Se o registro falha depois de alguém escrever no checkout, o trabalho fica e a auditoria
// diz onde recuperar.
func TestFailedWorktreeRecordKeepsWorkFoundInTheCheckout(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, w core.ADEWorktree){
		"uncommitted": func(t *testing.T, w core.ADEWorktree) { writeFile(t, w.Path, "canario.txt") },
		"committed":   func(t *testing.T, w core.ADEWorktree) { commitFile(t, w.Path, "canario.txt", "canário\n") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newADEFixture(t)
			var left core.ADEWorktree
			f.svc.cfg.Repo = insertAfter{f.st, func(w core.ADEWorktree) { left = w; change(t, w) }}
			var actions []string
			var facts map[string]any
			f.svc.cfg.Audit = func(_ context.Context, _, action, _ string, got map[string]any) {
				actions, facts = append(actions, action), got
			}
			if _, err := f.svc.CreateWorktree(context.Background(), "owner", f.p.ID, "", "tarefa", ""); err == nil {
				t.Fatal("expected the insert failure")
			}
			if raw, err := os.ReadFile(filepath.Join(left.Path, "canario.txt")); err != nil || string(raw) != "canário\n" {
				t.Fatalf("canary: %q err=%v", raw, err)
			}
			if git(t, f.repo, "branch", "--list", left.Branch) == "" {
				t.Fatal("the branch of the kept checkout was deleted")
			}
			if len(actions) != 1 || actions[0] != "ade.worktree.orphaned" || facts["path"] != left.Path || facts["branch"] != left.Branch {
				t.Fatalf("recovery not recorded: %v %v", actions, facts)
			}
		})
	}
}

// Another process can grow the file between the load and the save. The daemon must refuse
// it without reading it whole into memory and without touching it.
func TestWriteFileRefusesAFileThatGrewPastTheLimit(t *testing.T) {
	f := newADEFixture(t)
	svc, w := f.svc, f.worktree(t, "tarefa")
	full := filepath.Join(w.Path, "README.md")
	loaded := base64.StdEncoding.EncodeToString([]byte("hi\n"))
	const size = 64 << 20
	if err := os.Truncate(full, size); err != nil {
		t.Fatal(err)
	}

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	err := svc.WriteFile(context.Background(), "owner", w.ID, "README.md", &loaded, base64.StdEncoding.EncodeToString([]byte("novo\n")))
	runtime.ReadMemStats(&after)

	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("write over a grown file: %v", err)
	}
	if got := after.TotalAlloc - before.TotalAlloc; got > size/4 {
		t.Errorf("write allocated %d bytes to compare a file over the limit", got)
	}
	if info, err := os.Stat(full); err != nil || info.Size() != size {
		t.Fatalf("file was touched: %v %v", info, err)
	}
	if _, err := svc.ReadFile(context.Background(), "owner", w.ID, "README.md"); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("read over the limit: %v", err)
	}
}

// The limit comes before any access to the disk: a path outside the root gets the same
// answer whether it exists or not, and without a root nothing is authorized.
func TestAuthorizeDirChecksTheRootBeforeTheDisk(t *testing.T) {
	base := t.TempDir()
	svc, _ := newService(t, base)
	outside := t.TempDir()
	for _, path := range []string{outside, filepath.Join(outside, "nao-existe"), filepath.Join(base, "..", "nao-existe")} {
		if _, err := svc.authorizeDir(path); err == nil || !strings.Contains(err.Error(), "outside") {
			t.Errorf("authorizeDir(%q) = %v, want outside the root", path, err)
		}
	}
	open, _ := newService(t, "")
	if _, err := open.authorizeDir(outside); !errors.Is(err, core.ErrInvalidInput) {
		t.Errorf("without a root: %v", err)
	}
}

// The editor opens files through the worktree root, so no link takes a read or a write
// outside it: not a link to a folder, nor one whose target does not exist yet.
func TestEditorNeverFollowsALinkOutOfTheWorktree(t *testing.T) {
	f := newADEFixture(t)
	w := f.worktree(t, "tarefa")
	outside := t.TempDir()
	writeFile(t, outside, "segredo.txt")
	if err := os.Symlink(outside, filepath.Join(w.Path, "pasta")); err != nil {
		t.Skip("symlinks need a privilege this runner lacks")
	}
	if err := os.Symlink(filepath.Join(outside, "futura"), filepath.Join(w.Path, "pendente")); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := f.svc.ReadFile(ctx, "owner", w.ID, "pasta/segredo.txt"); !errors.Is(err, core.ErrInvalidInput) {
		t.Errorf("read through a link: %v", err)
	}
	for _, path := range []string{"pasta/novo.txt", "pendente/novo.txt", "pendente"} {
		if err := f.svc.WriteFile(ctx, "owner", w.ID, path, nil, "eAo="); !errors.Is(err, core.ErrInvalidInput) {
			t.Errorf("write to %s: %v", path, err)
		}
	}
	if left, err := os.ReadDir(outside); err != nil || len(left) != 1 {
		t.Fatalf("something was written outside: %v %v", left, err)
	}
	if err := f.svc.WriteFile(ctx, "owner", w.ID, "nova/pasta/arquivo.txt", nil, "eAo="); err != nil {
		t.Fatalf("write in a new folder: %v", err)
	}
}

func TestEditorFailedSavePreservesOriginal(t *testing.T) {
	for _, stage := range []string{"write", "close"} {
		t.Run(stage, func(t *testing.T) {
			dir := t.TempDir()
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			const name = "original"
			const before = "conteúdo completo"
			if err := root.WriteFile(name, []byte(before), 0o700); err != nil {
				t.Fatal(err)
			}
			old, err := root.Stat(name)
			if err != nil {
				t.Fatal(err)
			}
			injected := errors.New("falha simulada")
			err = replaceEditorFile(root, name, old.Mode(), func(f *os.File) error {
				if _, err := f.WriteString("parcial"); err != nil {
					return err
				}
				if stage == "write" {
					return injected
				}
				return nil
			}, func(f *os.File) error {
				if err := f.Close(); err != nil {
					return err
				}
				if stage == "close" {
					return injected
				}
				return nil
			})
			if !errors.Is(err, injected) {
				t.Fatalf("erro: %v", err)
			}
			got, err := root.ReadFile(name)
			if err != nil || string(got) != before {
				t.Fatalf("original: %q, %v", got, err)
			}
			after, err := root.Stat(name)
			if err != nil || after.Mode() != old.Mode() {
				t.Fatalf("modo alterado: %v %v", after, err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 || entries[0].Name() != name {
				t.Fatalf("temporário não removido: %v %v", entries, err)
			}
		})
	}
}

func TestEditorSuccessfulSavePermissions(t *testing.T) {
	f := newADEFixture(t)
	w := f.worktree(t, "tarefa")
	ctx := context.Background()
	full := filepath.Join(w.Path, "vazio")
	if err := os.WriteFile(full, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(full)
	if err != nil {
		t.Fatal(err)
	}
	empty := ""
	for _, tc := range []struct {
		name string
		base *string
		mode os.FileMode
	}{{"vazio", &empty, before.Mode().Perm()}, {"novo", nil, 0o600}} {
		if err := f.svc.WriteFile(ctx, "owner", w.ID, tc.name, tc.base, "eA=="); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(w.Path, tc.name)
		got, err := os.ReadFile(path)
		if err != nil || string(got) != "x" {
			t.Fatalf("conteúdo %q, %v", got, err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != tc.mode {
			t.Fatalf("modo %o, esperado %o", info.Mode().Perm(), tc.mode)
		}
	}
}
