package mcpgw_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"calango/internal/core"
)

// allText joins every text content of a result, so a dedupe notice and the recorded
// payload can both be checked.
func allText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	var parts []string
	for _, c := range res.Content {
		tc, ok := c.(*mcp.TextContent)
		if !ok {
			continue
		}
		parts = append(parts, tc.Text)
	}
	return strings.Join(parts, "\n")
}

func writeNote(t *testing.T, sess *mcp.ClientSession, title string) *mcp.CallToolResult {
	t.Helper()
	res, err := sess.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "notes__create_note", Arguments: map[string]any{"title": title},
	})
	if err != nil {
		t.Fatalf("call create_note: %v", err)
	}
	return res
}

func approvalCount(t *testing.T, e *env) int {
	t.Helper()
	list, err := e.apps.List(context.Background(), owner, "")
	if err != nil {
		t.Fatalf("list approvals: %v", err)
	}
	return len(list)
}

// newRun admits another running run for the same agent, with its own conversation.
func (e *env) newRun(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	conv, err := core.NewID(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.InsertConversation(ctx, core.Conversation{ID: conv, Kind: "dm", CreatedAt: time.Now()}, e.agentID); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}
	runID, err := core.NewID(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if err := e.st.AdmitRun(ctx, nil, core.Run{
		ID: runID, AgentID: e.agentID, ConversationID: conv, IdempotencyKey: runID,
		Trigger: "message", Status: core.RunStatus("running"), StartedAt: &started,
	}); err != nil {
		t.Fatalf("admit run: %v", err)
	}
	return runID
}

func TestRepeatedWriteIntentRunsOnce(t *testing.T) {
	remote, calls := resultServer(t, "created note")
	e := newEnv(t)
	e.registerNotes(t, remote.URL, core.AccessWrite)
	gw := startGateway(t, e, 5*time.Second)
	ep, release, err := gw.Open(context.Background(), owner, e.agentID, e.runID)
	if err != nil || ep == nil {
		t.Fatalf("open turn: %v", err)
	}
	defer release()
	sess := connect(t, ep.URL, ep.Token)

	done := make(chan *mcp.CallToolResult, 1)
	go func() { done <- writeNote(t, sess, "same") }()
	ap := e.waitPending(t)
	if _, err := e.apps.Decide(context.Background(), owner, ap.ID, "dev-1", true, false); err != nil {
		t.Fatalf("approve: %v", err)
	}
	first := <-done
	if first.IsError || !strings.Contains(allText(t, first), "created note") {
		t.Fatalf("first write = %+v", first)
	}

	second := writeNote(t, sess, "same")
	if second.IsError || !strings.Contains(allText(t, second), "was not dispatched again") {
		t.Fatalf("second write = %+v", second)
	}
	// The payload was already delivered to the first call: the single-consumption
	// policy approved for #57 does not hand the same result out twice.
	if !strings.Contains(allText(t, second), "already retrieved") {
		t.Fatalf("second write did not report the consumed result: %+v", second)
	}
	if strings.Contains(allText(t, second), "created note") {
		t.Fatalf("second write repeated the consumed payload: %+v", second)
	}
	if calls.Load() != 1 {
		t.Fatalf("connector calls = %d, want 1", calls.Load())
	}
	if n := approvalCount(t, e); n != 1 {
		t.Fatalf("approvals = %d, want 1", n)
	}
}

func TestRepeatedWriteIntentWithAlwaysAllowRunsOnce(t *testing.T) {
	remote, calls := resultServer(t, "created note")
	e := newEnv(t)
	e.registerNotes(t, remote.URL, core.AccessWrite)
	gw := startGateway(t, e, 5*time.Second)
	ep, release, err := gw.Open(context.Background(), owner, e.agentID, e.runID)
	if err != nil || ep == nil {
		t.Fatalf("open turn: %v", err)
	}
	defer release()
	sess := connect(t, ep.URL, ep.Token)

	// The person allows this kind once: the seed write stores the rule.
	done := make(chan *mcp.CallToolResult, 1)
	go func() { done <- writeNote(t, sess, "seed") }()
	seed := e.waitPending(t)
	if _, err := e.apps.Decide(context.Background(), owner, seed.ID, "dev-1", true, true); err != nil {
		t.Fatalf("approve and remember: %v", err)
	}
	<-done
	if calls.Load() != 1 {
		t.Fatalf("seed calls = %d, want 1", calls.Load())
	}

	// Two identical calls now go through the rule with no card, and must still run once.
	first := writeNote(t, sess, "rule")
	if first.IsError || !strings.Contains(allText(t, first), "created note") {
		t.Fatalf("first ruled write = %+v", first)
	}
	second := writeNote(t, sess, "rule")
	if second.IsError || !strings.Contains(allText(t, second), "was not dispatched again") {
		t.Fatalf("second ruled write = %+v", second)
	}
	if calls.Load() != 2 {
		t.Fatalf("connector calls = %d, want 2 (seed plus one ruled write)", calls.Load())
	}
	if n := approvalCount(t, e); n != 2 {
		t.Fatalf("approvals = %d, want 2 (seed plus one ruled write)", n)
	}
}

func TestDifferentWriteIntentsRunNormally(t *testing.T) {
	remote, calls := resultServer(t, "created note")
	e := newEnv(t)
	e.registerNotes(t, remote.URL, core.AccessWrite)
	gw := startGateway(t, e, 5*time.Second)
	ep, release, err := gw.Open(context.Background(), owner, e.agentID, e.runID)
	if err != nil || ep == nil {
		t.Fatalf("open turn: %v", err)
	}
	defer release()
	sess := connect(t, ep.URL, ep.Token)

	for _, title := range []string{"one", "two"} {
		done := make(chan *mcp.CallToolResult, 1)
		go func() { done <- writeNote(t, sess, title) }()
		ap := e.waitPending(t)
		if _, err := e.apps.Decide(context.Background(), owner, ap.ID, "dev-1", true, false); err != nil {
			t.Fatalf("approve %s: %v", title, err)
		}
		if res := <-done; res.IsError {
			t.Fatalf("write %s = %+v", title, res)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("connector calls = %d, want 2", calls.Load())
	}
	if n := approvalCount(t, e); n != 2 {
		t.Fatalf("approvals = %d, want 2", n)
	}
}

func TestConcurrentIdenticalWritesRunOnce(t *testing.T) {
	remote, calls := resultServer(t, "created note")
	e := newEnv(t)
	e.registerNotes(t, remote.URL, core.AccessWrite)
	gw := startGateway(t, e, 5*time.Second)
	ep, release, err := gw.Open(context.Background(), owner, e.agentID, e.runID)
	if err != nil || ep == nil {
		t.Fatalf("open turn: %v", err)
	}
	defer release()
	sess := connect(t, ep.URL, ep.Token)

	var wg sync.WaitGroup
	results := make(chan *mcp.CallToolResult, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- writeNote(t, sess, "twice")
		}()
	}
	ap := e.waitPending(t)
	if _, err := e.apps.Decide(context.Background(), owner, ap.ID, "dev-1", true, false); err != nil {
		t.Fatalf("approve: %v", err)
	}
	wg.Wait()
	close(results)
	delivered := 0
	consumed := 0
	for res := range results {
		text := allText(t, res)
		if res.IsError {
			t.Fatalf("concurrent result = %+v", res)
		}
		// Exactly one caller receives the payload; the other is told the result was
		// already delivered, and neither repeats the external effect.
		if strings.Contains(text, "created note") {
			delivered++
			continue
		}
		if strings.Contains(text, "already retrieved") {
			consumed++
			continue
		}
		t.Fatalf("concurrent result = %+v", res)
	}
	if delivered != 1 || consumed != 1 {
		t.Fatalf("delivered = %d, already consumed = %d, want 1 and 1", delivered, consumed)
	}
	if calls.Load() != 1 {
		t.Fatalf("connector calls = %d, want 1", calls.Load())
	}
	if n := approvalCount(t, e); n != 1 {
		t.Fatalf("approvals = %d, want 1", n)
	}
}

func TestAnotherRunCanRepeatTheIntent(t *testing.T) {
	ctx := context.Background()
	remote, calls := resultServer(t, "created note")
	e := newEnv(t)
	e.registerNotes(t, remote.URL, core.AccessWrite)
	gw := startGateway(t, e, 5*time.Second)

	first, release, err := gw.Open(ctx, owner, e.agentID, e.runID)
	if err != nil || first == nil {
		t.Fatalf("open turn: %v", err)
	}
	defer release()
	sess := connect(t, first.URL, first.Token)
	done := make(chan *mcp.CallToolResult, 1)
	go func() { done <- writeNote(t, sess, "same") }()
	ap := e.waitPending(t)
	if _, err := e.apps.Decide(ctx, owner, ap.ID, "dev-1", true, false); err != nil {
		t.Fatalf("approve: %v", err)
	}
	<-done

	// A different run is a different authority: the same intent is allowed again.
	otherRun := e.newRun(t)
	second, stop, err := gw.Open(ctx, owner, e.agentID, otherRun)
	if err != nil || second == nil {
		t.Fatalf("open second turn: %v", err)
	}
	defer stop()
	otherSess := connect(t, second.URL, second.Token)
	done2 := make(chan *mcp.CallToolResult, 1)
	go func() { done2 <- writeNote(t, otherSess, "same") }()
	next := e.waitPending(t)
	if next.ID == ap.ID {
		t.Fatal("the second run reused the first run's approval")
	}
	if _, err := e.apps.Decide(ctx, owner, next.ID, "dev-1", true, false); err != nil {
		t.Fatalf("approve second: %v", err)
	}
	<-done2
	if calls.Load() != 2 {
		t.Fatalf("connector calls = %d, want 2", calls.Load())
	}
}
