package main

import (
	"os"
	"testing"
)

func TestParseFlagsDefaults(t *testing.T) {
	cfg, show, err := parseFlags(nil)
	if err != nil {
		t.Fatalf("parseFlags() error = %v", err)
	}
	if show {
		t.Fatalf("showVersion should be false")
	}
	if cfg.RequirementsPath != "requirements.yml" {
		t.Errorf("default RequirementsPath = %q, want requirements.yml", cfg.RequirementsPath)
	}
}

func TestParseFlagsRepeatedR(t *testing.T) {
	tmp := t.TempDir()
	a := tmp + "/a.yml"
	b := tmp + "/b.yml"
	if err := os.WriteFile(a, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, _, err := parseFlags([]string{"-r", a, "-r", b, "-u"})
	if err != nil {
		t.Fatalf("parseFlags() error = %v", err)
	}
	if cfg.UpdateFile != true {
		t.Errorf("UpdateFile should be true")
	}
	if cfg.RequirementsPath != a+";"+b {
		t.Errorf("RequirementsPath = %q, want %q", cfg.RequirementsPath, a+";"+b)
	}
}

func TestParseFlagsShellExpansion(t *testing.T) {
	tmp := t.TempDir()
	f1 := tmp + "/file1.yml"
	f2 := tmp + "/file2.yml"
	if err := os.WriteFile(f1, []byte("f1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("f2"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Simulate shell expansion: -r file1 file2 -u
	cfg, _, err := parseFlags([]string{"-r", f1, f2, "-u", "-no-tui"})
	if err != nil {
		t.Fatalf("parseFlags() error = %v", err)
	}
	if !cfg.UpdateFile {
		t.Errorf("UpdateFile should be true")
	}
	if !cfg.NoTUI {
		t.Errorf("NoTUI should be true")
	}
	if cfg.RequirementsPath != f1+";"+f2 {
		t.Errorf("RequirementsPath = %q, want %q", cfg.RequirementsPath, f1+";"+f2)
	}
}

func TestParseFlagsIgnoresNonExistentFiles(t *testing.T) {
	tmp := t.TempDir()
	exists := tmp + "/exists.yml"
	if err := os.WriteFile(exists, []byte("exists"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, _, err := parseFlags([]string{"-r", exists, "-r", "does-not-exist.yml"})
	if err != nil {
		t.Fatalf("parseFlags() error = %v", err)
	}
	if cfg.RequirementsPath != exists {
		t.Errorf("RequirementsPath = %q, want only existing file %q", cfg.RequirementsPath, exists)
	}
}

func TestParseFlagsVersion(t *testing.T) {
	_, show, err := parseFlags([]string{"-v"})
	if err != nil {
		t.Fatalf("parseFlags() error = %v", err)
	}
	if !show {
		t.Errorf("showVersion should be true")
	}
}

func TestParseFlagsCollectionsPath(t *testing.T) {
	// -cp flag sets collections path
	cfg, _, err := parseFlags([]string{"-cp", "/custom/collections"})
	if err != nil {
		t.Fatalf("parseFlags() error = %v", err)
	}
	if cfg.CollectionsPath != "/custom/collections" {
		t.Errorf("CollectionsPath = %q, want /custom/collections", cfg.CollectionsPath)
	}
}

func TestParseFlagsRolesPath(t *testing.T) {
	// -p flag sets roles path
	cfg, _, err := parseFlags([]string{"-p", "/custom/roles"})
	if err != nil {
		t.Fatalf("parseFlags() error = %v", err)
	}
	if cfg.RolesPath != "/custom/roles" {
		t.Errorf("RolesPath = %q, want /custom/roles", cfg.RolesPath)
	}
}

func TestParseFlagsInvalid(t *testing.T) {
	_, _, err := parseFlags([]string{"-not-a-flag"})
	if err == nil {
		t.Fatal("parseFlags() with an unknown flag: want error, got nil")
	}
}
