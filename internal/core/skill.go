package core

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Skill bounds (issue #124). A skill is a short reusable procedure, not a document.
const (
	MaxSkillNameChars = 100
	MaxSkillDescChars = 500
	MaxSkillBodyChars = 20000
)

// SkillScope says which runs may use an approved skill.
type SkillScope string

const (
	// SkillScopeAccount skills can be used by every agent of the owner.
	SkillScopeAccount SkillScope = "account"
	// SkillScopeAgent skills can be used only by AgentID.
	SkillScopeAgent SkillScope = "agent"
)

// SkillSource records where a skill came from. An agent-proposed skill is
// source "agent"; a skill proposed by the person is "user"; an imported skill
// promoted into the table is "import".
type SkillSource string

const (
	SkillSourceUser   SkillSource = "user"
	SkillSourceAgent  SkillSource = "agent"
	SkillSourceImport SkillSource = "import"
)

// SkillStatus records the approval lifecycle. Only active skills are eligible
// to reach an agent run.
type SkillStatus string

const (
	SkillProposed SkillStatus = "proposed"
	SkillActive   SkillStatus = "active"
	SkillInactive SkillStatus = "inactive"
	SkillRejected SkillStatus = "rejected"
	SkillExpired  SkillStatus = "expired"
)

// Skill is a reusable procedure proposed by an agent or the person and
// approved before it takes effect.
type Skill struct {
	ID          string
	OwnerID     string
	Scope       SkillScope
	AgentID     string // set only for SkillScopeAgent
	Name        string
	Description string
	BodyMD      string
	Source      SkillSource
	Status      SkillStatus
	Version     int
	ContentHash string
	ApprovedAt  *time.Time
	ExpiresAt   *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   *time.Time
}

// Normalize trims the text fields and defaults the source/scope/status.
func (s *Skill) Normalize() {
	s.Name = strings.TrimSpace(s.Name)
	s.Description = strings.TrimSpace(s.Description)
	s.BodyMD = strings.TrimSpace(s.BodyMD)
	if s.Scope == "" {
		s.Scope = SkillScopeAccount
	}
	if s.Source == "" {
		s.Source = SkillSourceUser
	}
	if s.Status == "" {
		s.Status = SkillProposed
	}
	if s.Version == 0 {
		s.Version = 1
	}
}

// Validate checks the normalized fields a person can set.
func (s Skill) Validate() error {
	if s.OwnerID == "" {
		return fmt.Errorf("%w: skill owner is required", ErrInvalidInput)
	}
	switch s.Scope {
	case SkillScopeAccount:
		if s.AgentID != "" {
			return fmt.Errorf("%w: scope_id is only used with scope agent", ErrInvalidInput)
		}
	case SkillScopeAgent:
		if s.AgentID == "" {
			return fmt.Errorf("%w: scope agent needs scope_id", ErrInvalidInput)
		}
	default:
		return fmt.Errorf("%w: scope must be account or agent", ErrInvalidInput)
	}
	switch s.Source {
	case SkillSourceUser, SkillSourceAgent, SkillSourceImport:
	default:
		return fmt.Errorf("%w: source must be user, agent or import", ErrInvalidInput)
	}
	switch s.Status {
	case SkillProposed, SkillActive, SkillInactive, SkillRejected, SkillExpired:
	default:
		return fmt.Errorf("%w: status must be proposed, active, inactive, rejected or expired", ErrInvalidInput)
	}
	if s.Name == "" {
		return fmt.Errorf("%w: skill name is required", ErrInvalidInput)
	}
	if utf8.RuneCountInString(s.Name) > MaxSkillNameChars {
		return fmt.Errorf("%w: skill name exceeds %d characters", ErrInvalidInput, MaxSkillNameChars)
	}
	if utf8.RuneCountInString(s.Description) > MaxSkillDescChars {
		return fmt.Errorf("%w: skill description exceeds %d characters", ErrInvalidInput, MaxSkillDescChars)
	}
	if s.BodyMD == "" {
		return fmt.Errorf("%w: skill instructions are required", ErrInvalidInput)
	}
	if utf8.RuneCountInString(s.BodyMD) > MaxSkillBodyChars {
		return fmt.Errorf("%w: skill instructions exceed %d characters", ErrInvalidInput, MaxSkillBodyChars)
	}
	return nil
}
