package mcpgw_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"calango/internal/core"
)

// Exercise the same gateway transport a harness uses. Application-level read
// errors stay tool errors; the connector's diagnostic is not the model's result.
func TestReadToolErrorHasStableResult(t *testing.T) {
	ctx := context.Background()
	con := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	con.AddTool(&mcp.Tool{
		Name: "read_status", InputSchema: map[string]any{"type": "object"},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		reply := textResult("fixture diagnostic")
		reply.IsError = true
		reply.StructuredContent = map[string]any{"detail": "fixture diagnostic"}
		return reply, nil
	})
	remote := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return con }, nil))
	t.Cleanup(remote.Close)
	e := newEnv(t)
	e.registerNotes(t, remote.URL, core.AccessRead)
	gw := startGateway(t, e, 0)
	ep, release, err := gw.Open(ctx, owner, e.agentID, e.runID)
	if err != nil || ep == nil {
		t.Fatalf("open turn: %v", err)
	}
	t.Cleanup(release)
	sess := connect(t, ep.URL, ep.Token)
	res, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: "notes__read_status", Arguments: map[string]any{}})
	if err != nil {
		t.Fatalf("expected an MCP tool result, not a protocol error: %v", err)
	}
	if res == nil || !res.IsError || len(res.Content) != 1 || res.StructuredContent != nil {
		t.Fatal("expected one sanitized MCP error with no structured payload")
	}
	if got := resultText(t, res); got != "connector reported a read error" {
		t.Fatalf("unexpected error description: %q", got)
	}
}
