package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"calango/internal/approvals"
	"calango/internal/core"
	"calango/internal/store"
)

// seedApprovalRun creates the agent, conversation and run an approval needs, and returns
// their ids. It mirrors what a real run does before asking for a decision.
func seedApprovalRun(t *testing.T, database *store.Store) (agentID, runID string) {
	t.Helper()
	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	agentID, err := core.NewID(now)
	if err != nil {
		t.Fatalf("agent id: %v", err)
	}
	runID, err = core.NewID(now)
	if err != nil {
		t.Fatalf("run id: %v", err)
	}
	conversationID, err := core.NewID(now)
	if err != nil {
		t.Fatalf("conversation id: %v", err)
	}
	if err := database.InsertAgent(context.Background(), core.Agent{
		ID: agentID, OwnerID: testOwner, Name: "Aprovação", RunOn: core.RunOnPC,
		ApprovalLevel: core.ApprovalSensitive, TokenLimitMonth: 1000, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("insert agent: %v", err)
	}
	if err := database.InsertConversation(context.Background(), core.Conversation{
		ID: conversationID, Kind: "dm", CreatedAt: now,
	}, agentID); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}
	started := now
	if err := database.AdmitRun(context.Background(), nil, core.Run{
		ID: runID, AgentID: agentID, ConversationID: conversationID,
		IdempotencyKey: runID, Trigger: "message", Status: core.RunStatus("running"),
		StartedAt: &started,
	}); err != nil {
		t.Fatalf("insert run: %v", err)
	}
	return agentID, runID
}

// TestApprovalResponseShowsDigestAndReceiptTimes proves the product data the approval
// screen needs is in the answer: the digest of the approved snapshot, the order inside the
// run, the times of decision and expiry, and the receipt state. The internal outcome
// reason stays out of the response.
func TestApprovalResponseShowsDigestAndReceiptTimes(t *testing.T) {
	h, database, approvalSvc := newTestEnvWithApproval(t, nil)
	agentID, runID := seedApprovalRun(t, database)

	action := core.Action{
		Kind: core.ActionConnectorWrite, Target: "notes/create",
		Args: json.RawMessage(`{"title":"groceries"}`),
	}
	digest, err := action.Digest()
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	pending, err := approvalSvc.Request(context.Background(), testOwner, agentID, runID, action)
	if err != nil {
		t.Fatalf("request approval: %v", err)
	}

	list := call(t, h, http.MethodGet, "/v1/approvals", testToken, "")
	expectStatus(t, list, http.StatusOK)
	var listed []approvalResponse
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode approvals: %v", err)
	}
	if len(listed) != 1 {
		t.Fatalf("listed %d approvals, want 1", len(listed))
	}
	got := listed[0]
	if got.Digest != digest {
		t.Fatalf("digest = %q, want %q", got.Digest, digest)
	}
	if got.Seq != pending.Seq || got.Seq != 1 {
		t.Fatalf("seq = %d, want %d", got.Seq, pending.Seq)
	}
	if got.ExpiresAt == "" {
		t.Fatal("approval has no expiry in the answer")
	}
	if got.DecidedAt != "" || got.Outcome != "" {
		t.Fatalf("pending approval shows decision data: decided_at=%q outcome=%q", got.DecidedAt, got.Outcome)
	}
	if got.Target != action.Target || got.Action != string(action.Kind) {
		t.Fatalf("action data = %+v, want kind %q and target %q", got, action.Kind, action.Target)
	}

	// A decisão com executor sem resultado guardado: o recibo é "completed", e o texto
	// interno do motivo não aparece na resposta.
	approvalSvc.SetExecutor(core.ActionConnectorWrite,
		func(_ context.Context, _, _ string, _ core.Action) (approvals.Receipt, error) {
			return approvals.Receipt{Reason: "the action completed; its result could not be retained"}, nil
		})
	decided := call(t, h, http.MethodPost, "/v1/approvals/"+pending.ID+"/decide", testToken, `{"decision":"approve"}`)
	expectStatus(t, decided, http.StatusOK)
	if body := decided.Body.String(); strings.Contains(body, "could not be retained") {
		t.Fatalf("internal outcome reason leaked into the answer: %s", body)
	}
	var after approvalResponse
	if err := json.Unmarshal(decided.Body.Bytes(), &after); err != nil {
		t.Fatalf("decode decision: %v", err)
	}
	if after.Status != string(core.ApprovalApproved) {
		t.Fatalf("decision status = %q, want approved", after.Status)
	}
	if after.DecidedAt == "" {
		t.Fatal("decision answer has no decided_at")
	}
	if after.Digest != digest {
		t.Fatalf("decision digest = %q, want %q", after.Digest, digest)
	}
	// A decisão é devolvida antes do recibo: a execução corre fora do pedido, então o
	// primeiro retorno mostra "aprovada sem recibo" e o recibo chega na consulta seguinte.
	if after.Outcome != "" && after.Outcome != string(core.OutcomeCompleted) {
		t.Fatalf("decision outcome = %q, want empty or completed", after.Outcome)
	}
	receipt := waitForOutcome(t, h, pending.ID, string(core.OutcomeCompleted))
	if receipt.Digest != digest || receipt.DecidedAt == "" {
		t.Fatalf("receipt = %+v, want digest and decided_at", receipt)
	}
}

