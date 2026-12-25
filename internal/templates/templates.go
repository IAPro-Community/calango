// Portable agent/team templates (issue #218). A manifest is a versioned JSON
// declarative document with an allowlist of fields: no credentials, history,
// personal memory, private ids, local paths, grants, tokens or permissions.
// Import validates the whole manifest first and writes everything in one
// transaction with rollback; routines arrive paused and skills inactive.
package templates

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"calango/internal/core"
	"calango/internal/skills"
)

// MaxManifestBytes bounds an imported manifest; larger payloads are refused.
const MaxManifestBytes = 256 * 1024

// SchemaVersion is the only manifest version this build accepts.
const SchemaVersion = 1

// Limits on the number of entries in one manifest.
const (
	MaxAgents   = 8
	MaxRoutines = 32
	MaxSkills   = 32
)

// ErrBlocked marks content refused for security reasons (links, traversal, scripts).
var ErrBlocked = errors.New("template content refused")

// Manifest is one portable template: skills, agents and suggested routines.
type Manifest struct {
	SchemaVersion int             `json:"schema_version"`
	ID            string          `json:"id,omitempty"`
	Title         string          `json:"title,omitempty"`
	Description   string          `json:"description,omitempty"`
	Skills        []SkillTemplate `json:"skills,omitempty"`
	Agents        []AgentTemplate `json:"agents"`
}

// SkillTemplate is a skill carried by the manifest. On import it becomes an
// inactive skill (never executable until the person activates it), scoped to each
// agent that references it, or to the account when no agent does.
type SkillTemplate struct {
	// Ref identifies the skill inside the manifest when two of them share a name.
	// Agents reference a skill by Ref or, without one, by name.
	Ref         string `json:"ref,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	BodyMD      string `json:"body_md"`
}

// key is how agents reference the skill, compared without case.
func (s SkillTemplate) key() string {
	if ref := strings.TrimSpace(s.Ref); ref != "" {
		return strings.ToLower(ref)
	}
	return strings.ToLower(strings.TrimSpace(s.Name))
}

// AgentTemplate is an agent configuration. Models name a provider kind and a
// model, never a private account id: the host binds the first account of the
// owner for that kind and the preview names it when there is more than one.
// Approval level trusted is never granted by an import.
type AgentTemplate struct {
	Name            string            `json:"name"`
	Role            string            `json:"role,omitempty"`
	Instructions    string            `json:"instructions"`
	Models          []ModelTemplate   `json:"models"`
	ReasoningEffort string            `json:"reasoning_effort,omitempty"`
	RunOn           string            `json:"run_on,omitempty"`
	TokenLimitMonth int64             `json:"token_limit_month"`
	ApprovalLevel   string            `json:"approval_level,omitempty"`
	Skills          []string          `json:"skills,omitempty"`
	Routines        []RoutineTemplate `json:"routines,omitempty"`
}

// ModelTemplate names a capability: a provider kind and the model to request.
type ModelTemplate struct {
	ProviderKind string `json:"provider_kind"`
	Model        string `json:"model"`
}

// RoutineTemplate is a suggested routine. Imported routines are always paused.
type RoutineTemplate struct {
	Name        string `json:"name"`
	Prompt      string `json:"prompt"`
	TriggerKind string `json:"trigger_kind"`
	Schedule    string `json:"schedule"`
	RunOn       string `json:"run_on,omitempty"`
	QuietStart  *int   `json:"quiet_start,omitempty"`
	QuietEnd    *int   `json:"quiet_end,omitempty"`
	MaxRetries  int    `json:"max_retries,omitempty"`
	NotifyOn    string `json:"notify_on,omitempty"`
}

// DecodeManifest parses a manifest strictly: unknown fields, trailing data and
// oversized payloads are refused.
func DecodeManifest(data []byte) (Manifest, error) {
	if len(data) > MaxManifestBytes {
		return Manifest{}, fmt.Errorf("%w: manifest exceeds %d bytes", core.ErrInvalidInput, MaxManifestBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("%w: invalid manifest: %v", core.ErrInvalidInput, err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return Manifest{}, fmt.Errorf("%w: trailing data after manifest", core.ErrInvalidInput)
	}
	return m, nil
}

var safeToken = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._@+:/-]{0,99}$`)

