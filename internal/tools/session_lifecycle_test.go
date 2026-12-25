package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"calango/internal/core"
	"calango/internal/store"
)

func TestPendingConnectorHandshakeCannotResurrectSession(t *testing.T) {
	for _, operation := range []string{"delete", "close", "cancel"} {
		for _, call := range []string{"catalog", "call"} {
			t.Run(operation+"/"+call, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				entered := make(chan struct{})
				released := make(chan struct{})
				var releaseOnce sync.Once
				release := func() { releaseOnce.Do(func() { close(released) }) }
				var handshakes, dispatches atomic.Int32
				srv := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
				srv.AddTool(&mcp.Tool{Name: "read_note", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
					return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "fixture ok"}}}, nil
				})
				handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil)
				remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method == http.MethodPost {
						body, err := io.ReadAll(r.Body)
						if err != nil {
							http.Error(w, "fixture could not read request", http.StatusBadRequest)
							return
						}
						r.Body = io.NopCloser(bytes.NewReader(body))
						var message struct{ Method string }
						if err := json.Unmarshal(body, &message); err != nil {
							http.Error(w, "fixture could not decode request", http.StatusBadRequest)
							return
						}
						switch message.Method {
						case "initialize":
							if handshakes.Add(1) == 1 {
								close(entered)
								select {
								case <-released:
								case <-ctx.Done():
									http.Error(w, "fixture timeout", http.StatusGatewayTimeout)
									return
								}
							}
						case "tools/list", "tools/call":
							dispatches.Add(1)
						}
					}
					handler.ServeHTTP(w, r)
				}))
				t.Cleanup(remote.Close)
				t.Cleanup(release)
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
				register := func() core.Connector {
					c, err := s.Register(ctx, "fixture-owner", NewConnector{Name: "fixture", Transport: core.TransportHTTP, URL: remote.URL})
					if err != nil {
						t.Fatal(err)
					}
					return c
				}
				c := register()
				invoke := func(callCtx context.Context, conn core.Connector) error {
					if call == "catalog" {
						_, err := s.RemoteTools(callCtx, conn)
						return err
					}
					_, err := s.CallRemote(callCtx, conn, "read_note", nil)
					return err
				}
				current := func(id string) *mcp.ClientSession {
					s.mu.Lock()
					defer s.mu.Unlock()
					return s.sessions[id]
				}
				callCtx, cancelCall := context.WithCancel(ctx)
				defer cancelCall()
				done := make(chan error, 1)
				go func() { done <- invoke(callCtx, c) }()
				select {
				case <-entered:
				case <-ctx.Done():
					t.Fatal("initialize was not observed")
				}
				switch operation {
				case "delete":
					if err := s.Delete(ctx, "other-owner", c.ID); !errors.Is(err, core.ErrNotFound) {
						t.Fatalf("wrong-owner delete: %v", err)
					}
					if err := s.Delete(ctx, c.OwnerID, c.ID); err != nil {
						t.Fatal(err)
					}
				case "close":
					s.Close()
				case "cancel":
					cancelCall()
				}
				release()
				select {
				case err := <-done:
					if !errors.Is(err, ErrUnavailable) || err.Error() != ErrUnavailable.Error() {
						t.Fatalf("pending operation returned %v, want sanitized ErrUnavailable", err)
					}
				case <-ctx.Done():
					t.Fatal("pending operation did not return")
				}
				if current(c.ID) != nil || dispatches.Load() != 0 || handshakes.Load() != 1 {
					t.Fatalf("unexpected cache/remote activity: handshakes=%d dispatches=%d", handshakes.Load(), dispatches.Load())
				}
				if operation != "cancel" {
					if err := invoke(ctx, c); !errors.Is(err, ErrUnavailable) {
						t.Fatalf("stale snapshot returned %v", err)
					}
					if handshakes.Load() != 1 || dispatches.Load() != 0 {
						t.Fatal("stale snapshot dispatched remote traffic")
					}
				}
				if operation == "close" {
					return
				}
				if operation == "delete" {
					old := c
					c = register()
					if c.ID == old.ID {
						t.Fatal("registered replacement reused ID")
					}
				}
				if err := invoke(ctx, c); err != nil {
					t.Fatalf("valid connector did not work: %v", err)
				}
				if current(c.ID) == nil || handshakes.Load() != 2 || dispatches.Load() == 0 {
					t.Fatal("valid connector did not establish a new usable session")
				}
				wrongOwner := c
				wrongOwner.OwnerID = "other-owner"
				prior := dispatches.Load()
				if err := invoke(ctx, wrongOwner); !errors.Is(err, ErrUnavailable) || dispatches.Load() != prior {
					t.Fatal("owner-scoped lookup did not protect an already cached session")
				}
			})
		}
	}
}
