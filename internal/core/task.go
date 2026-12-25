package core

import (
	"fmt"
	"strings"
	"time"
)

// TaskState is editorial: a successful run never completes the whole task.
type TaskState string

const (
	TaskOpen      TaskState = "open"
	TaskDone      TaskState = "done"
	TaskCancelled TaskState = "cancelled"

	TaskOriginManual       = "manual"
	TaskOriginRunReference = "run_reference"
	MaxTaskTitleBytes      = 200
)

// Task is owned work spanning zero or more real agent executions. A run reference
// records provenance, not proof that user-supplied text was authored by an agent.
type Task struct {
	ID            string
	OwnerID       string
	Title         string
	Description   string
	AgentID       string
	Origin        string
	SourceRunID   string
	State         TaskState
	Revision      int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
	DeletedAt     *time.Time
	SourceAgentID string
	LatestRunID   string
	LatestStatus  RunStatus
}

func (t *Task) Normalize() {
	t.Title = strings.TrimSpace(t.Title)
}

func (t Task) Validate() error {
	if t.OwnerID == "" || strings.TrimSpace(t.Title) == "" || len(t.Title) > MaxTaskTitleBytes {
		return fmt.Errorf("%w: task needs an owner and a title of at most %d bytes", ErrInvalidInput, MaxTaskTitleBytes)
	}
	if len(t.Description) > MaxMessageBytes {
		return fmt.Errorf("%w: task description exceeds %d bytes", ErrInvalidInput, MaxMessageBytes)
	}
	if t.State != TaskOpen && t.State != TaskDone && t.State != TaskCancelled {
		return fmt.Errorf("%w: task state must be open, done or cancelled", ErrInvalidInput)
	}
	if (t.Origin == TaskOriginManual && t.SourceRunID == "") || (t.Origin == TaskOriginRunReference && t.SourceRunID != "") {
		return nil
	}
	return fmt.Errorf("%w: task origin must agree with its source run", ErrInvalidInput)
}
