package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"calango/internal/core"
)

func TestTaskCreationIsIdempotent(t *testing.T) {
	h := newTestHandler(t)
	body := `{"title":"  Planejar entrega  ","description":"Cenário sintético de tarefa"}`
	first := postWithKey(t, h, "/v1/tasks", "task-create-1", body)
	expectStatus(t, first, http.StatusCreated)
	var created struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		State    string `json:"state"`
		Revision string `json:"revision"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Title != "Planejar entrega" || created.State != "open" || created.Revision != "1" {
		t.Fatalf("created task = %+v", created)
	}
	replayed := postWithKey(t, h, "/v1/tasks", "task-create-1", body)
	expectStatus(t, replayed, http.StatusCreated)
	var same struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(replayed.Body.Bytes(), &same); err != nil {
		t.Fatal(err)
	}
	if same.ID != created.ID {
		t.Fatalf("repeated request created another task: %s != %s", same.ID, created.ID)
	}
	listed := call(t, h, http.MethodGet, "/v1/tasks", testToken, "")
	expectStatus(t, listed, http.StatusOK)
	var tasks []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &tasks); err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].ID != created.ID {
		t.Fatalf("persisted tasks = %+v, want the original task only", tasks)
	}
}

func TestTaskCookieSessionCannotAdmitTaskThroughConversation(t *testing.T) {
	h := newTestHandler(t)
	created := postWithKey(t, h, "/v1/tasks", "task-surface", `{"title":"Desktop-owned work"}`)
	expectStatus(t, created, http.StatusCreated)
	var task taskResponse
	if err := json.Unmarshal(created.Body.Bytes(), &task); err != nil {
		t.Fatal(err)
	}
	conversationID := createDM(t, h)
	cookie, session := loginWeb(t, h, issuePairingCode(t, h, ""))
	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/conversations", "", cookie, ""), http.StatusOK)
	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/tasks", "", cookie, ""), http.StatusForbidden)
	req := httptest.NewRequest(http.MethodPost, webTestOrigin+"/v1/conversations/"+conversationID+"/messages",
		strings.NewReader(`{"body":"Do not expand pilot permissions","task_id":"`+task.ID+`"}`))
	req.Header.Set("Origin", webTestOrigin)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "cookie-task-attempt")
	req.Header.Set(webCSRFHeader, session.CSRFToken)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	expectStatus(t, rec, http.StatusForbidden)
}

func TestTaskHTTPRevisionAndTombstoneHistory(t *testing.T) {
	h := newTestHandler(t)
	created := postWithKey(t, h, "/v1/tasks", "task-life", `{"title":"Initial"}`)
	expectStatus(t, created, http.StatusCreated)
	var task taskResponse
	if err := json.Unmarshal(created.Body.Bytes(), &task); err != nil {
		t.Fatal(err)
	}
	path := "/v1/tasks/" + task.ID
	updated := call(t, h, http.MethodPut, path, testToken, `{"title":"Final","state":"done","revision":"1"}`)
	expectStatus(t, updated, http.StatusOK)
	var final taskResponse
	if err := json.Unmarshal(updated.Body.Bytes(), &final); err != nil {
		t.Fatal(err)
	}
	if final.Revision != 2 || final.State != "done" || final.Title != "Final" {
		t.Fatalf("updated task = %+v", final)
	}
	expectStatus(t, call(t, h, http.MethodPut, path, testToken, `{"title":"Stale","state":"open","revision":"1"}`), http.StatusConflict)
	expectStatus(t, call(t, h, http.MethodPut, path, testToken, `{"title":"Unsafe numeric revision","state":"open","revision":2}`), http.StatusBadRequest)
	expectStatus(t, call(t, h, http.MethodDelete, path, testToken, ""), http.StatusBadRequest)
	expectStatus(t, call(t, h, http.MethodDelete, path+"?revision=1", testToken, ""), http.StatusConflict)
	expectStatus(t, call(t, h, http.MethodDelete, path+"?revision=2", testToken, ""), http.StatusNoContent)
	expectStatus(t, call(t, h, http.MethodGet, path, testToken, ""), http.StatusNotFound)
	expectStatus(t, postWithKey(t, h, "/v1/tasks", "task-life", `{"title":"Must not revive"}`), http.StatusConflict)
	history := call(t, h, http.MethodGet, path+"/history", testToken, "")
	expectStatus(t, history, http.StatusOK)
	var events []taskHistoryResponse
	if err := json.Unmarshal(history.Body.Bytes(), &events); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[0].Action != "task.created" || events[1].Action != "task.updated" || events[2].Action != "task.deleted" || events[2].Facts["revision"] != "3" {
		t.Fatalf("durable task history = %+v", events)
	}
}

func TestTaskCookieSessionCannotControlExistingTaskRun(t *testing.T) {
	h := newTestHandler(t)
	created := postWithKey(t, h, "/v1/tasks", "task-run-surface", `{"title":"Task capability is not a pilot permission"}`)
	expectStatus(t, created, http.StatusCreated)
	var task taskResponse
	if err := json.Unmarshal(created.Body.Bytes(), &task); err != nil {
		t.Fatal(err)
	}
	conversationID := createDM(t, h)
	sent := postWithKey(t, h, "/v1/conversations/"+conversationID+"/messages", "bearer-task-send",
		`{"body":"Authorized bearer request","task_id":"`+task.ID+`"}`)
	expectStatus(t, sent, http.StatusCreated)
	var admitted sendMessageResponse
	if err := json.Unmarshal(sent.Body.Bytes(), &admitted); err != nil {
		t.Fatal(err)
	}
	cookie, session := loginWeb(t, h, issuePairingCode(t, h, ""))
	runPath := "/v1/runs/" + admitted.Run.ID
	expectStatus(t, webCall(t, h, http.MethodGet, runPath, "", cookie, ""), http.StatusForbidden)
	for _, action := range []struct{ suffix, body string }{
		{"/stop", ""},
		{"/retry", `{"instructions":"Unauthorized retry"}`},
		{"/steer", `{"guidance":"Unauthorized guidance"}`},
	} {
		req := httptest.NewRequest(http.MethodPost, webTestOrigin+runPath+action.suffix, strings.NewReader(action.body))
		req.Header.Set("Origin", webTestOrigin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "cookie-"+action.suffix)
		req.Header.Set(webCSRFHeader, session.CSRFToken)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		expectStatus(t, rec, http.StatusForbidden)
	}
	detail := call(t, h, http.MethodGet, runPath, testToken, "")
	expectStatus(t, detail, http.StatusOK)
	var unchanged runDetailResponse
	if err := json.Unmarshal(detail.Body.Bytes(), &unchanged); err != nil {
		t.Fatal(err)
	}
	if unchanged.Status != "running" || unchanged.TaskID != task.ID {
		t.Fatalf("denied cookie operation changed the task run: %+v", unchanged)
	}
}

func TestTaskApprovalCancelAndRestartRetainRealExecution(t *testing.T) {
	remote, remoteCalls := proofRemote(t)
	dir := t.TempDir()
	clock := &proofClock{at: time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)}
	env := newProofEnv(t, dir, clock, true)
	gate := &proofProviderGate{started: make(chan struct{}, 1), release: make(chan struct{})}
	env.provider.gate.Store(gate)
	t.Cleanup(func() { close(gate.release) })
	conn := proofDecode[connectorResponse](t, env.do(t, http.MethodPost, "/v1/connectors",
		fmt.Sprintf(`{"name":"notes","transport":"http","url":%q}`, remote.URL)), http.StatusCreated)
	expectStatus(t, env.do(t, http.MethodPut, "/v1/agents/"+env.agentID+"/tools/"+conn.ID,
		`{"access":"write"}`), http.StatusNoContent)
	task := proofDecode[taskResponse](t, env.do(t, http.MethodPost, "/v1/tasks",
		fmt.Sprintf(`{"title":"Entrega sintética","agent_id":%q}`, env.agentID),
		[2]string{"Idempotency-Key", "task-approval-create"}), http.StatusCreated)
	conv := proofDecode[conversationResponse](t, env.do(t, http.MethodPost, "/v1/conversations",
		fmt.Sprintf(`{"agent_id":%q,"title":"Tarefa com aprovação"}`, env.agentID)), http.StatusCreated)
	sent := proofDecode[sendMessageResponse](t, env.do(t, http.MethodPost,
		"/v1/conversations/"+conv.ID+"/messages", fmt.Sprintf(`{"body":"Criar nota","task_id":%q}`, task.ID),
		[2]string{"Idempotency-Key", "task-approval-run"}), http.StatusCreated)
	select {
	case <-gate.started:
	case <-time.After(5 * time.Second):
		t.Fatal("task execution did not enter the real gateway")
	}
	token := proofOpenTurn(t, env, sent.Run.ID)
	text, isErr := proofCallTool(t, env, token, "notes__create_note", map[string]any{"title": "synthetic-task-note"})
	if isErr || !strings.Contains(text, "still pending") || remoteCalls.Load() != 0 {
		t.Fatalf("unapproved task write: text=%q error=%v effects=%d", text, isErr, remoteCalls.Load())
	}
	closeBody := fmt.Sprintf(`{"title":%q,"agent_id":%q,"state":"done","revision":"1"}`, task.Title, env.agentID)
	expectStatus(t, env.do(t, http.MethodPut, "/v1/tasks/"+task.ID, closeBody), http.StatusConflict)
	expectStatus(t, env.do(t, http.MethodDelete, "/v1/tasks/"+task.ID+"?revision=1", ""), http.StatusConflict)
	approved := proofApprove(t, env, "approve")
	if receipt := waitProofReceipt(t, env, approved.ID); receipt.Outcome != core.OutcomeCompleted {
		t.Fatalf("task approval receipt = %+v", receipt)
	}
	expectStatus(t, env.do(t, http.MethodPost, "/v1/runs/"+sent.Run.ID+"/stop", ""), http.StatusNoContent)
	if run := waitProofRun(t, env, sent.Run.ID); run.Status != string(core.RunStopped) || run.TaskID != task.ID {
		t.Fatalf("cancelled task run = %+v", run)
	}
	env.stop(t)
	restarted := newProofEnv(t, dir, clock, false)
	restored := proofDecode[taskResponse](t,
		restarted.do(t, http.MethodGet, "/v1/tasks/"+task.ID, ""), http.StatusOK)
	if restored.State != core.TaskOpen || restored.Revision != 1 ||
		restored.LatestRunID != sent.Run.ID || restored.LatestRunStatus != core.RunStopped {
		t.Fatalf("restored editorial/execution state = %+v", restored)
	}
	runs := proofDecode[[]runResponse](t,
		restarted.do(t, http.MethodGet, "/v1/tasks/"+task.ID+"/runs", ""), http.StatusOK)
	if len(runs) != 1 || runs[0].ID != sent.Run.ID || runs[0].TaskID != task.ID {
		t.Fatalf("task history after restart = %+v", runs)
	}
	receipts := proofDecode[[]approvalResponse](t,
		restarted.do(t, http.MethodGet, "/v1/approvals?status=approved", ""), http.StatusOK)
	if len(receipts) != 1 || receipts[0].ID != approved.ID || receipts[0].Outcome != string(core.OutcomeCompleted) {
		t.Fatalf("task approval after restart = %+v", receipts)
	}
	if remoteCalls.Load() != 1 || restarted.provider.calls.Load() != 0 {
		t.Fatalf("restart repeated work: effects=%d model calls=%d", remoteCalls.Load(), restarted.provider.calls.Load())
	}
	closed := proofDecode[taskResponse](t,
		restarted.do(t, http.MethodPut, "/v1/tasks/"+task.ID, closeBody), http.StatusOK)
	if closed.State != core.TaskDone || closed.Revision != 2 || closed.LatestRunStatus != core.RunStopped {
		t.Fatalf("explicit completion changed execution history: %+v", closed)
	}
}
