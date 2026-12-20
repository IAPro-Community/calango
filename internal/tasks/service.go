// Package tasks manages owner-scoped work without introducing an execution engine.
package tasks

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"calango/internal/core"
)

// Repository commits each mutation and its audit record atomically.
type Repository interface {
	GetTaskByKey(context.Context, string, string) (core.Task, error)
	InsertTask(context.Context, core.Task, string, core.AuditEvent) (core.Task, error)
	GetTask(context.Context, string, string) (core.Task, error)
	ListTasks(context.Context, string) ([]core.Task, error)
	ReplaceTask(context.Context, core.Task, int64, core.AuditEvent) (core.Task, error)
	DeleteTask(context.Context, string, string, int64, core.AuditEvent) error
	ListTaskRuns(context.Context, string, string) ([]core.Run, error)
	TaskHistory(context.Context, string, string) ([]core.AuditEvent, error)
}

type Service struct {
	repo  Repository
	now   func() time.Time
	newID func(time.Time) (string, error)
}

func NewService(repo Repository, now func() time.Time, newID func(time.Time) (string, error)) (*Service, error) {
	if repo == nil || now == nil || newID == nil {
		return nil, errors.New("tasks service needs a repository, clock and id generator")
	}
	return &Service{repo: repo, now: now, newID: newID}, nil
}

// Create returns the existing task for a repeated owner-scoped creation key.
// A deleted task consumes its original key permanently; replay cannot revive it.
func (s *Service) Create(ctx context.Context, ownerID string, in core.Task, key string) (core.Task, error) {
	if strings.TrimSpace(key) == "" || len(key) > 200 {
		return core.Task{}, fmt.Errorf("%w: task creation needs an Idempotency-Key of at most 200 bytes", core.ErrInvalidInput)
	}
	in.OwnerID, in.State, in.Origin = ownerID, core.TaskOpen, core.TaskOriginManual
	if in.SourceRunID != "" {
		in.Origin = core.TaskOriginRunReference
	}
	in.Normalize()
	if err := in.Validate(); err != nil {
		return core.Task{}, err
	}
	previous, err := s.repo.GetTaskByKey(ctx, ownerID, key)
	if err == nil {
		if previous.DeletedAt != nil {
			return core.Task{}, fmt.Errorf("%w: creation key belongs to a deleted task", core.ErrConflict)
		}
		return previous, nil
	}
	if !errors.Is(err, core.ErrNotFound) {
		return core.Task{}, err
	}
	now := s.now().UTC()
	in.ID, err = s.newID(now)
	if err != nil {
		return core.Task{}, fmt.Errorf("generate task id: %w", err)
	}
	in.CreatedAt, in.UpdatedAt, in.Revision = now, now, 1
	in.DeletedAt = nil
	ev, err := s.audit(in, "task.created")
	if err != nil {
		return core.Task{}, err
	}
	return s.repo.InsertTask(ctx, in, key, ev)
}

func (s *Service) Get(ctx context.Context, ownerID, id string) (core.Task, error) {
	return s.repo.GetTask(ctx, ownerID, id)
}

func (s *Service) List(ctx context.Context, ownerID string) ([]core.Task, error) {
	return s.repo.ListTasks(ctx, ownerID)
}

// Replace changes editable fields with an expected revision. Closing a task or
// changing its assignee while any run is active is refused by the repository.
func (s *Service) Replace(ctx context.Context, ownerID, id string, in core.Task, expected int64) (core.Task, error) {
	if expected < 1 || expected == math.MaxInt64 {
		return core.Task{}, fmt.Errorf("%w: invalid task revision", core.ErrInvalidInput)
	}
	current, err := s.repo.GetTask(ctx, ownerID, id)
	if err != nil {
		return core.Task{}, err
	}
	if current.Revision != expected {
		return core.Task{}, fmt.Errorf("%w: task revision changed", core.ErrConflict)
	}
	current.Title, current.Description, current.AgentID, current.State = in.Title, in.Description, in.AgentID, in.State
	current.Normalize()
	if err := current.Validate(); err != nil {
		return core.Task{}, err
	}
	current.Revision, current.UpdatedAt = expected+1, s.now().UTC()
	ev, err := s.audit(current, "task.updated")
	if err != nil {
		return core.Task{}, err
	}
	return s.repo.ReplaceTask(ctx, current, expected, ev)
}

// Delete is a tombstone, not deletion of run or audit history. Active runs must
// first be stopped through the existing conversations cancellation path.
func (s *Service) Delete(ctx context.Context, ownerID, id string, expected int64) error {
	if expected < 1 || expected == math.MaxInt64 {
		return fmt.Errorf("%w: invalid task revision", core.ErrInvalidInput)
	}
	t := core.Task{ID: id, OwnerID: ownerID, Revision: expected + 1, UpdatedAt: s.now().UTC()}
	ev, err := s.audit(t, "task.deleted")
	if err != nil {
		return err
	}
	return s.repo.DeleteTask(ctx, ownerID, id, expected, ev)
}

func (s *Service) Runs(ctx context.Context, ownerID, id string) ([]core.Run, error) {
	return s.repo.ListTaskRuns(ctx, ownerID, id)
}

func (s *Service) History(ctx context.Context, ownerID, id string) ([]core.AuditEvent, error) {
	return s.repo.TaskHistory(ctx, ownerID, id)
}

func (s *Service) audit(t core.Task, action string) (core.AuditEvent, error) {
	id, err := s.newID(t.UpdatedAt)
	if err != nil {
		return core.AuditEvent{}, fmt.Errorf("generate task audit id: %w", err)
	}
	return core.AuditEvent{
		ID: id, At: t.UpdatedAt, ActorKind: core.AuthorPerson, ActorID: t.OwnerID,
		Action: action, Subject: "task:" + t.ID,
		Facts: map[string]any{"revision": strconv.FormatInt(t.Revision, 10), "state": t.State, "agent_id": t.AgentID, "origin": t.Origin, "source_run_id": t.SourceRunID},
	}, nil
}
