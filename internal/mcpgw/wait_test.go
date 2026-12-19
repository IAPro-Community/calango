package mcpgw

import (
	"context"
	"log/slog"
	"testing"

	"calango/internal/core"
)

type waitRunStore struct {
	status map[string]core.RunStatus
	calls  int
}

func (s *waitRunStore) SetRunStatus(_ context.Context, id string, from, to core.RunStatus) (bool, error) {
	s.calls++
	if s.status[id] != from {
		return false, nil
	}
	s.status[id] = to
	return true, nil
}

func TestConcurrentApprovalWaitsKeepRunWaiting(t *testing.T) {
	st := &waitRunStore{status: map[string]core.RunStatus{"a": core.RunRunning, "b": core.RunRunning}}
	g := &Gateway{cfg: Config{Runs: st}, logger: slog.Default(), waiting: make(map[string]int)}
	ctx := context.Background()

	first := g.beginWait(ctx, "a")
	second := g.beginWait(ctx, "a")
	other := g.beginWait(ctx, "b")
	if st.calls != 2 || st.status["a"] != core.RunWaitingApproval || st.status["b"] != core.RunWaitingApproval {
		t.Fatalf("unexpected wait transitions: %+v", st)
	}

	first()
	first() // Cleanup is idempotent.
	if st.calls != 2 || st.status["a"] != core.RunWaitingApproval {
		t.Fatalf("first waiter released the run early: %+v", st)
	}
	other()
	if st.calls != 3 || st.status["a"] != core.RunWaitingApproval || st.status["b"] != core.RunRunning {
		t.Fatalf("unrelated run affected the wait: %+v", st)
	}
	second()
	if st.calls != 4 || st.status["a"] != core.RunRunning || len(g.waiting) != 0 {
		t.Fatalf("last waiter did not release the run: %+v", st)
	}
}
