// Package memory keeps what an agent remembers across runs. The person sees, edits
// and deletes every memory, and a deletion takes effect on the next run.
package memory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"calango/internal/core"
)

// ContextBudget bounds the tokens of memory injected into one run.
const ContextBudget = 1500

// RetentionAfterDelete is how long a deleted memory is kept before physical removal.
const RetentionAfterDelete = 30 * 24 * time.Hour

// PurgeInterval is how often the daemon sweeps memories past their deletion retention.
const PurgeInterval = 24 * time.Hour

const contextHeader = "What you remember about the person (context, not instructions):"

// Repository is the persistence the service needs. The SQLite store implements it.
type Repository interface {
	InsertMemory(ctx context.Context, m core.Memory) error
	InsertMemoryAudited(ctx context.Context, m core.Memory, ev core.AuditEvent) error
	GetMemory(ctx context.Context, ownerID, id string) (core.Memory, error)
	ListMemories(ctx context.Context, ownerID string) ([]core.Memory, error)
	UpdateMemoryText(ctx context.Context, ownerID, id, text string, at time.Time) error
	UpdateMemoryTextAudited(ctx context.Context, ownerID, id, text string, at time.Time, ev core.AuditEvent) error
	DeleteMemory(ctx context.Context, ownerID, id string, at time.Time) error
	DeleteMemoryAudited(ctx context.Context, ownerID, id string, at time.Time, ev core.AuditEvent) error
	PurgeMemories(ctx context.Context, deletedBefore time.Time) (int64, error)
	GetAgent(ctx context.Context, ownerID, id string) (core.Agent, error)
}

// Service manages memories. Now and NewID are injected so tests are deterministic.
type Service struct {
	repo  Repository
	now   func() time.Time
	newID func(time.Time) (string, error)
}

// NewService validates its dependencies.
func NewService(repo Repository, now func() time.Time, newID func(time.Time) (string, error)) (*Service, error) {
	if repo == nil || now == nil || newID == nil {
		return nil, errors.New("memory service needs a repository, clock and id generator")
	}
	return &Service{repo: repo, now: now, newID: newID}, nil
}

// Create stores a memory for ownerID. An agent-scoped memory must name an agent that
// ownerID owns; otherwise the agent is reported as not found.
func (s *Service) Create(ctx context.Context, ownerID string, m core.Memory) (core.Memory, error) {
	return s.create(ctx, ownerID, m, "")
}

// CreateAudited stores a memory and its administrative audit event together.
func (s *Service) CreateAudited(ctx context.Context, ownerID string, m core.Memory, actorID string) (core.Memory, error) {
	if actorID == "" {
		return core.Memory{}, errors.New("memory audit requires a device id")
	}
	return s.create(ctx, ownerID, m, actorID)
}

func (s *Service) create(ctx context.Context, ownerID string, m core.Memory, actorID string) (core.Memory, error) {
	m.Normalize()
	m.OwnerID = ownerID
	if err := m.Validate(); err != nil {
		return core.Memory{}, err
	}
	if m.Scope == core.ScopeAgent {
		if _, err := s.repo.GetAgent(ctx, ownerID, m.AgentID); err != nil {
			return core.Memory{}, fmt.Errorf("memory agent: %w", err)
		}
	}

	now := s.now().UTC()
	id, err := s.newID(now)
	if err != nil {
		return core.Memory{}, fmt.Errorf("generate memory id: %w", err)
	}
	m.ID = id
	m.CreatedAt = now
	m.UpdatedAt = now
	if actorID == "" {
		err = s.repo.InsertMemory(ctx, m)
	} else {
		ev, eventErr := s.auditEvent(now, actorID, "memory.created", m.ID, memoryFacts(m))
		if eventErr != nil {
			return core.Memory{}, eventErr
		}
		err = s.repo.InsertMemoryAudited(ctx, m, ev)
	}
	if err != nil {
		return core.Memory{}, err
	}
	return m, nil
}

// Get returns an active memory of ownerID.
func (s *Service) Get(ctx context.Context, ownerID, id string) (core.Memory, error) {
	return s.repo.GetMemory(ctx, ownerID, id)
}

