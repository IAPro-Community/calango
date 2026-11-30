package api

// Web sessions (issue #204). The browser never holds the node token or a device token:
// POST /v1/web/session exchanges a single-use pairing code for an opaque session id kept
// in memory, and the cookie carries only that id. Every subsequent call is authenticated
// by the cookie, checked for CSRF and same-origin, narrowed to a route allowlist (so
// privilege routes such as rotate-token, devices, vault, maestro, PTY and skills stay
// denied no matter the device scope), and only then falls back to the device token that
// the session keeps server-side.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"calango/internal/core"
)

const (
	// webSessionCookie is the only credential the browser stores. It is HttpOnly, so page
	// scripts cannot read it, and SameSite=Strict, so no other origin sends it.
	webSessionCookie = "calango_web_session"
	// webCSRFHeader carries the per-session token that proves the request came from the
	// page itself, not from a cross-site form.
	webCSRFHeader = "X-CSRF-Token"
	// webSessionTTL bounds a session. The user pairs again after it.
	webSessionTTL = 12 * time.Hour
	// webSessionIdle ends a session that was not used for a while.
	webSessionIdle = 2 * time.Hour
	// webSessionLimit bounds concurrent sessions, so a leak cannot grow the map forever.
	webSessionLimit = 32
)

// webSession is one browser login. Token is the paired device's bearer token and stays in
// this process only: it is never written to a response, a log or a cookie.
type webSession struct {
	id         string
	digest     string
	deviceID   string
	deviceName string
	scope      core.DeviceScope
	token      string
	csrf       string
	createdAt  time.Time
	expiresAt  time.Time
	lastSeen   time.Time
	remoteAddr string
}

// webSessionStore keeps the sessions in memory. A daemon restart drops them, so a browser
// must pair again; nothing durable is written that could be replayed.
type webSessionStore struct {
	mu       sync.Mutex
	now      func() time.Time
	ttl      time.Duration
	idle     time.Duration
	limit    int
	sessions map[string]*webSession
}

func newWebSessionStore(now func() time.Time) *webSessionStore {
	if now == nil {
		now = time.Now
	}
	return &webSessionStore{
		now: now, ttl: webSessionTTL, idle: webSessionIdle, limit: webSessionLimit,
		sessions: make(map[string]*webSession),
	}
}

// create registers a session for a paired device and returns the raw session id. Only its
// digest is stored, so a memory dump of the map does not hand out usable cookies.
func (s *webSessionStore) create(deviceID, deviceName string, scope core.DeviceScope, token, remoteAddr string) (string, *webSession, error) {
	sid, err := randomSecret(32)
	if err != nil {
		return "", nil, err
	}
	csrf, err := randomSecret(32)
	if err != nil {
		return "", nil, err
	}
	now := s.now()
	sess := &webSession{
		id: sid, digest: digestSecret(sid), deviceID: deviceID, deviceName: deviceName,
		scope: scope, token: token, csrf: csrf, createdAt: now, expiresAt: now.Add(s.ttl),
		lastSeen: now, remoteAddr: remoteAddr,
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(now)
	if len(s.sessions) >= s.limit {
		return "", nil, errors.New("api: too many web sessions; pair again after signing out")
	}
	s.sessions[sess.digest] = sess
	return sid, sess, nil
}

// hasRoom reports whether another session fits. The caller checks it before pairing, so a
// full store never leaves an orphan device behind.
func (s *webSessionStore) hasRoom() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(s.now())
	return len(s.sessions) < s.limit
}

// lookup resolves a session id and slides its expiry. An expired or idle session is dropped.
func (s *webSessionStore) lookup(sid string) (*webSession, bool) {
	if sid == "" {
		return nil, false
	}
	now := s.now()
	key := digestSecret(sid)
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[key]
	if !ok {
		return nil, false
	}
	if now.After(sess.expiresAt) || now.Sub(sess.lastSeen) > s.idle {
		delete(s.sessions, key)
		return nil, false
	}
	sess.lastSeen = now
	return sess, true
}

