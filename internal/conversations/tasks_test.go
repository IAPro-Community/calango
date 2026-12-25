package conversations_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"calango/internal/conversations"
	"calango/internal/core"
	"calango/internal/tasks"
)

func conversationTask(t *testing.T, e *env) (*tasks.Service, core.Task) {
	t.Helper()
	svc, err := tasks.NewService(e.st, e.clk.now, core.NewID)
	if err != nil {
		t.Fatal(err)
	}
	created, err := svc.Create(context.Background(), owner, core.Task{Title: "Synthetic task", AgentID: e.agentID}, "task-creation")
	if err != nil {
		t.Fatal(err)
	}
	return svc, created
}

func TestTaskRunPersistsReplyAndReplaysWithoutAnotherExecution(t *testing.T) {
	fp := &fakeProvider{chunks: []string{"task reply"}}
	e := newEnv(t, fp, 1000000, 0)
	svc, task := conversationTask(t, e)
	ctx := context.Background()
	msg, run, err := e.svc.SendTaskMessage(ctx, owner, task.ID, e.conv.ID, "Do the task", "task-send")
	if err != nil {
		t.Fatal(err)
	}
	finished := waitStatus(t, e, run.ID, core.RunDone)
	if finished.TaskID != task.ID || finished.Trigger != core.TriggerTask {
		t.Fatalf("task association = %+v", finished)
	}
	messages, err := e.svc.ListMessages(ctx, owner, e.conv.ID)
	if err != nil || len(messages) != 2 || messages[0].ID != msg.ID || messages[1].AuthorKind != core.AuthorAgent || messages[1].Body != "task reply" {
		t.Fatalf("task reply not persisted in its conversation: %+v, %v", messages, err)
	}
	current, err := svc.Get(ctx, owner, task.ID)
	if err != nil || current.State != core.TaskOpen || current.LatestStatus != core.RunDone {
		t.Fatalf("execution overwrote editorial state: %+v, %v", current, err)
	}
	e.svc.Wait()
	e.svc = e.newService()
	t.Cleanup(e.svc.Wait)
	if err := e.svc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	sameMsg, sameRun, err := e.svc.SendTaskMessage(ctx, owner, task.ID, e.conv.ID, "Do the task", "task-send")
	if err != nil || sameMsg.ID != msg.ID || sameRun.ID != run.ID {
		t.Fatalf("replay after service restart = %+v, %+v, %v", sameMsg, sameRun, err)
	}
	if got := fp.Prompts(); len(got) != 1 {
		t.Fatalf("replay dispatched another provider request: %+v", got)
	}
	if _, _, err := e.svc.SendMessage(ctx, owner, e.conv.ID, "ordinary message", "task-send"); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("ordinary message reused a task key: %v", err)
	}
}

func TestTaskStopRetryAndSteerRetainEveryRealRun(t *testing.T) {
	fp := &fakeProvider{head: []string{"partial "}, chunks: []string{"finished"}, release: make(chan struct{})}
	e := newEnv(t, fp, 1000000, 0)
	svc, task := conversationTask(t, e)
	ctx := context.Background()
	_, initial, err := e.svc.SendTaskMessage(ctx, owner, task.ID, e.conv.ID, "Do the task", "task-first")
	if err != nil {
		t.Fatal(err)
	}
	waitForText(t, e, initial.ID)
	if err := e.svc.Stop(ctx, owner, initial.ID); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, e, initial.ID, core.RunStopped)
	retry, err := e.svc.Retry(ctx, owner, initial.ID, "Try with more detail", "task-retry")
	if err != nil || retry.TaskID != task.ID || retry.Trigger != core.TriggerTask {
		t.Fatalf("task retry = %+v, %v", retry, err)
	}
	waitForText(t, e, retry.ID)
	continuation, err := e.svc.Steer(ctx, owner, retry.ID, "Use a short answer", "task-steer")
	if err != nil || continuation.TaskID != task.ID {
		t.Fatalf("task steer = %+v, %v", continuation, err)
	}
	waitStatus(t, e, retry.ID, core.RunStopped)
	waitStatus(t, e, continuation.ID, core.RunRunning)
	fp.Release()
	waitStatus(t, e, continuation.ID, core.RunDone)
	runs, err := svc.Runs(ctx, owner, task.ID)
	if err != nil || len(runs) != 3 {
		t.Fatalf("task execution history = %+v, %v", runs, err)
	}
	if runs[0].ID != initial.ID || runs[1].RetryOf != initial.ID || runs[2].SteerOf != retry.ID {
		t.Fatalf("task lost retry/steer lineage: %+v", runs)
	}
	for _, run := range runs {
		if run.TaskID != task.ID || run.Trigger != core.TriggerTask {
			t.Fatalf("task association lost: %+v", run)
		}
	}
	closed, err := svc.Replace(ctx, owner, task.ID, core.Task{Title: task.Title, AgentID: e.agentID, State: core.TaskDone}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Retry(ctx, owner, initial.ID, "Must not dispatch", "closed-task-retry"); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("closed task admitted another effect: %v", err)
	}
	if err := svc.Delete(ctx, owner, task.ID, closed.Revision); err != nil {
		t.Fatal(err)
	}
	_, replay, err := e.svc.SendTaskMessage(ctx, owner, task.ID, e.conv.ID, "Do the task", "task-first")
	if err != nil || replay.ID != initial.ID {
		t.Fatalf("historical replay after deletion = %+v, %v", replay, err)
	}
	if _, _, err := e.svc.SendTaskMessage(ctx, owner, task.ID, e.conv.ID, "New effect", "deleted-task-new"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("deleted task admitted a new effect: %v", err)
	}
}

