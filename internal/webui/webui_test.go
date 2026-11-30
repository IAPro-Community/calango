package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testHandler() http.Handler {
	return handlerFor(fstest.MapFS{
		"assets/index.html":       &fstest.MapFile{Data: []byte("<!doctype html><title>Calango Web</title>")},
		"assets/theme-boot.js":    &fstest.MapFile{Data: []byte("document.documentElement.dataset.theme='dark';")},
		"assets/assets/app-1.js":  &fstest.MapFile{Data: []byte("console.log('ok')")},
		"assets/assets/app-1.css": &fstest.MapFile{Data: []byte("body{background:#000}")},
	})
}

func TestServesIndexWithSecurityHeaders(t *testing.T) {
	h := testHandler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Calango Web") {
		t.Fatalf("body = %q, want the built index", rec.Body.String())
	}
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "script-src 'self'", "connect-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("CSP %q misses %q", csp, want)
		}
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("index Cache-Control = %q, want no-store", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
	if strings.Contains(csp, "ws:;") || strings.Contains(csp, "ws: ") {
		t.Fatalf("CSP still allows any WebSocket: %q", csp)
	}
}

// TestConnectSrcNamesOnlyThisHost proves the WebSocket exception is limited to the host
// that served the page: same host, same port, never a wildcard and never another host.
func TestConnectSrcNamesOnlyThisHost(t *testing.T) {
	h := testHandler()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "calango.example:7317"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"ws://calango.example:7317", "wss://calango.example:7317"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("CSP %q misses %q", csp, want)
		}
	}
	if strings.Contains(csp, "ws://*") || strings.Contains(csp, "ws:;") {
		t.Fatalf("CSP opens the WebSocket to any host: %q", csp)
	}
	if strings.Contains(csp, "ws:;") {
		t.Fatalf("CSP opens the WebSocket scheme: %q", csp)
	}
}

// TestConnectSrcIgnoresAForeignHost proves a hostile Host header cannot inject sources
// into the policy.
func TestConnectSrcIgnoresAForeignHost(t *testing.T) {
	h := testHandler()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "evil.example script-src *"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	csp := rec.Header().Get("Content-Security-Policy")
	if strings.Contains(csp, "evil.example") || strings.Contains(csp, "script-src *") {
		t.Fatalf("the Host header leaked into the CSP: %q", csp)
	}
	if !strings.Contains(csp, "connect-src 'self'") {
		t.Fatalf("CSP %q lost the same-origin connect-src", csp)
	}
}

// TestThemeBootIsJavaScript proves the theme boot is served as a script, not as the index:
// with nosniff, an HTML answer would stop the browser from applying the saved theme.
func TestThemeBootIsJavaScript(t *testing.T) {
	h := testHandler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/theme-boot.js", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "javascript") {
		t.Fatalf("Content-Type = %q, want a JavaScript type", got)
	}
	if !strings.Contains(rec.Body.String(), "dataset.theme") {
		t.Fatalf("body = %q, want the theme boot script", rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("Cache-Control = %q, want no-cache (the file is not hashed)", got)
	}
}

// TestMissingFileWithExtensionIs404 proves a broken bundle does not hide behind the index.
func TestMissingFileWithExtensionIs404(t *testing.T) {
	h := testHandler()
	for _, target := range []string{"/missing.js", "/theme-boot.css", "/nested/file.json"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s = %d, want 404", target, rec.Code)
		}
	}
}

func TestServesHashedAssetsAsImmutable(t *testing.T) {
	h := testHandler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app-1.css", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Fatalf("Cache-Control = %q, want immutable", got)
	}
	if !strings.Contains(rec.Body.String(), "background") {
		t.Fatalf("body = %q, want the asset", rec.Body.String())
	}
}

func TestUnknownAssetIs404AndClientRouteFallsBackToIndex(t *testing.T) {
	h := testHandler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/missing.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset status = %d, want 404", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/conversas", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Calango Web") {
		t.Fatalf("client route = %d %q, want the index", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "text/html") {
		t.Fatalf("client route Content-Type = %q, want HTML", got)
	}
}

func TestWriteMethodsAreRefused(t *testing.T) {
	h := testHandler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}")))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", rec.Code)
	}
}

func TestWithoutBuildExplainsHowToBuild(t *testing.T) {
	h := handlerFor(fstest.MapFS{"assets/README.md": &fstest.MapFile{Data: []byte("x")}})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "web:build") {
		t.Fatalf("status %d body %q, want the build instructions", rec.Code, rec.Body.String())
	}
}
