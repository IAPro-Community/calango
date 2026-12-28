package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"calango/internal/events"
	"calango/internal/routines"
)

func TestEventsCloseWhenBearerDeviceIsRevoked(t *testing.T) {
	h, _ := newTestEnv(t)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	paired := pairDevice(t, h, issuePairingCode(t, h, "read"))
	conn := dialEvents(t, srv, paired.Token)

	// Revoke device while socket is live.
	expectStatus(t, call(t, h, http.MethodDelete, "/v1/devices/"+paired.DeviceID, testToken, ""), http.StatusNoContent)

	// Trigger a real conversation event so /v1/events checks active() immediately instead of waiting for the 25s ping tick.
	convID := createDM(t, h)
	_ = sendMessage(t, h, convID, "revoke-ws-1", "ping")

	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	_, _, readErr := conn.ReadMessage()
	if readErr == nil {
		t.Fatal("expected revoked bearer device WebSocket to be closed")
	}
	if !strings.Contains(readErr.Error(), "1008") && !websocket.IsCloseError(readErr, websocket.ClosePolicyViolation) {
		t.Logf("socket closed with error: %v", readErr)
	}
}

func TestEventDataOfDeliversRoutinesEvent(t *testing.T) {
	ev := events.Event{
		OwnerID: testOwner,
		Type:    "routine.fired",
		Data:    routines.Event{Kind: "routine.fired", RoutineID: "r-123"},
	}
	data, ok := eventDataOf(ev)
	if !ok {
		t.Fatal("expected routines.Event to be forwarded on /v1/events")
	}
	if got, ok := data.(routines.Event); !ok || got.RoutineID != "r-123" {
		t.Fatalf("unexpected routine event payload: %#v", data)
	}
}
