package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"calango/internal/audit"
	"calango/internal/core"
	"calango/internal/store"
)

func TestMemoryHTTPAuditAtomicity(t *testing.T) {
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
					"CREATE TRIGGER memory_audit_failure BEFORE INSERT ON %s BEGIN SELECT RAISE(ABORT, 'synthetic audit failure'); END", failureTable)); err != nil {
					t.Fatal(err)
				}
				rec := call(t, h, method, target, token, body)
				if _, err := raw.ExecContext(t.Context(), "DROP TRIGGER memory_audit_failure"); err != nil {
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
				if f.ActorKind != "device" || f.ActorID != actor || f.Action != action || f.Subject != "memory:"+id || f.FactsJSON != facts {
					t.Fatalf("unexpected memory event: %+v", f)
				}
			}

			const createBody = `{"scope":"account","kind":"fact","text":"private synthetic original"}`
			const updateBody = `{"text":"private synthetic replacement"}`
			const facts = `{"kind":"fact","scope":"account"}`
			checkFailure(http.MethodPost, "/v1/memories", testToken, createBody)
			memories, err := database.ListMemories(t.Context(), testOwner)
			if err != nil || len(memories) != 0 {
				t.Fatalf("failed create persisted: %v, %v", memories, err)
			}

			before := export()
			created := call(t, h, http.MethodPost, "/v1/memories", testToken, createBody)
			expectStatus(t, created, http.StatusCreated)
			var m memoryResponse
			if err := json.Unmarshal(created.Body.Bytes(), &m); err != nil {
				t.Fatal(err)
			}
			checkEvent(before, "memory.created", m.ID, testDeviceID, facts)
			target := "/v1/memories/" + m.ID
			original, err := database.GetMemory(t.Context(), testOwner, m.ID)
			if err != nil {
				t.Fatal(err)
			}

			checkFailure(http.MethodPatch, target, paired.Token, updateBody)
			unchanged, err := database.GetMemory(t.Context(), testOwner, m.ID)
			if err != nil || !reflect.DeepEqual(original, unchanged) {
				t.Fatal("failed update changed stored memory")
			}
			before = export()
			expectStatus(t, call(t, h, http.MethodPatch, target, paired.Token, updateBody), http.StatusOK)
			checkEvent(before, "memory.updated", m.ID, paired.DeviceID, facts)
			updated, err := database.GetMemory(t.Context(), testOwner, m.ID)
			if err != nil || updated.Text != "private synthetic replacement" {
				t.Fatal("successful update not persisted")
			}

			checkFailure(http.MethodDelete, target, paired.Token, "")
			unchanged, err = database.GetMemory(t.Context(), testOwner, m.ID)
			if err != nil || !reflect.DeepEqual(updated, unchanged) {
				t.Fatal("failed delete changed stored memory")
			}
			before = export()
			expectStatus(t, call(t, h, http.MethodDelete, target, paired.Token, ""), http.StatusNoContent)
			checkEvent(before, "memory.deleted", m.ID, paired.DeviceID, "null")
			if _, err := database.GetMemory(t.Context(), testOwner, m.ID); !errors.Is(err, core.ErrNotFound) {
				t.Fatalf("deleted memory still active: %v", err)
			}

			// A second owner has an independent memory. Failed foreign access, invalid
			// input, and denied write-scope requests must append no memory events.
			at := time.Now().UTC()
			foreignID, err := core.NewID(at)
			if err != nil {
				t.Fatal(err)
			}
			foreign := core.Memory{ID: foreignID, OwnerID: "other-owner", Scope: core.ScopeAccount, Kind: core.KindFact, Text: "foreign synthetic", CreatedAt: at, UpdatedAt: at}
			if err := database.InsertMemory(t.Context(), foreign); err != nil {
				t.Fatal(err)
			}
			readonly := pairDevice(t, h, issuePairingCode(t, h, "read"))
			before = export()
			expectStatus(t, call(t, h, http.MethodPatch, "/v1/memories/"+foreignID, paired.Token, updateBody), http.StatusNotFound)
			expectStatus(t, call(t, h, http.MethodDelete, "/v1/memories/"+foreignID, paired.Token, ""), http.StatusNotFound)
			expectStatus(t, call(t, h, http.MethodPost, "/v1/memories", testToken, `{"scope":"account","text":" "}`), http.StatusBadRequest)
			expectStatus(t, call(t, h, http.MethodPost, "/v1/memories", readonly.Token, createBody), http.StatusForbidden)
			expectStatus(t, call(t, h, http.MethodDelete, target, paired.Token, ""), http.StatusNotFound)
			if after := export(); !reflect.DeepEqual(before, after) {
				t.Fatal("rejected operations changed audit")
			}
			foreignAfter, err := database.GetMemory(t.Context(), foreign.OwnerID, foreignID)
			if err != nil || foreignAfter.Text != foreign.Text {
				t.Fatal("foreign memory changed")
			}
		})
	}
}
