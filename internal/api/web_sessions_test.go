package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// webTestOrigin is the origin the test browser uses. httptest sets Host to example.com, and
// the session refuses a cookie request whose Origin names another site.
const webTestOrigin = "http://example.com"

var webTestPeers int64

// loginWeb posts a pairing code and returns the session cookie and the decoded response.
// Each call gets its own peer address, so the shared pairing limit does not interfere.
func loginWeb(t *testing.T, h http.Handler, code string) (*http.Cookie, webSessionResponse) {
	t.Helper()
	body := `{"pairing_code":"` + code + `","device_name":"Navegador de teste"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/web/session", strings.NewReader(body))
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
	req := httptest.NewRequest(method, path, strings.NewReader(body))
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
	bad := httptest.NewRequest(http.MethodPost, "/v1/web/session",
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

	reuse := httptest.NewRequest(http.MethodPost, "/v1/web/session",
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

	req := httptest.NewRequest(http.MethodGet, "/v1/agents", nil)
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
	cookie, _ := loginWeb(t, h, code)

	expectStatus(t, webCall(t, h, http.MethodDelete, "/v1/web/session", "", cookie, ""), http.StatusNoContent)
	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/agents", "", cookie, ""), http.StatusUnauthorized)

	// Revoking the paired device kills the session on its next call.
	secondCode := issuePairingCode(t, h, "")
	secondCookie, sess := loginWeb(t, h, secondCode)
	expectStatus(t, webCall(t, h, http.MethodGet, "/v1/agents", "", secondCookie, ""), http.StatusOK)
	expectStatus(t, call(t, h, http.MethodDelete, "/v1/devices/"+sess.DeviceID, testToken, ""), http.StatusNoContent)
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
	sid, sess, err := store.create("dev-1", "Navegador", "full", "device-token", "127.0.0.1")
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
		if _, _, err := store.create("dev", "Navegador", "full", "token", "127.0.0.1"); err != nil {
			t.Fatalf("create session %d: %v", i, err)
		}
	}
	if store.hasRoom() {
		t.Fatal("store reports room with a full session table")
	}
	if _, _, err := store.create("dev", "Navegador", "full", "token", "127.0.0.1"); err == nil {
		t.Fatal("store accepted a session past the limit")
	}
}
