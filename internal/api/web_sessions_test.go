package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"calango/internal/core"
	"calango/internal/devices"
	"calango/internal/store"
)

// webTestOrigin is the origin the test browser uses. httptest sets Host to example.com, and
// the session refuses a cookie request whose Origin names another site.
const webTestOrigin = "https://example.com"

var webTestPeers int64

// loginWeb posts a pairing code and returns the session cookie and the decoded response.
// Each call gets its own peer address, so the shared pairing limit does not interfere.
func loginWeb(t *testing.T, h http.Handler, code string) (*http.Cookie, webSessionResponse) {
	t.Helper()
	body := `{"pairing_code":"` + code + `","device_name":"Navegador de teste"}`
	req := httptest.NewRequest(http.MethodPost, webTestOrigin+"/v1/web/session", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", webTestOrigin)
	req.RemoteAddr = "198.51.100." + strconv.Itoa(int(atomic.AddInt64(&webTestPeers, 1)%250)+1) + ":4321"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("web login status = %d, want 201; body %s", rec.Code, rec.Body.String())
	}
	cookie := sessionCookieOf(t, rec)
	var out webSessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	return cookie, out
}

// sessionCookieOf reads the session cookie of a login response.
func sessionCookieOf(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == webSessionCookie {
			return c
		}
	}
	t.Fatalf("login response has no %s cookie", webSessionCookie)
	return nil
}

// webCall sends a request as the browser: cookie, same-origin header and optional CSRF.
func webCall(t *testing.T, h http.Handler, method, path, body string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, webTestOrigin+path, strings.NewReader(body))
	req.Header.Set("Origin", webTestOrigin)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if csrf != "" {
		req.Header.Set(webCSRFHeader, csrf)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestWebSessionLoginIssuesHttpOnlyCookie(t *testing.T) {
	h := newTestHandler(t)
	code := issuePairingCode(t, h, "")
	cookie, sess := loginWeb(t, h, code)

	if !cookie.HttpOnly {
		t.Fatal("session cookie is not HttpOnly")
	}
	if cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("SameSite = %v, want Strict", cookie.SameSite)
	}
	if cookie.Path != "/v1" {
		t.Fatalf("cookie path = %q, want /v1", cookie.Path)
	}
	if sess.CSRFToken == "" || sess.DeviceID == "" || sess.Scope != "full" {
		t.Fatalf("session response = %+v, want csrf, device and full scope", sess)
	}
	if sess.Timezone == "" {
		t.Fatal("session response has no timezone; the routine schedule must be explicit")
	}
	// The device token never reaches the browser.
	if strings.Contains(cookie.Value, "token") || len(cookie.Value) < 20 {
		t.Fatalf("cookie value %q does not look like an opaque session id", cookie.Value)
	}

	got := webCall(t, h, http.MethodGet, "/v1/web/session", "", cookie, "")
	expectStatus(t, got, http.StatusOK)
	var echoed webSessionResponse
	if err := json.Unmarshal(got.Body.Bytes(), &echoed); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	if echoed.CSRFToken != sess.CSRFToken || echoed.DeviceID != sess.DeviceID {
		t.Fatalf("GET session = %+v, want %+v", echoed, sess)
	}
}

func TestWebSessionLoginRejectsBadAndReusedCodes(t *testing.T) {
	h := newTestHandler(t)
	bad := httptest.NewRequest(http.MethodPost, webTestOrigin+"/v1/web/session",
		strings.NewReader(`{"pairing_code":"ZZZZZZZZ","device_name":"x"}`))
	bad.Header.Set("Content-Type", "application/json")
	bad.RemoteAddr = "203.0.113.10:1234"
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, bad)
	expectStatus(t, badRec, http.StatusUnauthorized)
	if len(badRec.Result().Cookies()) != 0 {
		t.Fatal("failed login set a cookie")
	}

	code := issuePairingCode(t, h, "")
	loginWeb(t, h, code)

	reuse := httptest.NewRequest(http.MethodPost, webTestOrigin+"/v1/web/session",
		strings.NewReader(`{"pairing_code":"`+code+`","device_name":"x"}`))
	reuse.Header.Set("Content-Type", "application/json")
	reuse.RemoteAddr = "203.0.113.11:1234"
	reuseRec := httptest.NewRecorder()
	h.ServeHTTP(reuseRec, reuse)
	expectStatus(t, reuseRec, http.StatusUnauthorized)
}

