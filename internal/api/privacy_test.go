package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"calango/internal/auth"
	"calango/internal/core"
	"calango/internal/devices"
)

func TestPrivateAPIResponsesMustNotBeCached(t *testing.T) {
	h := newTestHandler(t)
	for _, tc := range []struct {
		method, path, token, body string
	}{
		{http.MethodGet, "/v1/agents", testToken, ""},
		{http.MethodGet, "/v1/memories", testToken, ""},
		{http.MethodGet, "/v1/agents", "", ""},
		{http.MethodPost, "/v1/pair", "", "{}"},
	} {
		rec := call(t, h, tc.method, tc.path, tc.token, tc.body)
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s %s: Cache-Control=%q", tc.method, tc.path, got)
		}
	}
}

func TestForeignOwnerDeviceCannotAccessNode(t *testing.T) {
	ctx := context.Background()
	h, database := newTestEnv(t)
	svc, err := devices.NewService(database, time.Now, core.NewID)
	if err != nil {
		t.Fatal(err)
	}
	const foreignOwner = "owner-foreign"
	code, err := svc.CreatePairingCode(ctx, foreignOwner, "foreign-desktop", core.ScopeFull)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := svc.Pair(ctx, code.Code, "Foreign device", "ios")
	if err != nil {
		t.Fatal(err)
	}
	// Both credentials are valid in the same database; authority is not
	// transferable between the owners even with a full-scope device.
	before, err := database.DeviceByDigest(ctx, auth.Digest(foreign.Token))
	if err != nil || before.OwnerID != foreignOwner || !before.LastSeenAt.IsZero() {
		t.Fatal("foreign-device fixture is invalid")
	}
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/v1/agents", ""},
		{http.MethodGet, "/v1/memories", ""},
		{http.MethodGet, "/v1/audit/export", ""},
		{http.MethodPut, "/v1/vault/foreign-write", `{"value":"synthetic"}`},
		{http.MethodPost, "/v1/auth/rotate-token", ""},
	} {
		rec := call(t, h, tc.method, tc.path, foreign.Token, tc.body)
		expectStatus(t, rec, http.StatusUnauthorized)
		if errorCode(t, rec) != "unauthorized" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: unexpected denial", tc.path)
		}
	}
	after, err := database.DeviceByDigest(ctx, auth.Digest(foreign.Token))
	if err != nil || !after.LastSeenAt.IsZero() {
		t.Fatal("denied foreign token changed last seen")
	}

	// The local node token and a paired device of the configured owner
	// continue working. Denied rotation did not replace the local token.
	expectStatus(t, call(t, h, http.MethodGet, "/v1/agents", testToken, ""), http.StatusOK)
	local := pairDevice(t, h, issuePairingCode(t, h, "read"))
	expectStatus(t, call(t, h, http.MethodGet, "/v1/agents", local.Token, ""), http.StatusOK)
	expectStatus(t, call(t, h, http.MethodPut, "/v1/vault/foreign-write", local.Token, `{"value":"synthetic"}`), http.StatusForbidden)
}
