package api

import (
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"calango/internal/core"
	"calango/internal/events"
	"calango/internal/maestro"
	"calango/internal/providers"
	"calango/internal/routines"
)

const (
	// eventWriteWait bounds one write. A client that cannot take a frame in time is disconnected.
	eventWriteWait = 10 * time.Second
	// eventPongWait is how long a client may stay silent before it counts as gone.
	eventPongWait = 60 * time.Second
	// eventPingPeriod keeps idle connections open through proxies. It must stay below eventPongWait.
	eventPingPeriod = 25 * time.Second
)

// eventsUpgrader accepts any origin. Access control is the bearer token in the
// Authorization header: browsers do not send it on cross-site WebSocket handshakes.
var eventsUpgrader = websocket.Upgrader{
	CheckOrigin: func(*http.Request) bool { return true },
}

// eventFrame is one JSON message on /v1/events.
type eventFrame struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// stepEventData carries a step with its run id, so a client can route it without a lookup.
type stepEventData struct {
	RunID string `json:"run_id"`
	stepResponse
}

func (h *handler) registerEvents(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/events", h.need(core.PermRead, h.streamEvents))
}

// streamEvents upgrades the request to a WebSocket and pushes the owner's
// conversation events until the client leaves, goes silent, or falls too far
// behind. Nothing is replayed: after a reconnect the client reloads
// conversations and runs over the REST API.
func (h *handler) streamEvents(w http.ResponseWriter, r *http.Request) {
	// Subscribe before the upgrade. The client receives 101 only after the
	// subscription exists, so no event published after the handshake is missed.
	sub := h.events.Subscribe(h.ownerID)
	defer sub.Close()

	conn, err := eventsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		// Upgrade has already answered the request with an HTTP error.
		return
	}
	defer conn.Close()

	// Authentication must remain valid for the lifetime of the socket (cookie,
	// paired device bearer, and local token), not only at upgrade.
	sess := webSessionOf(r.Context())
	p := principalOf(r.Context())
	active := func() bool {
		if sess != nil {
			if !h.webSessions.active(sess) {
				return false
			}
			if sess.remoteID != "" {
				return h.remoteAccess.valid(r.Context(), sess.remoteID, sess.scope)
			}
			device, err := h.devices.CheckTokenForOwner(r.Context(), h.ownerID, sess.token)
			if err != nil || device.ID != sess.deviceID || !device.Scope.Allows(core.PermRead) {
				h.webSessions.removeByKey(sess.digest)
				return false
			}
			return true
		}
		if p.isLocal {
			return h.localToken.Matches(p.token)
		}
		if p.token == "" {
			return false
		}
		device, err := h.devices.CheckTokenForOwner(r.Context(), h.ownerID, p.token)
		return err == nil && device.ID == p.deviceID && device.Scope.Allows(core.PermRead)
	}
	closeUnauthorized := func() {
		_ = conn.WriteControl(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "session expired or revoked"),
			time.Now().Add(eventWriteWait))
	}

	// Clients send nothing. Reading exists to process pongs and to notice closes.
	if err := conn.SetReadDeadline(time.Now().Add(eventPongWait)); err != nil {
		return
	}
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(eventPongWait))
	})
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	ticker := time.NewTicker(eventPingPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-gone:
			return
		case ev, ok := <-sub.C:
			if !ok {
				_ = conn.WriteControl(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseTryAgainLater, "too slow: reconnect and reload state"),
					time.Now().Add(eventWriteWait))
				return
			}
			if !active() {
				closeUnauthorized()
				return
			}
			data, known := eventDataOf(ev)
			if !known {
				continue
			}
			if err := conn.SetWriteDeadline(time.Now().Add(eventWriteWait)); err != nil {
				return
			}
			if err := conn.WriteJSON(eventFrame{Type: ev.Type, Data: data}); err != nil {
				return
			}
		case <-ticker.C:
			if !active() {
				closeUnauthorized()
				return
			}
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(eventWriteWait)); err != nil {
				return
			}
		}
	}
}

// eventDataOf converts a published change into its API shape. Unknown payloads are skipped.
func eventDataOf(ev events.Event) (any, bool) {
	switch d := ev.Data.(type) {
	case core.Message:
		return messageOf(d), true
	case core.Run:
		return runOf(d), true
	case core.Step:
		return stepEventData{
			RunID: d.RunID,
			stepResponse: stepResponse{
				ID: d.ID, Seq: d.Seq, Kind: d.Kind, Payload: d.Payload, CreatedAt: d.CreatedAt,
			},
		}, true
	case providers.CapacityView:
		if ev.Type == events.TypeCapacityChanged {
			return d, true
		}
	case maestro.Status, maestro.Release:
		switch ev.Type {
		case events.TypeMaestroUpdated, events.TypeMaestroUpdateAvailable:
			return d, true
		}
	case map[string]string:
		if ev.Type == events.TypeMaestroUpdateFailed && d["result"] == "failed" {
			return d, true
		}
	case routines.Event:
		return d, true
	}
	return nil, false
}