// Validate checks the manifest's shape, size and safety. It performs no I/O.
func (m Manifest) Validate() error {
	if m.SchemaVersion != SchemaVersion {
		return fmt.Errorf("%w: unsupported schema_version %d", core.ErrInvalidInput, m.SchemaVersion)
	}
	if len(m.Agents) == 0 {
		return fmt.Errorf("%w: manifest needs at least one agent", core.ErrInvalidInput)
	}
	if len(m.Agents) > MaxAgents {
		return fmt.Errorf("%w: manifest has more than %d agents", core.ErrInvalidInput, MaxAgents)
	}
	if len(m.Skills) > MaxSkills {
		return fmt.Errorf("%w: manifest has more than %d skills", core.ErrInvalidInput, MaxSkills)
	}
	seenSkill := map[string]bool{}
	for i, sk := range m.Skills {
		name := strings.TrimSpace(sk.Name)
		if name == "" || !validLabel(name) {
			return fmt.Errorf("%w: skills[%d].name is invalid", core.ErrInvalidInput, i)
		}
		if ref := strings.TrimSpace(sk.Ref); ref != "" && !validLabel(ref) {
			return fmt.Errorf("%w: skills[%d].ref is invalid", core.ErrInvalidInput, i)
		}
		key := sk.key()
		if seenSkill[key] {
			return fmt.Errorf("%w: duplicate skill %q", core.ErrInvalidInput, name)
		}
		seenSkill[key] = true
		body := strings.TrimSpace(sk.BodyMD)
		if body == "" || utf8.RuneCountInString(body) > core.MaxSkillBodyChars {
			return fmt.Errorf("%w: skills[%d].body_md is invalid", core.ErrInvalidInput, i)
		}
		if utf8.RuneCountInString(sk.Description) > core.MaxSkillDescChars {
			return fmt.Errorf("%w: skills[%d].description exceeds %d characters", core.ErrInvalidInput, i, core.MaxSkillDescChars)
		}
		if err := checkSafeText("skills.body_md", sk.BodyMD); err != nil {
			return err
		}
		if err := skills.CheckContent(name, sk.Description, sk.BodyMD); err != nil {
			return fmt.Errorf("skills[%d]: %w", i, err)
		}
	}

	totalRoutines := 0
	seenAgent := map[string]bool{}
	for i, a := range m.Agents {
		name := strings.TrimSpace(a.Name)
		if name == "" || !validLabel(name) {
			return fmt.Errorf("%w: agents[%d].name is invalid", core.ErrInvalidInput, i)
		}
		key := strings.ToLower(name)
		if seenAgent[key] {
			return fmt.Errorf("%w: duplicate agent %q", core.ErrInvalidInput, name)
		}
		seenAgent[key] = true
		if strings.TrimSpace(a.Instructions) == "" || utf8.RuneCountInString(a.Instructions) > 20000 {
			return fmt.Errorf("%w: agents[%d].instructions is invalid", core.ErrInvalidInput, i)
		}
		if err := checkSafeText("agents.instructions", a.Instructions); err != nil {
			return err
		}
		if err := skills.CheckContent(name, a.Role, a.Instructions); err != nil {
			return fmt.Errorf("agents[%d]: %w", i, err)
		}
		if len(a.Models) == 0 || len(a.Models) > 8 {
			return fmt.Errorf("%w: agents[%d].models needs 1 to 8 entries", core.ErrInvalidInput, i)
		}
		for j, mod := range a.Models {
			if !validLabel(mod.ProviderKind) || strings.TrimSpace(mod.Model) == "" || len(mod.Model) > 100 || !safeToken.MatchString(mod.Model) {
				return fmt.Errorf("%w: agents[%d].models[%d] is invalid", core.ErrInvalidInput, i, j)
			}
		}
		if a.TokenLimitMonth <= 0 {
			return fmt.Errorf("%w: agents[%d].token_limit_month must be positive", core.ErrInvalidInput, i)
		}
		switch core.ReasoningEffort(a.ReasoningEffort) {
		case "", core.EffortLow, core.EffortMedium, core.EffortHigh, core.EffortMax:
		default:
			return fmt.Errorf("%w: agents[%d].reasoning_effort is invalid", core.ErrInvalidInput, i)
		}
		switch core.RunOn(a.RunOn) {
		case "", core.RunOnPC, core.RunOnVPS, core.RunOnAuto:
		default:
			return fmt.Errorf("%w: agents[%d].run_on is invalid", core.ErrInvalidInput, i)
		}
		switch core.ApprovalLevel(a.ApprovalLevel) {
		case "", core.ApprovalSensitive, core.ApprovalAlways, core.ApprovalTrusted:
		default:
			return fmt.Errorf("%w: agents[%d].approval_level is invalid", core.ErrInvalidInput, i)
		}
		for _, ref := range a.Skills {
			if !seenSkill[strings.ToLower(strings.TrimSpace(ref))] {
				return fmt.Errorf("%w: agents[%d] references unknown skill %q", core.ErrInvalidInput, i, ref)
			}
		}
		if len(a.Routines) > MaxRoutines {
			return fmt.Errorf("%w: agents[%d] has too many routines", core.ErrInvalidInput, i)
		}
		totalRoutines += len(a.Routines)
		var seenRoutine []string
		for j, r := range a.Routines {
			if strings.TrimSpace(r.Name) == "" || !validLabel(strings.TrimSpace(r.Name)) {
				return fmt.Errorf("%w: agents[%d].routines[%d].name is invalid", core.ErrInvalidInput, i, j)
			}
			rkey := strings.TrimSpace(r.Name)
			if slices.ContainsFunc(seenRoutine, func(n string) bool { return strings.EqualFold(n, rkey) }) {
				return fmt.Errorf("%w: duplicate routine %q in agent %q", core.ErrInvalidInput, r.Name, a.Name)
			}
			seenRoutine = append(seenRoutine, rkey)
			if strings.TrimSpace(r.Prompt) == "" || utf8.RuneCountInString(r.Prompt) > 10000 {
				return fmt.Errorf("%w: agents[%d].routines[%d].prompt is invalid", core.ErrInvalidInput, i, j)
			}
			if err := checkSafeText("routines.prompt", r.Prompt); err != nil {
				return err
			}
			if err := skills.CheckContent(r.Name, "", r.Prompt); err != nil {
				return fmt.Errorf("agents[%d].routines[%d]: %w", i, j, err)
			}
			if !validSchedule(strings.TrimSpace(r.Schedule)) {
				return fmt.Errorf("%w: agents[%d].routines[%d].schedule is invalid", core.ErrInvalidInput, i, j)
			}
		}
	}
	if totalRoutines > MaxRoutines {
		return fmt.Errorf("%w: manifest has more than %d routines", core.ErrInvalidInput, MaxRoutines)
	}
	return nil
}

