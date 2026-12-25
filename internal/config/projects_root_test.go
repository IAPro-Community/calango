package config

import (
	"os"
	"path/filepath"
	"testing"
)

// Without configuration the node only authorizes projects inside the person's home,
// never the whole disk.
func TestProjectsRootDefaultsToTheHomeDirectory(t *testing.T) {
	t.Setenv("CALANGO_PROJECTS_ROOT", "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ProjectsRoot != home {
		t.Fatalf("ProjectsRoot = %q, want %q", cfg.ProjectsRoot, home)
	}
}

func TestProjectsRootReadsAnAbsolutePathOnly(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CALANGO_PROJECTS_ROOT", root)
	if cfg, err := Load(); err != nil || cfg.ProjectsRoot != filepath.Clean(root) {
		t.Fatalf("ProjectsRoot = %q err=%v", cfg.ProjectsRoot, err)
	}
	t.Setenv("CALANGO_PROJECTS_ROOT", "projetos")
	if _, err := Load(); err == nil {
		t.Fatal("a relative root was accepted")
	}
}
