package api

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"calango/internal/agents"
	"calango/internal/audit"
	"calango/internal/core"
	"calango/internal/store"
)

func TestRoutineHTTPAuditAtomicity(t *testing.T) {
	for _, failureTable := range []string{"audit_log", "audit_checkpoints"} {
		t.Run(failureTable, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "calango.db")
			database, err := store.Open(t.Context(), path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = database.Close() })
			raw, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = raw.Close() })
			gw := &blockingGateway{done: make(chan struct{})}
			h, _, _ := newTestEnvWithStore(t, database, nil, gw, func() { close(gw.done) })

			paired := pairDevice(t, h, issuePairingCode(t, h, ""))
			agentID := createTestAgent(t, h)
			export := func() audit.Export {
				t.Helper()
				e, err := database.ExportAudit(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				v, err := database.VerifyAudit(t.Context())
				if err != nil || v.FirstBreak != nil {
					t.Fatalf("verify: %+v, %v", v, err)
				}
				return e
			}
			checkFailure := func(method, target, token, body string) {
				t.Helper()
				before := export()
				// The trigger is installed only on this test's disposable database.
				if _, err := raw.ExecContext(t.Context(), fmt.Sprintf(
					"CREATE TRIGGER routine_audit_failure BEFORE INSERT ON %s BEGIN SELECT RAISE(ABORT, 'synthetic audit failure'); END", failureTable)); err != nil {
					t.Fatal(err)
				}
				rec := call(t, h, method, target, token, body)
				if _, err := raw.ExecContext(t.Context(), "DROP TRIGGER routine_audit_failure"); err != nil {
					t.Fatal(err)
				}
				expectStatus(t, rec, http.StatusInternalServerError)
				if code := errorCode(t, rec); code != "internal" || strings.Contains(rec.Body.String(), "synthetic audit failure") {
					t.Fatalf("unexpected error: %s", rec.Body.String())
				}
				if after := export(); !reflect.DeepEqual(after, before) {
					t.Fatal("failed mutation changed audit records or checkpoint")
				}
			}
			checkEvent := func(before audit.Export, action, id, actor, facts string) {
				t.Helper()
				after := export()
				if len(after.Records) != len(before.Records)+1 || after.Checkpoint == nil || after.Checkpoint.EntryCount != int64(len(after.Records)) {
					t.Fatalf("unexpected audit delta: before=%d after=%d checkpoint=%+v", len(before.Records), len(after.Records), after.Checkpoint)
				}
				f := after.Records[len(after.Records)-1].Fields
				if f.ActorKind != "device" || f.ActorID != actor || f.Action != action || f.Subject != "routine:"+id || f.FactsJSON != facts {
					t.Fatalf("unexpected routine event: %+v", f)
				}
			}

			createBody := routineBodyFor(agentID)
			const updateBody = `{"prompt":"private synthetic replacement","schedule":"0 15 * * *","paused":true}`
			checkFailure(http.MethodPost, "/v1/routines", testToken, createBody)
			routines, err := database.ListRoutines(t.Context(), testOwner)
			if err != nil || len(routines) != 0 {
				t.Fatalf("failed create persisted: %v, %v", routines, err)
			}

			before := export()
			created := call(t, h, http.MethodPost, "/v1/routines", testToken, createBody)
			expectStatus(t, created, http.StatusCreated)
			id := decodeRoutine(t, created.Body.Bytes()).ID
			checkEvent(before, "routine.created", id, testDeviceID, fmt.Sprintf(`{"agent_id":%q}`, agentID))
			target := "/v1/routines/" + id
			original, err := database.GetRoutine(t.Context(), testOwner, id)
			if err != nil {
				t.Fatal(err)
			}

			// A pending occurrence exercises the foreign-key cascade on deletion.
			// No scheduler tick or provider invocation is made in this fixture.
			expectStatus(t, call(t, h, http.MethodPost, target+"/run", testToken, ""), http.StatusAccepted)
			history, err := database.ListOccurrences(t.Context(), id)
			if err != nil || len(history) != 1 || history[0].Status != core.OccurrencePending || history[0].Attempt != 0 {
				t.Fatalf("unexpected occurrence: %+v, %v", history, err)
			}
			checkHistory := func() {
				t.Helper()
				got, err := database.ListOccurrences(t.Context(), id)
				if err != nil || !reflect.DeepEqual(got, history) {
					t.Fatalf("occurrence history changed: %v, %v", got, err)
				}
			}

			checkFailure(http.MethodPatch, target, paired.Token, updateBody)
			unchanged, err := database.GetRoutine(t.Context(), testOwner, id)
			if err != nil || !reflect.DeepEqual(original, unchanged) {
				t.Fatal("failed patch changed routine, including its next scheduled time")
			}
			checkHistory()

			before = export()
			expectStatus(t, call(t, h, http.MethodPatch, target, paired.Token, updateBody), http.StatusOK)
			checkEvent(before, "routine.updated", id, paired.DeviceID, fmt.Sprintf(`{"agent_id":%q,"paused":true}`, agentID))
			updated, err := database.GetRoutine(t.Context(), testOwner, id)
			if err != nil || updated.Prompt != "private synthetic replacement" || updated.Schedule != "0 15 * * *" || !updated.Paused || updated.NextRunAt.Equal(original.NextRunAt) {
				t.Fatal("successful patch did not persist the new schedule/paused state")
			}
			checkHistory()

			checkFailure(http.MethodDelete, target, paired.Token, "")
			unchanged, err = database.GetRoutine(t.Context(), testOwner, id)
			if err != nil || !reflect.DeepEqual(updated, unchanged) {
				t.Fatal("failed delete changed stored routine")
			}
			checkHistory()
			before = export()
			expectStatus(t, call(t, h, http.MethodDelete, target, paired.Token, ""), http.StatusNoContent)
			checkEvent(before, "routine.deleted", id, paired.DeviceID, "null")
			if _, err := database.GetRoutine(t.Context(), testOwner, id); !errors.Is(err, core.ErrNotFound) {
				t.Fatalf("deleted routine still present: %v", err)
			}
			if got, err := database.ListOccurrences(t.Context(), id); err != nil || len(got) != 0 {
				t.Fatalf("successful delete left occurrence history: %v, %v", got, err)
			}

			// Use valid foreign-owner state, including a separate agent and account.
			const foreignOwner = "other-owner"
			at := time.Now().UTC()
			newFixtureID := func() string {
				t.Helper()
				id, err := core.NewID(at)
				if err != nil {
					t.Fatal(err)
				}
				return id
			}
			accountID := newFixtureID()
			if err := database.InsertProviderAccount(t.Context(), core.ProviderAccount{
				ID: accountID, OwnerID: foreignOwner, Kind: "anthropic", Label: "default", CreatedAt: at, UpdatedAt: at,
			}); err != nil {
				t.Fatal(err)
			}
			svc, err := agents.NewService(database, func() time.Time { return at }, core.NewID)
			if err != nil {
				t.Fatal(err)
			}
			foreignAgent, err := svc.Create(t.Context(), foreignOwner, core.Agent{
				Name: "Foreign routine agent", TokenLimitMonth: 1000,
				Providers: []core.ProviderRef{{AccountID: accountID, Kind: "anthropic", Label: "default", Model: "fake"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			foreign := original
			foreign.ID, foreign.OwnerID, foreign.AgentID = newFixtureID(), foreignOwner, foreignAgent.ID
			if err := database.InsertRoutine(t.Context(), foreign); err != nil {
				t.Fatal(err)
			}
			ended := original
			ended.ID, ended.EndedAt = newFixtureID(), &at
			if err := database.InsertRoutine(t.Context(), ended); err != nil {
				t.Fatal(err)
			}
			foreignBefore, err := database.GetRoutine(t.Context(), foreignOwner, foreign.ID)
			if err != nil {
				t.Fatal(err)
			}
			endedBefore, err := database.GetRoutine(t.Context(), testOwner, ended.ID)
			if err != nil {
				t.Fatal(err)
			}

			readonly := pairDevice(t, h, issuePairingCode(t, h, "read"))
			before = export()
			expectStatus(t, call(t, h, http.MethodPost, "/v1/routines", testToken, routineBodyFor(foreignAgent.ID)), http.StatusNotFound)
			expectStatus(t, call(t, h, http.MethodPatch, "/v1/routines/"+foreign.ID, paired.Token, updateBody), http.StatusNotFound)
			expectStatus(t, call(t, h, http.MethodDelete, "/v1/routines/"+foreign.ID, paired.Token, ""), http.StatusNotFound)
			expectStatus(t, call(t, h, http.MethodPost, "/v1/routines", testToken, fmt.Sprintf(`{"agent_id":%q,"name":"bad","prompt":" ","trigger_kind":"cron","schedule":"0 8 * * *"}`, agentID)), http.StatusBadRequest)
			expectStatus(t, call(t, h, http.MethodPost, "/v1/routines", readonly.Token, createBody), http.StatusForbidden)
			expectStatus(t, call(t, h, http.MethodPatch, "/v1/routines/"+ended.ID, paired.Token, updateBody), http.StatusConflict)
			expectStatus(t, call(t, h, http.MethodDelete, target, paired.Token, ""), http.StatusNotFound)
			if after := export(); !reflect.DeepEqual(before, after) {
				t.Fatal("rejected operations changed audit")
			}
			foreignAfter, err := database.GetRoutine(t.Context(), foreignOwner, foreign.ID)
			if err != nil || !reflect.DeepEqual(foreignBefore, foreignAfter) {
				t.Fatal("foreign routine changed")
			}
			endedAfter, err := database.GetRoutine(t.Context(), testOwner, ended.ID)
			if err != nil || !reflect.DeepEqual(endedBefore, endedAfter) {
				t.Fatal("ended routine changed")
			}
		})
	}
}
