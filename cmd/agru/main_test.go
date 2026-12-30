package main

import (
	"os"
	"path/filepath"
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

func TestParseFlagsPreservesGlobs(t *testing.T) {
	dir := t.TempDir()
	literal := filepath.Join(dir, "requirements.yml")
	if err := os.WriteFile(literal, []byte("roles: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	recursive := filepath.Join(dir, "molecule", "**", "requirements.yml")
	unmatched := filepath.Join(dir, "nothing", "**", "requirements.yml")
	brace := filepath.Join(dir, "{a,b}.yml")
	class := filepath.Join(dir, "requirements[12].yml")
	question := filepath.Join(dir, "requirements?.yml")

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"recursive glob", []string{"-r", recursive, "-u"}, recursive},
		{"unmatched glob", []string{"-r", unmatched}, unmatched},
		{
			"repeated globs and literal",
			[]string{"-r", recursive, "-r", literal, "-r", brace, "-r", class, "-r", question},
			recursive + ";" + literal + ";" + brace + ";" + class + ";" + question,
		},
		{"positional glob", []string{recursive, "-u"}, recursive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, _, err := parseFlags(tc.args)
			if err != nil {
				t.Fatalf("parseFlags() error = %v", err)
			}
			if cfg.RequirementsPath != tc.want {
				t.Errorf("RequirementsPath = %q, want %q", cfg.RequirementsPath, tc.want)
			}
		})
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
