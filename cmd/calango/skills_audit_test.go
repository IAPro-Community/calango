package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"calango/internal/audit"
	"calango/internal/config"
	"calango/internal/skills"
	"calango/internal/store"
)

// Exercise the daemon's production wiring, not a test audit callback. A no-op
// reimport must not duplicate the record and the export must survive reopening.
func TestSkillLifecycleAuditSurvivesRestartWithExpectedMetadata(t *testing.T) {
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "private-source-path")
	dir := filepath.Join(root, "demo")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(t.TempDir(), "node.db")
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = st.Close()
		}
	})
	lib := newSkillLibrary(config.Config{
		DataDir:    t.TempDir(),
		SkillRoots: []config.SkillRoot{{Origin: "project", Path: root}},
	}, st)
	if lib == nil {
		t.Fatal("library not initialized")
	}
	importVersion := func(body string, replace bool, want string) skills.Imported {
		t.Helper()
		content := "---\nname: demo\ndescription: private-description-marker\nlicense: MIT\n---\n" + body
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		found, err := lib.Discover(ctx)
		if err != nil || len(found.Skills) != 1 {
			t.Fatalf("discover: count=%d, err=%v", len(found.Skills), err)
		}
		src := found.Skills[0]
		got, result, err := lib.Import(ctx, skills.ImportRequest{SourceID: src.SourceID, Hash: src.Hash, Replace: replace})
		if err != nil || result != want {
			t.Fatalf("import: result=%q, want=%q, err=%v", result, want, err)
		}
		return got
	}
	first := importVersion("private-body-v1", false, skills.ResultCreated)
	importVersion("private-body-v1", false, skills.ResultUnchanged)
	next := importVersion("private-body-v2", true, skills.ResultReplaced)
	if err := lib.Remove(ctx, next.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	closed = true
	reopened, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reopened.Close() }()
	exp, err := reopened.ExportAudit(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v := audit.Verify(exp.Records, exp.Checkpoint); v.FirstBreak != nil || v.EntriesChecked != 3 {
		t.Fatalf("expected 3 verified entries, got %+v", v)
	}
	for i, want := range []struct {
		action string
		skill  skills.Imported
	}{{"skill.import", first}, {"skill.replace", next}, {"skill.remove", next}} {
		f := exp.Records[i].Fields
		if f.Action != want.action || f.Subject != "skill:"+want.skill.ID || f.ActorKind != "owner" || f.ActorID != localOwnerID {
			t.Fatalf("unexpected audit identity at index %d", i)
		}
		var facts map[string]any
		if err := json.Unmarshal([]byte(f.FactsJSON), &facts); err != nil {
			t.Fatal(err)
		}
		wantFacts := map[string]any{"name": "demo", "origin": "project", "hash": want.skill.Hash, "license": "MIT", "license_confirmed": false}
		if !reflect.DeepEqual(facts, wantFacts) {
			t.Fatalf("unexpected audit facts for %s", want.action)
		}
	}
}
