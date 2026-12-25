package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"calango/internal/core"
)

func TestConversationOrganizationPinnedArchivedUnreadAndSearch(t *testing.T) {
	h, database, _ := newTestEnvWithApproval(t, nil)

	// Two conversations with different agent names to exercise search.
	agentA := call(t, h, http.MethodPost, "/v1/agents", testToken, `{"name":"Calango","token_limit_month":1000,`+testChain+`}`)
	expectStatus(t, agentA, http.StatusCreated)
	var a struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(agentA.Body.Bytes(), &a)
	agentB := call(t, h, http.MethodPost, "/v1/agents", testToken, `{"name":"Outro","token_limit_month":1000,`+testChain+`}`)
	expectStatus(t, agentB, http.StatusCreated)
	var b struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(agentB.Body.Bytes(), &b)

	dmA := call(t, h, http.MethodPost, "/v1/conversations", testToken, `{"agent_id":"`+a.ID+`","title":"Plano do dia"}`)
	expectStatus(t, dmA, http.StatusCreated)
	var convA struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(dmA.Body.Bytes(), &convA)

	dmB := call(t, h, http.MethodPost, "/v1/conversations", testToken, `{"agent_id":"`+b.ID+`","title":"Revisão"}`)
	expectStatus(t, dmB, http.StatusCreated)
	var convB struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(dmB.Body.Bytes(), &convB)

	// An agent message makes the conversation unread until marked read.
	sent := sendMessage(t, h, convA.ID, "org-1", "oi")
	// The test clock is fixed at 2026-05-10T12:00Z; the reply is created just before it.
	now := time.Date(2026, 5, 10, 11, 59, 59, 0, time.UTC)
	reply := core.Message{
		ID: mustID26(t, now), ConversationID: convA.ID, AuthorKind: "agent", AuthorID: a.ID,
		Body: "resposta do agente", CreatedAt: now,
	}
	if err := database.FinishRunWithMessage(context.Background(), sent.Run.ID, core.RunDone, now, "", 0, 0, &reply); err != nil {
		t.Fatalf("finish run with reply: %v", err)
	}

	list := call(t, h, http.MethodGet, "/v1/conversations", testToken, "")
	expectStatus(t, list, http.StatusOK)
	var views []conversationResponse
	if err := json.Unmarshal(list.Body.Bytes(), &views); err != nil {
		t.Fatalf("decode views: %v", err)
	}
	byID := map[string]conversationResponse{}
	for _, v := range views {
		byID[v.ID] = v
	}
	if byID[convA.ID].Unread != 1 || byID[convA.ID].AgentName != "Calango" {
		t.Fatalf("convA view = %+v", byID[convA.ID])
	}
	if byID[convB.ID].Unread != 0 {
		t.Fatalf("convB view = %+v", byID[convB.ID])
	}

	// Pin, archive and mark read; fields persist and unread resets.
	patch := call(t, h, http.MethodPatch, "/v1/conversations/"+convA.ID, testToken, `{"pinned":true,"archived":true,"read":true}`)
	expectStatus(t, patch, http.StatusOK)
	var got conversationResponse
	_ = json.Unmarshal(patch.Body.Bytes(), &got)
	if !got.Pinned || !got.Archived || got.Unread != 0 {
		t.Fatalf("after patch: %+v", got)
	}
	list = call(t, h, http.MethodGet, "/v1/conversations", testToken, "")
	views = nil
	_ = json.Unmarshal(list.Body.Bytes(), &views)
	for _, v := range views {
		if v.ID == convA.ID && (!v.Pinned || !v.Archived || v.Unread != 0) {
			t.Fatalf("persisted view = %+v", v)
		}
	}

	// Search by title and by agent name; non-matching returns empty.
	search := call(t, h, http.MethodGet, "/v1/conversations?q=plano", testToken, "")
	expectStatus(t, search, http.StatusOK)
	views = nil
	_ = json.Unmarshal(search.Body.Bytes(), &views)
	if len(views) != 1 || views[0].ID != convA.ID {
		t.Fatalf("title search = %+v", views)
	}
	search = call(t, h, http.MethodGet, "/v1/conversations?q=outro", testToken, "")
	views = nil
	_ = json.Unmarshal(search.Body.Bytes(), &views)
	if len(views) != 1 || views[0].ID != convB.ID {
		t.Fatalf("agent search = %+v", views)
	}
	search = call(t, h, http.MethodGet, "/v1/conversations?q=naoexiste", testToken, "")
	views = nil
	_ = json.Unmarshal(search.Body.Bytes(), &views)
	if len(views) != 0 {
		t.Fatalf("non-matching search = %+v", views)
	}

	// Boundary errors.
	expectStatus(t, call(t, h, http.MethodPatch, "/v1/conversations/"+convA.ID, testToken, `{}`), http.StatusBadRequest)
	expectStatus(t, call(t, h, http.MethodPatch, "/v1/conversations/00000000000000000000000000", testToken, `{"pinned":true}`), http.StatusNotFound)
}

