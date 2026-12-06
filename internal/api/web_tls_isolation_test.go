package api

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Exercise real TLS handshakes and separate handler/store instances on
// loopback. Deliberately replay credentials across instances to prove that
// isolation does not depend on the browser keeping its cookies separate.
func TestWebTLSIsolatesParticipantInstances(t *testing.T) {
	type participant struct {
		handler http.Handler
		server  *httptest.Server
		cookie  *http.Cookie
		session webSessionResponse
		agentID string
		routine string
	}

	request := func(p *participant, method, path, body, origin string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		t.Helper()
		req, err := http.NewRequest(method, p.server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if csrf != "" {
			req.Header.Set(webCSRFHeader, csrf)
		}
		resp, err := p.server.Client().Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		if resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 {
			t.Fatal("request did not use a verified TLS connection")
		}
		rec := httptest.NewRecorder()
		for key, values := range resp.Header {
			rec.Header()[key] = append([]string(nil), values...)
		}
		rec.WriteHeader(resp.StatusCode)
		if _, err := io.Copy(rec, resp.Body); err != nil {
			t.Fatal(err)
		}
		return rec
	}

	start := func(name string) *participant {
		t.Helper()
		p := &participant{handler: newTestHandler(t)}
		p.server = httptest.NewTLSServer(p.handler)
		p.server.Client().Timeout = 10 * time.Second
		t.Cleanup(p.server.Close)

		agent := proofDecode[struct {
			ID string `json:"id"`
		}](t, call(t, p.handler, http.MethodPost, "/v1/agents", testToken,
			fmt.Sprintf(`{"name":%q,"token_limit_month":100000,%s}`, name, testChain)), http.StatusCreated)
		if agent.ID == "" {
			t.Fatal("agent has no ID")
		}
		p.agentID = agent.ID
		code := issuePairingCode(t, p.handler, "")
		login := request(p, http.MethodPost, "/v1/web/session",
			fmt.Sprintf(`{"pairing_code":%q,"device_name":%q}`, code, name), p.server.URL, nil, "")
		p.session = proofDecode[webSessionResponse](t, login, http.StatusCreated)
		p.cookie = sessionCookieOf(t, login)
		if !p.cookie.Secure || !p.cookie.HttpOnly || p.cookie.SameSite != http.SameSiteStrictMode || p.cookie.Domain != "" {
			t.Fatal("HTTPS session cookie must be Secure, HttpOnly, Strict and host-only")
		}
		if p.session.CSRFToken == "" || p.session.DeviceID == "" {
			t.Fatal("incomplete session response")
		}
		if strings.Contains(login.Body.String(), testToken) || strings.Contains(p.cookie.Value, testToken) {
			t.Fatal("administrative token exposed to browser")
		}
		created := proofDecode[routineResponse](t, request(p, http.MethodPost, "/v1/routines",
			fmt.Sprintf(`{"agent_id":%q,"name":%q,"prompt":"Planejar meu dia","trigger_kind":"cron","schedule":"0 7 * * *","run_on":"pc"}`, p.agentID, name),
			p.server.URL, p.cookie, p.session.CSRFToken), http.StatusCreated)
		p.routine = created.ID
		return p
	}

	a := start("Participant A")
	b := start("Participant B")
	if a.agentID == b.agentID || a.routine == b.routine || a.cookie.Value == b.cookie.Value {
		t.Fatal("fixtures unexpectedly share identities")
	}

	for _, pair := range [][2]*participant{{a, b}, {b, a}} {
		own, other := pair[0], pair[1]
		expectStatus(t, request(own, http.MethodGet, "/v1/routines/"+own.routine, "", own.server.URL, own.cookie, ""), http.StatusOK)
		expectStatus(t, request(other, http.MethodGet, "/v1/web/session", "", other.server.URL, own.cookie, ""), http.StatusUnauthorized)
		expectStatus(t, request(other, http.MethodGet, "/v1/routines/"+other.routine, "", other.server.URL, own.cookie, ""), http.StatusUnauthorized)
		expectStatus(t, request(own, http.MethodGet, "/v1/routines/"+other.routine, "", own.server.URL, own.cookie, ""), http.StatusNotFound)
		expectStatus(t, request(own, http.MethodPatch, "/v1/routines/"+other.routine, `{"paused":true}`, own.server.URL, own.cookie, own.session.CSRFToken), http.StatusNotFound)
		expectStatus(t, request(own, http.MethodPatch, "/v1/routines/"+own.routine, `{"paused":true}`, own.server.URL, own.cookie, other.session.CSRFToken), http.StatusForbidden)
		expectStatus(t, request(own, http.MethodGet, "/v1/routines/"+own.routine, "", other.server.URL, own.cookie, ""), http.StatusForbidden)
	}

	expectStatus(t, request(a, http.MethodDelete, "/v1/web/session", "", a.server.URL, a.cookie, a.session.CSRFToken), http.StatusNoContent)
	expectStatus(t, request(a, http.MethodGet, "/v1/routines/"+a.routine, "", a.server.URL, a.cookie, ""), http.StatusUnauthorized)
	expectStatus(t, request(b, http.MethodGet, "/v1/routines/"+b.routine, "", b.server.URL, b.cookie, ""), http.StatusOK)
}
