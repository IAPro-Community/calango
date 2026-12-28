package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/IAPro-Community/IAPro-SDK/remoteconnect"
)

func TestRemoteConnectOperationsAndFailClosedRoutes(t *testing.T) {
	ops, err := BuildRemoteConnectOperations(
		func(context.Context) (map[string]any, error) {
			return map[string]any{"status": "ok"}, nil
		},
		func(_ context.Context, g remoteconnect.DeviceGrant, route string) (remoteconnect.SessionOpenResponse, error) {
			return remoteconnect.SessionOpenResponse{URL: "https://calango.example.org/#boot=" + g.DeviceID, Machine: "calango-node"}, nil
		},
	)
	if err != nil {
		t.Fatalf("BuildRemoteConnectOperations: %v", err)
	}
	if len(ops) != 2 {
		t.Fatalf("expected 2 operations, got %d", len(ops))
	}

	// status.get allowed for read, denied for unknown scope or revoked grant.
	raw, err := ops[0].Handle(context.Background(), remoteconnect.DeviceGrant{DeviceID: "d1", Scope: "read"}, json.RawMessage(`null`))
	if err != nil || string(raw) != `{"status":"ok"}` {
		t.Fatalf("status.get got (%s, %v)", string(raw), err)
	}
	if _, err := ops[0].Handle(context.Background(), remoteconnect.DeviceGrant{DeviceID: "d1", Scope: "read", RevokedAt: 10}, json.RawMessage(`null`)); err == nil {
		t.Fatal("expected revoked status.get denied")
	}

	// session.open allowed for approve_only and full; rejected for foreign scope.
	if _, err := ops[1].Handle(context.Background(), remoteconnect.DeviceGrant{DeviceID: "d1", Scope: "approve_only"}, json.RawMessage(`{"route":"/approvals"}`)); err != nil {
		t.Fatalf("expected approve_only session.open allowed, got %v", err)
	}
	if _, err := ops[1].Handle(context.Background(), remoteconnect.DeviceGrant{DeviceID: "d1", Scope: "controller"}, json.RawMessage(`null`)); err == nil {
		t.Fatal("expected Nexus scope rejected on Calango operation")
	}

	// Unenrolled server fails closed with 503 on stream endpoint.
	h, _ := newTestEnv(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, remoteConnectStreamPath, nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("stream status = %d, want 503 when disabled", rec.Code)
	}
}
