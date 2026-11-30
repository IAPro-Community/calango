package mcpgw_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"calango/internal/core"
	"calango/internal/mcpgw"
	"calango/internal/tools"
)

// resultServer is a connector whose write tool always answers body and counts how
// many times it was called, so a test can prove the effect happened once.
func resultServer(t *testing.T, body string) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var calls atomic.Int64
	srv := mcp.NewServer(&mcp.Implementation{Name: "notes", Version: "1"}, nil)
	srv.AddTool(&mcp.Tool{
		Name: "create_note", Description: "writes a note", InputSchema: map[string]any{"type": "object"},
	}, func(_ context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		calls.Add(1)
		return textResult(body), nil
	})
	ts := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil))
	t.Cleanup(ts.Close)
	return ts, &calls
}

func waitCompleted(t *testing.T, e *env, id string) core.Approval {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		a, err := e.apps.Get(context.Background(), owner, id)
		if err != nil {
			t.Fatalf("get approval: %v", err)
		}
		if a.Outcome != "" {
			return a
		}
		if time.Now().After(deadline) {
			t.Fatalf("approval %s has no receipt; status %s", id, a.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// approvedWrite runs one approved connector write and returns the approval.
func approvedWrite(t *testing.T, e *env, sess *mcp.ClientSession, args map[string]any) core.Approval {
	t.Helper()
	ctx := context.Background()
	done := make(chan *mcp.CallToolResult, 1)
	go func() {
		res, _ := sess.CallTool(ctx, &mcp.CallToolParams{Name: "notes__create_note", Arguments: args})
		done <- res
	}()
	ap := e.waitPending(t)
	if _, err := e.apps.Decide(ctx, owner, ap.ID, "dev-1", true, false); err != nil {
		t.Fatalf("approve: %v", err)
	}
	res := <-done
	if res == nil || res.IsError {
		t.Fatalf("approved write result = %+v", res)
	}
	return waitCompleted(t, e, ap.ID)
}

// approvedWriteAfterTimeout runs one approved connector write whose waiting call gives
// up before the decision. The payload stays sealed in the store, untouched by any
// reader: this is the situation the durable result exists for, and the one the
// single-consumption policy must not break.
func approvedWriteAfterTimeout(t *testing.T, e *env, sess *mcp.ClientSession, args map[string]any) core.Approval {
	t.Helper()
	ctx := context.Background()
	done := make(chan *mcp.CallToolResult, 1)
	go func() {
		res, _ := sess.CallTool(ctx, &mcp.CallToolParams{Name: "notes__create_note", Arguments: args})
		done <- res
	}()
	ap := e.waitPending(t)
	res := <-done
	if res == nil || res.IsError || !strings.Contains(resultText(t, res), "still pending") {
		t.Fatalf("write before the decision = %+v", res)
	}
	if _, err := e.apps.Decide(ctx, owner, ap.ID, "dev-1", true, false); err != nil {
		t.Fatalf("approve: %v", err)
	}
	return waitCompleted(t, e, ap.ID)
}

func approvalResult(t *testing.T, sess *mcp.ClientSession, id string) *mcp.CallToolResult {
	t.Helper()
	res, err := sess.CallTool(bg, &mcp.CallToolParams{Name: "approval_result", Arguments: map[string]any{"approval_id": id}})
	if err != nil {
		t.Fatalf("approval_result: %v", err)
	}
	return res
}

// bg is the context of the test's own calls; timeouts come from the gateway window.
var bg = context.Background()

type allowCrossRun struct{}

func (allowCrossRun) AllowCrossRun(context.Context, string, string, string, core.Approval) bool {
	return true
}

func TestResultSurvivesRestartWithoutRepeatingWrite(t *testing.T) {
	remote, calls := resultServer(t, `created {"title":"durable"}`)
	e := newEnv(t)
	e.registerNotes(t, remote.URL, core.AccessWrite)
	gw := startGateway(t, e, 100*time.Millisecond)

	ep, release, err := gw.Open(bg, owner, e.agentID, e.runID)
	if err != nil || ep == nil {
		t.Fatalf("open turn: %v", err)
	}
	defer release()
	sess := connect(t, ep.URL, ep.Token)
	// The waiting call gives up before the decision, so nobody has read the payload:
	// this is the recovery case the durable result exists for.
	ap := approvedWriteAfterTimeout(t, e, sess, map[string]any{"title": "durable"})
	if ap.Outcome != core.OutcomeCompleted {
		t.Fatalf("receipt = %+v, want completed", ap)
	}
	if calls.Load() != 1 {
		t.Fatalf("connector calls = %d, want 1", calls.Load())
	}

	// The raw row is an envelope: the payload is not readable at rest.
	row, err := e.st.GetApprovalResult(bg, owner, ap.ID)
	if err != nil {
		t.Fatalf("stored result: %v", err)
	}
	if strings.Contains(row.Ciphertext, "durable") || row.KeyVersion < 1 || row.SizeBytes == 0 {
		t.Fatalf("stored result is not a sealed envelope: %+v", row)
	}

	// A new gateway over the same store has no in-memory payload: this is the restart.
	results, err := mcpgw.NewResults(e.st, e.keys, time.Hour, nil)
	if err != nil {
		t.Fatalf("new results: %v", err)
	}
	restarted := startGatewayWith(t, e, 100*time.Millisecond, results, nil)
	ep2, release2, err := restarted.Open(bg, owner, e.agentID, e.runID)
	if err != nil || ep2 == nil {
		t.Fatalf("open restarted turn: %v", err)
	}
	defer release2()
	sess2 := connect(t, ep2.URL, ep2.Token)

	// The payload survives the restart and is delivered once: the consumption is
	// single, as approved for #57.
	res := approvalResult(t, sess2, ap.ID)
	if res.IsError || resultText(t, res) != `created {"title":"durable"}` {
		t.Fatalf("lookup after restart = %+v", res)
	}
	for i := 0; i < 2; i++ {
		res = approvalResult(t, sess2, ap.ID)
		if res.IsError || !strings.Contains(resultText(t, res), "already retrieved") {
			t.Fatalf("lookup %d after the consumption = %+v", i, res)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("connector calls after lookups = %d, want 1", calls.Load())
	}
	if list, err := e.apps.List(bg, owner, ""); err != nil || len(list) != 1 {
		t.Fatalf("lookups created another approval: %v, %v", list, err)
	}
}

func TestCrossRunResultNeedsAnExplicitPolicy(t *testing.T) {
	remote, _ := resultServer(t, `created {"title":"private"}`)
	e := newEnv(t)
	e.registerNotes(t, remote.URL, core.AccessWrite)
	gw := startGateway(t, e, 10*time.Second)

	ep, release, err := gw.Open(bg, owner, e.agentID, e.runID)
	if err != nil || ep == nil {
		t.Fatalf("open turn: %v", err)
	}
	defer release()
	sess := connect(t, ep.URL, ep.Token)
	// The waiting call gives up before the decision, so the sealed payload stays for
	// the reader that comes later.
	ap := approvedWriteAfterTimeout(t, e, sess, map[string]any{"title": "private"})

	otherRun := strings.Repeat("o", 26)
	other, stop, err := gw.Open(bg, owner, e.agentID, otherRun)
	if err != nil || other == nil {
		t.Fatalf("open other turn: %v", err)
	}
	defer stop()
	res := approvalResult(t, connect(t, other.URL, other.Token), ap.ID)
	if !res.IsError || resultText(t, res) != "approval unavailable in this run" {
		t.Fatalf("default cross-run lookup = %+v", res)
	}

	// Only a configured policy opens a result to another run.
	open := startGatewayWith(t, e, 10*time.Second, e.results, allowCrossRun{})
	other2, stop2, err := open.Open(bg, owner, e.agentID, otherRun)
	if err != nil || other2 == nil {
		t.Fatalf("open policy turn: %v", err)
	}
	defer stop2()
	res = approvalResult(t, connect(t, other2.URL, other2.Token), ap.ID)
	if res.IsError || resultText(t, res) != `created {"title":"private"}` {
		t.Fatalf("policy cross-run lookup = %+v", res)
	}
}

func TestRevokedGrantHidesTheStoredResult(t *testing.T) {
	remote, calls := resultServer(t, `created {"title":"gone"}`)
	e := newEnv(t)
	e.registerNotes(t, remote.URL, core.AccessWrite)
	// A second write grant keeps approval_result advertised after the first is revoked,
	// so the test exercises the grant check instead of a missing tool.
	second, err := e.tools.Register(bg, owner, tools.NewConnector{Name: "notes2", Transport: core.TransportHTTP, URL: remote.URL})
	if err != nil {
		t.Fatalf("register second connector: %v", err)
	}
	if err := e.tools.Grant(bg, owner, e.agentID, second.ID, core.AccessWrite); err != nil {
		t.Fatalf("grant second connector: %v", err)
	}
	gw := startGateway(t, e, 10*time.Second)

	ep, release, err := gw.Open(bg, owner, e.agentID, e.runID)
	if err != nil || ep == nil {
		t.Fatalf("open turn: %v", err)
	}
	defer release()
	sess := connect(t, ep.URL, ep.Token)
	// The waiting call gives up before the decision, so the sealed payload is still
	// stored when the grant is revoked.
	ap := approvedWriteAfterTimeout(t, e, sess, map[string]any{"title": "gone"})

	conns, err := e.tools.List(bg, owner)
	if err != nil || len(conns) != 2 {
		t.Fatalf("list connectors: %v, %v", conns, err)
	}
	for _, conn := range conns {
		if conn.Name == "notes" {
			if err := e.tools.Revoke(bg, owner, e.agentID, conn.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	res := approvalResult(t, sess, ap.ID)
	if !res.IsError || resultText(t, res) != "approval unavailable in this run" {
		t.Fatalf("lookup after revoke = %+v", res)
	}
	if calls.Load() != 1 {
		t.Fatalf("connector calls = %d, want 1", calls.Load())
	}
	if got, err := e.st.GetApprovalResult(bg, owner, ap.ID); err != nil || got.ApprovalID != ap.ID {
		t.Fatalf("result was deleted by the revoke: %+v, %v", got, err)
	}
}

func TestApprovalResultRejectsInvalidInput(t *testing.T) {
	remote, _ := resultServer(t, "ok")
	e := newEnv(t)
	e.registerNotes(t, remote.URL, core.AccessWrite)
	gw := startGateway(t, e, 10*time.Second)
	ep, release, err := gw.Open(bg, owner, e.agentID, e.runID)
	if err != nil || ep == nil {
		t.Fatalf("open turn: %v", err)
	}
	defer release()
	sess := connect(t, ep.URL, ep.Token)

	res, err := sess.CallTool(bg, &mcp.CallToolParams{Name: "approval_result", Arguments: map[string]any{}})
	if err != nil || !res.IsError || !strings.Contains(resultText(t, res), "needs an approval_id") {
		t.Fatalf("missing id = %+v, %v", res, err)
	}
	res = approvalResult(t, sess, strings.Repeat("z", 26))
	if !res.IsError || resultText(t, res) != "approval unavailable in this run" {
		t.Fatalf("unknown id = %+v", res)
	}
}

func TestCorruptStoredResultIsUnavailableWithoutRepeatingTheWrite(t *testing.T) {
	remote, calls := resultServer(t, `created {"title":"fragile"}`)
	e := newEnv(t)
	e.registerNotes(t, remote.URL, core.AccessWrite)
	gw := startGateway(t, e, 10*time.Second)

	ep, release, err := gw.Open(bg, owner, e.agentID, e.runID)
	if err != nil || ep == nil {
		t.Fatalf("open turn: %v", err)
	}
	defer release()
	sess := connect(t, ep.URL, ep.Token)
	// The waiting call gives up before the decision: the sealed payload is still
	// stored when it is corrupted.
	ap := approvedWriteAfterTimeout(t, e, sess, map[string]any{"title": "fragile"})

	if err := e.st.ReplaceApprovalResultCiphertext(bg, ap.ID, `{"v":1,"k":"AA","p":"AA"}`, 1, 1); err != nil {
		t.Fatalf("corrupt stored result: %v", err)
	}
	res := approvalResult(t, sess, ap.ID)
	if res.IsError || !strings.Contains(resultText(t, res), "not available") {
		t.Fatalf("corrupt lookup = %+v", res)
	}
	if calls.Load() != 1 {
		t.Fatalf("connector calls = %d, want 1", calls.Load())
	}
	// An envelope that cannot be opened stays available until it expires; the read
	// never deletes it.
	if _, err := e.st.GetApprovalResult(bg, owner, ap.ID); err != nil {
		t.Fatalf("corrupt result was dropped: %v", err)
	}
	receipt, err := e.apps.Get(bg, owner, ap.ID)
	if err != nil || receipt.Outcome != core.OutcomeCompleted {
		t.Fatalf("receipt after corruption = %+v, %v", receipt, err)
	}
}

func TestOversizedResultCompletesWithoutRepeatingTheWrite(t *testing.T) {
	body := strings.Repeat("x", mcpgw.MaxResultBytes)
	remote, calls := resultServer(t, body)
	e := newEnv(t)
	e.registerNotes(t, remote.URL, core.AccessWrite)
	gw := startGateway(t, e, 10*time.Second)

	ep, release, err := gw.Open(bg, owner, e.agentID, e.runID)
	if err != nil || ep == nil {
		t.Fatalf("open turn: %v", err)
	}
	defer release()
	sess := connect(t, ep.URL, ep.Token)
	ap := approvedWrite(t, e, sess, map[string]any{"title": "big"})
	if ap.Outcome != core.OutcomeCompleted {
		t.Fatalf("receipt = %+v, want completed", ap)
	}
	res := approvalResult(t, sess, ap.ID)
	if res.IsError || !strings.Contains(resultText(t, res), "not available") {
		t.Fatalf("oversized lookup = %+v", res)
	}
	if _, err := e.st.GetApprovalResult(bg, owner, ap.ID); err == nil {
		t.Fatal("oversized result was stored")
	}
	if calls.Load() != 1 {
		t.Fatalf("connector calls = %d, want 1", calls.Load())
	}
	// The explicit reason is on record so an operator sees why the payload is gone.
	if ap.OutcomeReason == "" {
		t.Fatal("oversized completion did not record a reason")
	}
}
