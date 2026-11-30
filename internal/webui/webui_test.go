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
	for _, want := range []string{"default-src 'self'", "script-src 'self'", "frame-ancestors 'none'"} {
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