func TestTaskAuditFailureCannotReachProvider(t *testing.T) {
	fp := &fakeProvider{chunks: []string{"must not be produced"}}
	e := newEnv(t, fp, 1000000, 0)
	svc, task := conversationTask(t, e)
	history, err := svc.History(context.Background(), owner, task.ID)
	if err != nil || len(history) != 1 {
		t.Fatalf("initial audit = %+v, %v", history, err)
	}
	// The ID is new to messages/runs but already used by audit_log. No ID-call
	// ordering is assumed: only the audit insert must fail in the transaction.
	duplicateAuditID := history[0].ID
	broken, err := conversations.NewService(conversations.Config{
		Repo: e.st, Gateway: e.gw, Memory: e.memory, Now: e.clk.now,
		NewID: func(time.Time) (string, error) { return duplicateAuditID, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = broken.SendTaskMessage(context.Background(), owner, task.ID, e.conv.ID, "No untracked effect", "audit-failure")
	if err == nil {
		t.Fatal("task admission succeeded with a failed audit insert")
	}
	broken.Wait()
	if got := fp.Prompts(); len(got) != 0 {
		t.Fatalf("provider ran before audited task admission: %+v", got)
	}
	if _, err := e.st.GetRunByIdempotencyKey(context.Background(), "audit-failure"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("failed admission left a run: %v", err)
	}
}

type taskFinishBoundary struct {
	conversations.Repository
	finished chan struct{}
	resume   chan struct{}
	once     sync.Once
}

func (r *taskFinishBoundary) FinishRunWithMessage(ctx context.Context, id string, status core.RunStatus, at time.Time, code string, in, out int64, message *core.Message) error {
	if err := r.Repository.FinishRunWithMessage(ctx, id, status, at, code, in, out, message); err != nil {
		return err
	}
	r.once.Do(func() {
		close(r.finished)
		<-r.resume
	})
	return nil
}

func TestTaskAcceptedSteerRemainsPendingAcrossFinishBoundary(t *testing.T) {
	fp := &fakeProvider{head: []string{"partial "}, chunks: []string{"finished"}, release: make(chan struct{})}
	e := newEnv(t, fp, 1000000, 0)
	repo := &taskFinishBoundary{Repository: e.st, finished: make(chan struct{}), resume: make(chan struct{})}
	wrapped, err := conversations.NewService(conversations.Config{
		Repo: repo, Gateway: e.gw, Memory: e.memory, Now: e.clk.now, NewID: core.NewID,
	})
	if err != nil {
		t.Fatal(err)
	}
	e.svc = wrapped
	t.Cleanup(wrapped.Wait)
	t.Cleanup(fp.Release)
	var resumeOnce sync.Once
	defer resumeOnce.Do(func() { close(repo.resume) })
	svc, task := conversationTask(t, e)
	ctx := context.Background()
	_, initial, err := wrapped.SendTaskMessage(ctx, owner, task.ID, e.conv.ID, "Preserve accepted guidance", "boundary-first")
	if err != nil {
		t.Fatal(err)
	}
	waitForText(t, e, initial.ID)
	continuation, err := wrapped.Steer(ctx, owner, initial.ID, "Use this guidance", "boundary-steer")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-repo.finished:
	case <-time.After(5 * time.Second):
		t.Fatal("old run did not reach the controlled finish boundary")
	}
	if _, err := svc.Replace(ctx, owner, task.ID, core.Task{Title: task.Title, AgentID: e.agentID, State: core.TaskDone}, 1); !errors.Is(err, core.ErrConflict) {
		t.Errorf("task became idle before accepted continuation was durable: %v", err)
	}
	resumeOnce.Do(func() { close(repo.resume) })
	fp.Release()
	wrapped.Wait()
	stored, err := e.st.GetRun(ctx, continuation.ID)
	if err != nil || stored.TaskID != task.ID || stored.Status != core.RunDone {
		t.Fatalf("accepted continuation disappeared or failed: %+v, %v", stored, err)
	}
}
