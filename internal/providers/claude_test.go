package providers

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"calango/internal/core"
	"calango/internal/harness"
)

type memRepo struct {
	accounts []core.ProviderAccount
	nextID   int
}

func (r *memRepo) InsertProviderAccount(_ context.Context, a core.ProviderAccount) error {
	for _, existing := range r.accounts {
		if existing.OwnerID == a.OwnerID && existing.Kind == a.Kind && existing.Label == a.Label {
			return core.ErrConflict
		}
	}
	r.accounts = append(r.accounts, a)
	return nil
}

func (r *memRepo) ListProviderAccounts(_ context.Context, ownerID string) ([]core.ProviderAccount, error) {
	var out []core.ProviderAccount
	for _, a := range r.accounts {
		if a.OwnerID == ownerID {
			out = append(out, a)
		}
	}
	return out, nil
}

func (r *memRepo) GetProviderAccountByName(_ context.Context, ownerID, kind, label string) (core.ProviderAccount, error) {
	for _, a := range r.accounts {
		if a.OwnerID == ownerID && a.Kind == kind && a.Label == label {
			return a, nil
		}
	}
	return core.ProviderAccount{}, core.ErrNotFound
}

func (r *memRepo) DeleteProviderAccount(_ context.Context, ownerID, id string) error {
	for i, a := range r.accounts {
		if a.OwnerID == ownerID && a.ID == id {
			r.accounts = append(r.accounts[:i], r.accounts[i+1:]...)
			return nil
		}
	}
	return core.ErrNotFound
}

type stubSecrets struct{}

func (stubSecrets) Reveal(context.Context, string) (string, error) { return "key", nil }

func newClaudeService(t *testing.T) (*Service, *memRepo, string) {
	t.Helper()
	repo := &memRepo{}
	accountsDir := t.TempDir()
	svc, err := NewService(Config{
		Repo:         repo,
		Secrets:      stubSecrets{},
		CodexBin:     "codex",
		CodexWorkDir: t.TempDir(),
		ClaudeBin:    "claude",
		AccountsDir:  accountsDir,
		Now:          time.Now,
		NewID: func(now time.Time) (string, error) {
			repo.nextID++
			return "pa-" + string(rune('0'+repo.nextID)), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, repo, accountsDir
}

func TestProviderKindsIncludesClaudeCLI(t *testing.T) {
	svc, _, _ := newClaudeService(t)
	kinds := svc.ListProviderKinds()
	found := false
	for _, k := range kinds {
		if k.Kind == core.ProviderKindClaude {
			found = true
			if k.DisplayName != "Claude Code" || k.AuthKind == "" {
				t.Fatalf("claude kind descriptor = %+v", k)
			}
		}
	}
	if !found {
		t.Fatalf("claude kind missing from %+v", kinds)
	}
}

func TestClaudeAccountGetsIsolatedHomeAndResolvesToHarness(t *testing.T) {
	svc, _, accountsDir := newClaudeService(t)
	view, err := svc.Create(context.Background(), "owner", core.ProviderKindClaude, "work")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	home := filepath.Join(accountsDir, core.ProviderKindClaude, "work")
	if info, err := os.Stat(home); err != nil || !info.IsDir() {
		t.Fatalf("isolated claude home not created: %v", err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(home); err == nil && info.Mode().Perm() != 0o700 {
			t.Fatalf("home mode = %o, want 700", info.Mode().Perm())
		}
	}
	if view.Setup == "" {
		t.Fatal("setup hint must name how to sign in")
	}
	p, err := svc.Resolve(context.Background(), "owner", "claude/work")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	cli, ok := p.(*harness.Claude)
	if !ok {
		t.Fatalf("Resolve returned %T, want *harness.Claude", p)
	}
	if env := cli.Env(); len(env) != 2 || env[0] != "HOME="+home {
		t.Fatalf("Claude env = %q, want isolated HOME=%s", env, home)
	}
	// Deleting the account removes its isolated home.
	if err := svc.Delete(context.Background(), "owner", view.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(home); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("isolated claude home survived deletion: %v", err)
	}
}

func TestClaudeDefaultAccountSharesHome(t *testing.T) {
	svc, _, _ := newClaudeService(t)
	view, err := svc.Create(context.Background(), "owner", core.ProviderKindClaude, core.DefaultAccountLabel)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	p, err := svc.Resolve(context.Background(), "owner", "claude/default")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	cli := p.(*harness.Claude)
	if env := cli.Env(); len(env) != 0 {
		t.Fatalf("default account must keep the inherited home, got %q", env)
	}
	if err := svc.Delete(context.Background(), "owner", view.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
}

func TestClaudeAccountLabelValidationAndConflict(t *testing.T) {
	svc, _, _ := newClaudeService(t)
	if _, err := svc.Create(context.Background(), "owner", core.ProviderKindClaude, "Bad Label"); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid label err = %v", err)
	}
	if _, err := svc.Create(context.Background(), "owner", core.ProviderKindClaude, "work"); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if _, err := svc.Create(context.Background(), "owner", core.ProviderKindClaude, "work"); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("duplicate create err = %v, want conflict", err)
	}
}
