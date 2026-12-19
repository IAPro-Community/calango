package pty

import (
	"context"
	"os/exec"
	"path/filepath"

	"github.com/IAPro-Community/IAPro-SDK/gitops"
)

// GitSnapshot is an advisory observation, not a grant to mutate a repository.
type GitSnapshot struct {
	Changes     []gitops.Change     `json:"changes"`
	Worktrees   []gitops.Worktree   `json:"worktrees"`
	CommitDraft *gitops.CommitDraft `json:"commit_draft,omitempty"`
}

// ObserveGit reuses the terminal's owner/device boundary and directory policy.
// It operates on the initial authorized working directory, not on a shell's
// current cwd. The caller must independently check permission to use the PTY.
func (m *Manager) ObserveGit(ctx context.Context, ownerID, deviceID, sessionID string) (GitSnapshot, error) {
	s, err := m.lookup(ownerID, deviceID, sessionID)
	if err != nil {
		return GitSnapshot{}, err
	}
	dir, err := m.cfg.Dirs.ResolveDir(ctx, ownerID, s.info.Dir)
	if err != nil {
		return GitSnapshot{}, err
	}
	client := gitops.Client{Command: func(ctx context.Context, name string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Env = FilterEnv(m.cfg.Env)
		return cmd
	}}
	changes, err := client.Status(ctx, dir)
	if err != nil {
		return GitSnapshot{}, err
	}
	worktrees, err := client.Worktrees(ctx, dir)
	if err != nil {
		return GitSnapshot{}, err
	}
	allowed := make([]gitops.Worktree, 0, len(worktrees))
	for _, wt := range worktrees {
		resolved, err := m.cfg.Dirs.ResolveDir(ctx, ownerID, wt.Path)
		if err != nil || !filepath.IsAbs(resolved) {
			continue
		}
		wt.Path = resolved
		allowed = append(allowed, wt)
	}
	snapshot := GitSnapshot{Changes: changes, Worktrees: allowed}
	if draft, ok := gitops.SuggestStagedCommit(changes); ok {
		snapshot.CommitDraft = &draft
	}
	return snapshot, nil
}
