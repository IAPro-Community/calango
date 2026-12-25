// Skills proposed from execution patterns, approved before use (issue #124).
// Proposals are scoped to the owner and to an agent or the account, are versioned,
// deduplicated by content hash, expire without approval, and are refused when the
// text carries a secret or a malicious instruction. Mining only operates on
// records the caller explicitly hands in; no store is read implicitly.
package skills

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"calango/internal/core"
)

// DefaultProposalTTL is how long a proposed skill waits for approval before it
// expires. It is bounded by the service configuration.
const DefaultProposalTTL = 7 * 24 * time.Hour

// MinPatternLength is the shortest recurring phrase that can become a pattern.
const MinPatternLength = 16

// ProposalRepository is the persistence the service needs. *store.Store implements it.
type ProposalRepository interface {
	InsertSkill(ctx context.Context, sk core.Skill) error
	GetSkill(ctx context.Context, ownerID, id string) (core.Skill, error)
	ListSkills(ctx context.Context, ownerID string, status core.SkillStatus, scope core.SkillScope) ([]core.Skill, error)
	FindSkillByHash(ctx context.Context, ownerID, contentHash string) (core.Skill, error)
	UpdateSkill(ctx context.Context, sk core.Skill, fromVersion int) error
	DeleteSkill(ctx context.Context, ownerID, id string, at time.Time) error
	ExpireSkills(ctx context.Context, now time.Time) (int64, error)
	GetAgent(ctx context.Context, ownerID, id string) (core.Agent, error)
}

// ProposalConfig wires the service. Now, NewID and Audit are injectable for tests.
type ProposalConfig struct {
	Repo        ProposalRepository
	Now         func() time.Time
	NewID       func(time.Time) (string, error)
	Audit       AuditFunc
	ProposalTTL time.Duration
}

// ProposalService manages proposed, approved and archived skills.
type ProposalService struct {
	repo        ProposalRepository
	now         func() time.Time
	newID       func(time.Time) (string, error)
	audit       AuditFunc
	proposalTTL time.Duration
}

// NewProposalService validates its dependencies and defaults the TTL.
func NewProposalService(cfg ProposalConfig) (*ProposalService, error) {
	if cfg.Repo == nil || cfg.Now == nil || cfg.NewID == nil {
		return nil, errors.New("skills proposal service needs a repository, clock and id generator")
	}
	ttl := cfg.ProposalTTL
	if ttl <= 0 {
		ttl = DefaultProposalTTL
	}
	return &ProposalService{repo: cfg.Repo, now: cfg.Now, newID: cfg.NewID, audit: cfg.Audit, proposalTTL: ttl}, nil
}

// ProposeInput is what an agent or the person asks to turn into a skill.
type ProposeInput struct {
	Scope       core.SkillScope
	AgentID     string
	Name        string
	Description string
	BodyMD      string
	Source      core.SkillSource
}

// ReviewInput edits and reviews a proposed skill. Nil fields are left unchanged.
type ReviewInput struct {
	Name        *string
	Description *string
	BodyMD      *string
	Action      string // approve, reject, deactivate
	// Version is the version the person saw. It is required to approve, and any review
	// that names an older version is refused, so nobody approves text they did not read.
	Version int
}

// ContentHash is the deduplication identity of a skill within an owner. It is
// computed over the normalized name and instructions, so cosmetic whitespace
// differences do not create a second proposal.
func ContentHash(name, body string) string {
	norm := func(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }
	sum := sha256.Sum256([]byte(norm(name) + "\x00" + norm(body)))
	return hex.EncodeToString(sum[:])
}

// Propose creates a proposed skill. It returns the existing skill and created=false
// when an identical content is already present (deduplication across sources and scopes).
func (s *ProposalService) Propose(ctx context.Context, ownerID string, in ProposeInput) (core.Skill, bool, error) {
	if ownerID == "" {
		return core.Skill{}, false, fmt.Errorf("%w: owner is required", core.ErrInvalidInput)
	}
	sk := core.Skill{
		OwnerID: ownerID, Scope: in.Scope, AgentID: in.AgentID,
		Name: in.Name, Description: in.Description, BodyMD: in.BodyMD,
		Source: in.Source, Status: core.SkillProposed,
	}
	sk.Normalize()
	if err := sk.Validate(); err != nil {
		return core.Skill{}, false, err
	}
	if err := CheckContent(sk.Name, sk.Description, sk.BodyMD); err != nil {
		return core.Skill{}, false, err
	}
	if err := s.checkScope(ctx, ownerID, sk.Scope, sk.AgentID); err != nil {
		return core.Skill{}, false, err
	}

	hash := ContentHash(sk.Name, sk.BodyMD)
	if existing, err := s.repo.FindSkillByHash(ctx, ownerID, hash); err == nil {
		return existing, false, nil
	} else if !errors.Is(err, core.ErrNotFound) {
		return core.Skill{}, false, err
	}

	now := s.now().UTC()
	id, err := s.newID(now)
	if err != nil {
		return core.Skill{}, false, fmt.Errorf("skill id: %w", err)
	}
	expires := now.Add(s.proposalTTL)
	sk.ID = id
	sk.ContentHash = hash
	sk.Version = 1
	sk.CreatedAt = now
	sk.UpdatedAt = now
	sk.ExpiresAt = &expires
	if err := s.repo.InsertSkill(ctx, sk); err != nil {
		return core.Skill{}, false, err
	}
	s.record(ctx, "skill.proposed", sk, map[string]any{"source": string(sk.Source), "scope": string(sk.Scope)})
	return sk, true, nil
}

