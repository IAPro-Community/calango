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
	"log"
	"net"
	"net/http"
	"net/netip"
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
	// webLoginFailureLimit bounds failed logins per origin in webLoginFailureWindow. Only a
	// failure counts, so a person who mistypes a code once still pairs right after.
	webLoginFailureLimit  = 5
	webLoginFailureWindow = time.Minute
)

// failureLimiter counts failed attempts per origin in a sliding window. It is separate
// from the pairing limiter: pairing counts every attempt, a login counts only the ones
// that did not work.
type failureLimiter struct {
	mu     sync.Mutex
	now    func() time.Time
	max    int
	window time.Duration
	hits   map[string][]time.Time
	// lastPrune marks the last sweep, so the map of origins does not grow forever
	// with origins that never come back.
	lastPrune time.Time
}

func newFailureLimiter(max int, window time.Duration, now func() time.Time) *failureLimiter {
	if now == nil {
		now = time.Now
	}
	return &failureLimiter{now: now, max: max, window: window, hits: make(map[string][]time.Time)}
}

// blocked reports whether origin already spent its attempts. It never records.
func (l *failureLimiter) blocked(origin string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recentLocked(origin)) >= l.max
}

// record accounts one failure.
func (l *failureLimiter) record(origin string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.pruneLocked(now)
	l.hits[origin] = append(l.recentLocked(origin), now)
}

// pruneLocked drops the origins whose attempts are all outside the window. An origin
// that never comes back would otherwise keep its entry in the map forever, and a burst
// of origins is exactly what an attacker produces.
func (l *failureLimiter) pruneLocked(now time.Time) {
	if !l.lastPrune.IsZero() && now.Sub(l.lastPrune) < l.window {
		return
	}
	l.lastPrune = now
	cutoff := now.Add(-l.window)
	for origin, ats := range l.hits {
		kept := ats[:0]
		for _, at := range ats {
			if at.After(cutoff) {
				kept = append(kept, at)
			}
		}
		if len(kept) == 0 {
			delete(l.hits, origin)
			continue
		}
		l.hits[origin] = kept
	}
}

// recentLocked drops attempts outside the window and returns the kept ones.
func (l *failureLimiter) recentLocked(origin string) []time.Time {
	cutoff := l.now().Add(-l.window)
	var kept []time.Time
	for _, at := range l.hits[origin] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) == 0 {
		delete(l.hits, origin)
	} else {
		l.hits[origin] = kept
	}
	return kept
}

// webSession is one browser login. Token is the paired device's bearer token and stays in
// this process only: it is never written to a response, a log or a cookie.
type webSession struct {
	remoteID, challengeHash    string
	ownerUntil, challengeUntil time.Time
	id                         string
	digest                     string
	deviceID                   string
	deviceName                 string
	scope                      core.DeviceScope
	token                      string
	csrf                       string
	createdAt                  time.Time
	expiresAt                  time.Time
	lastSeen                   time.Time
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
	// reserved counts slots taken by logins that are still pairing, so the limit is
	// race-free: a slot is never given to two logins.
	reserved int
	// onEnd revokes the paired device of a session that ended by logout, expiry or
	// idleness, so no web device keeps a valid token without a session. It runs
	// outside the lock.
	onEnd func(deviceID string)
}

// notify revokes the devices of ended sessions. The caller must not hold the lock.
func (s *webSessionStore) notify(deviceIDs []string) {
	if s.onEnd == nil {
		return
	}
	for _, id := range deviceIDs {
		if !strings.HasPrefix(id, remoteDevicePrefix) {
			s.onEnd(id)
		}
	}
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
// digest is stored, so a memory dump of the map does not hand out usable cookies. The
// caller must hold a reservation (see reserve): the slot is taken by that reservation, so
// two logins racing for the last slot cannot leave a paired device without a session.
func (s *webSessionStore) create(deviceID, deviceName string, scope core.DeviceScope, token string) (string, *webSession, error) {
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
		lastSeen: now,
	}
	s.mu.Lock()
	ended := s.pruneLocked(now)
	if len(s.sessions) >= s.limit {
		s.mu.Unlock()
		s.notify(ended)
		// The reservation is not consumed here: the caller releases it.
		return "", nil, errors.New("api: too many web sessions; pair again after signing out")
	}
	if token == "" && strings.HasPrefix(deviceID, remoteDevicePrefix) {
		sess.remoteID = strings.TrimPrefix(deviceID, remoteDevicePrefix)
	}
	s.sessions[sess.digest] = sess
	if s.reserved > 0 {
		s.reserved--
	}
	s.mu.Unlock()
	s.notify(ended)
	return sid, sess, nil
}

