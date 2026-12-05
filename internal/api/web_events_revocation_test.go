package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestWebEventsStopAfterSessionRevocation(t *testing.T) {
	for _, reason := range []string{"logout", "device revoked"} {
		t.Run(reason, func(t *testing.T) {
			h := newTestHandler(t)
			srv := httptest.NewServer(h)
			t.Cleanup(srv.Close)
			convID := createDM(t, h)
			cookie, session := loginWeb(t, h, issuePairingCode(t, h, ""))
			otherCookie, _ := loginWeb(t, h, issuePairingCode(t, h, ""))

			dial := func(c *http.Cookie) *websocket.Conn {
				t.Helper()
				header := http.Header{}
				header.Set("Origin", srv.URL)
				header.Set("Cookie", c.Name+"="+c.Value)
				conn, _, err := websocket.DefaultDialer.Dial(eventsURL(srv), header)
				if err != nil {
					t.Fatalf("dial events: %v", err)
				}
				t.Cleanup(func() { _ = conn.Close() })
				return conn
			}

			revoked := dial(cookie)
			active := dial(otherCookie)
			if reason == "logout" {
				expectStatus(t, webCall(t, h, http.MethodDelete, "/v1/web/session", "", cookie, session.CSRFToken), http.StatusNoContent)
			} else {
				expectStatus(t, call(t, h, http.MethodDelete, "/v1/devices/"+session.DeviceID, testToken, ""), http.StatusNoContent)
			}

			// Publish a new event only after revocation. No frame may reach
			// the revoked browser; the other session must remain connected.
			sendMessage(t, h, convID, "revocation-proof", "after revocation")
			if err := revoked.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, _, err := revoked.ReadMessage(); !websocket.IsCloseError(err, websocket.ClosePolicyViolation) {
				t.Fatalf("revoked socket did not close with policy violation: %v", err)
			}
			if typ, _ := readFrame(t, active); typ != "message.created" {
				t.Fatalf("active socket received %q, want message.created", typ)
			}
		})
	}
}

func TestWebSessionStreamCheckDoesNotExtendIdleLifetime(t *testing.T) {
	now := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	store := newWebSessionStore(func() time.Time { return now })
	sid, sess, err := store.create("dev", "browser", "full", "token")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(webSessionIdle - time.Minute)
	if !store.active(sess) {
		t.Fatal("session expired prematurely")
	}
	now = now.Add(2 * time.Minute)
	if store.active(sess) {
		t.Fatal("stream activity extended the idle lifetime")
	}
	if _, ok := store.lookup(sid); ok {
		t.Fatal("expired session remained available")
	}
}