var safeSchedule = regexp.MustCompile(`^[0-9A-Za-z*/,: -]{1,100}$`)

// validSchedule accepts cron expressions and Go durations without traversal or links.
func validSchedule(s string) bool {
	return s != "" && !strings.Contains(s, "..") && !strings.Contains(s, "://") && safeSchedule.MatchString(s)
}

func validLabel(s string) bool {
	if strings.Contains(s, "..") || strings.ContainsAny(s, `/\`) || strings.Contains(s, "://") {
		return false
	}
	return safeToken.MatchString(s)
}

// checkSafeText refuses path traversal, external links, inline scripts and
// control characters in template text.
func checkSafeText(field, text string) error {
	lower := strings.ToLower(text)
	if strings.Contains(lower, "://") || strings.Contains(lower, "file:") {
		return fmt.Errorf("%w: %s contains a link", ErrBlocked, field)
	}
	if strings.Contains(text, "..") {
		return fmt.Errorf("%w: %s contains path traversal", ErrBlocked, field)
	}
	if strings.Contains(lower, "<script") || strings.Contains(lower, "javascript:") || strings.Contains(lower, "${") {
		return fmt.Errorf("%w: %s contains a script", ErrBlocked, field)
	}
	if strings.HasPrefix(strings.TrimSpace(text), "#!") {
		return fmt.Errorf("%w: %s starts with a shebang", ErrBlocked, field)
	}
	for _, r := range text {
		if r < 0x20 && r != '\n' && r != '\r' && r != '\t' {
			return fmt.Errorf("%w: %s contains control characters", ErrBlocked, field)
		}
	}
	return nil
}

// Plan is the preview of an import: what would be created, skipped or collided.
type Plan struct {
	ManifestID string `json:"manifest_id,omitempty"`
	// Digest identifies the manifest, this plan and the provider accounts it binds. An
	// import must carry it, so it writes only what the person saw.
	Digest   string     `json:"digest"`
	Agents   []PlanItem `json:"agents"`
	Routines []PlanItem `json:"routines"`
	Skills   []PlanItem `json:"skills"`
}

// PlanItem describes one item of an import plan.
type PlanItem struct {
	Name   string `json:"name"`
	Action string `json:"action"` // create, skip (identical exists)
	Detail string `json:"detail,omitempty"`
}

// Result reports what an import wrote.
type Result struct {
	ManifestID      string   `json:"manifest_id,omitempty"`
	CreatedAgents   int      `json:"created_agents"`
	CreatedRoutines int      `json:"created_routines"`
	CreatedSkills   int      `json:"created_skills"`
	SkippedAgents   int      `json:"skipped_agents"`
	SkippedRoutines int      `json:"skipped_routines"`
	SkippedSkills   int      `json:"skipped_skills"`
	AgentIDs        []string `json:"agent_ids,omitempty"`
}

// Repository is the persistence the service needs. *store.Store implements it.
type Repository interface {
	ListAgents(ctx context.Context, ownerID string) ([]core.Agent, error)
	GetAgent(ctx context.Context, ownerID, id string) (core.Agent, error)
	ListProviderAccounts(ctx context.Context, ownerID string) ([]core.ProviderAccount, error)
	ListRoutines(ctx context.Context, ownerID string) ([]core.Routine, error)
	ListSkills(ctx context.Context, ownerID string, status core.SkillStatus, scope core.SkillScope) ([]core.Skill, error)
	InsertTemplate(ctx context.Context, ownerID string, agents []core.TemplateAgent, routines []core.Routine, skills []core.Skill) (core.InsertedTemplate, error)
}

// Config wires the template service.
type Config struct {
	Repo  Repository
	Now   func() time.Time
	NewID func(time.Time) (string, error)
	Loc   *time.Location
	Audit func(ctx context.Context, action, subject string, facts map[string]any) error
}

// Service exports, previews and imports templates.
type Service struct {
	repo  Repository
	now   func() time.Time
	newID func(time.Time) (string, error)
	loc   *time.Location
	audit func(ctx context.Context, action, subject string, facts map[string]any) error
}

// NewService validates its dependencies.
func NewService(cfg Config) (*Service, error) {
	if cfg.Repo == nil || cfg.Now == nil || cfg.NewID == nil {
		return nil, errors.New("templates service needs a repository, clock and id generator")
	}
	loc := cfg.Loc
	if loc == nil {
		loc = time.UTC
	}
	return &Service{repo: cfg.Repo, now: cfg.Now, newID: cfg.NewID, loc: loc, audit: cfg.Audit}, nil
}

// Export builds a manifest from the owner's agents (all, or the id given). It
// copies only allowlisted fields: never account ids, grants, tokens or paths.
func (s *Service) Export(ctx context.Context, ownerID, agentID string) (Manifest, error) {
	allAgents, err := s.repo.ListAgents(ctx, ownerID)
	if err != nil {
		return Manifest{}, err
	}
	agents := allAgents
	if agentID != "" {
		filtered := make([]core.Agent, 0, 1)
		for _, a := range allAgents {
			if a.ID == agentID {
				filtered = append(filtered, a)
			}
		}
		if len(filtered) == 0 {
			return Manifest{}, fmt.Errorf("%w: agent %s", core.ErrNotFound, agentID)
		}
		agents = filtered
	}
	routines, err := s.repo.ListRoutines(ctx, ownerID)
	if err != nil {
		return Manifest{}, err
	}
	bookSkills, err := s.repo.ListSkills(ctx, ownerID, "", "")
	if err != nil {
		return Manifest{}, err
	}

	m := Manifest{SchemaVersion: SchemaVersion, ID: "export", Title: "Calango template"}
	usedKeys := map[string]bool{}
	shared := map[string]string{}
	// addSkill adds the skill once per scope and content and returns its key. A name
	// already taken by another content gets a numbered ref, so no body is dropped.
	addSkill := func(sk core.Skill) string {
		identity := string(sk.Scope) + sk.ContentHash + sk.Description
		if key, ok := shared[identity]; ok {
			return key
		}
		st := SkillTemplate{Name: sk.Name, Description: sk.Description, BodyMD: sk.BodyMD}
		for n := 2; usedKeys[st.key()]; n++ {
			st.Ref = fmt.Sprintf("skill-%d", n)
		}
		key := st.Name
		if st.Ref != "" {
			key = st.Ref
		}
		usedKeys[st.key()] = true
		shared[identity] = key
		m.Skills = append(m.Skills, st)
		return key
	}
	for _, sk := range bookSkills {
		if sk.Status == core.SkillRejected || sk.Status == core.SkillExpired {
			continue
		}
		if sk.Scope == core.SkillScopeAccount {
			addSkill(sk)
		}
	}

	agentIDs := make(map[string]bool, len(agents))
	for _, a := range agents {
		agentIDs[a.ID] = true
		at := AgentTemplate{
			Name: a.Name, Role: a.Role, Instructions: a.Instructions,
			ReasoningEffort: string(a.ReasoningEffort), RunOn: string(a.RunOn),
			TokenLimitMonth: a.TokenLimitMonth, ApprovalLevel: string(a.ApprovalLevel),
		}
		for _, p := range a.Providers {
			at.Models = append(at.Models, ModelTemplate{ProviderKind: p.Kind, Model: p.Model})
		}
		for _, sk := range bookSkills {
			if sk.Scope == core.SkillScopeAgent && sk.AgentID == a.ID && sk.Status != core.SkillRejected && sk.Status != core.SkillExpired {
				at.Skills = append(at.Skills, addSkill(sk))
			}
		}
		for _, r := range routines {
			if r.AgentID != a.ID {
				continue
			}
			at.Routines = append(at.Routines, RoutineTemplate{
				Name: r.Name, Prompt: r.Prompt, TriggerKind: string(r.TriggerKind), Schedule: r.Schedule,
				RunOn: string(r.RunOn), QuietStart: r.QuietStart, QuietEnd: r.QuietEnd,
				MaxRetries: r.MaxRetries, NotifyOn: string(r.NotifyOn),
			})
		}
		m.Agents = append(m.Agents, at)
	}
	return m, nil
}

type existing struct {
	agents   []core.Agent
	routines []core.Routine
	skills   []core.Skill
}

func (s *Service) load(ctx context.Context, ownerID string) (existing, error) {
	agents, err := s.repo.ListAgents(ctx, ownerID)
	if err != nil {
		return existing{}, err
	}
	routines, err := s.repo.ListRoutines(ctx, ownerID)
	if err != nil {
		return existing{}, err
	}
	bookSkills, err := s.repo.ListSkills(ctx, ownerID, "", "")
	if err != nil {
		return existing{}, err
	}
	return existing{agents: agents, routines: routines, skills: bookSkills}, nil
}

// resolve validates the manifest and builds the domain objects without writing.
func (s *Service) resolve(ctx context.Context, ownerID string, m Manifest, ex existing) ([]core.TemplateAgent, []core.Routine, []core.Skill, Plan, error) {
	if err := m.Validate(); err != nil {
		return nil, nil, nil, Plan{}, err
	}
	accounts, err := s.repo.ListProviderAccounts(ctx, ownerID)
	if err != nil {
		return nil, nil, nil, Plan{}, err
	}
	byKind := map[string]core.ProviderAccount{}
	accountsOfKind := map[string]int{}
	for _, a := range accounts {
		accountsOfKind[a.Kind]++
		if _, ok := byKind[a.Kind]; !ok {
			byKind[a.Kind] = a
		}
	}
	now := s.now().UTC()
	plan := Plan{ManifestID: m.ID}
	var tAgents []core.TemplateAgent
	var routines []core.Routine
	var newSkills []core.Skill

	// Skills arrive inactive. Content the agent can already use is skipped.
	addSkill := func(i int, st SkillTemplate, agent *core.Agent) error {
		item := PlanItem{Name: strings.TrimSpace(st.Name), Action: "create", Detail: "inactive, for the account"}
		sk := core.Skill{
			OwnerID: ownerID, Scope: core.SkillScopeAccount,
			Name: item.Name, Description: strings.TrimSpace(st.Description), BodyMD: strings.TrimSpace(st.BodyMD),
			Source: core.SkillSourceImport, Status: core.SkillInactive, Version: 1,
			ContentHash: skills.ContentHash(st.Name, st.BodyMD), CreatedAt: now, UpdatedAt: now,
		}
		if agent != nil {
			sk.Scope, sk.AgentID = core.SkillScopeAgent, agent.ID
			item.Detail = "inactive, for agent " + agent.Name
		}
		for _, es := range append(slices.Clone(ex.skills), newSkills...) {
			if es.ContentHash == sk.ContentHash && (es.Scope == core.SkillScopeAccount || agent != nil && es.AgentID == agent.ID) {
				detail := "identical content exists"
				if es.Description != sk.Description {
					detail += "; its current description is kept"
				}
				plan.Skills = append(plan.Skills, PlanItem{Name: item.Name, Action: "skip", Detail: detail})
				return nil
			}
		}
		id, err := s.newID(now)
		if err != nil {
			return fmt.Errorf("skill id: %w", err)
		}
		sk.ID = id
		if err := sk.Validate(); err != nil {
			return fmt.Errorf("skills[%d]: %w", i, err)
		}
		newSkills = append(newSkills, sk)
		plan.Skills = append(plan.Skills, item)
		return nil
	}
	skillIndex := make(map[string]int, len(m.Skills))
	for i, st := range m.Skills {
		skillIndex[st.key()] = i
	}
	referenced := make([]bool, len(m.Skills))

	for i, at := range m.Agents {
		refs := make([]core.ProviderRef, 0, len(at.Models))
		var details []string
		described := map[string]bool{}
		for j, mod := range at.Models {
			acc, ok := byKind[mod.ProviderKind]
			if !ok {
				return nil, nil, nil, Plan{}, fmt.Errorf("%w: agents[%d].models[%d]: no account for provider kind %q", core.ErrInvalidInput, i, j, mod.ProviderKind)
			}
			if n := accountsOfKind[mod.ProviderKind]; n > 1 && !described[mod.ProviderKind] {
				described[mod.ProviderKind] = true
				details = append(details, fmt.Sprintf("uses 1 of %d %s accounts: %q", n, mod.ProviderKind, acc.Label))
			}
			refs = append(refs, core.ProviderRef{AccountID: acc.ID, Kind: acc.Kind, Label: acc.Label, Model: mod.Model})
		}
		a := core.Agent{
			OwnerID: ownerID, Name: strings.TrimSpace(at.Name), Role: at.Role, Instructions: at.Instructions,
			Providers: refs, ReasoningEffort: core.ReasoningEffort(at.ReasoningEffort),
			RunOn: core.RunOn(at.RunOn), TokenLimitMonth: at.TokenLimitMonth, ApprovalLevel: core.ApprovalLevel(at.ApprovalLevel),
		}
		a.Normalize()
		if err := a.Validate(); err != nil {
			return nil, nil, nil, Plan{}, fmt.Errorf("agents[%d]: %w", i, err)
		}
		asWritten := a
		if a.ApprovalLevel == core.ApprovalTrusted {
			a.ApprovalLevel = core.ApprovalSensitive
			details = append(details, "approval level trusted is not imported; using sensitive")
		}
		create := true
		for _, ea := range ex.agents {
			if !strings.EqualFold(ea.Name, a.Name) {
				continue
			}
			if !sameAgentConfig(ea, a) && !sameAgentConfig(ea, asWritten) {
				return nil, nil, nil, Plan{}, fmt.Errorf("%w: agent %q already exists with a different configuration or provider account", core.ErrConflict, a.Name)
			}
			create = false
			a.ID = ea.ID
			a.CreatedAt, a.UpdatedAt = ea.CreatedAt, ea.UpdatedAt
			plan.Agents = append(plan.Agents, PlanItem{Name: a.Name, Action: "skip", Detail: "identical agent exists"})
			break
		}
		if create {
			id, err := s.newID(now)
			if err != nil {
				return nil, nil, nil, Plan{}, fmt.Errorf("agent id: %w", err)
			}
			a.ID = id
			a.CreatedAt, a.UpdatedAt = now, now
			plan.Agents = append(plan.Agents, PlanItem{Name: a.Name, Action: "create", Detail: strings.Join(details, "; ")})
		}
		tAgents = append(tAgents, core.TemplateAgent{Agent: a, Create: create})

		linked := map[int]bool{}
		for _, ref := range at.Skills {
			k := skillIndex[strings.ToLower(strings.TrimSpace(ref))]
			if linked[k] {
				continue
			}
			linked[k], referenced[k] = true, true
			if err := addSkill(k, m.Skills[k], &a); err != nil {
				return nil, nil, nil, Plan{}, err
			}
		}

		for j, rt := range at.Routines {
			rf := core.Routine{
				OwnerID: ownerID, AgentID: a.ID, Name: strings.TrimSpace(rt.Name), Prompt: rt.Prompt,
				TriggerKind: core.TriggerKind(rt.TriggerKind), Schedule: rt.Schedule, RunOn: core.RunOn(rt.RunOn),
				QuietStart: rt.QuietStart, QuietEnd: rt.QuietEnd, MaxRetries: rt.MaxRetries,
				NotifyOn: core.NotifyOn(rt.NotifyOn), Paused: true,
			}
			rf.Normalize()
			rf.CreatedAt, rf.UpdatedAt = now, now
			dup := false
			for _, er := range ex.routines {
				if er.OwnerID == ownerID && er.AgentID == a.ID && strings.EqualFold(er.Name, rf.Name) {
					dup = true
					break
				}
			}
			if dup {
				plan.Routines = append(plan.Routines, PlanItem{Name: rf.Name, Action: "skip", Detail: "routine exists"})
				continue
			}
			if err := rf.Validate(s.loc); err != nil {
				return nil, nil, nil, Plan{}, fmt.Errorf("agents[%d].routines[%d]: %w", i, j, err)
			}
			next, err := rf.NextAfter(now, s.loc)
			if err != nil {
				return nil, nil, nil, Plan{}, fmt.Errorf("agents[%d].routines[%d]: %w", i, j, err)
			}
			rf.ID, err = s.newID(now)
			if err != nil {
				return nil, nil, nil, Plan{}, fmt.Errorf("routine id: %w", err)
			}
			rf.NextRunAt = next
			routines = append(routines, rf)
			plan.Routines = append(plan.Routines, PlanItem{Name: rf.Name, Action: "create", Detail: "paused"})
		}
	}
	for i, st := range m.Skills {
		if referenced[i] {
			continue
		}
		if err := addSkill(i, st, nil); err != nil {
			return nil, nil, nil, Plan{}, err
		}
	}
	if plan.Digest, err = planDigest(ownerID, m, plan, tAgents); err != nil {
		return nil, nil, nil, Plan{}, err
	}
	return tAgents, routines, newSkills, plan, nil
}

// planDigest covers everything the person confirms: the manifest, what would be written
// and the provider account bound to each model.
func planDigest(ownerID string, m Manifest, plan Plan, agents []core.TemplateAgent) (string, error) {
	accounts := make([][]string, len(agents))
	for i, ta := range agents {
		for _, p := range ta.Agent.Providers {
			accounts[i] = append(accounts[i], p.AccountID)
		}
	}
	raw, err := json.Marshal([]any{ownerID, m, plan, accounts})
	if err != nil {
		return "", fmt.Errorf("template plan digest: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func sameAgentConfig(ex, a core.Agent) bool {
	if ex.Role != a.Role || ex.Instructions != a.Instructions || ex.TokenLimitMonth != a.TokenLimitMonth ||
		ex.RunOn != a.RunOn || ex.ApprovalLevel != a.ApprovalLevel || ex.ReasoningEffort != a.ReasoningEffort {
		return false
	}
	if len(ex.Providers) != len(a.Providers) {
		return false
	}
	for i := range ex.Providers {
		if ex.Providers[i].AccountID != a.Providers[i].AccountID || ex.Providers[i].Kind != a.Providers[i].Kind || ex.Providers[i].Model != a.Providers[i].Model {
			return false
		}
	}
	return true
}

// Preview validates and resolves the manifest without writing anything.
func (s *Service) Preview(ctx context.Context, ownerID string, m Manifest) (Plan, error) {
	ex, err := s.load(ctx, ownerID)
	if err != nil {
		return Plan{}, err
	}
	_, _, _, plan, err := s.resolve(ctx, ownerID, m, ex)
	return plan, err
}

// Import validates and writes the manifest in one transaction. Everything
// arrives paused/inactive; nothing starts executing. Importing an already
// present identical agent is idempotent (skipped); a different one conflicts.
// confirmed is the digest of the preview the person confirmed; if the plan or the
// provider accounts changed since then, nothing is written.
func (s *Service) Import(ctx context.Context, ownerID string, m Manifest, confirmed string) (Result, error) {
	if confirmed == "" {
		return Result{}, fmt.Errorf("%w: import requires the digest of a preview", core.ErrInvalidInput)
	}
	ex, err := s.load(ctx, ownerID)
	if err != nil {
		return Result{}, err
	}
	tAgents, routines, newSkills, plan, err := s.resolve(ctx, ownerID, m, ex)
	if err != nil {
		return Result{}, err
	}
	if plan.Digest != confirmed {
		return Result{}, fmt.Errorf("%w: the import plan changed since the preview; preview it again", core.ErrConflict)
	}
	result := Result{ManifestID: m.ID}
	for _, ta := range tAgents {
		if ta.Create {
			result.CreatedAgents++
			result.AgentIDs = append(result.AgentIDs, ta.Agent.ID)
		} else {
			result.SkippedAgents++
		}
	}
	inserted, err := s.repo.InsertTemplate(ctx, ownerID, tAgents, routines, newSkills)
	if err != nil {
		return Result{}, err
	}
	result.CreatedRoutines = inserted.CreatedRoutines
	result.CreatedSkills = inserted.CreatedSkills
	for _, p := range plan.Routines {
		if p.Action == "skip" {
			result.SkippedRoutines++
		}
	}
	for _, p := range plan.Skills {
		if p.Action == "skip" {
			result.SkippedSkills++
		}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if s.audit != nil {
		_ = s.audit(ctx, "template.imported", "template:"+m.ID, map[string]any{
			"agents": result.CreatedAgents, "routines": result.CreatedRoutines, "skills": result.CreatedSkills,
		})
	}
	return result, nil
}
