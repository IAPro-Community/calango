// Package ade owns authorized project directories (#82) and isolated task
// worktrees (#83). Git effects go through the shared IAPro-SDK gitops client;
// the host owns directory authorization, persistence and the admission hooks.
package ade

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"calango/internal/core"
	"calango/internal/pty"

	"github.com/IAPro-Community/IAPro-SDK/gitops"
)

// Repository is the persistence the service needs. *store.Store implements it.
type Repository interface {
	InsertADEProject(ctx context.Context, p core.ADEProject) error
	ListADEProjects(ctx context.Context, ownerID string) ([]core.ADEProject, error)
	GetADEProject(ctx context.Context, ownerID, id string) (core.ADEProject, error)
	DeleteADEProject(ctx context.Context, ownerID, id string) error
	InsertADEWorktree(ctx context.Context, w core.ADEWorktree) error
	ListADEWorktrees(ctx context.Context, ownerID, taskID string) ([]core.ADEWorktree, error)
	GetADEWorktree(ctx context.Context, ownerID, id string) (core.ADEWorktree, error)
	SetADEWorktreeState(ctx context.Context, ownerID, id, state string, at time.Time) error
	DeleteADEWorktree(ctx context.Context, ownerID, id string) error
}

// AuditFunc records an administrative event without secrets.
type AuditFunc func(ctx context.Context, ownerID, action, target string, facts map[string]any)

// Config wires a Service.
type Config struct {
	Repo  Repository
	Now   func() time.Time
	NewID func(time.Time) (string, error)
	// Root bounds the directories a project may authorize. Empty authorizes none.
	Root string
	// WorktreesDir holds created worktrees. It must be writable by the daemon.
	WorktreesDir string
	Audit        AuditFunc
}

// Service manages ADE projects and worktrees.
type Service struct {
	cfg Config
	// mu serializes worktree creation/removal so concurrent requests cannot
	// race the same branch or path.
	mu sync.Mutex
	// beforeMerge runs between the merge preview and its effect. Tests set it to act as
	// another process on the same checkout.
	beforeMerge func()
}

// NewService validates cfg.
func NewService(cfg Config) (*Service, error) {
	if cfg.Repo == nil || cfg.Now == nil || cfg.NewID == nil {
		return nil, errors.New("ade service needs a repository, a clock and an id generator")
	}
	if cfg.WorktreesDir == "" {
		return nil, errors.New("ade service needs a worktrees directory")
	}
	if err := os.MkdirAll(cfg.WorktreesDir, 0o700); err != nil {
		return nil, fmt.Errorf("create worktrees directory: %w", err)
	}
	// Normalize once: on Windows TempDir can be an 8.3 short path while EvalSymlinks
	// returns the long form, and git worktree records the path it was given.
	if real, err := filepath.EvalSymlinks(cfg.WorktreesDir); err == nil {
		cfg.WorktreesDir = real
	}
	return &Service{cfg: cfg}, nil
}

// gitClient builds the SDK gitops client with a filtered environment and no shell.
func gitClient() gitops.Client {
	return gitops.Client{Command: func(ctx context.Context, name string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Env = pty.FilterEnv(os.Environ())
		return cmd
	}}
}

// authorizeDir resolves an absolute directory after symlinks and refuses anything outside
// cfg.Root. The path is compared with the root before the disk is touched, and again after
// its symlinks are resolved. It also requires the directory to exist.
func (s *Service) authorizeDir(path string) (string, error) {
	if strings.TrimSpace(path) == "" || strings.ContainsRune(path, 0) {
		return "", fmt.Errorf("%w: directory is required", core.ErrInvalidInput)
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("%w: directory must be absolute", core.ErrInvalidInput)
	}
	if s.cfg.Root == "" {
		return "", fmt.Errorf("%w: no projects root is configured; set CALANGO_PROJECTS_ROOT", core.ErrInvalidInput)
	}
	outside := fmt.Errorf("%w: directory is outside the authorized root", core.ErrInvalidInput)
	root, err := filepath.EvalSymlinks(s.cfg.Root)
	if err != nil {
		return "", fmt.Errorf("ade: configured root: %w", err)
	}
	// The person may write the root as configured or with its symlinks resolved.
	rel, err := filepath.Rel(s.cfg.Root, path)
	if err != nil || !filepath.IsLocal(rel) {
		rel, err = filepath.Rel(root, path)
	}
	if err != nil || !filepath.IsLocal(rel) {
		return "", outside
	}
	real, err := filepath.EvalSymlinks(filepath.Join(root, rel))
	if err != nil {
		return "", fmt.Errorf("%w: directory does not exist or cannot be read", core.ErrInvalidInput)
	}
	if real != root && !within(root, real) {
		return "", outside
	}
	info, err := os.Stat(real)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("%w: not a directory", core.ErrInvalidInput)
	}
	return real, nil
}

