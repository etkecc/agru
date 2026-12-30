package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseFlagsDefaults(t *testing.T) {
	orig := os.Args
	defer func() { os.Args = orig }()
	os.Args = []string{"agru"}
	cfg, show := parseFlags()
	if show {
		t.Fatalf("showVersion should be false")
	}
	if cfg.RequirementsPath != "requirements.yml" {
		t.Errorf("default RequirementsPath = %q, want requirements.yml", cfg.RequirementsPath)
	}
}

func TestParseFlagsRepeatedR(t *testing.T) {
	orig := os.Args
	defer func() { os.Args = orig }()

	tmp := t.TempDir()
	a := tmp + "/a.yml"
	b := tmp + "/b.yml"
	if err := os.WriteFile(a, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}

	os.Args = []string{"agru", "-r", a, "-r", b, "-u"}
	cfg, _ := parseFlags()
	if cfg.UpdateFile != true {
		t.Errorf("UpdateFile should be true")
	}
	if cfg.RequirementsPath != a+";"+b {
		t.Errorf("RequirementsPath = %q, want %q", cfg.RequirementsPath, a+";"+b)
	}
}

func TestParseFlagsRequirementsGlobs(t *testing.T) {
	orig := os.Args
	defer func() { os.Args = orig }()

	dir := t.TempDir()
	literal := filepath.Join(dir, "requirements.yml")
	if err := os.WriteFile(literal, []byte("roles: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	glob := filepath.Join(dir, "molecule", "**", "requirements.yml")
	brace := filepath.Join(dir, "{a,b}.yml")
	// Quoted globs must reach ParsePattern, even if the pattern itself
	// is not a literal path or happens to have no matching files.
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"glob only", []string{"-r", glob}, glob},
		{"multiple patterns and literal", []string{"-r", glob, "-r", literal, "-r", brace}, glob + ";" + literal + ";" + brace},
	} {
		t.Run(tc.name, func(t *testing.T) {
			os.Args = append([]string{"agru"}, tc.args...)
			cfg, _ := parseFlags()
			if cfg.RequirementsPath != tc.want {
				t.Errorf("RequirementsPath = %q, want %q", cfg.RequirementsPath, tc.want)
			}
		})
	}
}

func TestParseFlagsShellExpansion(t *testing.T) {
	orig := os.Args
	defer func() { os.Args = orig }()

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
	os.Args = []string{"agru", "-r", f1, f2, "-u", "-no-tui"}
	cfg, _ := parseFlags()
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
	orig := os.Args
	defer func() { os.Args = orig }()

	tmp := t.TempDir()
	exists := tmp + "/exists.yml"
	if err := os.WriteFile(exists, []byte("exists"), 0o644); err != nil {
		t.Fatal(err)
	}

	os.Args = []string{"agru", "-r", exists, "-r", "does-not-exist.yml"}
	cfg, _ := parseFlags()
	if cfg.RequirementsPath != exists {
		t.Errorf("RequirementsPath = %q, want only existing file %q", cfg.RequirementsPath, exists)
	}
}

func TestParseFlagsVersion(t *testing.T) {
	orig := os.Args
	defer func() { os.Args = orig }()
	os.Args = []string{"agru", "-v"}
	_, show := parseFlags()
	if !show {
		t.Errorf("showVersion should be true")
	}
}

func TestParseFlagsCollectionsPath(t *testing.T) {
	orig := os.Args
	defer func() { os.Args = orig }()

	// -cp flag sets collections path
	os.Args = []string{"agru", "-cp", "/custom/collections"}
	cfg, _ := parseFlags()
	if cfg.CollectionsPath != "/custom/collections" {
		t.Errorf("CollectionsPath = %q, want /custom/collections", cfg.CollectionsPath)
	}
}

func TestParseFlagsRolesPath(t *testing.T) {
	orig := os.Args
	defer func() { os.Args = orig }()

	// -p flag sets roles path
	os.Args = []string{"agru", "-p", "/custom/roles"}
	cfg, _ := parseFlags()
	if cfg.RolesPath != "/custom/roles" {
		t.Errorf("RolesPath = %q, want /custom/roles", cfg.RolesPath)
	}
}
