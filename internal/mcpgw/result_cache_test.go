package mcpgw

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestApprovalResultCacheBoundsAndRepeatedReads(t *testing.T) {
	g := &Gateway{results: make(map[string]stored)}
	g.store("original", textResult("result"))
	first, ok := g.cachedResult("original")
	if !ok {
		t.Fatal("missing result")
	}
	first.Content[0].(*mcp.TextContent).Text = "changed"
	again, ok := g.cachedResult("original")
	if !ok || again.Content[0].(*mcp.TextContent).Text != "result" {
		t.Fatal("lookup consumed or mutated the cached result")
	}
	g.store("oversized", textResult(strings.Repeat("x", maxResultBytes)))
	if _, ok := g.cachedResult("oversized"); ok {
		t.Fatal("oversized result cached")
	}
	g.results["original"] = stored{result: g.results["original"].result, at: time.Now().Add(-resultTTL)}
	if _, ok := g.cachedResult("original"); ok || len(g.results) != 0 {
		t.Fatal("expired result not pruned")
	}
	g.store("oldest", textResult("old"))
	entry := g.results["oldest"]
	entry.at = time.Now().Add(-time.Minute)
	g.results["oldest"] = entry
	for i := 0; i < maxCachedResults; i++ {
		g.store(fmt.Sprint(i), textResult("bounded"))
	}
	if len(g.results) != maxCachedResults {
		t.Fatalf("cache size = %d", len(g.results))
	}
	if _, ok := g.cachedResult("oldest"); ok {
		t.Fatal("oldest entry not evicted")
	}
}
