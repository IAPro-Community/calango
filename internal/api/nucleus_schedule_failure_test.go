package api

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"calango/internal/core"
)

// Provas HTTP da issue #206 sobre falha e reinício de rotinas disparadas pelo
// relógio. Relógio do scheduler, API, SQLite, conversas, gateway e ledger são os
// reais da fixture; só o provedor é fake. Nenhum RunNow, provedor externo ou
// espera de relógio de parede.

type proofRoutine struct {
	path string
	due  time.Time
}

func proofCreateDaily(t *testing.T, env *proofEnv, start time.Time) proofRoutine {
	t.Helper()
	created := proofDecode[routineResponse](t,
		env.do(t, http.MethodPost, "/v1/routines",
			fmt.Sprintf(`{"agent_id":%q,"name":"Planejar meu dia","prompt":"Planeje meu dia","trigger_kind":"cron","schedule":"0 7 * * *","run_on":"pc","max_retries":3}`, env.agentID)),
		http.StatusCreated)
	if !created.NextRunAt.After(start) {
		t.Fatalf("next_run_at = %s, want after %s", created.NextRunAt, start)
	}
	return proofRoutine{path: "/v1/routines/" + created.ID, due: created.NextRunAt}
}

func proofHistory(t *testing.T, env *proofEnv, r proofRoutine) []occurrenceResponse {
	t.Helper()
	return proofDecode[[]occurrenceResponse](t, env.do(t, http.MethodGet, r.path+"/runs", ""), http.StatusOK)
}

func proofTick(t *testing.T, env *proofEnv, clock *proofClock, want int) {
	t.Helper()
	if n, err := env.routines.Tick(context.Background()); err != nil || n != want {
		t.Fatalf("tick at %s = (%d, %v), want %d", clock.Now(), n, err, want)
	}
}

// TestNucleusProofScheduledProviderFailureIsNotRepeatedAcrossRestart: a falha do
// provedor numa ocorrência agendada fica registrada com a run, não é reexecutada
// (nem após o recuo de retry, nem após reiniciar o daemon) e a próxima ocorrência
// do relógio roda uma única vez.
func TestNucleusProofScheduledProviderFailureIsNotRepeatedAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	clock := &proofClock{at: time.Date(2026, 5, 10, 6, 0, 0, 0, time.UTC)}
	env := newProofEnv(t, dir, clock, true)
	r := proofCreateDaily(t, env, clock.Now())

	env.provider.failNextCalls(1)
	clock.Set(r.due)
	proofTick(t, env, clock, 1)
	rows := proofHistory(t, env, r)
	if len(rows) != 1 || rows[0].Status != core.OccurrenceFailed || rows[0].RunID == "" ||
		rows[0].LastError == "" || !rows[0].ScheduledFor.Equal(r.due) {
		t.Fatalf("history after failure = %+v, want one failed scheduled occurrence with its run and error", rows)
	}
	failed := rows[0]
	if detail := waitProofRun(t, env, failed.RunID); detail.Status != string(core.RunFailed) {
		t.Fatalf("failed run status = %s, want failed", detail.Status)
	}
	if env.provider.failed.Load() != 1 || env.provider.calls.Load() != 0 {
		t.Fatalf("provider failed/succeeded = %d/%d, want 1/0", env.provider.failed.Load(), env.provider.calls.Load())
	}

	// Passado todo o recuo de retry, nada é reenviado ao provedor.
	clock.Set(r.due.Add(2 * time.Hour))
	proofTick(t, env, clock, 0)
	if env.provider.failed.Load() != 1 || env.provider.calls.Load() != 0 {
		t.Fatalf("provider touched again after failure: failed=%d ok=%d", env.provider.failed.Load(), env.provider.calls.Load())
	}
	env.stop(t)

	restarted := newProofEnv(t, dir, clock, false)
	proofTick(t, restarted, clock, 0)
	if rows := proofHistory(t, restarted, r); len(rows) != 1 || rows[0].ID != failed.ID ||
		rows[0].RunID != failed.RunID || rows[0].Status != core.OccurrenceFailed || rows[0].Attempt != failed.Attempt {
		t.Fatalf("history after restart = %+v, want the same failed occurrence", rows)
	}
	if restarted.provider.calls.Load() != 0 || restarted.provider.failed.Load() != 0 {
		t.Fatalf("restart redispatched the failed occurrence: ok=%d failed=%d", restarted.provider.calls.Load(), restarted.provider.failed.Load())
	}

	// O próximo horário do relógio roda uma vez, com a ocorrência falha intacta.
	next := r.due.Add(24 * time.Hour)
	clock.Set(next)
	proofTick(t, restarted, clock, 1)
	proofTick(t, restarted, clock, 0)
	rows = proofHistory(t, restarted, r)
	if len(rows) != 2 {
		t.Fatalf("history = %+v, want the failed and one new occurrence", rows)
	}
	var done, still int
	for _, row := range rows {
		switch {
		case row.ID == failed.ID:
			still++
			if row.Status != core.OccurrenceFailed || row.RunID != failed.RunID {
				t.Fatalf("failed occurrence changed: %+v", row)
			}
		case row.Status == core.OccurrenceDone && row.RunID != "" && row.RunID != failed.RunID &&
			row.OccurrenceID != failed.OccurrenceID && row.ScheduledFor.Equal(next):
			done++
		}
	}
	if done != 1 || still != 1 {
		t.Fatalf("history = %+v, want one failed (kept) and one done at %s", rows, next)
	}
	if restarted.provider.calls.Load() != 1 {
		t.Fatalf("provider calls after next schedule = %d, want exactly one", restarted.provider.calls.Load())
	}
}

// TestNucleusProofMissedSchedulesRunOnceAfterRestart: com o daemon parado em vários
// horários, ao voltar roda uma única ocorrência nova e o histórico anterior fica
// igual, sem duplicar nem repetir a execução já concluída.
func TestNucleusProofMissedSchedulesRunOnceAfterRestart(t *testing.T) {
	dir := t.TempDir()
	clock := &proofClock{at: time.Date(2026, 5, 10, 6, 0, 0, 0, time.UTC)}
	env := newProofEnv(t, dir, clock, true)
	r := proofCreateDaily(t, env, clock.Now())

	clock.Set(r.due)
	proofTick(t, env, clock, 1)
	rows := proofHistory(t, env, r)
	if len(rows) != 1 || rows[0].Status != core.OccurrenceDone || rows[0].RunID == "" {
		t.Fatalf("first scheduled result = %+v", rows)
	}
	first := rows[0]
	env.stop(t)

	// Parado em três horários agendados.
	clock.Set(r.due.Add(3*24*time.Hour + 30*time.Minute))
	restarted := newProofEnv(t, dir, clock, false)
	proofTick(t, restarted, clock, 1)
	proofTick(t, restarted, clock, 0)
	rows = proofHistory(t, restarted, r)
	if len(rows) != 2 {
		t.Fatalf("history after missed schedules = %+v, want the original and one coalesced occurrence", rows)
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if seen[row.OccurrenceID] || row.Status != core.OccurrenceDone || row.RunID == "" {
			t.Fatalf("duplicate or unfinished occurrence in %+v", rows)
		}
		seen[row.OccurrenceID] = true
		if row.ID == first.ID && (row.RunID != first.RunID || row.OccurrenceID != first.OccurrenceID) {
			t.Fatalf("original occurrence changed: %+v", row)
		}
	}
	if restarted.provider.calls.Load() != 1 {
		t.Fatalf("provider calls after restart = %d, want exactly one", restarted.provider.calls.Load())
	}
}
