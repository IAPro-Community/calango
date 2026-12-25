package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestSkillsProposalLifecycle(t *testing.T) {
	h, _ := newTestEnv(t)

	propose := `{"name":"Revisar PR","description":"Fluxo de revisão","body_md":"Rode os testes antes de revisar o diff.","source":"agent"}`
	rec := call(t, h, http.MethodPost, "/v1/skills", testToken, propose)
	expectStatus(t, rec, http.StatusCreated)
	var created skillResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.Status != "proposed" || created.Version != 1 || created.ID == "" {
		t.Fatalf("created = %+v", created)
	}

	// Same content is deduplicated (200 with the existing skill).
	dup := call(t, h, http.MethodPost, "/v1/skills", testToken, propose)
	expectStatus(t, dup, http.StatusOK)
	var got skillResponse
	if err := json.Unmarshal(dup.Body.Bytes(), &got); err != nil || got.ID != created.ID {
		t.Fatalf("dedupe: %v id=%s want %s", err, got.ID, created.ID)
	}

	// Secrets are refused with 400 and not stored.
	secret := `{"name":"Vazamento","body_md":"Use sk-abcdefghijklmnopqrstuvwxyz123456 no comando."}`
	expectStatus(t, call(t, h, http.MethodPost, "/v1/skills", testToken, secret), http.StatusBadRequest)

	// Edit bumps the version, approve activates, deactivate moves to inactive.
	edit := call(t, h, http.MethodPatch, "/v1/skills/"+created.ID, testToken, `{"body_md":"Rode os testes unitários antes de revisar o diff."}`)
	expectStatus(t, edit, http.StatusOK)
	if err := json.Unmarshal(edit.Body.Bytes(), &got); err != nil || got.Version != 2 || got.Status != "proposed" {
		t.Fatalf("after edit: %v %+v", err, got)
	}
	for body, want := range map[string]int{
		`{"action":"approve"}`:             http.StatusBadRequest, // no version reviewed
		`{"action":"approve","version":1}`: http.StatusConflict,   // text changed since
	} {
		expectStatus(t, call(t, h, http.MethodPatch, "/v1/skills/"+created.ID, testToken, body), want)
	}
	approve := call(t, h, http.MethodPatch, "/v1/skills/"+created.ID, testToken, `{"action":"approve","version":2}`)
	expectStatus(t, approve, http.StatusOK)
	if err := json.Unmarshal(approve.Body.Bytes(), &got); err != nil || got.Status != "active" || got.ApprovedAt == nil {
		t.Fatalf("after approve: %v %+v", err, got)
	}
	expectStatus(t, call(t, h, http.MethodPatch, "/v1/skills/"+created.ID, testToken, `{"action":"deactivate"}`), http.StatusOK)
	expectStatus(t, call(t, h, http.MethodPatch, "/v1/skills/"+created.ID, testToken, `{"action":"deactivate"}`), http.StatusConflict)

	// Filter by status; then delete removes it from reads.
	active := call(t, h, http.MethodGet, "/v1/skills?status=active", testToken, "")
	expectStatus(t, active, http.StatusOK)
	if strings.Contains(active.Body.String(), created.ID) {
		t.Fatalf("inactive skill listed as active: %s", active.Body.String())
	}
	expectStatus(t, call(t, h, http.MethodDelete, "/v1/skills/"+created.ID, testToken, ""), http.StatusNoContent)
	expectStatus(t, call(t, h, http.MethodGet, "/v1/skills/"+created.ID, testToken, ""), http.StatusNotFound)
}

func TestSkillsRequireWriteScope(t *testing.T) {
	h := newTestHandler(t)
	paired := pairDevice(t, h, issuePairingCode(t, h, "read"))
	expectStatus(t, call(t, h, http.MethodGet, "/v1/skills", paired.Token, ""), http.StatusOK)
	rec := call(t, h, http.MethodPost, "/v1/skills", paired.Token, `{"name":"X","body_md":"Instruções válidas para o teste de escopo."}`)
	expectStatus(t, rec, http.StatusForbidden)
}