// remove ends one session.
func (s *webSessionStore) remove(sid string) {
	if sid == "" {
		return
	}
	key := digestSecret(sid)
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, key)
}

// removeByKey ends the session the request presented, without needing the raw id again.
func (s *webSessionStore) removeByKey(digest string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, digest)
}

// pruneLocked drops expired sessions. The caller holds the lock.
func (s *webSessionStore) pruneLocked(now time.Time) {
	for key, sess := range s.sessions {
		if now.After(sess.expiresAt) || now.Sub(sess.lastSeen) > s.idle {
			delete(s.sessions, key)
		}
	}
}

// count is used by tests and reports.
func (s *webSessionStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sessions)
}

func randomSecret(n int) (string, error) {
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("api: read random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func digestSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// createWebSessionBody is the only public input of the flow: a pairing code and the name
// the browser shows in the device list.
type createWebSessionBody struct {
	PairingCode string `json:"pairing_code"`
	DeviceName  string `json:"device_name"`
}

// webSessionResponse describes the session without any credential: the browser keeps the
// cookie and the CSRF token, which is the only secret in the body.
type webSessionResponse struct {
	DeviceName string `json:"device_name"`
	DeviceID   string `json:"device_id"`
	Scope      string `json:"scope"`
	CSRFToken  string `json:"csrf_token,omitempty"`
	ExpiresAt  string `json:"expires_at"`
	// Timezone is the node's IANA time zone, so the routine schedule is explicit in the UI.
	Timezone string `json:"timezone"`
}

func (h *handler) registerWebSessions(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/web/session", h.currentWebSession)
}

// createWebSession exchanges a pairing code for a session. It is public like /v1/pair and
// shares its rate limit, so guessing a code is bounded per origin.
func (h *handler) createWebSession(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, codeForbidden, "cross-origin session request refused")
		return
	}
	if !h.pairLimit.allow(h.origin(r)) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, codeRateLimited, "too many attempts; wait a minute")
		return
	}
	var body createWebSessionBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeServiceError(w, err)
		return
	}
	if !h.webSessions.hasRoom() {
		writeError(w, http.StatusTooManyRequests, codeRateLimited, "too many open sessions; sign out of another browser")
		return
	}
	name := strings.TrimSpace(body.DeviceName)
	if name == "" {
		name = "Navegador"
	}
	paired, err := h.devices.Pair(r.Context(), body.PairingCode, name, "web")
	if err != nil {
		writeServiceError(w, err)
		return
	}
	sid, sess, err := h.webSessions.create(paired.DeviceID, name, paired.Scope, paired.Token, h.origin(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	h.setSessionCookie(w, r, sid, sess.expiresAt)
	writeJSON(w, http.StatusCreated, h.sessionResponse(sess, paired.Scope))
}

// currentWebSession returns the session of the caller. The request already passed
// authentication, so a valid cookie is required.
func (h *handler) currentWebSession(w http.ResponseWriter, r *http.Request) {
	sess := webSessionOf(r.Context())
	if sess == nil {
		unauthorized(w)
		return
	}
	writeJSON(w, http.StatusOK, h.sessionResponse(sess, sess.scope))
}

// deleteWebSession ends the session and clears the cookie. It is public on purpose: a
// logout must work even when the session already expired, and clearing a cookie is not a
// privilege action.
func (h *handler) deleteWebSession(w http.ResponseWriter, r *http.Request) {
	if !sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, codeForbidden, "cross-origin session request refused")
		return
	}
	if cookie, err := r.Cookie(webSessionCookie); err == nil {
		h.webSessions.remove(cookie.Value)
	}
	h.clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) sessionResponse(sess *webSession, scope core.DeviceScope) webSessionResponse {
	zone := time.Local
	if h.loc != nil {
		zone = h.loc
	}
	return webSessionResponse{
		DeviceName: sess.deviceName,
		DeviceID:   sess.deviceID,
		Scope:      string(scope),
		CSRFToken:  sess.csrf,
		ExpiresAt:  sess.expiresAt.UTC().Format(time.RFC3339),
		Timezone:   zone.String(),
	}
}

