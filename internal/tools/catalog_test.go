package tools_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"calango/internal/core"
	"calango/internal/tools"
)

func TestCatalogReportsReadOnlyHints(t *testing.T) {
	ctx := context.Background()
	ts := remoteServer(t)
	f := newFixture(t)

	c, err := f.svc.Register(ctx, owner, tools.NewConnector{Name: "notes", Transport: core.TransportHTTP, URL: ts.URL})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	list, err := f.svc.Catalog(ctx, owner, c.ID)
	if err != nil {
		t.Fatalf("catalog: %v", err)
	}
	readOnly := map[string]bool{}
	for _, info := range list {
		readOnly[info.Name] = info.ReadOnly
	}
	if len(readOnly) != 2 || !readOnly["read_note"] || readOnly["create_note"] {
		t.Fatalf("catalog read-only flags = %v, want read_note true and create_note false", readOnly)
	}
}

func TestCatalogReportsUnreachableConnectorAsUnavailable(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	c, err := f.svc.Register(ctx, owner, tools.NewConnector{Name: "down", Transport: core.TransportHTTP, URL: "http://127.0.0.1:9/mcp"})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, err := f.svc.Catalog(ctx, owner, c.ID); !errors.Is(err, tools.ErrUnavailable) {
		t.Fatalf("catalog of unreachable connector = %v, want ErrUnavailable", err)
	}
}

func TestCatalogIsOwnerScoped(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	c, err := f.svc.Register(ctx, owner, tools.NewConnector{Name: "down", Transport: core.TransportHTTP, URL: "http://127.0.0.1:9/mcp"})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, err := f.svc.Catalog(ctx, "someone-else", c.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("catalog for another owner = %v, want ErrNotFound", err)
	}
}

func TestFailedProbeKeepsNormalConnectorSession(t *testing.T) {
	ctx := context.Background()
	forward := remoteHandler()
	var starts atomic.Int32
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.Body != nil {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = r.Body.Close()
			r.Body = io.NopCloser(bytes.NewReader(body))
			var request struct{ Method string }
			if json.Unmarshal(body, &request) == nil && request.Method == "initialize" && starts.Add(1) > 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		}
		forward.ServeHTTP(w, r)
	}))
	t.Cleanup(fixture.Close)
	f := newFixture(t)
	c, err := f.svc.Register(ctx, owner, tools.NewConnector{Name: "notes", Transport: core.TransportHTTP, URL: fixture.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Catalog(ctx, owner, c.ID); err != nil {
		t.Fatalf("normal session setup: %v", err)
	}
	if n, err := f.svc.ProbeCatalog(ctx, owner, c.ID); n != 0 || !errors.Is(err, tools.ErrUnavailable) {
		t.Fatalf("failed diagnostic = (%d, %v), want (0, ErrUnavailable)", n, err)
	}
	if res, err := f.svc.CallRemote(ctx, c, "read_note", nil); err != nil || res == nil || res.IsError {
		t.Fatalf("normal session after diagnostic = (%v, %v)", res, err)
	}
	if got := starts.Load(); got != 2 {
		t.Errorf("session starts = %d, want one normal and one failed diagnostic", got)
	}
}
