package mcpgw_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"calango/internal/core"
)

func TestWaitingWriteDoesNotConsumeResultAfterGrantRevocation(t *testing.T) {
	const payload = "synthetic-private-completed-result"
	started := make(chan struct{})
	finish := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(finish) }) }
	var calls atomic.Int64
	srv := mcp.NewServer(&mcp.Implementation{Name: "notes", Version: "1"}, nil)
	srv.AddTool(&mcp.Tool{
		Name: "create_note", InputSchema: map[string]any{"type": "object"},
	}, func(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		select {
		case <-finish:
			return textResult(payload), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	remote := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil))
	t.Cleanup(remote.Close)
	e := newEnv(t)
	e.registerNotes(t, remote.URL, core.AccessWrite)
	gw := startGateway(t, e, 15*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ep, release, err := gw.Open(ctx, owner, e.agentID, e.runID)
	if err != nil || ep == nil {
		t.Fatalf("open turn: %v", err)
	}
	defer release()
	sess := connect(t, ep.URL, ep.Token)
	defer unblock()

	type response struct {
		result *mcp.CallToolResult
		err    error
	}
	done := make(chan response, 1)
	go func() {
		res, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: "notes__create_note", Arguments: map[string]any{"title": "test"}})
		done <- response{res, err}
	}()
	ap := e.waitPending(t)
	if _, err := e.apps.Decide(ctx, owner, ap.ID, "dev-1", true, false); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("approved connector did not start")
	}
	conns, err := e.tools.List(ctx, owner)
	if err != nil || len(conns) != 1 {
		t.Fatalf("connectors: %d, %v", len(conns), err)
	}
	if err := e.tools.Revoke(ctx, owner, e.agentID, conns[0].ID); err != nil {
		t.Fatal(err)
	}
	unblock()

	select {
	case got := <-done:
		if got.err != nil || got.result == nil || !got.result.IsError ||
			resultText(t, got.result) != "approval unavailable in this run" {
			t.Fatal("waiting call did not deny delivery after revocation")
		}
	case <-ctx.Done():
		t.Fatal("waiting call did not settle")
	}
	if ap := waitCompleted(t, e, ap.ID); ap.Outcome != core.OutcomeCompleted {
		t.Fatalf("effect outcome = %s, want completed", ap.Outcome)
	}
	row, err := e.st.GetApprovalResult(ctx, owner, ap.ID)
	if err != nil || strings.Contains(row.Ciphertext, payload) {
		t.Fatal("denied delivery must preserve the sealed payload")
	}
	if calls.Load() != 1 {
		t.Fatalf("connector calls = %d, want one", calls.Load())
	}
}
