package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"calango/internal/core"
)

// Exercita a janela após gravar a resposta e o custo, mas antes de confirmar
// a ocorrência. A falha é injetada somente no commit final da ocorrência:
// relógio, scheduler, API, SQLite, conversas e ledger são os reais da fixture.
func TestRoutineRecoversCommittedRunAfterRestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	clock := &proofClock{at: time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)}
	first := newProofEnv(t, dir, clock, true)

	routine := proofDecode[routineResponse](t, first.do(t, http.MethodPost, "/v1/routines",
		fmt.Sprintf(`{"agent_id":%q,"name":"Resumo diário","prompt":"Resuma meu dia","trigger_kind":"cron","schedule":"0 7 * * *","run_on":"pc"}`, first.agentID)), http.StatusCreated)
	if !routine.NextRunAt.After(clock.Now()) {
		t.Fatalf("next_run_at = %v, want future occurrence", routine.NextRunAt)
	}
	clock.Set(routine.NextRunAt)
	historyPath := "/v1/routines/" + routine.ID + "/runs"
	readHistory := func(e *proofEnv) []occurrenceResponse {
		t.Helper()
		return proofDecode[[]occurrenceResponse](t, e.do(t, http.MethodGet, historyPath, ""), http.StatusOK)
	}
	readUsage := func(e *proofEnv) []usageRow {
		t.Helper()
		return proofDecode[[]usageRow](t, e.do(t, http.MethodGet, "/v1/usage", ""), http.StatusOK)
	}
	injector, err := sql.Open("sqlite", filepath.Join(dir, "calango.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer injector.Close()
	if _, err := injector.ExecContext(ctx, `CREATE TRIGGER test_interrupt_routine_finish
		BEFORE UPDATE OF status ON routine_runs WHEN NEW.status = 'done'
		BEGIN SELECT RAISE(ABORT, 'test interrupted occurrence finish'); END`); err != nil {
		t.Fatal(err)
	}

	if _, err := first.routines.Tick(ctx); err == nil || !strings.Contains(err.Error(), "test interrupted occurrence finish") {
		t.Fatalf("tick error = %v, want injected failure at finish", err)
	}
	before := readHistory(first)
	if len(before) != 1 || before[0].Status != core.OccurrenceRunning || before[0].Attempt != 1 || before[0].RunID != "" || !before[0].ScheduledFor.Equal(routine.NextRunAt) {
		t.Fatalf("history before restart = %+v, want one scheduled occurrence still running", before)
	}
	occurrenceID := core.OccurrenceID(routine.ID, routine.NextRunAt)
	if before[0].OccurrenceID != occurrenceID {
		t.Fatalf("occurrence identifier = %q, want %q", before[0].OccurrenceID, occurrenceID)
	}
	key := occurrenceID + "#1"
	admitted, err := first.store.GetRunByIdempotencyKey(ctx, key)
	if err != nil || admitted.ID == "" || admitted.Status != core.RunDone {
		t.Fatalf("original run = %+v, err = %v, want completed run", admitted, err)
	}
	usageBefore := readUsage(first)
	if len(usageBefore) != 1 || usageBefore[0].TokensIn != 12 || usageBefore[0].TokensOut != 7 || usageBefore[0].CostMicros != 141 || first.provider.calls.Load() != 1 {
		t.Fatalf("usage before restart = %+v, provider calls = %d", usageBefore, first.provider.calls.Load())
	}

	first.stop(t)
	if _, err := injector.ExecContext(ctx, "DROP TRIGGER test_interrupt_routine_finish"); err != nil {
		t.Fatal(err)
	}
	if err := injector.Close(); err != nil {
		t.Fatal(err)
	}
	second := newProofEnv(t, dir, clock, false)
	if n, err := second.routines.Tick(ctx); err != nil || n != 1 {
		t.Fatalf("recovery tick = (%d, %v), want one reconciliation", n, err)
	}
	if n, err := second.routines.Tick(ctx); err != nil || n != 0 {
		t.Fatalf("duplicate tick = (%d, %v), want none", n, err)
	}
	after := readHistory(second)
	if len(after) != 1 || after[0].ID != before[0].ID || after[0].OccurrenceID != before[0].OccurrenceID ||
		after[0].RunID != admitted.ID || after[0].Attempt != 2 || after[0].Status != core.OccurrenceDone || after[0].LastError != "" {
		t.Fatalf("history after restart = %+v, want the original occurrence and run", after)
	}
	if detail := waitProofRun(t, second, admitted.ID); detail.Status != string(core.RunDone) {
		t.Fatalf("original run status = %s, want done", detail.Status)
	}
	if _, err := second.store.GetRunByIdempotencyKey(ctx, before[0].OccurrenceID+"#2"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("second execution key lookup = %v, want not found", err)
	}
	usageAfter := readUsage(second)
	if len(usageAfter) != 1 || usageAfter[0].TokensIn != usageBefore[0].TokensIn ||
		usageAfter[0].TokensOut != usageBefore[0].TokensOut || usageAfter[0].CostMicros != usageBefore[0].CostMicros ||
		second.provider.calls.Load() != 0 {
		t.Fatalf("usage after restart = %+v, provider calls = %d; want original cost and no new call", usageAfter, second.provider.calls.Load())
	}
}