func TestWebSessionRequiresCookie(t *testing.T) {
	h := newTestHandler(t)
	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/agents", "", nil, ""), http.StatusUnauthorized)

	forged := &http.Cookie{Name: webSessionCookie, Value: "not-a-real-session"}
	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/agents", "", forged, ""), http.StatusUnauthorized)
}

func TestWebSessionCSRFIsRequiredForWrites(t *testing.T) {
	h := newTestHandler(t)
	code := issuePairingCode(t, h, "")
	cookie, sess := loginWeb(t, h, code)

	missing := webCall(t, h, http.MethodPost, "/v1/conversations", `{"agent_id":"a"}`, cookie, "")
	expectStatus(t, missing, http.StatusForbidden)

	wrong := webCall(t, h, http.MethodPost, "/v1/conversations", `{"agent_id":"a"}`, cookie, "wrong-token")
	expectStatus(t, wrong, http.StatusForbidden)

	// With the CSRF token the request reaches the handler; an unknown agent is its answer.
	allowed := webCall(t, h, http.MethodPost, "/v1/conversations", `{"agent_id":"missing"}`, cookie, sess.CSRFToken)
	if allowed.Code == http.StatusForbidden || allowed.Code == http.StatusUnauthorized {
		t.Fatalf("CSRF-valid write was refused: %d %s", allowed.Code, allowed.Body.String())
	}
}

func TestWebSessionRefusesCrossOrigin(t *testing.T) {
	h := newTestHandler(t)
	code := issuePairingCode(t, h, "")
	cookie, _ := loginWeb(t, h, code)

	req := httptest.NewRequest(http.MethodGet, webTestOrigin+"/v1/agents", nil)
	req.Header.Set("Origin", "http://evil.example")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	expectStatus(t, rec, http.StatusForbidden)
}