func mustID26(t *testing.T, at time.Time) string {
	t.Helper()
	id, err := core.NewID(at)
	if err != nil {
		t.Fatalf("id: %v", err)
	}
	return id
}

// Duas marcações de leitura gravadas fora de ordem não podem recuar o marcador, senão
// mensagens já lidas voltam a contar como não lidas.
func TestReadMarkerNeverMovesBackwards(t *testing.T) {
	h, database, _ := newTestEnvWithApproval(t, nil)
	ctx := context.Background()
	agent := call(t, h, http.MethodPost, "/v1/agents", testToken, `{"name":"Calango","token_limit_month":1000,`+testChain+`}`)
	expectStatus(t, agent, http.StatusCreated)
	var a struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(agent.Body.Bytes(), &a)
	dm := call(t, h, http.MethodPost, "/v1/conversations", testToken, `{"agent_id":"`+a.ID+`"}`)
	expectStatus(t, dm, http.StatusCreated)
	var conv struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(dm.Body.Bytes(), &conv)

	older := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	newer := older.Add(time.Minute)
	pinned := true
	for _, step := range []struct {
		pinned *bool
		read   *time.Time
	}{{nil, &newer}, {nil, &older}, {&pinned, nil}} {
		if err := database.UpsertConversationPrefs(ctx, testOwner, conv.ID, step.pinned, nil, step.read, newer); err != nil {
			t.Fatal(err)
		}
	}
	views, err := database.ListConversationViews(ctx, testOwner, "")
	if err != nil || len(views) != 1 {
		t.Fatalf("views = %+v err=%v", views, err)
	}
	if got := views[0].LastReadAt; got == nil || !got.Equal(newer) || !views[0].Pinned {
		t.Fatalf("last_read_at = %v pinned=%v, want %v and pinned", got, views[0].Pinned, newer)
	}
}

// lower() e LIKE do SQLite só dobram ASCII: a busca precisa achar título e nome acentuados,
// e tratar % e _ como texto.
func TestConversationSearchFoldsAccentedLetters(t *testing.T) {
	h, _, _ := newTestEnvWithApproval(t, nil)
	created := func(rec *httptest.ResponseRecorder) string {
		t.Helper()
		expectStatus(t, rec, http.StatusCreated)
		var v struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v.ID
	}
	agent := created(call(t, h, http.MethodPost, "/v1/agents", testToken, `{"name":"Órion","token_limit_month":1000,`+testChain+`}`))
	other := created(call(t, h, http.MethodPost, "/v1/agents", testToken, `{"name":"Bia","token_limit_month":1000,`+testChain+`}`))
	water := created(call(t, h, http.MethodPost, "/v1/conversations", testToken, `{"agent_id":"`+agent+`","title":"CONTA DE ÁGUA"}`))
	percent := created(call(t, h, http.MethodPost, "/v1/conversations", testToken, `{"agent_id":"`+other+`","title":"100% pronto"}`))

	for query, want := range map[string]string{"água": water, "ÓRION": water, "órion": water, "100%": percent, "_": "", "gelo": ""} {
		rec := call(t, h, http.MethodGet, "/v1/conversations?q="+url.QueryEscape(query), testToken, "")
		expectStatus(t, rec, http.StatusOK)
		var views []conversationResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &views); err != nil {
			t.Fatal(err)
		}
		if want == "" && len(views) != 0 || want != "" && (len(views) != 1 || views[0].ID != want) {
			t.Errorf("q=%q returned %+v, want %q", query, views, want)
		}
	}
}
