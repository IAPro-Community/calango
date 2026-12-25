package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func postIdempotent(t *testing.T, h http.Handler, path, key, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAgentDraftReturnsEditablePreviewWithoutPersisting(t *testing.T) {
	h := newTestHandler(t)
	rec := call(t, h, http.MethodPost, "/v1/agents/draft", testToken,
		`{"description":"Crie um agente chamado Planejador que é assistente diário, com orçamento de 50 mil tokens, modelo claude-test"}`)
	expectStatus(t, rec, http.StatusOK)
	var d struct {
		Name            string   `json:"name"`
		Role            string   `json:"role"`
		TokenLimitMonth int64    `json:"token_limit_month"`
		SuggestedModel  string   `json:"suggested_model"`
		ApprovalLevel   string   `json:"approval_level"`
		Needs           []string `json:"needs"`
		Complete        bool     `json:"complete"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatalf("decode draft: %v", err)
	}
	if d.Name != "Planejador" || d.Role != "assistente diário" || d.TokenLimitMonth != 50000 || d.SuggestedModel != "claude-test" || !d.Complete {
		t.Fatalf("draft = %+v", d)
	}
	if d.ApprovalLevel != "sensitive" {
		t.Fatalf("approval = %s, want sensitive", d.ApprovalLevel)
	}
	if rec := call(t, h, http.MethodGet, "/v1/agents", testToken, ""); strings.Contains(rec.Body.String(), "Planejador") {
		t.Fatalf("draft persisted an agent: %s", rec.Body.String())
	}

	// Ambiguous description is incomplete and lists what is missing.
	amb := call(t, h, http.MethodPost, "/v1/agents/draft", testToken, `{"description":"Quero alguém para organizar tarefas."}`)
	expectStatus(t, amb, http.StatusOK)
	d = struct {
		Name            string   `json:"name"`
		Role            string   `json:"role"`
		TokenLimitMonth int64    `json:"token_limit_month"`
		SuggestedModel  string   `json:"suggested_model"`
		ApprovalLevel   string   `json:"approval_level"`
		Needs           []string `json:"needs"`
		Complete        bool     `json:"complete"`
	}{}
	_ = json.Unmarshal(amb.Body.Bytes(), &d)
	if d.Complete || len(d.Needs) != 3 {
		t.Fatalf("ambiguous draft = %+v", d)
	}
	// Empty description is refused.
	expectStatus(t, call(t, h, http.MethodPost, "/v1/agents/draft", testToken, `{"description":"  "}`), http.StatusBadRequest)
}

func TestAgentDraftAmbiguousBudgetNeedsReviewWithoutCreatingAgent(t *testing.T) {
	h := newTestHandler(t)
	before := call(t, h, http.MethodGet, "/v1/agents", testToken, "")
	expectStatus(t, before, http.StatusOK)
	for _, amount := range []string{"1000– 2000 tokens", "1.000.. tokens"} {
		body, err := json.Marshal(map[string]string{"description": "Agente chamado Ana, modelo x1, " + amount})
		if err != nil {
			t.Fatal(err)
		}
		rec := call(t, h, http.MethodPost, "/v1/agents/draft", testToken, string(body))
		expectStatus(t, rec, http.StatusOK)
		var d struct {
			Budget   int64    `json:"token_limit_month"`
			Needs    []string `json:"needs"`
			Complete bool     `json:"complete"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
			t.Fatal(err)
		}
		if d.Budget != 0 || d.Complete || !slices.Contains(d.Needs, "budget") {
			t.Errorf("%s: preview = %+v", amount, d)
		}
	}
	after := call(t, h, http.MethodGet, "/v1/agents", testToken, "")
	expectStatus(t, after, http.StatusOK)
	if before.Body.String() != after.Body.String() {
		t.Fatal("a prévia alterou a lista de agentes")
	}
}

func TestAgentCreateIsIdempotentWithCreationKey(t *testing.T) {
	h := newTestHandler(t)
	body := `{"name":"Ana","token_limit_month":1000,` + testChain + `}`
	first := postIdempotent(t, h, "/v1/agents", "create-key-1", body)
	expectStatus(t, first, http.StatusCreated)
	var a struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(first.Body.Bytes(), &a)

	again := postIdempotent(t, h, "/v1/agents", "create-key-1", body)
	expectStatus(t, again, http.StatusOK)
	var same struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(again.Body.Bytes(), &same)
	if same.ID != a.ID {
		t.Fatalf("repeated key created another agent: %s vs %s", same.ID, a.ID)
	}
	// A different key creates another agent.
	other := postIdempotent(t, h, "/v1/agents", "create-key-2", body)
	expectStatus(t, other, http.StatusCreated)
	// Without a key, two creations are two agents (existing behaviour).
	plain := call(t, h, http.MethodPost, "/v1/agents", testToken, body)
	expectStatus(t, plain, http.StatusCreated)
	// An oversized key is refused.
	expectStatus(t, postIdempotent(t, h, "/v1/agents", strings.Repeat("k", 201), body), http.StatusBadRequest)
}
