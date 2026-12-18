package routines

import (
	"testing"

	"calango/internal/core"
)

// An interrupted attempt must not finalize an occurrence that has already been
// claimed by a newer worker. The durable attempt number is the write fence.
func TestOccurrenceCompletionRejectsStaleAttempt(t *testing.T) {
	e := newEnv(t, &fakeExec{}, at(8, 0))
	r := e.routine(nil)
	e.clk.t = at(9, 0)

	now, ok, err := e.svc.schedule(e.ctx)
	if err != nil || !ok {
		t.Fatalf("schedule: ok=%v err=%v", ok, err)
	}
	due, err := e.st.ListDueOccurrences(e.ctx, now)
	if err != nil || len(due) != 1 {
		t.Fatalf("due occurrences: %+v, err=%v", due, err)
	}

	_, stale, ok, err := e.svc.claim(e.ctx, due[0], now)
	if err != nil || !ok || stale.Attempt != 1 {
		t.Fatalf("first claim: %+v, ok=%v err=%v", stale, ok, err)
	}

	e.clk.t = at(9, 1)
	if n, err := e.svc.Start(e.ctx); err != nil || n != 1 {
		t.Fatalf("recover: count=%d err=%v", n, err)
	}
	_, current, ok, err := e.svc.claim(e.ctx, stale, e.clk.now())
	if err != nil || !ok || current.Attempt != 2 || current.ID != stale.ID {
		t.Fatalf("second claim: %+v, ok=%v err=%v", current, ok, err)
	}

	stale.Status = core.OccurrenceFailed
	stale.LastError = "stale worker"
	stale.UpdatedAt = e.clk.now()
	stale.NextAttemptAt = e.clk.now()
	ended := e.clk.now()
	if err := e.st.FinishOccurrenceWithRoutine(e.ctx, stale, "", &ended); err == nil {
		t.Fatal("stale attempt was allowed to finalize the current claim")
	}
	stored, err := e.st.GetRoutineByID(e.ctx, r.ID)
	if err != nil || stored.EndedAt != nil {
		t.Fatalf("stale worker modified routine metadata: %+v, err=%v", stored, err)
	}

	rows := e.occurrences(r.ID)
	if len(rows) != 1 || rows[0].Status != core.OccurrenceRunning || rows[0].Attempt != 2 {
		t.Fatalf("current claim changed by stale worker: %+v", rows)
	}

	current.Status = core.OccurrenceDone
	current.LastError = ""
	current.UpdatedAt = e.clk.now()
	current.NextAttemptAt = e.clk.now()
	if err := e.st.FinishOccurrenceWithRoutine(e.ctx, current, "", &ended); err != nil {
		t.Fatalf("current attempt failed to finalize: %v", err)
	}

	rows = e.occurrences(r.ID)
	if len(rows) != 1 || rows[0].Status != core.OccurrenceDone || rows[0].Attempt != 2 || rows[0].LastError != "" {
		t.Fatalf("unexpected final occurrence: %+v", rows)
	}
	stored, err = e.st.GetRoutineByID(e.ctx, r.ID)
	if err != nil || stored.EndedAt == nil || !stored.EndedAt.Equal(ended) {
		t.Fatalf("current worker did not persist completion metadata: %+v, err=%v", stored, err)
	}
}
