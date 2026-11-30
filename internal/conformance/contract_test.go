package conformance

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// docPath points to the contract document that maps every conformance item to
// the tests that prove it.
var docPath = filepath.Join("..", "..", "DEV", "CONFORMIDADE_ADAPTADORES.md")

// testNamePattern matches a Go test function name in backticks.
var testNamePattern = regexp.MustCompile("`(Test[A-Za-z0-9]*)`")

// declaredTest finds the declaration of a test function in the repository.
func declaredTest(t *testing.T, name string) bool {
	t.Helper()
	root := filepath.Join("..", "..")
	found := false
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == ".git" || info.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(raw), "func "+name+"(") {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repository: %v", err)
	}
	return found
}

// TestContractDocumentMatchesTheCode makes DEV/CONFORMIDADE_ADAPTADORES.md
// executable: every test named in the contract must exist in the tree. A
// renamed or deleted test breaks this check instead of leaving the document
// claiming coverage that no longer exists.
func TestContractDocumentMatchesTheCode(t *testing.T) {
	raw, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("read contract document: %v", err)
	}
	seen := make(map[string]bool)
	missing := make([]string, 0)
	for _, match := range testNamePattern.FindAllStringSubmatch(string(raw), -1) {
		name := match[1]
		if seen[name] {
			continue
		}
		seen[name] = true
		if !declaredTest(t, name) {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("contract document names %d test(s) that do not exist: %s",
			len(missing), strings.Join(missing, ", "))
	}
	if len(seen) < 20 {
		t.Fatalf("contract document names only %d tests: expected the full contract", len(seen))
	}
}

// TestContractDocumentCoversEveryItem checks that the document covers each
// conformance item required by the issue: availability, authentication,
// events, streaming, usage, errors, cancellation and fallback.
func TestContractDocumentCoversEveryItem(t *testing.T) {
	raw, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("read contract document: %v", err)
	}
	doc := string(raw)
	for _, item := range []string{
		"Disponibilidade", "Autenticação", "Eventos", "Streaming",
		"Uso", "Erros", "Cancelamento", "Fallback", "Orçamento", "Permissões",
	} {
		if !strings.Contains(doc, "| "+item+" |") {
			t.Errorf("contract document has no row for %q", item)
		}
	}
}

// TestFixturesAreSanitized checks that no protocol fixture carries a real
// credential or provider output: fixtures are versioned per protocol and
// must stay synthetic.
func TestFixturesAreSanitized(t *testing.T) {
	for _, dir := range []string{
		filepath.Join("..", "anthropic", "testdata", "messages"),
		filepath.Join("..", "harness", "testdata", "codex"),
	} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read fixtures in %s: %v", dir, err)
		}
		if len(entries) == 0 {
			t.Errorf("fixture directory %s is empty", dir)
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				t.Fatalf("read fixture %s: %v", entry.Name(), err)
			}
			body := string(raw)
			for _, secret := range []string{"sk-ant-", "sk-", "Bearer ", "ANTHROPIC_API_KEY="} {
				if strings.Contains(body, secret) {
					t.Errorf("fixture %s contains %q", entry.Name(), secret)
				}
			}
			if strings.Contains(strings.ToLower(body), "password") {
				t.Errorf("fixture %s contains a password", entry.Name())
			}
		}
	}
}

// TestProtocolFixturesCoverEdgeCases checks that each protocol directory
// carries the edge cases the contract requires: complete, incomplete,
// duplicated and out of order.
func TestProtocolFixturesCoverEdgeCases(t *testing.T) {
	cases := []struct {
		dir    string
		marker []string
	}{
		{filepath.Join("..", "anthropic", "testdata", "messages"), []string{"complete", "missing-stop", "duplicate", "out-of-order"}},
		{filepath.Join("..", "harness", "testdata", "codex"), []string{"complete", "duplicate", "out-of-order", "malformed", "missing-terminal"}},
	}
	for _, tc := range cases {
		entries, err := os.ReadDir(tc.dir)
		if err != nil {
			t.Fatalf("read fixtures in %s: %v", tc.dir, err)
		}
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		joined := strings.Join(names, " ")
		for _, marker := range tc.marker {
			if !strings.Contains(joined, marker) {
				t.Errorf("%s has no fixture for %q (found %s)", tc.dir, marker, joined)
			}
		}
	}
}

// TestContractDocumentStatesTheRealHomologationLimit records that the
// document does not claim real-provider homologation: the suite is
// automatic and credential-free.
func TestContractDocumentStatesTheRealHomologationLimit(t *testing.T) {
	raw, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("read contract document: %v", err)
	}
	doc := string(raw)
	if !strings.Contains(doc, "não foi executada") && !strings.Contains(doc, "não equivale") {
		t.Error("contract document must state that real-provider homologation was not executed")
	}
	if !strings.Contains(doc, "sem credenciais") {
		t.Error("contract document must state that the automatic suite runs without credentials")
	}
}