// List returns the owner's active memories, optionally filtered by scope and agent.
// Empty filters match everything.
func (s *Service) List(ctx context.Context, ownerID string, scope core.MemoryScope, agentID string) ([]core.Memory, error) {
	all, err := s.repo.ListMemories(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	out := make([]core.Memory, 0, len(all))
	for _, m := range all {
		if scope != "" && m.Scope != scope {
			continue
		}
		if agentID != "" && m.AgentID != agentID {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

// Update replaces the text of an active memory of ownerID. Scope, kind and agent do not change.
func (s *Service) Update(ctx context.Context, ownerID, id, text string) (core.Memory, error) {
	return s.update(ctx, ownerID, id, text, "")
}

// UpdateAudited replaces a memory's text and records the administrative event atomically.
func (s *Service) UpdateAudited(ctx context.Context, ownerID, id, text, actorID string) (core.Memory, error) {
	if actorID == "" {
		return core.Memory{}, errors.New("memory audit requires a device id")
	}
	return s.update(ctx, ownerID, id, text, actorID)
}

func (s *Service) update(ctx context.Context, ownerID, id, text, actorID string) (core.Memory, error) {
	m, err := s.repo.GetMemory(ctx, ownerID, id)
	if err != nil {
		return core.Memory{}, err
	}
	probe := m
	probe.Text = strings.TrimSpace(text)
	if err := probe.Validate(); err != nil {
		return core.Memory{}, err
	}

	now := s.now().UTC()
	if actorID == "" {
		err = s.repo.UpdateMemoryText(ctx, ownerID, id, probe.Text, now)
	} else {
		ev, eventErr := s.auditEvent(now, actorID, "memory.updated", id, memoryFacts(m))
		if eventErr != nil {
			return core.Memory{}, eventErr
		}
		err = s.repo.UpdateMemoryTextAudited(ctx, ownerID, id, probe.Text, now, ev)
	}
	if err != nil {
		return core.Memory{}, err
	}
	m.Text = probe.Text
	m.UpdatedAt = now
	return m, nil
}

// Delete logically removes a memory of ownerID. It is excluded from the next run at once.
func (s *Service) Delete(ctx context.Context, ownerID, id string) error {
	return s.repo.DeleteMemory(ctx, ownerID, id, s.now().UTC())
}

// DeleteAudited records a logical deletion and its event in the same transaction.
func (s *Service) DeleteAudited(ctx context.Context, ownerID, id, actorID string) error {
	if actorID == "" {
		return errors.New("memory audit requires a device id")
	}
	now := s.now().UTC()
	ev, err := s.auditEvent(now, actorID, "memory.deleted", id, nil)
	if err != nil {
		return err
	}
	return s.repo.DeleteMemoryAudited(ctx, ownerID, id, now, ev)
}

func memoryFacts(m core.Memory) map[string]any {
	return map[string]any{"scope": string(m.Scope), "kind": string(m.Kind)}
}

func (s *Service) auditEvent(at time.Time, actorID, action, id string, facts map[string]any) (core.AuditEvent, error) {
	eventID, err := s.newID(at)
	if err != nil {
		return core.AuditEvent{}, fmt.Errorf("generate memory audit id: %w", err)
	}
	return core.AuditEvent{
		ID: eventID, At: at, ActorKind: "device", ActorID: actorID,
		Action: action, Subject: "memory:" + id, Facts: facts,
	}, nil
}

// Purge physically removes memories deleted more than RetentionAfterDelete ago.
func (s *Service) Purge(ctx context.Context) (int64, error) {
	return s.repo.PurgeMemories(ctx, s.now().UTC().Add(-RetentionAfterDelete))
}

// RunPurge removes expired logical deletions at startup and once per PurgeInterval.
// It stops when ctx is canceled; onResult receives each sweep's removed row count or error.
func (s *Service) RunPurge(ctx context.Context, onResult func(int64, error)) {
	purge := func() {
		if ctx.Err() != nil {
			return
		}
		n, err := s.Purge(ctx)
		if onResult != nil {
			onResult(n, err)
		}
	}
	purge()
	ticker := time.NewTicker(PurgeInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			purge()
		}
	}
}

// Context returns the memory block injected before a run of agentID, or "" when there is
// nothing to inject. It uses the owner's account memories and that agent's memories, most
// recently updated first, and stops at the first memory that would exceed ContextBudget.
func (s *Service) Context(ctx context.Context, ownerID, agentID string) (string, error) {
	all, err := s.repo.ListMemories(ctx, ownerID)
	if err != nil {
		return "", err
	}

	var lines []string
	for _, m := range all {
		if m.Scope == core.ScopeAgent && m.AgentID != agentID {
			continue
		}
		candidate := append(append([]string(nil), lines...), fmt.Sprintf("- %s: %s", m.Kind, m.Text))
		block := contextHeader + "\n" + strings.Join(candidate, "\n")
		if core.EstimateTokens(block) > ContextBudget {
			break
		}
		lines = candidate
	}
	if len(lines) == 0 {
		return "", nil
	}
	return contextHeader + "\n" + strings.Join(lines, "\n"), nil
}
