package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"calango/internal/core"
	"calango/internal/tasks"
)

var taskProofTime = time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)

func taskID(t *testing.T) string {
	t.Helper()
	id, err := core.NewID(taskProofTime)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func taskService(t *testing.T, st *Store) *tasks.Service {
	t.Helper()
	svc, err := tasks.NewService(st, func() time.Time { return taskProofTime }, core.NewID)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func taskDatabase(t *testing.T) (*Store, *tasks.Service) {
	t.Helper()
	st, err := Open(context.Background(), filepath.Join(t.TempDir(), "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st, taskService(t, st)
}

func taskActor(t *testing.T, st *Store, owner string) (core.Agent, core.Conversation) {
	t.Helper()
	a := core.Agent{
		ID: taskID(t), OwnerID: owner, Name: "Task proof", RunOn: "pc", ApprovalLevel: "sensitive",
		TokenLimitMonth: 1000, CreatedAt: taskProofTime, UpdatedAt: taskProofTime,
	}
	if err := st.InsertAgent(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	c := core.Conversation{ID: taskID(t), Kind: core.ConversationDM, CreatedAt: taskProofTime}
	if err := st.InsertConversation(context.Background(), c, a.ID); err != nil {
		t.Fatal(err)
	}
	return a, c
}

func taskRun(t *testing.T, task string, a core.Agent, c core.Conversation) (core.Message, core.Run, core.AuditEvent) {
	t.Helper()
	msg := core.Message{
		ID: taskID(t), ConversationID: c.ID, AuthorKind: core.AuthorPerson,
		AuthorID: a.OwnerID, Body: "Synthetic task request", CreatedAt: taskProofTime,
	}
	run := core.Run{
		ID: taskID(t), AgentID: a.ID, ConversationID: c.ID, SourceMessageID: msg.ID,
		IdempotencyKey: taskID(t), Trigger: core.TriggerTask, TaskID: task, Status: core.RunQueued,
	}
	return msg, run, core.AuditEvent{ID: taskID(t), At: taskProofTime}
}

func TestTaskSurvivesReopenAndCreationReplay(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "node.db")
	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	svc := taskService(t, st)
	created, err := svc.Create(ctx, "owner-a", core.Task{Title: "Keep after restart", Description: "private-task-text"}, "create-task")
	if err != nil {
		_ = st.Close()
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	svc = taskService(t, st)
	replayed, err := svc.Create(ctx, "owner-a", core.Task{Title: "Keep after restart", Description: "private-task-text"}, "create-task")
	if err != nil || replayed.ID != created.ID || replayed.Revision != 1 {
		t.Fatalf("replay after reopen = %+v, %v", replayed, err)
	}
	if _, err := svc.Get(ctx, "owner-b", created.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("foreign owner read = %v", err)
	}
	other, err := svc.Create(ctx, "owner-b", core.Task{Title: "Independent key scope"}, "create-task")
	if err != nil || other.ID == created.ID {
		t.Fatalf("owner-scoped key = %+v, %v", other, err)
	}
	history, err := svc.History(ctx, "owner-a", created.ID)
	if err != nil || len(history) != 1 || history[0].Action != "task.created" || history[0].ActorID != "owner-a" {
		t.Fatalf("creation history = %+v, %v", history, err)
	}
	for _, event := range history {
		for _, fact := range event.Facts {
			if text, ok := fact.(string); ok && strings.Contains(text, "private-task-text") {
				t.Fatal("free-form task description entered the audit log")
			}
		}
	}
}

func TestTaskConcurrentCreationAndRevision(t *testing.T) {
	_, svc := taskDatabase(t)
	ctx := context.Background()
	start := make(chan struct{})
	results := make(chan core.Task, 2)
	errorsOut := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			got, err := svc.Create(ctx, "owner-a", core.Task{Title: "One task"}, "concurrent")
			results <- got
			errorsOut <- err
		}()
	}
	close(start)
	wg.Wait()
	first, second := <-results, <-results
	if err := <-errorsOut; err != nil {
		t.Fatal(err)
	}
	if err := <-errorsOut; err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("concurrent creation produced two identities: %s, %s", first.ID, second.ID)
	}
	start = make(chan struct{})
	for _, title := range []string{"Edit A", "Edit B"} {
		wg.Add(1)
		go func(title string) {
			defer wg.Done()
			<-start
			_, err := svc.Replace(ctx, "owner-a", first.ID, core.Task{Title: title, State: core.TaskOpen}, 1)
			errorsOut <- err
		}(title)
	}
	close(start)
	wg.Wait()
	accepted, conflicts := 0, 0
	for range 2 {
		err := <-errorsOut
		switch {
		case err == nil:
			accepted++
		case errors.Is(err, core.ErrConflict):
			conflicts++
		default:
			t.Fatalf("revision race = %v", err)
		}
	}
	if accepted != 1 || conflicts != 1 {
		t.Fatalf("revision race accepted=%d conflicts=%d", accepted, conflicts)
	}
	current, err := svc.Get(ctx, "owner-a", first.ID)
	if err != nil || current.Revision != 2 || (current.Title != "Edit A" && current.Title != "Edit B") {
		t.Fatalf("revision winner = %+v, %v", current, err)
	}
	history, err := svc.History(ctx, "owner-a", first.ID)
	if err != nil || len(history) != 2 || history[1].Facts["revision"] != "2" {
		t.Fatalf("atomic revision history = %+v, %v", history, err)
	}
}

func TestTaskAuditFailureRollsBackMutationAndAdmission(t *testing.T) {
	st, svc := taskDatabase(t)
	ctx := context.Background()
	a, c := taskActor(t, st, "owner-a")
	created, err := svc.Create(ctx, a.OwnerID, core.Task{Title: "Original", AgentID: a.ID}, "task")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`CREATE TRIGGER fail_task_mutation BEFORE INSERT ON audit_log
		WHEN NEW.action IN ('task.updated', 'task.run_admitted') BEGIN SELECT RAISE(ABORT, 'fixture audit unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Replace(ctx, a.OwnerID, created.ID, core.Task{Title: "Lost edit", AgentID: a.ID, State: core.TaskDone}, 1); err == nil {
		t.Fatal("task update succeeded without its audit record")
	}
	current, err := svc.Get(ctx, a.OwnerID, created.ID)
	if err != nil || current.Title != "Original" || current.Revision != 1 || current.State != core.TaskOpen {
		t.Fatalf("failed audit changed task: %+v, %v", current, err)
	}
	msg, run, audit := taskRun(t, created.ID, a, c)
	if err := st.AdmitTaskRun(ctx, &msg, run, audit); err == nil {
		t.Fatal("run was admitted without its task audit")
	}
	if _, err := st.GetMessage(ctx, msg.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("rolled-back message = %v", err)
	}
	if _, err := st.GetRunByIdempotencyKey(ctx, run.IdempotencyKey); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("rolled-back run = %v", err)
	}
	history, err := svc.History(ctx, a.OwnerID, created.ID)
	if err != nil || len(history) != 1 {
		t.Fatalf("failed mutations entered history: %+v, %v", history, err)
	}
}

func TestTaskAdmissionOwnershipAndRealRunState(t *testing.T) {
	st, svc := taskDatabase(t)
	ctx := context.Background()
	a, c := taskActor(t, st, "owner-a")
	other, otherConversation := taskActor(t, st, "owner-b")
	created, err := svc.Create(ctx, a.OwnerID, core.Task{Title: "Actual execution", AgentID: a.ID}, "task")
	if err != nil {
		t.Fatal(err)
	}
	foreignMsg, foreignRun, foreignAudit := taskRun(t, created.ID, other, otherConversation)
	if err := st.AdmitTaskRun(ctx, &foreignMsg, foreignRun, foreignAudit); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("cross-owner run admitted: %v", err)
	}
	msg, run, audit := taskRun(t, created.ID, a, c)
	wrongConversation := run
	wrongConversation.ConversationID = otherConversation.ID
	if err := st.AdmitTaskRun(ctx, &msg, wrongConversation, audit); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("foreign conversation admitted: %v", err)
	}
	if err := st.AdmitRun(ctx, &msg, run); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("task bypassed audited admission: %v", err)
	}
	if err := st.AdmitTaskRun(ctx, &msg, run, audit); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Replace(ctx, a.OwnerID, created.ID, core.Task{Title: created.Title, AgentID: a.ID, State: core.TaskDone}, 1); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("closed task with queued work: %v", err)
	}
	if err := svc.Delete(ctx, a.OwnerID, created.ID, 1); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("deleted task with queued work: %v", err)
	}
	claimed, err := st.ClaimRun(ctx, run.ID, taskProofTime)
	if err != nil || !claimed {
		t.Fatalf("claim task run = %t, %v", claimed, err)
	}
	moved, err := st.SetRunStatus(ctx, run.ID, core.RunRunning, core.RunWaitingApproval)
	if err != nil || !moved {
		t.Fatalf("approval state = %t, %v", moved, err)
	}
	current, err := svc.Get(ctx, a.OwnerID, created.ID)
	if err != nil || current.State != core.TaskOpen || current.LatestRunID != run.ID || current.LatestStatus != core.RunWaitingApproval {
		t.Fatalf("task did not reflect real approval wait: %+v, %v", current, err)
	}
	if err := svc.Delete(ctx, a.OwnerID, created.ID, 1); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("deleted task waiting for approval: %v", err)
	}
	if err := st.FinishRun(ctx, run.ID, core.RunDone, taskProofTime, "", 1, 1); err != nil {
		t.Fatal(err)
	}
	current, err = svc.Get(ctx, a.OwnerID, created.ID)
	if err != nil || current.State != core.TaskOpen || current.LatestStatus != core.RunDone {
		t.Fatalf("one successful run completed editorial work: %+v, %v", current, err)
	}
	if _, err := svc.Create(ctx, other.OwnerID, core.Task{Title: "Stolen source", SourceRunID: run.ID}, "foreign-source"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("foreign source accepted: %v", err)
	}
	referenced, err := svc.Create(ctx, a.OwnerID, core.Task{Title: "User records a reference", SourceRunID: run.ID}, "owned-source")
	if err != nil || referenced.Origin != core.TaskOriginRunReference || referenced.SourceAgentID != a.ID {
		t.Fatalf("source provenance = %+v, %v", referenced, err)
	}
	if err := svc.Delete(ctx, a.OwnerID, created.ID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(ctx, a.OwnerID, created.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("deleted task still live: %v", err)
	}
	runs, err := svc.Runs(ctx, a.OwnerID, created.ID)
	if err != nil || len(runs) != 1 || runs[0].ID != run.ID || runs[0].TaskID != created.ID {
		t.Fatalf("deletion lost execution history: %+v, %v", runs, err)
	}
	if _, err := svc.Create(ctx, a.OwnerID, core.Task{Title: "Revive"}, "task"); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("creation replay revived deleted task: %v", err)
	}
	if _, err := svc.History(ctx, other.OwnerID, created.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("foreign audit history = %v", err)
	}
}

func TestTaskDeletionAndAdmissionShareOneWriteBoundary(t *testing.T) {
	st, svc := taskDatabase(t)
	ctx := context.Background()
	a, c := taskActor(t, st, "owner-a")
	task, err := svc.Create(ctx, a.OwnerID, core.Task{Title: "Race without orphan", AgentID: a.ID}, "race")
	if err != nil {
		t.Fatal(err)
	}
	msg, run, audit := taskRun(t, task.ID, a, c)
	start := make(chan struct{})
	admitted, deleted := make(chan error, 1), make(chan error, 1)
	go func() { <-start; admitted <- st.AdmitTaskRun(ctx, &msg, run, audit) }()
	go func() { <-start; deleted <- svc.Delete(ctx, a.OwnerID, task.ID, 1) }()
	close(start)
	admitErr, deleteErr := <-admitted, <-deleted
	switch {
	case admitErr == nil && errors.Is(deleteErr, core.ErrConflict):
		current, err := svc.Get(ctx, a.OwnerID, task.ID)
		if err != nil || current.LatestRunID != run.ID || current.LatestStatus != core.RunQueued {
			t.Fatalf("admission winner = %+v, %v", current, err)
		}
	case deleteErr == nil && errors.Is(admitErr, core.ErrNotFound):
		if _, err := st.GetRunByIdempotencyKey(ctx, run.IdempotencyKey); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("deletion winner left an admitted run: %v", err)
		}
		if _, err := st.GetMessage(ctx, msg.ID); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("deletion winner left a source message: %v", err)
		}
	default:
		t.Fatalf("admission=%v deletion=%v; want exactly one consistent winner", admitErr, deleteErr)
	}
}

func TestTaskSteerAuditFailurePreservesPredecessor(t *testing.T) {
	for _, active := range []bool{false, true} {
		name := "queued"
		if active {
			name = "running"
		}
		t.Run(name, func(t *testing.T) {
			st, svc := taskDatabase(t)
			ctx := context.Background()
			a, c := taskActor(t, st, "owner-a")
			task, err := svc.Create(ctx, a.OwnerID, core.Task{Title: "Atomic guidance", AgentID: a.ID}, "task")
			if err != nil {
				t.Fatal(err)
			}
			msg, old, audit := taskRun(t, task.ID, a, c)
			if err := st.AdmitTaskRun(ctx, &msg, old, audit); err != nil {
				t.Fatal(err)
			}
			want := core.RunQueued
			if active {
				if claimed, err := st.ClaimRun(ctx, old.ID, taskProofTime); err != nil || !claimed {
					t.Fatalf("claim = %t, %v", claimed, err)
				}
				want = core.RunRunning
			}
			if _, err := st.db.Exec(`CREATE TRIGGER fail_steer_audit BEFORE INSERT ON audit_log
				WHEN NEW.action = 'task.run_admitted' BEGIN SELECT RAISE(ABORT, 'fixture audit unavailable'); END`); err != nil {
				t.Fatal(err)
			}
			next := old
			next.ID, next.IdempotencyKey, next.SteerOf = taskID(t), taskID(t), old.ID
			nextAudit := core.AuditEvent{ID: taskID(t), At: taskProofTime}
			if err := st.AdmitSteeredRun(ctx, next, &nextAudit, taskProofTime); err == nil {
				t.Fatal("continuation succeeded without its audit")
			}
			current, err := st.GetRun(ctx, old.ID)
			if err != nil || current.Status != want {
				t.Fatalf("failed continuation changed predecessor: %+v, %v", current, err)
			}
			if _, err := st.GetRun(ctx, next.ID); !errors.Is(err, core.ErrNotFound) {
				t.Fatalf("failed continuation persisted: %v", err)
			}
		})
	}
}

func TestTaskInterruptedAncestorBlocksQueuedSteerDescendants(t *testing.T) {
	st, svc := taskDatabase(t)
	ctx := context.Background()
	a, c := taskActor(t, st, "owner-a")
	task, err := svc.Create(ctx, a.OwnerID, core.Task{Title: "Uncertain predecessor", AgentID: a.ID}, "task")
	if err != nil {
		t.Fatal(err)
	}
	msg, first, audit := taskRun(t, task.ID, a, c)
	if err := st.AdmitTaskRun(ctx, &msg, first, audit); err != nil {
		t.Fatal(err)
	}
	if claimed, err := st.ClaimRun(ctx, first.ID, taskProofTime); err != nil || !claimed {
		t.Fatalf("claim = %t, %v", claimed, err)
	}
	second := first
	second.ID, second.IdempotencyKey, second.SteerOf = taskID(t), taskID(t), first.ID
	secondAudit := core.AuditEvent{ID: taskID(t), At: taskProofTime}
	if err := st.AdmitSteeredRun(ctx, second, &secondAudit, taskProofTime); err != nil {
		t.Fatal(err)
	}
	third := second
	third.ID, third.IdempotencyKey, third.SteerOf = taskID(t), taskID(t), second.ID
	thirdAudit := core.AuditEvent{ID: taskID(t), At: taskProofTime}
	if err := st.AdmitSteeredRun(ctx, third, &thirdAudit, taskProofTime); err != nil {
		t.Fatal(err)
	}
	if n, err := st.InterruptRunningRuns(ctx, taskProofTime); err != nil || n != 2 {
		t.Fatalf("recovered records=%d, %v; want interrupted ancestor and queued descendant", n, err)
	}
	for _, id := range []string{first.ID, third.ID} {
		run, err := st.GetRun(ctx, id)
		if err != nil || run.Status != core.RunFailed || run.ErrorCode != core.ErrCodeInterrupted {
			t.Fatalf("uncertain steer chain may dispatch: %+v, %v", run, err)
		}
	}
	middle, err := st.GetRun(ctx, second.ID)
	if err != nil || middle.Status != core.RunStopped {
		t.Fatalf("queued superseded guidance = %+v, %v", middle, err)
	}
	queued, err := st.ConversationsWithQueuedRuns(ctx)
	if err != nil || len(queued) != 0 {
		t.Fatalf("startup left uncertain work dispatchable: %v, %v", queued, err)
	}
}
