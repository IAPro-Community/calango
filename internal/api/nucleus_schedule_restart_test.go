package api

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"calango/internal/core"
)

// TestNucleusProofScheduledHistoryAcrossRestart exercises the HTTP routine
// lifecycle against the persisted database and the scheduler's injected clock.
// No RunNow call, external provider or wall-clock sleep is needed.
func TestNucleusProofScheduledHistoryAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 5, 10, 6, 0, 0, 0, time.UTC)
	clock := &proofClock{at: start}
	env := newProofEnv(t, dir, clock, true)
	ctx := context.Background()

	created := proofDecode[routineResponse](t,
		env.do(t, http.MethodPost, "/v1/routines",
			fmt.Sprintf(`{"agent_id":%q,"name":"Planejar meu dia","prompt":"Planeje meu dia","trigger_kind":"cron","schedule":"0 7 * * *","run_on":"pc"}`, env.agentID)),
		http.StatusCreated)
	path := "/v1/routines/" + created.ID
	firstDue := start.Add(time.Hour)
	if !created.NextRunAt.Equal(firstDue) {
		t.Fatalf("first schedule = %s, want %s", created.NextRunAt, firstDue)
	}

	tick := func(e *proofEnv, want int) {
		t.Helper()
		if n, err := e.routines.Tick(ctx); err != nil || n != want {
			t.Fatalf("tick at %s = (%d, %v), want %d", clock.Now(), n, err, want)
		}
	}
	history := func(e *proofEnv) []occurrenceResponse {
		t.Helper()
		return proofDecode[[]occurrenceResponse](t, e.do(t, http.MethodGet, path+"/runs", ""), http.StatusOK)
	}
	tick(env, 0)
	if rows := history(env); len(rows) != 0 {
		t.Fatalf("history before due time = %+v", rows)
	}

	clock.Set(firstDue)
	tick(env, 1)
	rows := history(env)
	if len(rows) != 1 || rows[0].Status != core.OccurrenceDone || rows[0].RunID == "" || !rows[0].ScheduledFor.Equal(firstDue) {
		t.Fatalf("first scheduled result = %+v", rows)
	}
	first := rows[0]
	if got := env.provider.calls.Load(); got != 1 {
		t.Fatalf("initial provider calls = %d, want 1", got)
	}

	paused := proofDecode[routineResponse](t, env.do(t, http.MethodPatch, path, `{"paused":true}`), http.StatusOK)
	if !paused.Paused {
		t.Fatal("pause was not applied")
	}
	env.stop(t)

	// Restart after two scheduled times were missed while paused.
	clock.Set(firstDue.Add(49 * time.Hour))
	restarted := newProofEnv(t, dir, clock, false)
	stored := proofDecode[routineResponse](t, restarted.do(t, http.MethodGet, path, ""), http.StatusOK)
	if !stored.Paused {
		t.Fatal("pause did not survive restart")
	}
	tick(restarted, 0)
	rows = history(restarted)
	if len(rows) != 1 || rows[0].ID != first.ID || rows[0].OccurrenceID != first.OccurrenceID || rows[0].RunID != first.RunID || rows[0].Status != core.OccurrenceDone {
		t.Fatalf("history after restart changed: %+v", rows)
	}
	if detail := waitProofRun(t, restarted, first.RunID); detail.Status != string(core.RunDone) {
		t.Fatalf("persisted run status = %s, want done", detail.Status)
	}

	resumed := proofDecode[routineResponse](t, restarted.do(t, http.MethodPatch, path, `{"paused":false}`), http.StatusOK)
	nextDue := firstDue.Add(72 * time.Hour)
	if resumed.Paused || !resumed.NextRunAt.Equal(nextDue) {
		t.Fatalf("resume = %+v, want next schedule %s", resumed, nextDue)
	}
	tick(restarted, 0)
	clock.Set(nextDue.Add(-time.Second))
	tick(restarted, 0)
	if got := restarted.provider.calls.Load(); got != 0 {
		t.Fatalf("provider called %d times before resumed schedule", got)
	}

	clock.Set(nextDue)
	tick(restarted, 1)
	tick(restarted, 0)
	rows = history(restarted)
	if len(rows) != 2 {
		t.Fatalf("history = %+v, want exactly two scheduled occurrences", rows)
	}
	byID := make(map[string]occurrenceResponse, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	persisted, ok := byID[first.ID]
	if !ok || persisted.RunID != first.RunID || persisted.OccurrenceID != first.OccurrenceID || persisted.Status != core.OccurrenceDone {
		t.Fatalf("original occurrence changed: %+v", persisted)
	}
	for _, row := range rows {
		if row.ID == first.ID {
			continue
		}
		if row.OccurrenceID == first.OccurrenceID || row.RunID == "" || row.RunID == first.RunID || row.Status != core.OccurrenceDone || !row.ScheduledFor.Equal(nextDue) {
			t.Fatalf("resumed occurrence = %+v", row)
		}
	}
	if got := restarted.provider.calls.Load(); got != 1 {
		t.Fatalf("provider calls after resume = %d, want exactly one", got)
	}
}
