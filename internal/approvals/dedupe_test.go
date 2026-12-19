package approvals_test

import (
	"context"
	"sync"
	"testing"

	"calango/internal/core"
)

// secondRun admits another running run for the same agent, so a test can prove that
// dedupe is scoped to one run.
func secondRun(t *testing.T, e *env, key string) string {
	t.Helper()
	ctx := context.Background()
	convID, err := core.NewID(e.clk.t)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.InsertConversation(ctx, core.Conversation{ID: convID, Kind: "dm", CreatedAt: e.clk.t}, e.agentID); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}
	runID, err := core.NewID(e.clk.t)
	if err != nil {
		t.Fatal(err)
	}
	started := e.clk.t
	if err := e.st.AdmitRun(ctx, nil, core.Run{
		ID: runID, AgentID: e.agentID, ConversationID: convID, IdempotencyKey: key,
		Trigger: "message", Status: core.RunStatus("running"), StartedAt: &started,
	}); err != nil {
		t.Fatalf("admit run: %v", err)
	}
	return runID
}

func TestRepeatedIntentInOneRunReusesTheApproval(t *testing.T) {
	e := newEnv(t)
	first := e.request(email())
	second := e.request(email())
	if first.ID != second.ID {
		t.Fatalf("second request created %s; want the existing %s", second.ID, first.ID)
	}
	if first.Seq != second.Seq {
		t.Fatalf("seq changed from %d to %d", first.Seq, second.Seq)
	}
	list, err := e.svc.List(context.Background(), owner, "")
	if err != nil || len(list) != 1 {
		t.Fatalf("approvals = %d, %v; want one", len(list), err)
	}
	if n := e.count("approval.requested"); n != 1 {
		t.Fatalf("approval.requested = %d, want 1", n)
	}
}

func TestDifferentIntentRunsNormally(t *testing.T) {
	e := newEnv(t)
	first := e.request(email())
	other := core.Action{Kind: core.ActionSendEmail, Target: "bia@example.com", Args: email().Args}
	second := e.request(other)
	if first.ID == second.ID {
		t.Fatalf("a different target reused approval %s", first.ID)
	}
	if list, _ := e.svc.List(context.Background(), owner, ""); len(list) != 2 {
		t.Fatalf("approvals = %d, want two", len(list))
	}
}

func TestSameIntentInAnotherRunIsIndependent(t *testing.T) {
	e := newEnv(t)
	first := e.request(email())
	otherRun := secondRun(t, e, "other-run")
	second, err := e.svc.Request(context.Background(), owner, e.agentID, otherRun, email())
	if err != nil {
		t.Fatalf("request in another run: %v", err)
	}
	if first.ID == second.ID {
		t.Fatal("dedupe leaked across runs")
	}
	if second.RunID != otherRun {
		t.Fatalf("approval run = %s, want %s", second.RunID, otherRun)
	}
}

func TestConcurrentIdenticalIntentsCreateOneApproval(t *testing.T) {
	e := newEnv(t)
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		ids  []string
		errs []error
	)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a, err := e.svc.Request(context.Background(), owner, e.agentID, e.runID, email())
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, err)
				return
			}
			ids = append(ids, a.ID)
		}()
	}
	wg.Wait()
	if len(errs) != 0 {
		t.Fatalf("request errors: %v", errs)
	}
	for _, id := range ids {
		if id != ids[0] {
			t.Fatalf("concurrent requests returned %v, want one id", ids)
		}
	}
	if list, _ := e.svc.List(context.Background(), owner, ""); len(list) != 1 {
		t.Fatalf("approvals = %d, want one", len(list))
	}
}

func TestRepeatedIntentAfterCompletionIsNotDispatchedAgain(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	first := e.request(email())
	if _, err := e.svc.Decide(ctx, owner, first.ID, "dev-1", true, false); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := e.svc.Execute(ctx, owner, first.ID, email(), func(context.Context, core.Action) error { return nil }); err != nil {
		t.Fatalf("execute: %v", err)
	}

	again := e.request(email())
	if again.ID != first.ID || again.Outcome != core.OutcomeCompleted {
		t.Fatalf("repeat = %+v, want the completed %s", again, first.ID)
	}
	if n := e.count("approval.executed"); n != 1 {
		t.Fatalf("approval.executed = %d, want 1", n)
	}
}