// setSessionCookie writes the HttpOnly cookie. Secure follows the request scheme: a node
// behind TLS (or a reverse proxy that sets X-Forwarded-Proto) gets it, a plain loopback
// HTTP origin does not, because the browser would drop it.
func (h *handler) setSessionCookie(w http.ResponseWriter, r *http.Request, sid string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     webSessionCookie,
		Value:    sid,
		Path:     "/v1",
		HttpOnly: true,
		Secure:   secureRequest(r),
		SameSite: http.SameSiteStrictMode,
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
	})
}

func (h *handler) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     webSessionCookie,
		Value:    "",
		Path:     "/v1",
		HttpOnly: true,
		Secure:   secureRequest(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

// secureRequest reports whether the browser reached the node over TLS, directly or through
// a proxy that forwards the scheme.
func secureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// sameOriginRequest refuses a browser request whose Origin names another site. Non-browser
// clients send no Origin, and they still need the session cookie, which they cannot read.
func sameOriginRequest(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if !strings.EqualFold(u.Host, r.Host) {
		return false
	}
	scheme := "http"
	if secureRequest(r) {
		scheme = "https"
	}
	return strings.EqualFold(u.Scheme, scheme) || u.Scheme == ""
}

// webRouteAllowed is the allowlist of routes a cookie session may call. Everything else,
// including rotate-token, pairing codes, devices, vault, provider accounts, maestro, PTY,
// skills and audit export, is denied in the server regardless of the device scope.
func webRouteAllowed(method, path string) bool {
	switch method {
	case http.MethodGet:
		switch path {
		case "/v1/agents", "/v1/provider-accounts", "/v1/usage", "/v1/approvals",
			"/v1/conversations", "/v1/routines", "/v1/events", "/v1/license", "/v1/web/session":
			return true
		}
		return strings.HasPrefix(path, "/v1/conversations/") ||
			strings.HasPrefix(path, "/v1/runs/") ||
			strings.HasPrefix(path, "/v1/routines/")
	case http.MethodPost:
		switch path {
		case "/v1/agents", "/v1/conversations":
			return true
		}
		return strings.HasPrefix(path, "/v1/conversations/") ||
			strings.HasPrefix(path, "/v1/runs/") ||
			strings.HasPrefix(path, "/v1/approvals/") ||
			strings.HasPrefix(path, "/v1/routines/")
	case http.MethodPatch:
		return strings.HasPrefix(path, "/v1/routines/")
	}
	return false
}

// webSessionKey carries the session of the request through the handler chain.
type webSessionKey struct{}

func withWebSession(ctx context.Context, sess *webSession) context.Context {
	return context.WithValue(ctx, webSessionKey{}, sess)
}

func webSessionOf(ctx context.Context) *webSession {
	sess, _ := ctx.Value(webSessionKey{}).(*webSession)
	return sess
}

// webSessionFromRequest returns the session the cookie names, if it is still valid.
func (h *handler) webSessionFromRequest(r *http.Request) (*webSession, bool) {
	cookie, err := r.Cookie(webSessionCookie)
	if err != nil {
		return nil, false
	}
	return h.webSessions.lookup(cookie.Value)
}

// authorizeWebSession enforces origin, CSRF and the route allowlist for a cookie session.
func (h *handler) authorizeWebSession(w http.ResponseWriter, r *http.Request, sess *webSession) bool {
	if !sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, codeForbidden, "cross-origin request refused")
		return false
	}
	if !webRouteAllowed(r.Method, r.URL.Path) {
		writeError(w, http.StatusForbidden, codeForbidden, "this route is not available to the web client")
		return false
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	if !equalSecret(r.Header.Get(webCSRFHeader), sess.csrf) {
		writeError(w, http.StatusForbidden, codeForbidden, "missing or invalid CSRF token")
		return false
	}
	return true
}

// equalSecret compares two tokens without leaking their prefix through timing.
func equalSecret(a, b string) bool {
	if len(a) != len(b) || a == "" {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}