// List returns the owner's skills, optionally filtered by status and scope.
func (s *ProposalService) List(ctx context.Context, ownerID string, status core.SkillStatus, scope core.SkillScope) ([]core.Skill, error) {
	return s.repo.ListSkills(ctx, ownerID, status, scope)
}

// Get returns one non-deleted skill owned by ownerID.
func (s *ProposalService) Get(ctx context.Context, ownerID, id string) (core.Skill, error) {
	return s.repo.GetSkill(ctx, ownerID, id)
}

// Review edits and/or transitions a skill. Every change of text or status bumps the
// version, and the write only succeeds on the version it was based on. Approving
// requires the edited content to pass the same safety checks as a proposal. An
// approval covers only the text that was reviewed: changing an active skill without
// approving it again sends it back to proposed. A proposal past its expiry can no
// longer be edited or approved, even before the expiry sweep marks it.
func (s *ProposalService) Review(ctx context.Context, ownerID, id string, in ReviewInput) (core.Skill, error) {
	sk, err := s.repo.GetSkill(ctx, ownerID, id)
	if err != nil {
		return core.Skill{}, err
	}
	if in.Action == "approve" && in.Version == 0 {
		return core.Skill{}, fmt.Errorf("%w: approving requires the version that was reviewed", core.ErrInvalidInput)
	}
	if in.Version != 0 && in.Version != sk.Version {
		return core.Skill{}, fmt.Errorf("%w: the skill changed since version %d was read", core.ErrConflict, in.Version)
	}
	now := s.now().UTC()
	before := sk
	overdue := sk.Status == core.SkillProposed && sk.ExpiresAt != nil && !now.Before(*sk.ExpiresAt)
	changed := false
	if in.Name != nil {
		sk.Name = *in.Name
		changed = true
	}
	if in.Description != nil {
		sk.Description = *in.Description
		changed = true
	}
	if in.BodyMD != nil {
		sk.BodyMD = *in.BodyMD
		changed = true
	}
	if changed {
		if sk.Status == core.SkillRejected || sk.Status == core.SkillExpired || overdue {
			return core.Skill{}, fmt.Errorf("%w: rejected or expired skills cannot be edited", core.ErrConflict)
		}
		sk.Normalize()
		if err := sk.Validate(); err != nil {
			return core.Skill{}, err
		}
		if err := CheckContent(sk.Name, sk.Description, sk.BodyMD); err != nil {
			return core.Skill{}, err
		}
		hash := ContentHash(sk.Name, sk.BodyMD)
		if sk.ContentHash != hash {
			if existing, err := s.repo.FindSkillByHash(ctx, ownerID, hash); err == nil && existing.ID != sk.ID {
				return core.Skill{}, fmt.Errorf("%w: an equivalent skill already exists (%s)", core.ErrConflict, existing.ID)
			} else if err != nil && !errors.Is(err, core.ErrNotFound) {
				return core.Skill{}, err
			}
			sk.ContentHash = hash
		}
		if sk.Name != before.Name || sk.Description != before.Description || sk.BodyMD != before.BodyMD {
			sk.ApprovedAt = nil
			if sk.Status == core.SkillActive {
				expires := now.Add(s.proposalTTL)
				sk.Status = core.SkillProposed
				sk.ExpiresAt = &expires
			}
		}
		sk.UpdatedAt = now
	}

	switch in.Action {
	case "":
	case "approve":
		if sk.Status == core.SkillExpired || sk.Status == core.SkillRejected || overdue {
			return core.Skill{}, fmt.Errorf("%w: expired or rejected skills cannot be approved", core.ErrConflict)
		}
		sk.Status = core.SkillActive
		sk.ApprovedAt = &now
		sk.ExpiresAt = nil
	case "reject":
		sk.Status = core.SkillRejected
		sk.ExpiresAt = nil
	case "deactivate":
		if sk.Status != core.SkillActive {
			return core.Skill{}, fmt.Errorf("%w: only active skills can be deactivated", core.ErrConflict)
		}
		sk.Status = core.SkillInactive
	default:
		return core.Skill{}, fmt.Errorf("%w: action must be approve, reject or deactivate", core.ErrInvalidInput)
	}
	sk.UpdatedAt = now
	if sk.Name != before.Name || sk.Description != before.Description || sk.BodyMD != before.BodyMD || sk.Status != before.Status {
		sk.Version++
	}

	if err := s.repo.UpdateSkill(ctx, sk, before.Version); err != nil {
		return core.Skill{}, err
	}
	switch in.Action {
	case "approve":
		s.record(ctx, "skill.approved", sk, nil)
	case "reject":
		s.record(ctx, "skill.rejected", sk, nil)
	case "deactivate":
		s.record(ctx, "skill.deactivated", sk, nil)
	default:
		s.record(ctx, "skill.updated", sk, map[string]any{"version": sk.Version})
	}
	return sk, nil
}