// reserve takes one slot of the session limit before the device is paired. The
// reservation is what makes the limit race-free: two logins cannot both pass the
// capacity check and then fail, leaving a device without a session. The caller
// releases it when the pairing fails.
func (s *webSessionStore) reserve() bool {
	s.mu.Lock()
	ended := s.pruneLocked(s.now())
	ok := len(s.sessions)+s.reserved < s.limit
	if ok {
		s.reserved++
	}
	s.mu.Unlock()
	s.notify(ended)
	return ok
}

// releaseReservation gives a reserved slot back when the login did not complete.
func (s *webSessionStore) releaseReservation() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reserved > 0 {
		s.reserved--
	}
}

// hasRoom reports whether another session fits. The caller checks it before pairing, so a
// full store never leaves an orphan device behind.
func (s *webSessionStore) hasRoom() bool {
	s.mu.Lock()
	ended := s.pruneLocked(s.now())
	ok := len(s.sessions)+s.reserved < s.limit
	s.mu.Unlock()
	s.notify(ended)
	return ok
}

// lookup resolves a session id and slides its expiry. An expired or idle session is dropped.
func (s *webSessionStore) lookup(sid string) (*webSession, bool) {
	if sid == "" {
		return nil, false
	}
	now := s.now()
	key := digestSecret(sid)
	s.mu.Lock()
	sess, ok := s.sessions[key]
	if !ok {
		s.mu.Unlock()
		return nil, false
	}
	if now.After(sess.expiresAt) || now.Sub(sess.lastSeen) > s.idle {
		delete(s.sessions, key)
		s.mu.Unlock()
		s.notify([]string{sess.deviceID})
		return nil, false
	}
	sess.lastSeen = now
	s.mu.Unlock()
	return sess, true
}

// active checks a previously authenticated session without extending its idle
// lifetime. A background stream is not user activity.
func (s *webSessionStore) active(sess *webSession) bool {
	now := s.now()
	s.mu.Lock()
	current, ok := s.sessions[sess.digest]
	if !ok || current != sess {
		s.mu.Unlock()
		return false
	}
	if now.After(sess.expiresAt) || now.Sub(sess.lastSeen) > s.idle {
		delete(s.sessions, sess.digest)
		s.mu.Unlock()
		s.notify([]string{sess.deviceID})
		return false
	}
	s.mu.Unlock()
	return true
}

// remove ends one session by logout and revokes its device.
func (s *webSessionStore) remove(sid string) {
	if sid == "" {
		return
	}
	s.end(digestSecret(sid))
}

// end drops the session with this digest and revokes its device: the session was
// closed by its user, so the device token has no further use.
func (s *webSessionStore) end(digest string) {
	s.mu.Lock()
	sess, ok := s.sessions[digest]
	delete(s.sessions, digest)
	s.mu.Unlock()
	if ok {
		s.notify([]string{sess.deviceID})
	}
}

// removeByKey drops the session without touching its device. It is for a session
// whose device was already revoked elsewhere.
func (s *webSessionStore) removeByKey(digest string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, digest)
}

// pruneLocked drops expired sessions and returns their devices, which the caller
// revokes with notify after releasing the lock.
func (s *webSessionStore) pruneLocked(now time.Time) []string {
	var ended []string
	for key, sess := range s.sessions {
		if now.After(sess.expiresAt) || now.Sub(sess.lastSeen) > s.idle {
			delete(s.sessions, key)
			ended = append(ended, sess.deviceID)
		}
	}
	return ended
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
	RemoteBoot  string `json:"remote_boot"`
	PairingCode string `json:"pairing_code"`
	DeviceName  string `json:"device_name"`
}

