package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"calango/internal/ade"
	"calango/internal/core"
	"calango/internal/store"
)

func gitTest(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_NOSYSTEM=1", "HOME="+t.TempDir(),
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func testRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitTest(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, dir, "add", "README.md")
	gitTest(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func newADETestHandler(t *testing.T, root string) http.Handler {
	t.Helper()
	gw := &blockingGateway{done: make(chan struct{})}
	worktrees := filepath.Join(t.TempDir(), "worktrees")
	return newADEHandler(t, root, worktrees, gw)
}

func newADEHandler(t *testing.T, root, worktrees string, gw *blockingGateway) http.Handler {
	t.Helper()
	h, _, _ := newTestEnvWithGateway(t, nil, gw, func() { close(gw.done) }, func(c *Config) {
		db, ok := c.Audit.(*store.Store)
		if !ok {
			t.Fatalf("audit ledger is not a store: %T", c.Audit)
		}
		svc, err := ade.NewService(ade.Config{
			Repo:         db,
			Now:          func() time.Time { return time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC) },
			NewID:        core.NewID,
			Root:         root,
			WorktreesDir: worktrees,
		})
		if err != nil {
			t.Fatalf("ade service: %v", err)
		}
		c.ADE = svc
	})
	return h
}

func TestADERoutesLifecycle(t *testing.T) {
	base := t.TempDir()
	repo := testRepo(t)
	inRoot := filepath.Join(base, "repo")
	gitTest(t, base, "clone", "-q", repo, inRoot)
	h := newADETestHandler(t, base)

	// 1. Create project.
	rec := call(t, h, http.MethodPost, "/v1/ade/projects", testToken, jsonBody(t, map[string]any{"name": "Projeto", "repo_path": inRoot}))
	expectStatus(t, rec, http.StatusCreated)
	var p adeProjectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.DefaultBase != "main" {
		t.Fatalf("default base = %q", p.DefaultBase)
	}
	// 2. Create worktree.
	rec = call(t, h, http.MethodPost, "/v1/ade/worktrees", testToken, jsonBody(t, map[string]any{"project_id": p.ID, "task_id": "t1", "name": "Tarefa"}))
	expectStatus(t, rec, http.StatusCreated)
	var w adeWorktreeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &w); err != nil {
		t.Fatal(err)
	}
	// 3. Diff.
	if err := os.WriteFile(filepath.Join(w.Path, "novo.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec = call(t, h, http.MethodGet, "/v1/ade/worktrees/"+w.ID+"/diff", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	var diff adeDiffResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &diff); err != nil {
		t.Fatal(err)
	}
	if len(diff.Changes) != 1 || diff.Changes[0].Path != "novo.txt" {
		t.Fatalf("diff = %+v", diff.Changes)
	}
	// 4. Discard without confirm is 400.
	rec = call(t, h, http.MethodPost, "/v1/ade/worktrees/"+w.ID+"/discard", testToken, `{}`)
	expectStatus(t, rec, http.StatusBadRequest)
	// 5. Discard dirty with confirm is 409.
	rec = call(t, h, http.MethodPost, "/v1/ade/worktrees/"+w.ID+"/discard", testToken, `{"confirm":true}`)
	expectStatus(t, rec, http.StatusConflict)
	// 6. Clean and commit, then merge.
	if err := os.Remove(filepath.Join(w.Path, "novo.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.Path, "README.md"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, w.Path, "add", "README.md")
	gitTest(t, w.Path, "commit", "-q", "-m", "change")
	rec = call(t, h, http.MethodPost, "/v1/ade/worktrees/"+w.ID+"/merge", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	// 7. Project deletion no longer blocked after merge; delete 204.
	rec = call(t, h, http.MethodDelete, "/v1/ade/projects/"+p.ID, testToken, "")
	expectStatus(t, rec, http.StatusNoContent)
	// 8. Auth required.
	rec = call(t, h, http.MethodGet, "/v1/ade/projects", "", "")
	expectStatus(t, rec, http.StatusUnauthorized)
}

func TestADERoutesRejectDirectoryOutsideRoot(t *testing.T) {
	base := t.TempDir()
	outside := testRepo(t)
	h := newADETestHandler(t, base)
	rec := call(t, h, http.MethodPost, "/v1/ade/projects", testToken, jsonBody(t, map[string]any{"name": "Fora", "repo_path": outside}))
	expectStatus(t, rec, http.StatusBadRequest)
	if !strings.Contains(rec.Body.String(), "outside") {
		t.Fatalf("body = %s", rec.Body.String())
	}
	_ = context.Background()
}

func jsonBody(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