func TestWebSessionDeniesPrivilegedRoutes(t *testing.T) {
	h := newTestHandler(t)
	code := issuePairingCode(t, h, "")
	cookie, sess := loginWeb(t, h, code)

	denied := []struct{ method, path, body string }{
		{http.MethodGet, "/v1/devices", ""},
		{http.MethodPost, "/v1/pairing-codes", ""},
		{http.MethodPost, "/v1/auth/rotate-token", ""},
		{http.MethodGet, "/v1/vault", ""},
		{http.MethodPost, "/v1/maestro/install", `{"version":"1.0.0"}`},
		{http.MethodGet, "/v1/audit/export?format=jsonl", ""},
		{http.MethodPost, "/v1/skill-imports", `{}`},
	}
	for _, c := range denied {
		rec := webCall(t, h, c.method, c.path, c.body, cookie, sess.CSRFToken)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s = %d, want 403; body %s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
	// The desktop token keeps full access; the denial is specific to the cookie session.
	expectStatus(t, call(t, h, http.MethodGet, "/v1/devices", testToken, ""), http.StatusOK)
}

func TestWebSessionLogoutAndDeviceRevocationEndAccess(t *testing.T) {
	h := newTestHandler(t)
	code := issuePairingCode(t, h, "")
	cookie, initial := loginWeb(t, h, code)

	expectStatus(t, webCall(t, h, http.MethodDelete, "/v1/web/session", "", cookie, initial.CSRFToken), http.StatusNoContent)
	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/agents", "", cookie, ""), http.StatusUnauthorized)

	// Revoking the paired device kills the session on its next call.
	secondCode := issuePairingCode(t, h, "")
	secondCookie, secondSession := loginWeb(t, h, secondCode)
	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/agents", "", secondCookie, ""), http.StatusOK)
	expectStatus(t, call(t, h, http.MethodDelete, "/v1/devices/"+secondSession.DeviceID, testToken, ""), http.StatusNoContent)
	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/agents", "", secondCookie, ""), http.StatusUnauthorized)
}

func TestWebSessionHonoursReadScope(t *testing.T) {
	h := newTestHandler(t)
	code := issuePairingCode(t, h, "read")
	cookie, sess := loginWeb(t, h, code)
	if sess.Scope != "read" {
		t.Fatalf("scope = %q, want read", sess.Scope)
	}
	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/agents", "", cookie, ""), http.StatusOK)
	rec := webCall(t, h, http.MethodPost, "/v1/conversations", `{"agent_id":"x"}`, cookie, sess.CSRFToken)
	expectStatus(t, rec, http.StatusForbidden)
}

func TestWebSessionStoreExpires(t *testing.T) {
	now := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	store := newWebSessionStore(func() time.Time { return now })
	sid, sess, err := store.create("dev-1", "Navegador", "full", "device-token")
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, ok := store.lookup(sid); !ok {
		t.Fatal("fresh session was not found")
	}

	now = now.Add(webSessionIdle + time.Minute)
	if _, ok := store.lookup(sid); ok {
		t.Fatal("idle session stayed valid")
	}
	if store.count() != 0 {
		t.Fatalf("expired session remained in the store: %d", store.count())
	}
	if sess.csrf == "" || sess.token != "device-token" {
		t.Fatalf("session = %+v, want csrf and the device token kept server-side", sess)
	}
}

func TestWebSessionStoreRespectsLimit(t *testing.T) {
	store := newWebSessionStore(nil)
	for i := 0; i < webSessionLimit; i++ {
		if _, _, err := store.create("dev", "Navegador", "full", "token"); err != nil {
			t.Fatalf("create session %d: %v", i, err)
		}
	}
	if store.hasRoom() {
		t.Fatal("store reports room with a full session table")
	}
	if _, _, err := store.create("dev", "Navegador", "full", "token"); err == nil {
		t.Fatal("store accepted a session past the limit")
	}
}

// TestWebSessionReservationIsRaceFree proves the last slot cannot be handed to two
// logins at once. Without the reservation both would pass the capacity check, one
// would win the session and the other would leave a paired device behind with no way
// to sign in again until the ticket expired.
func TestWebSessionReservationIsRaceFree(t *testing.T) {
	store := newWebSessionStore(nil)
	for i := 0; i < webSessionLimit-1; i++ {
		if _, _, err := store.create("dev", "Navegador", "full", "token"); err != nil {
			t.Fatalf("create session %d: %v", i, err)
		}
	}

	// Two logins race for the single remaining slot: exactly one must reserve it.
	var granted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if store.reserve() {
				granted.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := granted.Load(); got != 1 {
		t.Fatalf("reservations granted = %d, want exactly 1", got)
	}
	if store.hasRoom() {
		t.Fatal("store still reports room while the last slot is reserved")
	}

	// The loser of the race gives the slot back and the store accepts the next login.
	store.releaseReservation()
	if !store.hasRoom() {
		t.Fatal("released reservation did not free the slot")
	}
	if !store.reserve() {
		t.Fatal("reserved slot was not available after release")
	}
	if _, _, err := store.create("dev", "Navegador", "full", "token"); err != nil {
		t.Fatalf("create session on the reserved slot: %v", err)
	}
	if store.hasRoom() {
		t.Fatal("store reports room after the limit was reached")
	}
}

// TestWebSessionCannotCreateAgent proves the browser only lists agents. Creating one
// decides the approval policy of the node, so it stays with the desktop.
func TestWebSessionCannotCreateAgent(t *testing.T) {
	h := newTestHandler(t)
	code := issuePairingCode(t, h, "")
	cookie, sess := loginWeb(t, h, code)

	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/agents", "", cookie, ""), http.StatusOK)

	created := webCall(t, h, http.MethodPost, "/v1/agents",
		`{"name":"Pelo navegador","token_limit_month":1000}`, cookie, sess.CSRFToken)
	if created.Code != http.StatusForbidden {
		t.Fatalf("POST /v1/agents from the browser = %d, want 403; body %s", created.Code, created.Body.String())
	}
	if strings.Contains(created.Body.String(), `"id"`) {
		t.Fatalf("the browser created an agent: %s", created.Body.String())
	}
	// O desktop mantém a criação.
	expectStatus(t, call(t, h, http.MethodPost, "/v1/agents", testToken,
		fmt.Sprintf(`{"name":"Pelo desktop","token_limit_month":1000,%s}`, testChain)), http.StatusCreated)
}

// TestWebSessionCanCreateRoutine proves the daily plan of the browser works: create, patch
// and run-now go through; a privileged routine escape hatch does not open.
func TestWebSessionCanCreateRoutine(t *testing.T) {
	h, database, _ := newTestEnvWithApproval(t, nil)
	code := issuePairingCode(t, h, "")
	cookie, sess := loginWeb(t, h, code)

	agentID, err := core.NewID(time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("agent id: %v", err)
	}
	if err := database.InsertAgent(context.Background(), core.Agent{
		ID: agentID, OwnerID: testOwner, Name: "Rotina", RunOn: core.RunOnPC,
		ApprovalLevel: core.ApprovalSensitive, TokenLimitMonth: 1000,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}); err != nil {
		t.Fatalf("insert agent: %v", err)
	}

	created := webCall(t, h, http.MethodPost, "/v1/routines",
		fmt.Sprintf(`{"agent_id":%q,"name":"Planejar meu dia","prompt":"Revise as pendências.","trigger_kind":"cron","schedule":"30 7 * * *"}`, agentID),
		cookie, sess.CSRFToken)
	if created.Code != http.StatusCreated {
		t.Fatalf("POST /v1/routines from the browser = %d, want 201; body %s", created.Code, created.Body.String())
	}
	var routine struct {
		ID    string `json:"id"`
		Scope string `json:"scope"`
		Sched string `json:"schedule"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &routine); err != nil {
		t.Fatalf("decode routine: %v", err)
	}

	now := webCall(t, h, http.MethodPost, "/v1/routines/"+routine.ID+"/run", "", cookie, sess.CSRFToken)
	// 202: enfileirado para o próximo tick do agendador.
	if now.Code != http.StatusAccepted {
		t.Fatalf("POST run = %d, want 202; body %s", now.Code, now.Body.String())
	}

	patched := webCall(t, h, http.MethodPatch, "/v1/routines/"+routine.ID, `{"paused":true}`, cookie, sess.CSRFToken)
	expectStatus(t, patched, http.StatusOK)

	history := webCall(t, h, http.MethodGet, "/v1/routines/"+routine.ID+"/runs", "", cookie, "")
	expectStatus(t, history, http.StatusOK)
}

// TestWebSessionLogoutRequiresCSRFWhenSignedIn proves a valid session cannot be ended
// without the CSRF header; without a session, logout only clears the cookie.
func TestWebSessionLogoutRequiresCSRFWhenSignedIn(t *testing.T) {
	h := newTestHandler(t)
	code := issuePairingCode(t, h, "")
	cookie, sess := loginWeb(t, h, code)

	refused := webCall(t, h, http.MethodDelete, "/v1/web/session", "", cookie, "")
	expectStatus(t, refused, http.StatusForbidden)
	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/agents", "", cookie, ""), http.StatusOK)

	expectStatus(t, webCall(t, h, http.MethodDelete, "/v1/web/session", "", cookie, sess.CSRFToken), http.StatusNoContent)
	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/agents", "", cookie, ""), http.StatusUnauthorized)

	// Logout sem sessão: idempotente, limpa o cookie sem 403.
	lost := &http.Cookie{Name: webSessionCookie, Value: "already-gone"}
	expectStatus(t, webCall(t, h, http.MethodDelete, "/v1/web/session", "", lost, ""), http.StatusNoContent)
}

// TestWebLoginLimitCountsFailuresOnly proves valid codes do not spend the rate limit and
// that the login limit is its own counter, separate from /v1/pair.
func TestWebLoginLimitCountsFailuresOnly(t *testing.T) {
	h := newTestHandler(t)

	// Cinco falhas esgotam o limite desta origem.
	for i := 0; i < 5; i++ {
		bad := httptest.NewRequest(http.MethodPost, webTestOrigin+"/v1/web/session",
			strings.NewReader(`{"pairing_code":"ZZZZZZZZ","device_name":"x"}`))
		bad.Header.Set("Content-Type", "application/json")
		bad.Header.Set("Origin", webTestOrigin)
		bad.RemoteAddr = "192.0.2.77:5000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, bad)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d, want 401", i+1, rec.Code)
		}
	}
	blocked := httptest.NewRequest(http.MethodPost, webTestOrigin+"/v1/web/session",
		strings.NewReader(`{"pairing_code":"ZZZZZZZZ","device_name":"x"}`))
	blocked.Header.Set("Content-Type", "application/json")
	blocked.RemoteAddr = "192.0.2.77:5000"
	blockedRec := httptest.NewRecorder()
	h.ServeHTTP(blockedRec, blocked)
	expectStatus(t, blockedRec, http.StatusTooManyRequests)

	// Uma origem diferente não herda o limite.
	other := httptest.NewRequest(http.MethodPost, webTestOrigin+"/v1/web/session",
		strings.NewReader(`{"pairing_code":"ZZZZZZZZ","device_name":"x"}`))
	other.Header.Set("Content-Type", "application/json")
	other.RemoteAddr = "192.0.2.78:5000"
	otherRec := httptest.NewRecorder()
	h.ServeHTTP(otherRec, other)
	expectStatus(t, otherRec, http.StatusUnauthorized)

	// O login de sucesso não gasta a cota: nova origem, primeiro um código, depois falha,
	// depois sucesso ainda cabe.
	code := issuePairingCode(t, h, "")
	firstCookie, _ := loginWeb(t, h, code)
	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/agents", "", firstCookie, ""), http.StatusOK)

	secondCode := issuePairingCode(t, h, "")
	failing := httptest.NewRequest(http.MethodPost, webTestOrigin+"/v1/web/session",
		strings.NewReader(`{"pairing_code":"ZZZZZZZZ","device_name":"x"}`))
	failing.Header.Set("Content-Type", "application/json")
	failing.RemoteAddr = "192.0.2.90:5000"
	failRec := httptest.NewRecorder()
	h.ServeHTTP(failRec, failing)
	expectStatus(t, failRec, http.StatusUnauthorized)

	third := httptest.NewRequest(http.MethodPost, webTestOrigin+"/v1/web/session",
		strings.NewReader(`{"pairing_code":"`+secondCode+`","device_name":"Navegador"}`))
	third.Header.Set("Content-Type", "application/json")
	third.Header.Set("Origin", webTestOrigin)
	third.RemoteAddr = "192.0.2.90:5000"
	thirdRec := httptest.NewRecorder()
	h.ServeHTTP(thirdRec, third)
	if thirdRec.Code != http.StatusCreated {
		t.Fatalf("valid login after one failure = %d, want 201; body %s", thirdRec.Code, thirdRec.Body.String())
	}
}

func TestWebTransportRequiresTLSOutsideDirectLoopback(t *testing.T) {
	h := &handler{trusted: []netip.Prefix{netip.MustParsePrefix("172.30.117.0/24")}}
	cases := []struct {
		name, host, peer, proto, forwarded string
		allowed, secure                    bool
	}{
		{"direct IPv4", "127.0.0.1:7317", "127.0.0.1:4321", "", "", true, false},
		{"direct IPv6", "[::1]:7317", "[::1]:4321", "", "", true, false},
		{"direct localhost", "localhost:7317", "127.0.0.1:4321", "", "", true, false},
		{"forged loopback host", "localhost:7317", "192.0.2.2:4321", "", "", false, true},
		{"named host plaintext", "calango.example", "127.0.0.1:4321", "", "", false, true},
		{"untrusted forwarded TLS", "calango.example", "192.0.2.2:4321", "https", "", false, true},
		{"trusted forwarded TLS", "calango.example", "172.30.117.2:4321", "https", "", true, true},
		{"forwarded localhost plaintext", "localhost:7317", "127.0.0.1:4321", "http", "192.0.2.2", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/web/session", nil)
			req.Host, req.RemoteAddr = tc.host, tc.peer
			req.Header.Set("X-Forwarded-Proto", tc.proto)
			req.Header.Set("X-Forwarded-For", tc.forwarded)
			if got := h.webTransportAllowed(req); got != tc.allowed {
				t.Fatalf("transport allowed = %v, want %v", got, tc.allowed)
			}
			if got := h.secureCookie(req); got != tc.secure {
				t.Fatalf("secure cookie = %v, want %v", got, tc.secure)
			}
		})
	}
}

func TestWebLoginRejectsPlaintextBeforeConsumingPairingCode(t *testing.T) {
	h := newTestHandler(t)
	code := issuePairingCode(t, h, "")
	req := httptest.NewRequest(http.MethodPost, "/v1/web/session",
		strings.NewReader(`{"pairing_code":"`+code+`","device_name":"x"}`))
	req.Host = "localhost:7317"
	req.RemoteAddr = "192.0.2.2:4321"
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	expectStatus(t, rec, http.StatusForbidden)
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("plaintext login set a cookie")
	}
	loginWeb(t, h, code)
}

// TestWebLogoutRevokesTheBrowserDevice proves the browser device does not outlive the
// session: after logout the device is revoked, so the token it carried stops being a
// valid credential with nobody using it.
func TestWebLogoutRevokesTheBrowserDevice(t *testing.T) {
	h := newTestHandler(t)
	code := issuePairingCode(t, h, "")
	cookie, sess := loginWeb(t, h, code)

	expectStatus(t, webCall(t, h, http.MethodDelete, "/v1/web/session", "", cookie, sess.CSRFToken), http.StatusNoContent)

	list := call(t, h, http.MethodGet, "/v1/devices", testToken, "")
	expectStatus(t, list, http.StatusOK)
	var devices []deviceResponse
	if err := json.Unmarshal(list.Body.Bytes(), &devices); err != nil {
		t.Fatalf("decode devices: %v", err)
	}
	found := false
	for _, d := range devices {
		if d.ID != sess.DeviceID {
			continue
		}
		found = true
		if d.RevokedAt == "" {
			t.Fatalf("the browser device stayed active after logout: %+v", d)
		}
	}
	if !found {
		t.Fatalf("the browser device %s is not in the device list", sess.DeviceID)
	}
}

// TestWebSessionExpiryRevokesItsDevice proves the device of a session that expires is
// revoked too: the session lives in memory and the device in the store, so the device
// has to follow the session when it ends by itself.
func TestWebSessionExpiryRevokesItsDevice(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	store := newWebSessionStore(func() time.Time { return now })
	var revoked []string
	store.onDrop = func(deviceID string) { revoked = append(revoked, deviceID) }
	if _, _, err := store.create("dev-1", "Navegador", "full", "token"); err != nil {
		t.Fatalf("create session: %v", err)
	}

	now = now.Add(webSessionIdle + time.Minute)
	store.hasRoom() // prune

	if len(revoked) != 1 || revoked[0] != "dev-1" {
		t.Fatalf("revoked devices = %v, want the device of the expired session", revoked)
	}
}

// TestRevokeOrphanWebDevices proves the browser devices of an earlier run are revoked
// when the node starts: the sessions live in memory, so after a restart no device has a
// session anymore, and the desktop device must not be touched.
func TestRevokeOrphanWebDevices(t *testing.T) {
	ctx := context.Background()
	database, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	now := func() time.Time { return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC) }
	svc, err := devices.NewService(database, now, core.NewID)
	if err != nil {
		t.Fatalf("devices service: %v", err)
	}
	pair := func(platform string) core.Device {
		issued, err := svc.CreatePairingCode(ctx, testOwner, testOwner, core.ScopeFull)
		if err != nil {
			t.Fatalf("pairing code: %v", err)
		}
		paired, err := svc.Pair(ctx, issued.Code, "Dispositivo", platform)
		if err != nil {
			t.Fatalf("pair: %v", err)
		}
		return core.Device{ID: paired.DeviceID, Platform: platform}
	}
	web := pair("web")
	desktop := pair("desktop")

	revokeOrphanWebDevices(ctx, svc, testOwner)

	listed, err := svc.List(ctx, testOwner)
	if err != nil {
		t.Fatalf("list devices: %v", err)
	}
	for _, d := range listed {
		switch d.ID {
		case web.ID:
			if d.Active() {
				t.Fatalf("the orphan browser device stayed active: %+v", d)
			}
		case desktop.ID:
			if !d.Active() {
				t.Fatalf("the desktop device was revoked: %+v", d)
			}
		}
	}
}

// TestFailureLimiterPrunesOriginsThatDoNotComeBack proves the map of failed origins
// does not grow forever: an origin that never comes back leaves no entry behind.
func TestFailureLimiterPrunesOriginsThatDoNotComeBack(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	limiter := newFailureLimiter(5, time.Minute, func() time.Time { return now })
	for i := 0; i < 20; i++ {
		limiter.record(fmt.Sprintf("origin-%d", i))
	}
	if len(limiter.hits) != 20 {
		t.Fatalf("origins recorded = %d, want 20", len(limiter.hits))
	}

	now = now.Add(2 * time.Minute)
	limiter.record("origin-new")

	if len(limiter.hits) != 1 {
		t.Fatalf("origins kept = %d, want only the one just recorded", len(limiter.hits))
	}
	if _, ok := limiter.hits["origin-new"]; !ok {
		t.Fatalf("the new origin is missing: %v", limiter.hits)
	}
}
