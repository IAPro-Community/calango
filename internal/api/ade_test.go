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
	rec = call(t, h, http.MethodPost, "/v1/ade/worktrees", testToken, `{"project_id":"`+p.ID+`","task_id":"t1","name":"Tarefa"}`)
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

func TestADEFileRoutesConfinedAndGuarded(t *testing.T) {
	base := t.TempDir()
	repo := testRepo(t)
	inRoot := filepath.Join(base, "repo")
	gitTest(t, base, "clone", "-q", repo, inRoot)
	h := newADETestHandler(t, base)

	rec := call(t, h, http.MethodPost, "/v1/ade/projects", testToken, jsonBody(t, map[string]any{"name": "Projeto", "repo_path": inRoot}))
	expectStatus(t, rec, http.StatusCreated)
	var p adeProjectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	rec = call(t, h, http.MethodPost, "/v1/ade/worktrees", testToken, jsonBody(t, map[string]any{"project_id": p.ID, "name": "Editor"}))
	expectStatus(t, rec, http.StatusCreated)
	var w adeWorktreeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &w); err != nil {
		t.Fatal(err)
	}

	// Tree lists README.md.
	rec = call(t, h, http.MethodGet, "/v1/ade/worktrees/"+w.ID+"/files", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	var tree []adeTreeEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &tree); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range tree {
		if e.Path == "README.md" && !e.Dir {
			found = true
		}
	}
	if !found {
		t.Fatalf("tree missing README.md: %+v", tree)
	}

	// Read returns base64.
	rec = call(t, h, http.MethodGet, "/v1/ade/worktrees/"+w.ID+"/file?path=README.md", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	var f adeFileResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &f); err != nil {
		t.Fatal(err)
	}
	if f.Content != "aGkK" { // "hi\n"
		t.Fatalf("content = %q", f.Content)
	}

	// Escape attempts are rejected.
	for _, bad := range []string{"../escape.txt", "/etc/passwd", ".git/config", "a/../../x"} {
		rec = call(t, h, http.MethodGet, "/v1/ade/worktrees/"+w.ID+"/file?path="+bad, testToken, "")
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
			t.Fatalf("path %q status = %d, want 4xx", bad, rec.Code)
		}
	}
	// Symlink escaping the worktree is rejected (skipped when symlinks need
	// privileges the runner does not have).
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("no"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(w.Path, "link")); err == nil {
		rec = call(t, h, http.MethodGet, "/v1/ade/worktrees/"+w.ID+"/file?path=link/secret.txt", testToken, "")
		expectStatus(t, rec, http.StatusBadRequest)
	}

	// Write with matching expected succeeds and reports diff.
	rec = call(t, h, http.MethodPut, "/v1/ade/worktrees/"+w.ID+"/file", testToken,
		`{"path":"README.md","expected":"aGkK","content":"YnllCg=="}`) // "bye\n"
	expectStatus(t, rec, http.StatusNoContent)
	rec = call(t, h, http.MethodGet, "/v1/ade/worktrees/"+w.ID+"/file-diff?path=README.md", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	var fd adeFileDiffResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &fd); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fd.Diff, "+bye") {
		t.Fatalf("diff = %q", fd.Diff)
	}

	// Stale expected conflicts.
	rec = call(t, h, http.MethodPut, "/v1/ade/worktrees/"+w.ID+"/file", testToken,
		`{"path":"README.md","expected":"aGkK","content":"eAo="}`)
	expectStatus(t, rec, http.StatusConflict)

	// New file requires empty expected.
	rec = call(t, h, http.MethodPut, "/v1/ade/worktrees/"+w.ID+"/file", testToken,
		`{"path":"novo.txt","content":"eAo="}`)
	expectStatus(t, rec, http.StatusNoContent)
	rec = call(t, h, http.MethodGet, "/v1/ade/worktrees/"+w.ID+"/file?path=novo.txt", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	if err := json.Unmarshal(rec.Body.Bytes(), &f); err != nil || f.Content != "eAo=" {
		t.Fatalf("novo.txt = %+v %v", f, err)
	}

	// Without expected the caller declares a new file: an existing one is never replaced.
	file := "/v1/ade/worktrees/" + w.ID + "/file"
	rec = call(t, h, http.MethodPut, file, testToken, `{"path":"novo.txt","content":"eQo="}`)
	expectStatus(t, rec, http.StatusConflict)
	// An empty expected means the file was loaded empty.
	rec = call(t, h, http.MethodPut, file, testToken, `{"path":"novo.txt","expected":"","content":"eQo="}`)
	expectStatus(t, rec, http.StatusConflict)
	rec = call(t, h, http.MethodPut, file, testToken, `{"path":"vazio.txt","expected":"","content":"eQo="}`)
	expectStatus(t, rec, http.StatusConflict)
	rec = call(t, h, http.MethodPut, file, testToken, `{"path":"vazio.txt","content":""}`)
	expectStatus(t, rec, http.StatusNoContent)
	rec = call(t, h, http.MethodPut, file, testToken, `{"path":"vazio.txt","expected":"","content":"eQo="}`)
	expectStatus(t, rec, http.StatusNoContent)

	// The diff is against HEAD, so staging a change does not hide it.
	gitTest(t, w.Path, "add", "README.md")
	rec = call(t, h, http.MethodGet, "/v1/ade/worktrees/"+w.ID+"/file-diff?path=README.md", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	if err := json.Unmarshal(rec.Body.Bytes(), &fd); err != nil || !strings.Contains(fd.Diff, "+bye") {
		t.Fatalf("staged diff = %q %v", fd.Diff, err)
	}
	// Git metadata is refused whatever the letter case, for case-insensitive disks.
	rec = call(t, h, http.MethodPut, file, testToken, `{"path":".GIT","content":"eQo="}`)
	expectStatus(t, rec, http.StatusBadRequest)
}

func jsonBody(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
