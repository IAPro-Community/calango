// Package webui serves the built web client from the daemon itself (issue #204). Being
// same-origin with the API is what lets the browser use an HttpOnly session cookie and
// what keeps the node's token out of any URL, storage or log. The assets are embedded, so
// the binary is still a single file; without a web build the handler answers with the
// instructions to produce one.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// assets holds the Vite output (`npm run web:build` copies apps/web/dist here). The
// README keeps the directory present so the embed compiles before the first web build.
//
//go:embed all:assets
var assets embed.FS

// securityPolicy is the CSP of the web client. Scripts are only same-origin files, no
// inline script is needed (the theme boot is an external file); style allows inline
// attributes because the screens set a few widths. Connect is 'self' only: the client
// talks to its own origin, and CSP 3 counts a same-host WebSocket (ws://<host>) as 'self'.
// If a browser in the pilot does not, add the exact ws://host origin here (WEB_PILOTO §2).
const securityPolicy = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; " +
	"font-src 'self'; " +
	"connect-src 'self'; " +
	"frame-ancestors 'none'; " +
	"base-uri 'none'; " +
	"form-action 'self'; " +
	"object-src 'none'"

// notBuiltPage is served until the web client is built. It is a plain page, not a mock of
// the product: pretending the UI exists would hide a broken build.
const notBuiltPage = `<!doctype html>
<html lang="pt-BR"><head><meta charset="utf-8"><title>Calango Web</title></head>
<body style="font-family: system-ui; padding: 2rem; max-width: 46rem; line-height: 1.5">
<h1>Cliente Web não compilado</h1>
<p>Este binário não contém o build do Web. Gere os assets e recompile o daemon:</p>
<pre>npm ci
npm run web:build
go build ./cmd/calango</pre>
</body></html>`

// Handler returns the static handler of the web client. Mount it under the prefix the
// build was made for (Vite base "/web/"), stripping the prefix before calling it.
func Handler() http.Handler {
	return handlerFor(assets)
}

func handlerFor(embedded fs.FS) http.Handler {
	dist, err := fs.Sub(embedded, "assets")
	if err != nil {
		dist = nil
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", securityPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")

		clean := path.Clean("/" + strings.TrimPrefix(r.URL.Path, "/"))
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// The index names hashed assets, so it must never be cached; the assets themselves
		// are content-addressed and can be cached for long.
		if clean == "/" || clean == "/index.html" {
			serveIndex(w, r, dist)
			return
		}
		if strings.HasPrefix(clean, "/assets/") {
			serveAsset(w, r, dist, strings.TrimPrefix(clean, "/"))
			return
		}
		// A real file of the dist root (theme-boot.js, robots.txt, future files): serve it
		// with its own content type, not the index. A request for a missing file that has
		// an extension is a broken asset, not a client route: answer 404 so a missing
		// bundle never hides behind an HTML page.
		name := strings.TrimPrefix(clean, "/")
		if dist != nil {
			if info, err := fs.Stat(dist, name); err == nil && !info.IsDir() {
				serveRootFile(w, r, dist, name)
				return
			}
		}
		if path.Ext(clean) != "" {
			http.NotFound(w, r)
			return
		}
		// A client-side route: answer with the index so a reload keeps working.
		serveIndex(w, r, dist)
	})
}

func serveIndex(w http.ResponseWriter, r *http.Request, dist fs.FS) {
	w.Header().Set("Cache-Control", "no-store")
	if dist == nil {
		writeNotBuilt(w)
		return
	}
	body, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		writeNotBuilt(w)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(body)
}

// serveRootFile serves a file of the dist root. It is not content-addressed, so it must be
// revalidated instead of cached for a year.
func serveRootFile(w http.ResponseWriter, r *http.Request, dist fs.FS, name string) {
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, dist, name)
}

func serveAsset(w http.ResponseWriter, r *http.Request, dist fs.FS, name string) {
	if dist == nil {
		http.NotFound(w, r)
		return
	}
	if _, err := fs.Stat(dist, name); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFileFS(w, r, dist, name)
}

func writeNotBuilt(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(notBuiltPage))
}
