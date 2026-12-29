package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"calango/internal/core"
	"github.com/IAPro-Community/IAPro-SDK/remoteconnect"
)

const ownerPrefix = "/v1/remote-connect/owner/"
const remoteDevicePrefix = "remote:"

type pendingBoot struct {
	device  string
	scope   core.DeviceScope
	expires time.Time
}

// RemoteAccess binds one configured tunnel to its host ledger. Only digests
// of ephemeral entry codes are retained. No local or device token is issued.
type RemoteAccess struct {
	origin, endpoint, host string
	grants                 remoteconnect.SessionGrantStore
	now                    func() time.Time
	mu                     sync.Mutex
	closed                 atomic.Bool
	boots                  map[string]pendingBoot
	sessions               *webSessionStore
}

func NewRemoteAccess(origin, endpoint, host string, grants remoteconnect.SessionGrantStore) (*RemoteAccess, error) {
	if remoteconnect.ValidateEndpointURL(origin, origin) != nil || remoteconnect.ValidateQuickTunnelURL(endpoint) != nil || host == "" || grants == nil {
		return nil, errors.New("invalid remote configuration")
	}
	return &RemoteAccess{origin: origin, endpoint: endpoint, host: host, grants: grants, now: time.Now, boots: map[string]pendingBoot{}}, nil
}

func (a *RemoteAccess) Open(ctx context.Context, g remoteconnect.DeviceGrant, route string) (remoteconnect.SessionOpenResponse, error) {
	var empty remoteconnect.SessionOpenResponse
	scope := core.DeviceScope(g.Scope)
	if ctx.Err() != nil || g.HostID != a.host || g.DeviceID == "" || g.RevokedAt != 0 || scope.Validate() != nil || (route != "" && route != "/" && route != "/web/") {
		return empty, remoteconnect.ErrRemoteAdmission
	}
	secret, err := randomSecret(32)
	if err != nil {
		return empty, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	for hash, b := range a.boots {
		if !now.Before(b.expires) || b.device == g.DeviceID {
			delete(a.boots, hash)
		}
	}
	if a.closed.Load() || len(a.boots) >= webSessionLimit {
		return empty, remoteconnect.ErrRemoteAdmission
	}
	a.boots[digestSecret(secret)] = pendingBoot{g.DeviceID, scope, now.Add(time.Minute)}
	return remoteconnect.SessionOpenResponse{URL: a.endpoint + "/web/#boot=" + secret, Machine: "Calango"}, nil
}

func (a *RemoteAccess) valid(ctx context.Context, device string, scope core.DeviceScope) bool {
	if a == nil {
		return false
	}
	grant, err := a.grants.Active(ctx, a.host, device)
	return !a.closed.Load() && err == nil && grant.HostID == a.host && grant.DeviceID == device && grant.RevokedAt == 0 && grant.Scope == string(scope)
}

// Close ends this host generation, including previously redeemed browser sessions.
func (a *RemoteAccess) Close() {
	a.closed.Store(true)
	a.revoke("")
}

func (a *RemoteAccess) RevokeSessions(device string) {
	if device != "" {
		a.revoke(device)
	}
}

func (a *RemoteAccess) revoke(device string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for hash, b := range a.boots {
		if device == "" || b.device == device {
			delete(a.boots, hash)
		}
	}
	if s := a.sessions; s != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for key, sess := range s.sessions {
			if sess.remoteID != "" && (device == "" || sess.remoteID == device) {
				delete(s.sessions, key)
			}
		}
	}
}

func (h *handler) exchangeRemote(w http.ResponseWriter, r *http.Request, secret string) {
	a := h.remoteAccess
	if a == nil || !h.remoteOrigin(r) || r.Header.Get("Origin") != a.endpoint || r.URL.RawQuery != "" {
		h.webSessions.releaseReservation()
		unauthorized(w)
		return
	}
	a.mu.Lock()
	key := digestSecret(secret)
	b, found := a.boots[key]
	delete(a.boots, key)
	a.mu.Unlock()
	if !found || !a.now().Before(b.expires) || !a.valid(r.Context(), b.device, b.scope) {
		h.webSessions.releaseReservation()
		unauthorized(w)
		return
	}
	sid, sess, err := h.webSessions.create(remoteDevicePrefix+b.device, "Calango", b.scope, "")
	if err != nil {
		h.webSessions.releaseReservation()
		writeServiceError(w, err)
		return
	}
	// A revocation may have raced the creation of the session.
	if !a.valid(r.Context(), b.device, b.scope) {
		h.webSessions.removeByKey(sess.digest)
		unauthorized(w)
		return
	}
	h.setSessionCookie(w, r, sid, sess.expiresAt)
	writeJSON(w, http.StatusCreated, h.sessionResponse(r, sess, b.scope))
}

func (h *handler) remoteOrigin(r *http.Request) bool {
	return h.remoteAccess != nil && h.requestScheme(r)+"://"+r.Host == h.remoteAccess.endpoint
}

// Authorizing one browser never grants other cookies or paired bearers
// access. The verification code is only useful with the local desktop token.
func (h *handler) localBrowser(r *http.Request, sess *webSession) bool {
	return h.remoteAccess != nil && sess != nil && sess.remoteID == "" && sess.scope == core.ScopeFull && directLoopback(r) && h.sameOriginRequest(r)
}
func (h *handler) ownerWebRequest(r *http.Request, sess *webSession) bool {
	if !strings.HasPrefix(r.URL.Path, ownerPrefix) || !h.localBrowser(r, sess) || !equalSecret(r.Header.Get(webCSRFHeader), sess.csrf) {
		return false
	}
	if r.Method == "POST" && r.URL.Path == ownerPrefix+"challenge" {
		return true
	}
	if r.URL.Path == ownerPrefix+"authorize" {
		return false
	}
	s := h.webSessions
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions[sess.digest] == sess && s.now().Before(sess.ownerUntil)
}

func (h *handler) challengeOwner(w http.ResponseWriter, r *http.Request, sess *webSession) {
	code, err := randomSecret(9)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	s := h.webSessions
	s.mu.Lock()
	now := s.now()
	sess.challengeHash = digestSecret(code)
	sess.challengeUntil = now.Add(time.Minute)
	expires := sess.challengeUntil.Unix()
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{"challenge": code, "expires_at": expires})
}
func (h *handler) authorizeOwner(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Challenge string `json:"challenge"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeServiceError(w, err)
		return
	}
	hash := digestSecret(req.Challenge)
	s := h.webSessions
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for _, sess := range s.sessions {
		if sess.remoteID == "" && sess.scope == core.ScopeFull && equalSecret(hash, sess.challengeHash) && now.Before(sess.challengeUntil) && now.Before(sess.expiresAt) && now.Sub(sess.lastSeen) < s.idle {
			sess.challengeHash = ""
			sess.ownerUntil = now.Add(5 * time.Minute)
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	writeError(w, 409, codeForbidden, "invalid or expired challenge")
}

type notifyingLedger struct {
	remoteconnect.HostLedger
	onRevoke func(string)
}

func (l notifyingLedger) Revoke(ctx context.Context, host, id string, now time.Time) (remoteconnect.DeviceGrant, error) {
	grant, err := l.HostLedger.Revoke(ctx, host, id, now)
	if err == nil {
		l.onRevoke(id)
	}
	return grant, err
}
