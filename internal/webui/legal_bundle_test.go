//go:build webbundle

package webui

import (
	"bytes"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Run after web:build: use the actual embedded handler (no session, fake FS or network).
func TestBuiltLegalBundle(t *testing.T) {
	root := filepath.Join("..", "..")
	h := http.StripPrefix("/web", Handler())
	get := func(name, wantType string) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/web/legal/"+name, nil))
		typ, _, err := mime.ParseMediaType(w.Header().Get("Content-Type"))
		if w.Code != 200 || err != nil || typ != wantType {
			t.Fatalf("%s: status %d type %q", name, w.Code, typ)
		}
		return w.Body.Bytes()
	}
	index := get("notices.html", "text/html")
	check := func(source string) {
		t.Helper()
		want, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(source)))
		if err != nil {
			t.Fatal(err)
		}
		name := source
		if !strings.HasSuffix(name, ".txt") {
			name += ".txt"
		}
		if !bytes.Contains(index, []byte(`href="`+name+`"`)) {
			t.Errorf("missing index link: %s", name)
		}
		for _, base := range []string{filepath.Join(root, "apps", "web", "dist"), "assets"} {
			got, err := os.ReadFile(filepath.Join(base, "legal", filepath.FromSlash(name)))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s differs in %s", source, base)
			}
		}
		if !bytes.Equal(get(name, "text/plain"), want) {
			t.Errorf("%s differs over HTTP", source)
		}
	}
	check("NOTICE")
	check("LICENSE")
	err := fs.WalkDir(os.DirFS(root), "third_party/npm", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			check(name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
