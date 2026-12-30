package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/etkecc/agru/internal/models"
)

func TestParseFileRolesAndCollections(t *testing.T) {
	content := `---
collections:
  - name: git+https://github.com/ansible-collections/community.docker
    version: 3.13.0
  - community.general

roles:
  - src: git+https://github.com/org/role-a.git
    version: v1.0.0
`
	filePath := writeTemp(t, content)
	p := New(newFakeRunner())

	main, additional, colls, extras, mapForm, err := p.ParseFile(filePath)
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}
	if len(main) != 1 {
		t.Errorf("main len = %d, want 1", len(main))
	}
	if len(additional) != 0 {
		t.Errorf("additional len = %d, want 0", len(additional))
	}
	if !mapForm {
		t.Errorf("mapForm = false, want true")
	}
	if len(colls) != 2 {
		t.Fatalf("colls len = %d, want 2", len(colls))
	}
	// First collection: supported git URL
	if colls[0].Unsupported() != "" {
		t.Errorf("colls[0].Unsupported() = %q, want empty", colls[0].Unsupported())
	}
	if colls[0].GetFQCN() != "community.docker" {
		t.Errorf("colls[0].GetFQCN() = %q, want community.docker", colls[0].GetFQCN())
	}
	// Second collection: unsupported galaxy name
	if colls[1].Unsupported() != models.ReasonGalaxySource {
		t.Errorf("colls[1].Unsupported() = %q, want %q", colls[1].Unsupported(), models.ReasonGalaxySource)
	}
	// Collections no longer appear in extras (FileMap has dedicated Collections field)
	if extras != nil {
		if _, ok := extras["collections"]; ok {
			t.Errorf("extras should not contain collections key anymore")
		}
	}
}

func TestIncludeFileCollectionsIgnored(t *testing.T) {
	tmpDir := t.TempDir()

	// Included file with collections (should be ignored)
	includeContent := `---
collections:
  - name: git+https://github.com/ansible-collections/community.docker
    version: 3.13.0

roles:
  - src: git+https://github.com/org/included-role.git
    version: v1.0.0
`
	includePath := filepath.Join(tmpDir, "included.yml")
	if err := os.WriteFile(includePath, []byte(includeContent), 0o600); err != nil {
		t.Fatal(err)
	}

	mainContent := `---
roles:
  - src: git+https://github.com/org/main-role.git
    version: v1.0.0
  - include: ` + includePath + `
`
	mainPath := filepath.Join(tmpDir, "requirements.yml")
	if err := os.WriteFile(mainPath, []byte(mainContent), 0o600); err != nil {
		t.Fatal(err)
	}

	p := New(newFakeRunner())
	main, additional, colls, _, _, err := p.ParseFile(mainPath)
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}

	// Main file should have 2 entries (main-role + include)
	if len(main) != 2 {
		t.Errorf("main len = %d, want 2", len(main))
	}
	// Additional should have the included role
	if len(additional) != 1 {
		t.Errorf("additional len = %d, want 1", len(additional))
	}
	if additional[0].GetName() != "included-role" {
		t.Errorf("additional[0] = %q, want included-role", additional[0].GetName())
	}
	// Collections from included file should NOT appear in main collections
	if len(colls) != 0 {
		t.Errorf("colls len = %d, want 0 (include file collections should be ignored)", len(colls))
	}
}

func TestUnusualBasenameIsSupported(t *testing.T) {
	content := `---
collections:
  - name: git+https://x/ns..git
    version: 1.0.0
`
	filePath := writeTemp(t, content)
	p := New(newFakeRunner())

	_, _, colls, _, mapForm, err := p.ParseFile(filePath)
	_ = mapForm
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}
	if len(colls) != 1 {
		t.Fatalf("colls len = %d, want 1", len(colls))
	}
	if colls[0].Unsupported() != "" {
		t.Errorf("unsupported = %q, want empty", colls[0].Unsupported())
	}
}

func TestParseFileKeepsDistinctFragmentsFromSameRepo(t *testing.T) {
	content := `---
collections:
  - name: git+https://github.com/org/community.repo.git#/collA/
    version: 1.0.0
  - name: git+https://github.com/org/community.repo.git#/collB/
    version: 1.0.0
`
	filePath := writeTemp(t, content)
	p := New(newFakeRunner())
	_, _, colls, extras, mapForm, err := p.ParseFile(filePath)
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}
	if len(colls) != 2 {
		t.Fatalf("ParseFile() kept %d collections, want both fragment entries", len(colls))
	}
	if err := p.UpdateFile(nil, colls, extras, mapForm, filePath, nil); err != nil {
		t.Fatalf("UpdateFile() error = %v", err)
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("reading updated file: %v", err)
	}
	out := string(data)
	for _, fragment := range []string{"#/collA/", "#/collB/"} {
		if !strings.Contains(out, fragment) {
			t.Errorf("UpdateFile() lost fragment %s:\n%s", fragment, out)
		}
	}
}
