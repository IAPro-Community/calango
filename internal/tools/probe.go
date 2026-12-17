package tools

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	probeTimeout  = 10 * time.Second
	maxProbePages = 16
	maxProbeTools = 512
)

// ProbeCatalog tests only the advertised catalog. A short-lived session keeps
// diagnostics from cancelling pending tool calls on the normal agent session.
func (s *Service) ProbeCatalog(ctx context.Context, ownerID, id string) (int, error) {
	if !s.probeMu.TryLock() {
		return 0, ErrUnavailable
	}
	defer s.probeMu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	c, err := s.Get(ctx, ownerID, id)
	if err != nil {
		return 0, err
	}
	transport, err := transportFor(c)
	if err != nil {
		return 0, ErrUnavailable
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "calango", Version: "1"}, nil)
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return 0, ErrUnavailable
	}
	defer func() { _ = session.Close() }()
	return countProbeCatalog(ctx, session.ListTools)
}

func countProbeCatalog(ctx context.Context, list func(context.Context, *mcp.ListToolsParams) (*mcp.ListToolsResult, error)) (int, error) {
	count := 0
	cursor := ""
	for page := 0; page < maxProbePages; page++ {
		if ctx.Err() != nil {
			return 0, ErrUnavailable
		}
		result, err := list(ctx, &mcp.ListToolsParams{Cursor: cursor})
		if err != nil || result == nil || ctx.Err() != nil || len(result.Tools) > maxProbeTools-count {
			return 0, ErrUnavailable
		}
		count += len(result.Tools)
		if result.NextCursor == "" {
			return count, nil
		}
		cursor = result.NextCursor
	}
	return 0, ErrUnavailable
}