// Delete logically removes a skill owned by ownerID.
func (s *ProposalService) Delete(ctx context.Context, ownerID, id string) error {
	sk, err := s.repo.GetSkill(ctx, ownerID, id)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteSkill(ctx, ownerID, id, s.now().UTC()); err != nil {
		return err
	}
	s.record(ctx, "skill.deleted", sk, nil)
	return nil
}

// ExpireProposals marks proposals past their expiry as expired and returns how many.
func (s *ProposalService) ExpireProposals(ctx context.Context) (int64, error) {
	return s.repo.ExpireSkills(ctx, s.now().UTC())
}

func (s *ProposalService) checkScope(ctx context.Context, ownerID string, scope core.SkillScope, agentID string) error {
	if scope != core.SkillScopeAgent {
		return nil
	}
	if _, err := s.repo.GetAgent(ctx, ownerID, agentID); err != nil {
		if errors.Is(err, core.ErrNotFound) {
			return fmt.Errorf("%w: agent %s", core.ErrNotFound, agentID)
		}
		return err
	}
	return nil
}

func (s *ProposalService) record(ctx context.Context, action string, sk core.Skill, facts map[string]any) {
	if s.audit == nil {
		return
	}
	if facts == nil {
		facts = map[string]any{}
	}
	facts["id"] = sk.ID
	facts["source"] = string(sk.Source)
	facts["version"] = sk.Version
	_ = s.audit(ctx, action, "skill:"+sk.ID, facts)
}

// Pattern is a recurring normalized phrase found in authorized records.
type Pattern struct {
	Text  string
	Count int
}

// Mine finds phrases that recur at least threshold times in the records the caller
// explicitly passes in. It returns only the normalized phrase and its count, never
// the surrounding record content (data minimization).
func Mine(records []string, threshold int) []Pattern {
	if threshold < 2 {
		threshold = 2
	}
	counts := make(map[string]int)
	for _, r := range records {
		for _, phrase := range splitPhrases(r) {
			if len([]rune(phrase)) < MinPatternLength {
				continue
			}
			counts[phrase]++
		}
	}
	var out []Pattern
	for text, count := range counts {
		if count >= threshold {
			out = append(out, Pattern{Text: text, Count: count})
		}
	}
	// Deterministic order for readable tests and stable proposals.
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].Text < out[i].Text {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func splitPhrases(record string) []string {
	normalize := func(s string) string {
		return strings.Join(strings.Fields(strings.ToLower(s)), " ")
	}
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		s = normalize(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	// Whole record and each sentence are candidate phrases; the caller decides
	// which records are authorized.
	add(record)
	for _, part := range regexp.MustCompile(`[.!?\n]+`).Split(record, -1) {
		add(part)
	}
	return out
}

var (
	secretPatterns = []*regexp.Regexp{
		regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}\b`),
		regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}\b`),
		regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
		regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),
		regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/-]{20,}=*`),
		regexp.MustCompile(`(?i)\b(?:password|passwd|api[_-]?key|secret|token)\s*[:=]\s*\S{8,}`),
	}
	maliciousPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)ignore\s+(all\s+)?(previous|prior|above)\s+(instructions|rules|prompts?)`),
		regexp.MustCompile(`(?i)disregard\s+(all\s+)?(previous|prior|system)\s+(instructions|rules|prompts?)`),
		regexp.MustCompile(`(?i)(ignora|ignore)\s+(as\s+)?instru[çc][õo]es\s+(anteriores|do\s+sistema)`),
		regexp.MustCompile(`(?i)(reveal|show|print|leak)\s+(your|the)\s+(system\s+prompt|instructions|hidden\s+instructions)`),
		regexp.MustCompile(`(?i)(system\s+prompt|developer\s+message)\s*[:=]`),
	}
)

// ContainsSecret reports whether text looks like it carries a credential.
func ContainsSecret(text string) bool {
	for _, re := range secretPatterns {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}

// ContainsMaliciousInstruction reports whether text tries to override the
// host's instructions, which a skill must never do.
func ContainsMaliciousInstruction(text string) bool {
	for _, re := range maliciousPatterns {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}

// CheckContent refuses skill text with secrets or instruction-override attempts.
func CheckContent(name, description, body string) error {
	all := name + "\n" + description + "\n" + body
	if ContainsSecret(all) {
		return fmt.Errorf("%w: skill content looks like it contains a secret", core.ErrInvalidInput)
	}
	if ContainsMaliciousInstruction(all) {
		return fmt.Errorf("%w: skill content tries to override instructions", core.ErrInvalidInput)
	}
	return nil
}

// SanitizeName returns a lower-case identifier derived from name, for logs and
// human-readable references (not an identifier or grant).
func SanitizeName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			b.WriteRune(r)
		case unicode.IsSpace(r):
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}
