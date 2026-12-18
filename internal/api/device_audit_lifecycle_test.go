package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"calango/internal/auth"
	"calango/internal/core"
)

func TestDeviceAuditLifecycleDoesNotExportCredentials(t *testing.T) {
	ctx := context.Background()
	h, database := newTestEnv(t)
	code := issuePairingCode(t, h, "read")
	device := pairDevice(t, h, code)
	path := "/v1/devices/" + device.DeviceID

	// A read-scoped device may not revoke itself, and an already-consumed
	// pairing code may not create another device or an audit success.
	expectStatus(t, call(t, h, http.MethodDelete, path, device.Token, ""), http.StatusForbidden)
	replay := fmt.Sprintf(`{"code":%q,"device_name":"Replay","platform":"ios"}`, code)
	expectStatus(t, call(t, h, http.MethodPost, "/v1/pair", "", replay), http.StatusUnauthorized)
	expectStatus(t, call(t, h, http.MethodDelete, path, testToken, ""), http.StatusNoContent)
	expectStatus(t, call(t, h, http.MethodDelete, path, testToken, ""), http.StatusNoContent)
	expectStatus(t, call(t, h, http.MethodGet, "/v1/agents", device.Token, ""), http.StatusUnauthorized)

	for _, want := range []struct {
		action  string
		actor   string
		subject string
		key     string
		value   string
	}{
		{"pairing_code.created", testDeviceID, "pairing_code", "scope", "read"},
		{"device.paired", device.DeviceID, device.DeviceID, "platform", "ios"},
		{"device.revoked", testDeviceID, device.DeviceID, "", ""},
	} {
		events, err := database.ListAudit(ctx, want.action)
		if err != nil || len(events) != 1 {
			t.Fatalf("%s: want one event, got %d (%v)", want.action, len(events), err)
		}
		ev := events[0]
		if ev.ActorKind != "device" || ev.ActorID != want.actor || ev.Subject != want.subject {
			t.Fatalf("%s: unexpected actor or subject", want.action)
		}
		if want.key == "" {
			if len(ev.Facts) != 0 {
				t.Fatalf("%s: unexpected facts", want.action)
			}
		} else if len(ev.Facts) != 1 || ev.Facts[want.key] != want.value {
			t.Fatalf("%s: unexpected facts", want.action)
		}
	}
	verification, err := database.VerifyAudit(ctx)
	if err != nil || verification.FirstBreak != nil {
		t.Fatalf("audit chain failed verification: %v", err)
	}

	for _, format := range []string{"jsonl", "csv"} {
		rec := call(t, h, http.MethodGet, "/v1/audit/export?format="+format, testToken, "")
		expectStatus(t, rec, http.StatusOK)
		body := rec.Body.String()
		for _, forbidden := range []string{code, core.NormalizePairingCode(code), device.Token, testToken,
			auth.Digest(core.NormalizePairingCode(code)), auth.Digest(device.Token)} {
			if forbidden != "" && strings.Contains(body, forbidden) {
				t.Fatalf("%s export leaked credential material", format)
			}
		}
		for _, action := range []string{"pairing_code.created", "device.paired", "device.revoked"} {
			if !strings.Contains(body, action) {
				t.Fatalf("%s export missing %s", format, action)
			}
		}
	}
}