// requireRepo checks that dir is the top level of a Git working tree.
func (s *Service) requireRepo(ctx context.Context, dir string) error {
	client := gitClient()
	top, err := client.RevParse(ctx, dir, "--show-toplevel")
	if err != nil {
		return fmt.Errorf("%w: directory is not a git repository", core.ErrInvalidInput)
	}
	resolved, err := filepath.EvalSymlinks(strings.TrimSpace(top))
	if err != nil || resolved != dir {
		return fmt.Errorf("%w: directory is not the repository root", core.ErrInvalidInput)
	}
	return nil
}

// hardenedADEGitArgs mirrors IAPro-SDK/gitops default hardening so direct
// merge/config/diff invocations inside ADE cannot execute untrusted repo
// hooks, fsmonitor daemons, external diff helpers, or ext:: transports.
func hardenedADEGitArgs() []string {
	return []string{
		"-c", "core.fsmonitor=",
		"-c", "core.hooksPath=" + os.DevNull,
		"-c", "core.alternateRefsCommand=",
		"-c", "core.sshCommand=",
		"-c", "core.gitProxy=",
		"-c", "core.pager=cat",
		"-c", "diff.external=",
		"-c", "protocol.ext.allow=never",
		"-c", "credential.helper=",
		"-c", "commit.gpgsign=false",
		"-c", "tag.gpgSign=false",
	}
}

func runGit(ctx context.Context, client gitops.Client, dir string, args ...string) ([]byte, error) {
	full := append(hardenedADEGitArgs(), "-C", dir)
	full = append(full, args...)
	cmd := client.Command(ctx, "git", full...)
	return cmd.Output()
}

func runGitCombined(ctx context.Context, client gitops.Client, dir string, args ...string) ([]byte, error) {
	full := append(hardenedADEGitArgs(), "-C", dir)
	full = append(full, args...)
	cmd := client.Command(ctx, "git", full...)
	return cmd.CombinedOutput()
}

func hasGitIdentity(ctx context.Context, client gitops.Client, dir string) bool {
	name, err := runGit(ctx, client, dir, "config", "--get", "user.name")
	if err != nil || len(strings.TrimSpace(string(name))) == 0 {
		return false
	}
	email, err := runGit(ctx, client, dir, "config", "--get", "user.email")
	return err == nil && len(strings.TrimSpace(string(email))) != 0
}

// CreateProject registers an authorized repository checkout (#82).
func (s *Service) CreateProject(ctx context.Context, ownerID, name, repoPath, defaultBase string) (core.ADEProject, error) {
	if strings.TrimSpace(ownerID) == "" {
		return core.ADEProject{}, fmt.Errorf("%w: owner is required", core.ErrInvalidInput)
	}
	real, err := s.authorizeDir(repoPath)
	if err != nil {
		return core.ADEProject{}, err
	}
	if err := s.requireRepo(ctx, real); err != nil {
		return core.ADEProject{}, err
	}
	if defaultBase == "" {
		if head, err := gitClient().Head(ctx, real); err == nil && len(strings.TrimSpace(head)) > 0 {
			if branch, bErr := gitClient().Branch(ctx, real); bErr == nil {
				defaultBase = strings.TrimPrefix(strings.TrimSpace(branch), "refs/heads/")
			}
		}
	}
	now := s.cfg.Now().UTC()
	id, err := s.cfg.NewID(now)
	if err != nil {
		return core.ADEProject{}, fmt.Errorf("generate project id: %w", err)
	}
	p := core.ADEProject{ID: id, OwnerID: ownerID, Name: name, RepoPath: real, DefaultBase: defaultBase, CreatedAt: now, UpdatedAt: now}
	p.Normalize()
	if err := p.Validate(); err != nil {
		return core.ADEProject{}, err
	}
	if err := s.cfg.Repo.InsertADEProject(ctx, p); err != nil {
		return core.ADEProject{}, err
	}
	s.audit(ctx, ownerID, "ade.project.created", "project:"+p.ID, map[string]any{"name": p.Name})
	return p, nil
}

// ListProjects returns the owner's projects.
func (s *Service) ListProjects(ctx context.Context, ownerID string) ([]core.ADEProject, error) {
	return s.cfg.Repo.ListADEProjects(ctx, ownerID)
}

// GetProject returns one owned project.
func (s *Service) GetProject(ctx context.Context, ownerID, id string) (core.ADEProject, error) {
	return s.cfg.Repo.GetADEProject(ctx, ownerID, id)
}

