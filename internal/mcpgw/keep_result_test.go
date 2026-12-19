package mcpgw

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"calango/internal/core"
)

// TestKeepResultMeasuresTheSerializedPayload proves the limit that decides is the one
// of the serialized payload, not of the raw content. The content below is under the
// limit, but JSON escapes every quote and doubles its size: the result must not be
// retained, and the reason must say why.
func TestKeepResultMeasuresTheSerializedPayload(t *testing.T) {
	repo := newMemResultStore()
	results := newTestResults(t, repo, testKeys(t, 1), time.Hour, time.Now)
	g := &Gateway{cfg: Config{Results: results}, logger: slog.Default()}

	res := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: strings.Repeat(`"`, MaxResultBytes/2)}}}
	receipt := g.keepResult("owner", core.Approval{ID: "approval-1", AgentID: "agent-1"}, res)
	if receipt.Result != nil {
		t.Fatal("a payload over the serialized limit was retained")
	}
	if receipt.Reason == "" {
		t.Fatal("the completion did not record why the payload was dropped")
	}
	if _, err := repo.GetApprovalResult(context.Background(), "owner", "approval-1"); err == nil {
		t.Fatal("the oversized payload was stored")
	}
}

// TestKeepResultRecordsTheSerializedSize proves the size kept with the receipt is the
// size of what was sealed, so the stored measurement matches the payload.
func TestKeepResultRecordsTheSerializedSize(t *testing.T) {
	repo := newMemResultStore()
	results := newTestResults(t, repo, testKeys(t, 1), time.Hour, time.Now)
	g := &Gateway{cfg: Config{Results: results}, logger: slog.Default()}

	res := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: `{"title":"prova"}`}}}
	receipt := g.keepResult("owner", core.Approval{ID: "approval-2", AgentID: "agent-1"}, res)
	if receipt.Result == nil {
		t.Fatalf("the payload was not retained: %s", receipt.Reason)
	}
	payload, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Result.SizeBytes != int64(len(payload)) {
		t.Fatalf("size recorded = %d, want the serialized size %d", receipt.Result.SizeBytes, len(payload))
	}
}
