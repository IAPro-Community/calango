package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/IAPro-Community/IAPro-SDK/remoteconnect"
	"github.com/IAPro-Community/IAPro-SDK/remoteconnect/wsadapter"

	"calango/internal/core"
)

const remoteConnectStreamPath = "/remote-connect/v1/stream"

// RemoteConnectScopes lists the exact Calango device scopes exposed through
// Remote Connect, matching internal/core/device.go.
var RemoteConnectScopes = []string{
	string(core.ScopeRead),
	string(core.ScopeApproveOnly),
	string(core.ScopeFull),
}

// BuildRemoteConnectOperations constructs the typed product operations exposed
// over the IAPro-SDK Remote Connect transport. It reuses the canonical
// remoteconnect.NewSessionOpenOperation contract shared with Nexus.
func BuildRemoteConnectOperations(statusFn func(context.Context) (map[string]any, error), opener remoteconnect.SessionOpenHandler) ([]remoteconnect.Operation, error) {
	if statusFn == nil || opener == nil {
		return nil, errors.New("api: remote connect status and session opener are required")
	}
	sessionOp, err := remoteconnect.NewSessionOpenOperation(RemoteConnectScopes, opener)
	if err != nil {
		return nil, err
	}
	statusOp := remoteconnect.Operation{
		Name:   "status.get",
		Scopes: RemoteConnectScopes,
		Handle: func(ctx context.Context, grant remoteconnect.DeviceGrant, payload json.RawMessage) (json.RawMessage, error) {
			if ctx == nil || ctx.Err() != nil || grant.RevokedAt != 0 || grant.DeviceID == "" {
				return nil, errors.New("remote status operation denied")
			}
			if len(payload) > 0 && string(payload) != "null" {
				return nil, errors.New("remote status operation denied")
			}
			data, err := statusFn(ctx)
			if err != nil {
				return nil, err
			}
			return json.Marshal(data)
		},
	}
	return []remoteconnect.Operation{statusOp, sessionOp}, nil
}

// ComposeRemoteConnect builds an IAPro-SDK HostRuntime and owner API handler
// for Calango using wsadapter.Upgrade and the canonical owner approval queue.
// No listener or tunnel is started here.
func ComposeRemoteConnect(
	origin string,
	identity *remoteconnect.HostIdentity,
	ledger remoteconnect.HostLedger,
	registry remoteconnect.HostRegistry,
	sequence remoteconnect.SequenceAllocator,
	ops []remoteconnect.Operation,
	onRevoke func(deviceID string),
) (*remoteconnect.HostRuntime, http.Handler, error) {
	if err := remoteconnect.ValidateEndpointURL(origin, origin); err != nil {
		return nil, nil, err
	}
	router, err := remoteconnect.NewOperationRouter(ops)
	if err != nil {
		return nil, nil, err
	}
	upgrade, err := wsadapter.Upgrade(origin)
	if err != nil {
		return nil, nil, err
	}
	queue := remoteconnect.NewOwnerApprovalQueue()
	if onRevoke != nil && ledger != nil {
		ledger = notifyingLedger{ledger, onRevoke}
	}
	host, err := remoteconnect.NewHostRuntime(identity, ledger, registry, sequence, origin, upgrade, router, queue.Request)
	if err != nil {
		return nil, nil, err
	}
	innerOwner, err := remoteconnect.NewOwnerHandler(host, queue, RemoteConnectScopes)
	if err != nil {
		return nil, nil, err
	}
	return host, innerOwner, nil
}

func (h *handler) handleRemoteConnectStream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.remoteConnect == nil {
		http.Error(w, "remote connection unavailable", http.StatusServiceUnavailable)
		return
	}
	h.remoteConnect.ServeHTTP(w, r)
}

func (h *handler) handleRemoteConnectOwner(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, sess := principalOf(r.Context()), webSessionOf(r.Context())
	desktop := p.isLocal && directLoopback(r) && (r.Header.Get("Origin") == "" || r.Header.Get("Origin") == "app://calango")
	if !desktop && !h.ownerWebRequest(r, sess) {
		writeError(w, 403, codeForbidden, "local owner required")
		return
	}
	if r.URL.RawPath != "" || r.URL.RawQuery != "" || r.URL.ForceQuery {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if h.remoteConnectOwner == nil {
		http.Error(w, "remote connection unavailable", http.StatusServiceUnavailable)
		return
	}
	op := strings.TrimPrefix(r.URL.Path, ownerPrefix)
	switch op {
	case "challenge":
		if desktop || r.Method != "POST" {
			http.Error(w, "not allowed", http.StatusForbidden)
			return
		}
		h.challengeOwner(w, r, sess)
		return
	case "authorize":
		if !desktop || r.Method != "POST" {
			http.Error(w, "not allowed", http.StatusForbidden)
			return
		}
		h.authorizeOwner(w, r)
		return
	case "config":
		if r.Method != "GET" || h.remoteAccess == nil {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, 200, map[string]string{"origin": h.remoteAccess.origin})
		return
	}
	req := r.Clone(r.Context())
	req.URL.Path = remoteconnect.OwnerAPIPath + op
	h.remoteConnectOwner.ServeHTTP(w, req)
}
