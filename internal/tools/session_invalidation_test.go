package tools

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"calango/internal/core"
	"calango/internal/store"
)

// The SDK sending middleware holds two failures from session A independently.
// The service must preserve the replacement session B when the later one returns.
func TestLateMCPErrorDoesNotInvalidateReplacement(t *testing.T) {
	for _, tc := range []struct {
		name, method string
		want         error
		call         func(context.Context, *Service, core.Connector) error
	}{
		{
			name: "catalog", method: "tools/list", want: ErrUnavailable,
			call: func(ctx context.Context, s *Service, c core.Connector) error {
				_, err := s.RemoteTools(ctx, c)
				return err
			},
		},
		{
			name: "call", method: "tools/call", want: ErrCallFailed,
			call: func(ctx context.Context, s *Service, c core.Connector) error {
				_, err := s.CallRemote(ctx, c, "read_note", nil)
				return err
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			newServer := func() *mcp.Server {
				srv := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
				srv.AddTool(&mcp.Tool{
					Name: "read_note", InputSchema: map[string]any{"type": "object"},
					Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
				}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
					return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "fixture ok"}}}, nil
				})
				return srv
			}
			// The two errors on A are held in the SDK sending middleware, before
			// any transport dispatch. Handshake and other methods pass normally.
			type gate struct {
				entered, release chan struct{}
			}
			gates := []gate{
				{entered: make(chan struct{}), release: make(chan struct{})},
				{entered: make(chan struct{}), release: make(chan struct{})},
			}
			var calls atomic.Int32
			aClient := mcp.NewClient(&mcp.Implementation{Name: "fixture-client", Version: "1"}, nil)
			aClient.AddSendingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
				return func(callCtx context.Context, method string, req mcp.Request) (mcp.Result, error) {
					if method != tc.method {
						return next(callCtx, method, req)
					}
					idx := int(calls.Add(1)) - 1
					if idx >= len(gates) {
						return nil, errors.New("unexpected repeat in fixture")
					}
					close(gates[idx].entered)
					select {
					case <-gates[idx].release:
						return nil, errors.New("synthetic delayed protocol error")
					case <-callCtx.Done():
						return nil, callCtx.Err()
					}
				}
			})
			serverTransport, clientTransport := mcp.NewInMemoryTransports()
			aServer, err := newServer().Connect(ctx, serverTransport, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = aServer.Close() })
			a, err := aClient.Connect(ctx, clientTransport, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = a.Close() })

			// Reconnection uses the actual Service path to a loopback fixture.
			var fail atomic.Bool
			bServer := newServer()
			handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return bServer }, nil)
			remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if fail.Load() {
					http.Error(w, "synthetic protocol error", http.StatusBadGateway)
					return
				}
				handler.ServeHTTP(w, r)
			}))
			t.Cleanup(remote.Close)
			st, err := store.OpenMemory(ctx)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.Close() })
			s, err := NewService(st, time.Now, core.NewID)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(s.Close)
			c, err := s.Register(ctx, "fixture-owner", NewConnector{Name: "fixture", Transport: core.TransportHTTP, URL: remote.URL})
			if err != nil {
				t.Fatal(err)
			}
			s.sessions[c.ID] = a

			current := func() *mcp.ClientSession {
				s.mu.Lock()
				defer s.mu.Unlock()
				return s.sessions[c.ID]
			}
			checkError := func(err error) {
				t.Helper()
				if !errors.Is(err, tc.want) || err.Error() != tc.want.Error() {
					t.Fatalf("error = %v, want sanitized %v", err, tc.want)
				}
			}
			start := func(idx int) <-chan error {
				t.Helper()
				done := make(chan error, 1)
				go func() { done <- tc.call(ctx, s, c) }()
				select {
				case <-gates[idx].entered:
				case <-ctx.Done():
					t.Fatalf("call %d did not reach the observed session: %v", idx, ctx.Err())
				}
				return done
			}
			wait := func(done <-chan error) {
				t.Helper()
				select {
				case err := <-done:
					checkError(err)
				case <-ctx.Done():
					t.Fatalf("call did not return: %v", ctx.Err())
				}
			}
			read := func() {
				t.Helper()
				res, err := s.CallRemote(ctx, c, "read_note", nil)
				if err != nil || res == nil || res.IsError || len(res.Content) != 1 {
					t.Fatalf("read fixture: response=%+v err=%v", res, err)
				}
				if msg, ok := res.Content[0].(*mcp.TextContent); !ok || msg.Text != "fixture ok" {
					t.Fatalf("unexpected fixture result: %+v", res.Content)
				}
			}

			first := start(0)
			second := start(1)
			close(gates[0].release)
			wait(first)
			if current() != nil {
				t.Fatal("failure from current session A did not evict A")
			}
			read() // A is gone; this call establishes B.
			b := current()
			if b == nil || b == a {
				t.Fatal("expected replacement session B")
			}

			close(gates[1].release)
			wait(second)
			if current() != b {
				t.Fatal("late error from A evicted replacement session B")
			}
			read()
			if current() != b || calls.Load() != 2 {
				t.Fatal("B was replaced or a failed A operation was repeated")
			}

			fail.Store(true)
			checkError(tc.call(ctx, s, c))
			if current() != nil {
				t.Fatal("failure from current session B did not evict B")
			}
			fail.Store(false)
			read()
			if fresh := current(); fresh == nil || fresh == b || fresh == a {
				t.Fatal("expected a new session after B failed")
			}
		})
	}
}