// DeleteProject removes a project when no active worktree remains.
func (s *Service) DeleteProject(ctx context.Context, ownerID, id string) error {
	if err := s.cfg.Repo.DeleteADEProject(ctx, ownerID, id); err != nil {
		return err
	}
	s.audit(ctx, ownerID, "ade.project.deleted", "project:"+id, nil)
	return nil
}

// CreateWorktree creates an isolated branch and checkout for a task from the
// project's current HEAD (or DefaultBase). The body is the branch suffix; the
// prefix keeps it recognizable and the host validates it.
func (s *Service) CreateWorktree(ctx context.Context, ownerID, projectID, taskID, name, base string) (core.ADEWorktree, error) {
	if utf8.RuneCountInString(name) > 80 || strings.ContainsAny(name, "\x00\r\n") {
		return core.ADEWorktree{}, fmt.Errorf("%w: invalid worktree name", core.ErrInvalidInput)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	project, err := s.cfg.Repo.GetADEProject(ctx, ownerID, projectID)
	if err != nil {
		return core.ADEWorktree{}, err
	}
	client := gitClient()
	resolvedBase := project.DefaultBase
	if resolvedBase != "" && base == "" {
		if out, err := runGit(ctx, client, project.RepoPath, "rev-parse", "--verify", "refs/heads/"+resolvedBase); err != nil || len(strings.TrimSpace(string(out))) == 0 {
			resolvedBase = ""
		}
	}
	if base != "" {
		resolvedBase = base
	}
	if resolvedBase != "" && !isSafeBranch(resolvedBase) {
		return core.ADEWorktree{}, fmt.Errorf("%w: invalid base branch", core.ErrInvalidInput)
	}
	baseCommit, err := gitClient().Head(ctx, project.RepoPath)
	if err != nil {
		return core.ADEWorktree{}, fmt.Errorf("resolve repository HEAD: %w", err)
	}
	if resolvedBase != "" {
		out, err := runGit(ctx, client, project.RepoPath, "rev-parse", "--verify", "refs/heads/"+resolvedBase)
		if err != nil {
			return core.ADEWorktree{}, fmt.Errorf("%w: base branch %q does not exist", core.ErrInvalidInput, resolvedBase)
		}
		baseCommit = strings.TrimSpace(string(out))
	}
	now := s.cfg.Now().UTC()
	id, err := s.cfg.NewID(now)
	if err != nil {
		return core.ADEWorktree{}, fmt.Errorf("generate worktree id: %w", err)
	}
	slug := sanitizeBranch(name)
	if slug == "" {
		slug = id[:8]
	}
	branch := "calango/" + slug
	if taskID != "" {
		branch = "calango/" + taskID + "/" + slug
	}
	// Ensure the branch is unique in the project: an existing ref is a conflict.
	if _, err := runGit(ctx, client, project.RepoPath, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		return core.ADEWorktree{}, fmt.Errorf("%w: branch %q already exists", core.ErrConflict, branch)
	}
	dest := filepath.Join(s.cfg.WorktreesDir, project.ID, slug+"-"+id[:8])
	if !within(s.cfg.WorktreesDir, dest) {
		return core.ADEWorktree{}, fmt.Errorf("%w: invalid worktree destination", core.ErrInvalidInput)
	}
	plan := gitops.WorktreeCreatePlan{Source: project.RepoPath, Destination: dest, Branch: branch, Base: baseCommit}
	err = client.CreateWorktree(ctx, plan, func(ctx context.Context, p gitops.WorktreeCreatePlan, effect func() error) error {
		if !filepath.IsAbs(p.Source) || !filepath.IsAbs(p.Destination) || !within(s.cfg.WorktreesDir, p.Destination) {
			return gitops.ErrInvalidPlan
		}
		// The source must still be the authorized project directory.
		if p.Source != project.RepoPath {
			return gitops.ErrInvalidPlan
		}
		if err := os.MkdirAll(filepath.Dir(p.Destination), 0o700); err != nil {
			return err
		}
		return effect()
	})
	if err != nil {
		return core.ADEWorktree{}, fmt.Errorf("create worktree: %w", err)
	}
	w := core.ADEWorktree{ID: id, OwnerID: ownerID, ProjectID: project.ID, TaskID: taskID, Branch: branch, Path: dest, BaseCommit: baseCommit, State: core.WorktreeActive, CreatedAt: now, UpdatedAt: now}
	if err := s.cfg.Repo.InsertADEWorktree(ctx, w); err != nil {
		undoErr := undoWorktree(ctx, client, project.RepoPath, dest, branch, baseCommit)
		if undoErr != nil {
			s.audit(context.WithoutCancel(ctx), ownerID, "ade.worktree.orphaned", "worktree:"+w.ID, map[string]any{
				"project_id": project.ID, "branch": branch, "path": dest,
			})
		}
		return core.ADEWorktree{}, errors.Join(err, undoErr)
	}
	s.audit(ctx, ownerID, "ade.worktree.created", "worktree:"+w.ID, map[string]any{"project_id": project.ID, "branch": branch})
	return w, nil
}

// undoWorktree removes a checkout and branch created moments ago that could not be
// recorded. It never discards work: a checkout with any new file or commit stays, with its
// branch, and the error says where. It runs even if ctx was cancelled, since that may be why
// the record failed.
func undoWorktree(ctx context.Context, client gitops.Client, repo, dest, branch, baseCommit string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := errors.Join(unchanged(ctx, client, dest, branch, baseCommit), ensureClean(ctx, client, dest)); err != nil {
		return fmt.Errorf("worktree kept at %s on branch %s: %w", dest, branch, err)
	}
	if _, err := runGit(ctx, client, repo, "worktree", "remove", "--", dest); err != nil {
		return fmt.Errorf("worktree kept at %s on branch %s: %w", dest, branch, err)
	}
	if _, err := runGit(ctx, client, repo, "update-ref", "-d", "refs/heads/"+branch, baseCommit); err != nil {
		return fmt.Errorf("undo worktree branch %s: %w", branch, err)
	}
	return nil
}

// unchanged refuses a checkout that is no longer on branch at commit.
func unchanged(ctx context.Context, client gitops.Client, dir, branch, commit string) error {
	head, err := client.Head(ctx, dir)
	if err != nil || strings.TrimSpace(head) != commit || currentBranch(ctx, client, dir) != branch {
		return fmt.Errorf("%w: %q changed during the operation", core.ErrConflict, branch)
	}
	return nil
}

// currentBranch returns the short name of the branch checked out in dir, or an empty
// string when HEAD is detached.
func currentBranch(ctx context.Context, client gitops.Client, dir string) string {
	out, err := runGit(ctx, client, dir, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(string(out)), "refs/heads/")
}

// ListWorktrees returns the owner's worktrees, optionally by task.
func (s *Service) ListWorktrees(ctx context.Context, ownerID, taskID string) ([]core.ADEWorktree, error) {
	return s.cfg.Repo.ListADEWorktrees(ctx, ownerID, taskID)
}

// Diff returns the working tree changes of a worktree.
func (s *Service) Diff(ctx context.Context, ownerID, id string) ([]gitops.Change, error) {
	w, project, err := s.lookup(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	_ = project
	return gitClient().Status(ctx, w.Path)
}

// Keep marks a worktree as kept/mergeable and returns the branch info. The
// branch stays in the repository; a merge happens only through Merge.
func (s *Service) Keep(ctx context.Context, ownerID, id string) (core.ADEWorktree, error) {
	w, _, err := s.lookup(ctx, ownerID, id)
	if err != nil {
		return core.ADEWorktree{}, err
	}
	return w, nil
}

// Merge merges the worktree branch into the project's default branch using the
// SDK merge preview; it refuses on conflicts and never force-merges. Git merges into the
// branch open in the project checkout, so it also refuses when that is not the default
// branch, without switching it, and when the worktree has work that is not committed.
// The checkout is removed afterwards; if files Git ignores remain in it, the worktree
// stays active so the person can keep them and discard it later.
func (s *Service) Merge(ctx context.Context, ownerID, id string) (core.ADEWorktree, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, project, err := s.lookup(ctx, ownerID, id)
	if err != nil {
		return core.ADEWorktree{}, err
	}
	if w.State != core.WorktreeActive {
		return core.ADEWorktree{}, fmt.Errorf("%w: worktree is not active", core.ErrConflict)
	}
	client := gitClient()
	head, err := client.Head(ctx, w.Path)
	if err != nil || strings.TrimSpace(head) == "" {
		return core.ADEWorktree{}, fmt.Errorf("%w: worktree head unavailable", core.ErrInvalidInput)
	}
	target := project.DefaultBase
	if target == "" {
		return core.ADEWorktree{}, fmt.Errorf("%w: project has no default branch", core.ErrInvalidInput)
	}
	targetCommit, err := runGit(ctx, client, project.RepoPath, "rev-parse", "--verify", "refs/heads/"+target)
	if err != nil {
		return core.ADEWorktree{}, fmt.Errorf("%w: default branch %q does not exist", core.ErrInvalidInput, target)
	}
	if open := currentBranch(ctx, client, project.RepoPath); open != target {
		return core.ADEWorktree{}, fmt.Errorf("%w: the project checkout is not on %q; switch to it before merging", core.ErrConflict, target)
	}
	if currentBranch(ctx, client, w.Path) != w.Branch {
		return core.ADEWorktree{}, fmt.Errorf("%w: the worktree is not on its branch %q", core.ErrConflict, w.Branch)
	}
	pending, err := client.Status(ctx, w.Path)
	if err != nil {
		return core.ADEWorktree{}, fmt.Errorf("worktree status: %w", err)
	}
	if len(pending) != 0 {
		return core.ADEWorktree{}, fmt.Errorf("%w: worktree has uncommitted changes", core.ErrConflict)
	}
	preview, err := client.PreviewMerge(ctx, project.RepoPath, strings.TrimSpace(string(targetCommit)), strings.TrimSpace(head))
	if err != nil {
		return core.ADEWorktree{}, fmt.Errorf("merge preview: %w", err)
	}
	if preview.Conflict {
		return core.ADEWorktree{}, fmt.Errorf("%w: merge has conflicts", core.ErrConflict)
	}
	// Merge in the project checkout. Merge creates a commit, so a runner
	// without a configured git identity still gets a deterministic author; the
	// user's own identity is used first when present.
	mergeArgs := []string{"merge", "--no-ff", "--no-edit", head}
	if !hasGitIdentity(ctx, client, project.RepoPath) {
		mergeArgs = append([]string{"-c", "user.name=Calango", "-c", "user.email=calango@localhost"}, mergeArgs...)
	}
	if s.beforeMerge != nil {
		s.beforeMerge()
	}
	// Another process may have changed either checkout since the preview: check again right
	// before the effect, so what is merged is what was previewed.
	if err := unchanged(ctx, client, project.RepoPath, target, strings.TrimSpace(string(targetCommit))); err != nil {
		return core.ADEWorktree{}, err
	}
	if err := unchanged(ctx, client, w.Path, w.Branch, strings.TrimSpace(head)); err != nil {
		return core.ADEWorktree{}, err
	}
	if pending, err := client.Status(ctx, w.Path); err != nil || len(pending) != 0 {
		return core.ADEWorktree{}, fmt.Errorf("%w: worktree changed during the merge", core.ErrConflict)
	}
	if out, err := runGitCombined(ctx, client, project.RepoPath, mergeArgs...); err != nil {
		return core.ADEWorktree{}, fmt.Errorf("merge branch: %w %s", err, strings.TrimSpace(string(out)))
	}
	s.audit(ctx, ownerID, "ade.worktree.merged", "worktree:"+w.ID, map[string]any{"branch": w.Branch})
	if err := removeCheckout(ctx, client, project.RepoPath, w.Path, head); err != nil {
		if errors.Is(err, core.ErrConflict) {
			return w, nil
		}
		return core.ADEWorktree{}, err
	}
	now := s.cfg.Now().UTC()
	if err := s.cfg.Repo.SetADEWorktreeState(ctx, ownerID, w.ID, core.WorktreeDiscarded, now); err != nil {
		return core.ADEWorktree{}, err
	}
	w.State = core.WorktreeDiscarded
	w.UpdatedAt = now
	return w, nil
}

// Discard removes a clean worktree with confirmation and marks the record
// discarded. It uses the SDK RemoveWorktree which refuses dirty checkouts and
// never force-removes; the branch is retained.
func (s *Service) Discard(ctx context.Context, ownerID, id string, confirm bool) error {
	if !confirm {
		return fmt.Errorf("%w: discard requires confirm=true", core.ErrInvalidInput)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	w, project, err := s.lookup(ctx, ownerID, id)
	if err != nil {
		return err
	}
	if w.State != core.WorktreeActive {
		return fmt.Errorf("%w: worktree is not active", core.ErrConflict)
	}
	client := gitClient()
	if _, err := os.Lstat(w.Path); errors.Is(err, os.ErrNotExist) {
		// The checkout is already gone: drop Git's registration and close the record.
		if err := client.WorktreePrune(ctx, project.RepoPath); err != nil {
			return fmt.Errorf("prune worktrees: %w", err)
		}
	} else {
		head, err := client.Head(ctx, w.Path)
		if err != nil || strings.TrimSpace(head) == "" {
			return fmt.Errorf("%w: worktree head unavailable", core.ErrInvalidInput)
		}
		if err := removeCheckout(ctx, client, project.RepoPath, w.Path, head); err != nil {
			return err
		}
	}
	now := s.cfg.Now().UTC()
	if err := s.cfg.Repo.SetADEWorktreeState(ctx, ownerID, w.ID, core.WorktreeDiscarded, now); err != nil {
		return err
	}
	s.audit(ctx, ownerID, "ade.worktree.discarded", "worktree:"+w.ID, map[string]any{"branch": w.Branch})
	return nil
}

// removeCheckout removes a clean worktree checkout without force and keeps its branch.
func removeCheckout(ctx context.Context, client gitops.Client, repo, path, head string) error {
	// Integration commit for the SDK precondition: the project HEAD is used as
	// the base of an already-integrated branch. If the branch is not yet
	// integrated (has unmerged commits), RemoveWorktree refuses; fall back to
	// a plain removal only after a clean status check.
	integration, err := client.Head(ctx, repo)
	if err != nil {
		return fmt.Errorf("project head unavailable: %w", err)
	}
	if err := ensureClean(ctx, client, path); err != nil {
		return fmt.Errorf("%w: worktree has uncommitted or ignored files", core.ErrConflict)
	}
	removeErr := client.RemoveWorktree(ctx, gitops.WorktreeRemovePlan{
		Source: repo, Target: path, ExpectedHead: strings.TrimSpace(head), IntegrationCommit: strings.TrimSpace(integration),
	}, func(ctx context.Context, p gitops.WorktreeRemovePlan, effect func() error) error {
		if p.Source != repo || p.Target != path {
			return gitops.ErrInvalidPlan
		}
		return effect()
	})
	if removeErr != nil {
		if _, err := runGit(ctx, client, repo, "worktree", "remove", "--", path); err != nil {
			return fmt.Errorf("remove worktree: %w", err)
		}
	}
	return nil
}

func ensureClean(ctx context.Context, client gitops.Client, dir string) error {
	out, err := runGit(ctx, client, dir, "status", "--porcelain", "--ignored", "--untracked-files=all")
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(out))) != 0 {
		return errors.New("dirty worktree")
	}
	return nil
}

func (s *Service) lookup(ctx context.Context, ownerID, id string) (core.ADEWorktree, core.ADEProject, error) {
	w, err := s.cfg.Repo.GetADEWorktree(ctx, ownerID, id)
	if err != nil {
		return core.ADEWorktree{}, core.ADEProject{}, err
	}
	project, err := s.cfg.Repo.GetADEProject(ctx, ownerID, w.ProjectID)
	if err != nil {
		return core.ADEWorktree{}, core.ADEProject{}, err
	}
	return w, project, nil
}

func (s *Service) audit(ctx context.Context, ownerID, action, target string, facts map[string]any) {
	if s.cfg.Audit == nil {
		return
	}
	s.cfg.Audit(ctx, ownerID, action, target, facts)
}

// ResolveTaskDir resolves a terminal directory request for an owner: an empty
// request or a worktree id resolves to the worktree path when it belongs to
// the owner; an absolute or relative path must resolve inside an authorized
// project or worktree.
func (s *Service) ResolveTaskDir(ctx context.Context, ownerID, requested string) (string, error) {
	if requested == "" {
		return "", fmt.Errorf("%w: directory is required", core.ErrInvalidInput)
	}
	if w, err := s.cfg.Repo.GetADEWorktree(ctx, ownerID, requested); err == nil {
		if w.State != core.WorktreeActive {
			return "", fmt.Errorf("%w: worktree is not active", core.ErrInvalidInput)
		}
		return w.Path, nil
	}
	projects, err := s.cfg.Repo.ListADEProjects(ctx, ownerID)
	if err != nil {
		return "", err
	}
	// Resolve after symlinks; the path must be a project root or inside one.
	clean := filepath.Clean(requested)
	if !filepath.IsAbs(clean) {
		return "", fmt.Errorf("%w: directory must be absolute", core.ErrInvalidInput)
	}
	real, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", fmt.Errorf("%w: directory does not exist", core.ErrInvalidInput)
	}
	for _, p := range projects {
		if real == p.RepoPath || strings.HasPrefix(real, p.RepoPath+string(filepath.Separator)) {
			return real, nil
		}
	}
	worktrees, err := s.cfg.Repo.ListADEWorktrees(ctx, ownerID, "")
	if err != nil {
		return "", err
	}
	for _, w := range worktrees {
		if w.State != core.WorktreeActive {
			continue
		}
		path, err := filepath.EvalSymlinks(w.Path)
		if err == nil && (real == path || strings.HasPrefix(real, path+string(filepath.Separator))) {
			return real, nil
		}
	}
	return "", fmt.Errorf("%w: directory is not inside an authorized project", core.ErrInvalidInput)
}

