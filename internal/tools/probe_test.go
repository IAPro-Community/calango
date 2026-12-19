package tools

import (
	"context"
	"errors"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestCountProbeCatalog(t *testing.T) {
	t.Run("counts pages", func(t *testing.T) {
		calls := 0
		count, err := countProbeCatalog(context.Background(), func(_ context.Context, p *mcp.ListToolsParams) (*mcp.ListToolsResult, error) {
			calls++
			if p.Cursor == "" {
				return &mcp.ListToolsResult{NextCursor: "second", Tools: make([]*mcp.Tool, 2)}, nil
			}
			return &mcp.ListToolsResult{Tools: make([]*mcp.Tool, 3)}, nil
		})
		if count != 5 || err != nil || calls != 2 {
			t.Fatalf("count=%d err=%v calls=%d", count, err, calls)
		}
	})
	t.Run("rejects oversized results", func(t *testing.T) {
		count, err := countProbeCatalog(context.Background(), func(context.Context, *mcp.ListToolsParams) (*mcp.ListToolsResult, error) {
			return &mcp.ListToolsResult{Tools: make([]*mcp.Tool, maxProbeTools+1)}, nil
		})
		if count != 0 || !errors.Is(err, ErrUnavailable) {
			t.Fatalf("count=%d err=%v", count, err)
		}
	})
	t.Run("limits empty pages", func(t *testing.T) {
		calls := 0
		count, err := countProbeCatalog(context.Background(), func(context.Context, *mcp.ListToolsParams) (*mcp.ListToolsResult, error) {
			calls++
			return &mcp.ListToolsResult{NextCursor: "next"}, nil
		})
		if count != 0 || !errors.Is(err, ErrUnavailable) || calls != maxProbePages {
			t.Fatalf("count=%d err=%v calls=%d", count, err, calls)
		}
	})
	t.Run("passes cancellation during request", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		count, err := countProbeCatalog(ctx, func(requestCtx context.Context, _ *mcp.ListToolsParams) (*mcp.ListToolsResult, error) {
			cancel()
			return nil, requestCtx.Err()
		})
		if count != 0 || !errors.Is(err, ErrUnavailable) {
			t.Fatalf("count=%d err=%v", count, err)
		}
	})
}
