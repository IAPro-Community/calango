package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"calango/internal/core"
	"github.com/IAPro-Community/IAPro-SDK/remoteconnect"
)

func TestRemoteOwnerRejectsFullBearerAndProxy(t *testing.T) {
	h := &handler{remoteConnectOwner: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })}
	for _, tc := range []struct {
		local, proxy bool
		want         int
	}{{false, false, 403}, {true, true, 403}, {true, false, 204}} {
		r := httptest.NewRequest("GET", "http://localhost:7317/v1/remote-connect/owner/state", nil)
		r.RemoteAddr = "127.0.0.1:4321"
		if tc.proxy {
			r.Header.Set("X-Forwarded-For", "192.0.2.1")
		}
		r = r.WithContext(withPrincipal(r.Context(), principal{scope: core.ScopeFull, isLocal: tc.local}))
		w := httptest.NewRecorder()
		h.handleRemoteConnectOwner(w, r)
		if w.Code != tc.want {
			t.Errorf("local=%v proxy=%v got %d", tc.local, tc.proxy, w.Code)
		}
	}
}

type testRemoteLedger struct {
	remoteconnect.SessionGrantStore
	grant remoteconnect.DeviceGrant
}

func (l *testRemoteLedger) Active(context.Context, string, string) (remoteconnect.DeviceGrant, error) {
	return l.grant, nil
}

func TestRemoteSessionIsolationAndDesktopConsent(t *testing.T) {
	const endpoint = "https://calango-test.trycloudflare.com"
	const local = "http://127.0.0.1:7317"
	ledger := &testRemoteLedger{grant: remoteconnect.DeviceGrant{HostID: "host", DeviceID: "remote1", Scope: "full"}}
	a, err := NewRemoteAccess("https://registry.example.org", endpoint, "host", ledger)
	if err != nil {
		t.Fatal(err)
	}
	gw := &blockingGateway{done: make(chan struct{})}
	h, _, _ := newTestEnvWithGateway(t, nil, gw, func() { close(gw.done) }, func(c *Config) {
		c.RemoteAccess = a
		c.RemoteConnectOwner = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != remoteconnect.OwnerAPIPath+"state" {
				t.Error("wrong path")
			}
			w.WriteHeader(200)
		})
	})
	callOwner := func(method, origin, path, body string, cookie *http.Cookie, csrf string, desktop bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, origin+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:4512"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		if desktop {
			r.Header.Del("Origin")
			r.Header.Set("Authorization", "Bearer "+testToken)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if csrf != "" {
			r.Header.Set(webCSRFHeader, csrf)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d", method, path, w.Code, want)
		}
		return w
	}
	const state = ownerPrefix + "state"
	cookie, sess := loginWeb(t, h, issuePairingCode(t, h, ""))
	callOwner("GET", local, state, "", cookie, sess.CSRFToken, false, 403)
	callOwner("POST", local, ownerPrefix+"challenge", "{}", cookie, "", false, 403)
	challenge := callOwner("POST", local, ownerPrefix+"challenge", "{}", cookie, sess.CSRFToken, false, 200)
	var answer struct {
		Challenge string `json:"challenge"`
	}
	if err = json.Unmarshal(challenge.Body.Bytes(), &answer); err != nil || answer.Challenge == "" {
		t.Fatal("missing challenge")
	}
	auth, _ := json.Marshal(answer)
	callOwner("POST", local, ownerPrefix+"authorize", string(auth), cookie, sess.CSRFToken, false, 403)
	callOwner("POST", local, ownerPrefix+"authorize", string(auth), nil, "", true, 204)
	callOwner("POST", local, ownerPrefix+"authorize", string(auth), nil, "", true, 409)
	callOwner("GET", local, state, "", cookie, sess.CSRFToken, false, 200)
	callOwner("GET", local, state, "", cookie, "", false, 403)
	callOwner("GET", endpoint, state, "", cookie, sess.CSRFToken, false, 403)
	other, otherSess := loginWeb(t, h, issuePairingCode(t, h, ""))
	callOwner("GET", local, state, "", other, otherSess.CSRFToken, false, 403)
	a.sessions.now = func() time.Time { return time.Now().Add(6 * time.Minute) }
	callOwner("GET", local, state, "", cookie, sess.CSRFToken, false, 403)
	open := func() string {
		response, err := a.Open(context.Background(), ledger.grant, "/")
		if err != nil {
			t.Fatal(err)
		}
		secret := strings.TrimPrefix(response.URL, endpoint+"/web/#boot=")
		if len(secret) != 43 {
			t.Fatal("invalid boot fragment")
		}
		return `{"remote_boot":"` + secret + `"}`
	}
	const sessionPath = "/v1/web/session"
	if _, err := a.Open(context.Background(), ledger.grant, "https://invalid.example/"); err == nil {
		t.Fatal("accepted an external URL")
	}
	body := open()
	callOwner("POST", local, sessionPath, body, nil, "", false, 401)
	w := callOwner("POST", endpoint, sessionPath, body, nil, "", false, 201)
	callOwner("POST", endpoint, sessionPath, body, nil, "", false, 401)
	remote := sessionCookieOf(t, w)
	var result webSessionResponse
	if json.Unmarshal(w.Body.Bytes(), &result) != nil || result.LocalOwnerAvailable || !remote.Secure || !remote.HttpOnly {
		t.Fatal("invalid remote session")
	}
	callOwner("GET", endpoint, sessionPath, "", remote, "", false, 200)
	callOwner("POST", local, ownerPrefix+"challenge", "{}", remote, result.CSRFToken, false, 403)
	callOwner("GET", endpoint, state, "", remote, result.CSRFToken, false, 403)
	ledger.grant.RevokedAt = 1
	callOwner("GET", endpoint, sessionPath, "", remote, "", false, 401)
	ledger.grant.RevokedAt = 0
	body = open()
	a.RevokeSessions("remote1")
	callOwner("POST", endpoint, sessionPath, body, nil, "", false, 401)
	body = open()
	a.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	callOwner("POST", endpoint, sessionPath, body, nil, "", false, 401)
	body = open()
	w = callOwner("POST", endpoint, sessionPath, body, nil, "", false, 201)
	active := sessionCookieOf(t, w)
	body = open()
	a.Close()
	callOwner("GET", endpoint, sessionPath, "", active, "", false, 401)
	callOwner("POST", endpoint, sessionPath, body, nil, "", false, 401)
	if _, err := a.Open(context.Background(), ledger.grant, "/"); err == nil {
		t.Fatal("inactive host issued a boot code")
	}
}