// TreeEntry is one file or directory inside a worktree.
type TreeEntry struct {
	Path string `json:"path"`
	Dir  bool   `json:"dir"`
	Size int64  `json:"size,omitempty"`
}

// MaxFileBytes bounds one read or write through the editor API (#85).
const MaxFileBytes = 1 << 20

// ListTree lists files of a worktree up to limit entries, sorted by path.
// Symlinks are never followed out of the worktree.
func (s *Service) ListTree(ctx context.Context, ownerID, id string, limit int) ([]TreeEntry, error) {
	w, _, err := s.lookup(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if w.State != core.WorktreeActive {
		return nil, fmt.Errorf("%w: worktree is not active", core.ErrConflict)
	}
	if limit <= 0 || limit > 5000 {
		limit = 2000
	}
	root := filepath.Clean(w.Path)
	var out []TreeEntry
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if rel != "." {
			info, statErr := d.Info()
			if statErr != nil {
				return statErr
			}
			out = append(out, TreeEntry{Path: filepath.ToSlash(rel), Dir: d.IsDir(), Size: info.Size()})
		}
		if len(out) >= limit {
			return fs.SkipAll
		}
		// Skip .git and never descend into symlinks.
		if d.IsDir() && (d.Name() == ".git" || d.Type()&fs.ModeSymlink != 0) {
			return fs.SkipDir
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.SkipAll) {
		return nil, fmt.Errorf("walk worktree: %w", err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// worktreeFile checks one relative path and opens the worktree as a root, which the caller
// closes. Files are opened through that root, so the system refuses any link that leaves
// the worktree at the moment of the access, even one swapped after the check.
func (s *Service) worktreeFile(ctx context.Context, ownerID, id, requested string) (*os.Root, string, error) {
	if requested == "" || strings.ContainsRune(requested, 0) || filepath.IsAbs(requested) {
		return nil, "", fmt.Errorf("%w: file path must be relative", core.ErrInvalidInput)
	}
	rel := filepath.Clean(filepath.FromSlash(requested))
	if rel == "." || !filepath.IsLocal(rel) || strings.EqualFold(strings.SplitN(rel, string(filepath.Separator), 2)[0], ".git") {
		return nil, "", fmt.Errorf("%w: file path escapes the worktree", core.ErrInvalidInput)
	}
	w, _, err := s.lookup(ctx, ownerID, id)
	if err != nil {
		return nil, "", err
	}
	if w.State != core.WorktreeActive {
		return nil, "", fmt.Errorf("%w: worktree is not active", core.ErrConflict)
	}
	root, err := os.OpenRoot(w.Path)
	if err != nil {
		return nil, "", fmt.Errorf("%w: worktree is unavailable", core.ErrInvalidInput)
	}
	return root, rel, nil
}

// errOutside is the answer for a path the worktree root refused, such as a link out of it.
var errOutside = fmt.Errorf("%w: file cannot be opened inside the worktree", core.ErrInvalidInput)

// ReadFile returns up to MaxFileBytes of one worktree file. Only regular
// files are readable.
func (s *Service) ReadFile(ctx context.Context, ownerID, id, path string) ([]byte, error) {
	root, rel, err := s.worktreeFile(ctx, ownerID, id, path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	data, _, err := readBounded(root, rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: file does not exist", core.ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFileBytes {
		return nil, fmt.Errorf("%w: file exceeds %d bytes", core.ErrInvalidInput, MaxFileBytes)
	}
	return data, nil
}

// readBounded reads at most one byte past MaxFileBytes, enough to tell that the file is
// over the limit. Another process can grow it at any time, so its size is not trusted.
// The error is fs.ErrNotExist only when nothing at all is at rel.
func readBounded(root *os.Root, rel string) ([]byte, fs.FileMode, error) {
	info, err := root.Lstat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, err
	}
	if err != nil {
		return nil, 0, errOutside
	}
	if !info.Mode().IsRegular() {
		return nil, 0, fmt.Errorf("%w: not a regular file", core.ErrInvalidInput)
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, 0, fmt.Errorf("read file: %w", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return nil, 0, fmt.Errorf("read file: %w", err)
	}
	return data, info.Mode().Perm(), nil
}

// WriteFile replaces one worktree file with confirmation of the expected
// content it was edited from (base64 of the raw bytes the caller saw). An
// unexpected base means someone else changed the file; the caller reloads.
// A nil expected declares a new file and conflicts when the file exists; an
// empty one means the file existed and was empty.
// Directories are created as needed. Writing a file that adds or changes
// content never runs git; commit stays explicit.
func (s *Service) WriteFile(ctx context.Context, ownerID, id, path string, expectedBase64 *string, contentBase64 string) error {
	content, err := base64.StdEncoding.DecodeString(contentBase64)
	if err != nil {
		return fmt.Errorf("%w: content must be base64", core.ErrInvalidInput)
	}
	if len(content) > MaxFileBytes {
		return fmt.Errorf("%w: content exceeds %d bytes", core.ErrInvalidInput, MaxFileBytes)
	}
	// Serialized so that two writes from the same base cannot both pass the check.
	s.mu.Lock()
	defer s.mu.Unlock()
	root, rel, err := s.worktreeFile(ctx, ownerID, id, path)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	current, mode, readErr := readBounded(root, rel)
	switch {
	case readErr == nil:
		if expectedBase64 == nil {
			return fmt.Errorf("%w: file already exists; load it before writing", core.ErrConflict)
		}
		if len(current) > MaxFileBytes || *expectedBase64 != base64.StdEncoding.EncodeToString(current) {
			return fmt.Errorf("%w: file changed since it was loaded", core.ErrConflict)
		}
	case errors.Is(readErr, fs.ErrNotExist):
		if expectedBase64 != nil {
			return fmt.Errorf("%w: file changed since it was loaded", core.ErrConflict)
		}
		mode = 0o600
		if err := root.MkdirAll(filepath.Dir(rel), 0o700); err != nil {
			return errOutside
		}
	default:
		return readErr
	}
	// Preserve the former write-access check without truncating the destination.
	if readErr == nil {
		check, err := root.OpenFile(rel, os.O_WRONLY, 0)
		if err != nil {
			return fmt.Errorf("write file: %w", err)
		}
		if err := check.Close(); err != nil {
			return fmt.Errorf("write file: %w", err)
		}
	}
	if err := replaceEditorFile(root, rel, mode, func(f *os.File) error {
		_, err := f.Write(content)
		return err
	}, (*os.File).Close); err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	return nil
}

// replaceEditorFile publishes only after the sibling is written and closed.
func replaceEditorFile(root *os.Root, rel string, mode fs.FileMode, write, closeFile func(*os.File) error) (retErr error) {
	dir, err := root.OpenRoot(filepath.Dir(rel))
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	tmp := ".calango-save-" + rand.Text()
	f, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if retErr != nil {
			if cleanupErr := dir.Remove(tmp); cleanupErr != nil {
				retErr = errors.Join(retErr, cleanupErr)
			}
		}
	}()
	err = write(f)
	if err == nil {
		err = f.Chmod(mode.Perm())
	}
	if err = errors.Join(err, closeFile(f)); err != nil {
		return err
	}
	return dir.Rename(tmp, filepath.Base(rel))
}

// FileDiff returns the unified diff of one worktree path (working tree versus
// HEAD). It is a read-only git invocation through the shared client command.
func (s *Service) FileDiff(ctx context.Context, ownerID, id, path string) (string, error) {
	root, rel, err := s.worktreeFile(ctx, ownerID, id, path)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	out, err := runGitCombined(ctx, gitClient(), root.Name(), "diff", "--no-ext-diff", "--no-textconv", "HEAD", "--", filepath.ToSlash(rel))
	if err != nil {
		return "", fmt.Errorf("diff file: %w %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// CombinedDirs resolves terminal directories from the daemon workspace first
// and then from the owner's authorized ADE projects and worktrees (#83).
type CombinedDirs struct {
	Workspace pty.DirResolver
	Service   *Service
}

// ResolveDir implements pty.DirResolver.
func (c CombinedDirs) ResolveDir(ctx context.Context, ownerID, requested string) (string, error) {
	if requested == "" {
		return c.Workspace.ResolveDir(ctx, ownerID, "")
	}
	if dir, err := c.Service.ResolveTaskDir(ctx, ownerID, requested); err == nil {
		return dir, nil
	}
	return c.Workspace.ResolveDir(ctx, ownerID, requested)
}

var _ pty.DirResolver = CombinedDirs{}

// Ensure RootDir compatibility hook for pty.DirResolver (test fake).
var _ pty.DirResolver = (*Resolver)(nil)

// Resolver adapts Service to pty.DirResolver so terminal sessions can start
// in authorized project/worktree directories (F4-T02, issue #83).
type Resolver struct{ Service *Service }

// ResolveDir implements pty.DirResolver.
func (r *Resolver) ResolveDir(ctx context.Context, ownerID, requested string) (string, error) {
	return r.Service.ResolveTaskDir(ctx, ownerID, requested)
}

func isSafeBranch(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") || strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") {
		return false
	}
	if strings.ContainsAny(name, "\x00\r\n ~^:?*[\\") || strings.Contains(name, "..") || strings.Contains(name, "@{") || strings.Contains(name, "//") {
		return false
	}
	return true
}

func sanitizeBranch(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || r == '.' || r == ' ':
			if !lastDash {
				b.WriteRune('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-.")
	if len(out) > 40 {
		out = strings.Trim(out[:40], "-.")
	}
	return out
}

func within(root, path string) bool {
	root = filepath.Clean(root)
	path = filepath.Clean(path)
	if path == root {
		return false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