// webSessionResponse describes the session without any credential: the browser keeps the
// cookie and the CSRF token, which is the only secret in the body.
type webSessionResponse struct {
	LocalOwnerAvailable bool   `json:"local_owner_available,omitempty"`
	DeviceName          string `json:"device_name"`
	DeviceID            string `json:"device_id"`
	Scope               string `json:"scope"`
	CSRFToken           string `json:"csrf_token,omitempty"`
	ExpiresAt           string `json:"expires_at"`
	// Timezone is the node's IANA time zone, so the routine schedule is explicit in the UI.
	Timezone string `json:"timezone"`
}

func (h *handler) registerWebSessions(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/web/session", h.currentWebSession)
}

// createWebSession exchanges a pairing code for a session. It is public like /v1/pair, but
// it has its own limit: only failed attempts count, so guessing a code stays bounded per
// origin while a valid code never spends anybody's quota.
func (h *handler) createWebSession(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.webTransportAllowed(r) {
		writeError(w, http.StatusForbidden, codeForbidden, "web sessions require HTTPS outside direct loopback")
		return
	}
	if !h.sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, codeForbidden, "cross-origin session request refused")
		return
	}
	origin := h.origin(r)
	if h.webLoginLimit.blocked(origin) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, codeRateLimited, "too many failed logins; wait a minute")
		return
	}
	var body createWebSessionBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeServiceError(w, err)
		return
	}
	if !h.webSessions.reserve() {
		writeError(w, http.StatusTooManyRequests, codeRateLimited, "too many open sessions; sign out of another browser")
		return
	}
	if body.RemoteBoot != "" {
		if body.PairingCode != "" || body.DeviceName != "" {
			h.webSessions.releaseReservation()
			unauthorized(w)
			return
		}
		h.exchangeRemote(w, r, body.RemoteBoot)
		return
	}
	name := strings.TrimSpace(body.DeviceName)
	if name == "" {
		name = "Navegador"
	}
	paired, err := h.devices.Pair(r.Context(), body.PairingCode, name, "web")
	if err != nil {
		// Só a falha conta no limite: um código válido nunca gasta a cota de ninguém.
		h.webSessions.releaseReservation()
		h.webLoginLimit.record(origin)
		writeServiceError(w, err)
		return
	}
	sid, sess, err := h.webSessions.create(paired.DeviceID, name, paired.Scope, paired.Token)
	if err != nil {
		// A vaga reservada não foi usada: devolva-a e desfaça o pareamento, para o
		// browser não ficar com um dispositivo órfão quando o limite é disputado.
		h.webSessions.releaseReservation()
		if revokeErr := h.devices.Revoke(r.Context(), h.ownerID, h.ownerID, paired.DeviceID); revokeErr != nil {
			log.Printf("api: web login could not revoke the orphan device %s: %v", paired.DeviceID, revokeErr)
		}
		writeServiceError(w, err)
		return
	}
	h.setSessionCookie(w, r, sid, sess.expiresAt)
	writeJSON(w, http.StatusCreated, h.sessionResponse(r, sess, paired.Scope))
}

// currentWebSession returns the session of the caller. The request already passed
// authentication, so a valid cookie is required.
func (h *handler) currentWebSession(w http.ResponseWriter, r *http.Request) {
	sess := webSessionOf(r.Context())
	if sess == nil {
		unauthorized(w)
		return
	}
	writeJSON(w, http.StatusOK, h.sessionResponse(r, sess, sess.scope))
}

// deleteWebSession ends the session and clears the cookie. With a live session it is a
// write and asks for the CSRF token; without one it only clears the cookie, so a logout
// still works after the session expired.
func (h *handler) deleteWebSession(w http.ResponseWriter, r *http.Request) {
	if !h.webTransportAllowed(r) {
		writeError(w, http.StatusForbidden, codeForbidden, "web sessions require HTTPS outside direct loopback")
		return
	}
	if !h.sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, codeForbidden, "cross-origin session request refused")
		return
	}
	// Com uma sessão válida, o logout é uma escrita: exige CSRF como qualquer outra. Sem
	// sessão (cookie expirado ou forjado), só limpa o cookie: logout idempotente.
	if sess, ok := h.webSessionFromRequest(r); ok {
		if !equalSecret(r.Header.Get(webCSRFHeader), sess.csrf) {
			writeError(w, http.StatusForbidden, codeForbidden, "missing or invalid CSRF token")
			return
		}
		h.webSessions.end(sess.digest)
	} else if cookie, err := r.Cookie(webSessionCookie); err == nil {
		h.webSessions.remove(cookie.Value)
	}
	h.clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

