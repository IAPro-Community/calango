package core

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// ADEProject is an authorized repository checkout owned by one person (#82).
// RepoPath is the absolute, symlink-resolved directory the owner authorized as
// a project; no agent or routine chooses it by itself.
type ADEProject struct {
	ID          string
	OwnerID     string
	Name        string
	RepoPath    string
	DefaultBase string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ADEWorktree is an isolated branch/worktree created for one task (#83).
// State is active, merged, or discarded; discarded worktrees keep their
// record until removed.
type ADEWorktree struct {
	ID         string
	OwnerID    string
	ProjectID  string
	TaskID     string
	Branch     string
	Path       string
	BaseCommit string
	State      string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// AWEWorktree states.
const (
	WorktreeActive    = "active"
	WorktreeDiscarded = "discarded"
)

// MaxProjectNameChars bounds a project name.
const MaxProjectNameChars = 80

// Normalize trims the project's user-facing fields.
func (p *ADEProject) Normalize() {
	p.Name = strings.TrimSpace(p.Name)
	p.DefaultBase = strings.TrimSpace(p.DefaultBase)
}

// Validate checks the project fields. Errors wrap ErrInvalidInput.
func (p ADEProject) Validate() error {
	if p.Name == "" || utf8.RuneCountInString(p.Name) > MaxProjectNameChars {
		return fmt.Errorf("%w: project name must be 1-%d characters", ErrInvalidInput, MaxProjectNameChars)
	}
	if p.RepoPath == "" {
		return fmt.Errorf("%w: repository path is required", ErrInvalidInput)
	}
	if p.DefaultBase != "" && (strings.HasPrefix(p.DefaultBase, "-") || strings.ContainsAny(p.DefaultBase, "\x00\r\n")) {
		return fmt.Errorf("%w: invalid default base branch", ErrInvalidInput)
	}
	return nil
}