// waitForOutcome reads the approval until its receipt reaches want (the executor runs in
// its own goroutine, so the receipt never rides the decision response).
func waitForOutcome(t *testing.T, h http.Handler, approvalID, want string) approvalResponse {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		rec := call(t, h, http.MethodGet, "/v1/approvals?status=approved", testToken, "")
		expectStatus(t, rec, http.StatusOK)
		var list []approvalResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatalf("decode approvals: %v", err)
		}
		for _, item := range list {
			if item.ID == approvalID && item.Outcome == want {
				// O contrato expõe o motivo do recibo, mas somente sanitizado e limitado:
				// sem caracteres de controle, dentro do limite e sem quebrar o JSON.
				if len(item.OutcomeReason) > maxOutcomeReason+len("…") {
					t.Fatalf("outcome reason is unbounded: %d chars", len(item.OutcomeReason))
				}
				for _, r := range item.OutcomeReason {
					if r < 0x20 || r == 0x7f {
						t.Fatalf("outcome reason keeps control characters: %q", item.OutcomeReason)
					}
				}
				return item
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("approval %s never reached outcome %q", approvalID, want)
	return approvalResponse{}
}

// TestSanitizeArgsMasksSecrets proves the arguments shown for a decision never carry a
// secret: the model can put a token in a tool call, and the screen must not repeat it.
func TestSanitizeArgsMasksSecrets(t *testing.T) {
	raw := json.RawMessage(`{"path":"notes.md","token":"abc123","nested":{"api_key":"k-9","name":"ok"}}`)
	clean := sanitizeArgs(raw)
	text := string(clean)
	for _, leaked := range []string{"abc123", "k-9"} {
		if strings.Contains(text, leaked) {
			t.Fatalf("sanitized args still carry %q: %s", leaked, text)
		}
	}
	if !strings.Contains(text, redactedValue) {
		t.Fatalf("sanitized args have no redaction marker: %s", text)
	}
	if !strings.Contains(text, "notes.md") || !strings.Contains(text, "ok") {
		t.Fatalf("sanitized args lost useful data: %s", text)
	}

	// Uma lista também é percorrida: um segredo dentro de um array de objetos não pode
	// escapar para a tela só porque não está na raiz dos argumentos.
	list := sanitizeArgs(json.RawMessage(`{"headers":[{"name":"ok","authorization":"Bearer s3cr3t"},{"name":"x"}]}`))
	listText := string(list)
	if strings.Contains(listText, "s3cr3t") {
		t.Fatalf("sanitized args still carry a secret from a list: %s", listText)
	}
	if !strings.Contains(listText, "ok") || !strings.Contains(listText, "x") {
		t.Fatalf("sanitized args lost useful list data: %s", listText)
	}

	// Um corpo que não é objeto de argumentos continua como veio.
	if got := string(sanitizeArgs(json.RawMessage(`"text"`))); got != `"text"` {
		t.Fatalf("non-object args changed: %s", got)
	}
}