// revokeWebDevice revokes the device behind an ended web session. The node itself is
// the actor: the session is gone, so there is no device left to attribute it to.
func (h *handler) revokeWebDevice(deviceID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := h.devices.Revoke(ctx, h.ownerID, h.ownerID, deviceID); err != nil {
		log.Printf("api: could not revoke the device of an ended web session %s: %v", deviceID, err)
	}
}

func (h *handler) sessionResponse(r *http.Request, sess *webSession, scope core.DeviceScope) webSessionResponse {
	zone := time.Local
	if h.loc != nil {
		zone = h.loc
	}
	return webSessionResponse{
		LocalOwnerAvailable: h.localBrowser(r, sess), DeviceName: sess.deviceName,
		DeviceID:  sess.deviceID,
		Scope:     string(scope),
		CSRFToken: sess.csrf,
		ExpiresAt: sess.expiresAt.UTC().Format(time.RFC3339),
		Timezone:  zone.String(),
	}
}

// setSessionCookie writes the HttpOnly cookie. Secure follows the request: HTTPS (directly
// or through a proxy that sets X-Forwarded-Proto) always gets it; plain HTTP gets it too
// unless the host is loopback, so a cookie is never sent over cleartext to a named host.
func (h *handler) setSessionCookie(w http.ResponseWriter, r *http.Request, sid string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     webSessionCookie,
		Value:    sid,
		Path:     "/v1",
		HttpOnly: true,
		Secure:   h.secureCookie(r),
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
		Secure:   h.secureCookie(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

// requestScheme accepts forwarded HTTPS only from an explicitly trusted proxy.
func (h *handler) requestScheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		if ip, err := netip.ParseAddr(peer); err == nil {
			for _, prefix := range h.trusted {
				if prefix.Contains(ip.Unmap()) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
					return "https"
				}
			}
		}
	}
	return "http"
}

// directLoopback is the only cleartext exception. Host alone is attacker-controlled;
// require the actual TCP peer and reject forwarded requests.
func directLoopback(r *http.Request) bool {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(peer)
	if ip == nil || !ip.IsLoopback() {
		return false
	}
	if r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-For") != "" ||
		r.Header.Get("X-Forwarded-Host") != "" || r.Header.Get("X-Forwarded-Proto") != "" {
		return false
	}
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip = net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (h *handler) webTransportAllowed(r *http.Request) bool {
	return h.requestScheme(r) == "https" || directLoopback(r)
}

// secureCookie permits an insecure cookie only for direct HTTP loopback, for the
// local desktop workflow. Remote plaintext requests are rejected before pairing.
func (h *handler) secureCookie(r *http.Request) bool {
	return h.requestScheme(r) == "https" || !directLoopback(r)
}

// sameOriginRequest refuses a browser request whose Origin names another site.
func (h *handler) sameOriginRequest(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host) && strings.EqualFold(u.Scheme, h.requestScheme(r))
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
		// /v1/agents fica de fora: o navegador lista agentes, não cria. Criar agente pelo
		// Web exigiria um portão de aprovação próprio (ver DEV/WEB_PILOTO.md §6).
		switch path {
		case "/v1/conversations", "/v1/routines":
			return true
		}
		return strings.HasPrefix(path, "/v1/conversations/") ||
			strings.HasPrefix(path, "/v1/runs/") ||
			strings.HasPrefix(path, "/v1/approvals/") ||
			strings.HasPrefix(path, "/v1/routines/")
	case http.MethodPatch:
		// A organização de conversas (#220) é escrita do proprietário e não
		// pode tocar autorização, cofre, dispositivos ou outro recurso privilegiado.
		return strings.HasPrefix(path, "/v1/routines/") || strings.HasPrefix(path, "/v1/conversations/")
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
	if !h.webTransportAllowed(r) {
		writeError(w, http.StatusForbidden, codeForbidden, "web sessions require HTTPS outside direct loopback")
		return false
	}
	if !h.sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, codeForbidden, "cross-origin request refused")
		return false
	}
	if !webRouteAllowed(r.Method, r.URL.Path) && !h.ownerWebRequest(r, sess) {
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
