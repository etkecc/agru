package parser

import (
	"os"
	"strings"
	"testing"

	"github.com/etkecc/agru/internal/models"
)

func TestUpdateFile(t *testing.T) {
	fr := newFakeRunner()
	repo := "https://github.com/org/role-a.git"
	cmd := "git ls-remote -tq --sort=-version:refname " + repo
	fr.outputs[cmd] = "abc\trefs/tags/v2.0.0\ndef\trefs/tags/v1.0.0"

	entries := models.File{
		{Src: "git+" + repo, Version: "v1.0.0"},
	}
	// Manually set name to avoid path.Base parsing
	entries[0].Name = "role-a"

	tmpPath := writeTemp(t, "")
	p := New(fr)

	if err := p.UpdateFile(entries, nil, nil, false, tmpPath, nil); err != nil {
		t.Fatalf("UpdateFile() error = %v", err)
	}

	// Entry version should be updated in place
	if entries[0].Version != "v2.0.0" {
		t.Errorf("UpdateFile() entry version = %q, want v2.0.0", entries[0].Version)
	}

	// File should be written
	content, err := os.ReadFile(tmpPath)
	if err != nil {
		t.Fatalf("reading updated file: %v", err)
	}
	if !strings.HasPrefix(string(content), "---\n") {
		t.Errorf("UpdateFile() file content should start with ---, got: %q", string(content[:20]))
	}
}

// -u must round-trip the collections block untouched instead of eating it on the way out.
func TestUpdateFilePreservesCollections(t *testing.T) {
	fr := newFakeRunner()
	repo := "https://github.com/org/role-a.git"
	fr.outputs["git ls-remote -tq --sort=-version:refname "+repo] = "abc\trefs/tags/v2.0.0"

	content := `---

collections:
  - name: community.general
    version: 8.0.0

roles:
  - src: git+` + repo + `
    version: v1.0.0
`
	filePath := writeTemp(t, content)
	p := New(fr)

	entries, _, colls, extras, mapForm, err := p.ParseFile(filePath)
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}
	if err := p.UpdateFile(entries, colls, extras, mapForm, filePath, nil); err != nil {
		t.Fatalf("UpdateFile() error = %v", err)
	}

	out, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("reading updated file: %v", err)
	}
	got := string(out)
	if !strings.Contains(got, "community.general") {
		t.Errorf("UpdateFile() dropped the collections block:\n%s", got)
	}
	if !strings.Contains(got, "version: v2.0.0") {
		t.Errorf("UpdateFile() did not bump the role version:\n%s", got)
	}
}

// extras ride in from parse time, so an unreadable file at write time still keeps its collections.
func TestUpdateFilePreservesCollectionsWhenUnreadableAtWrite(t *testing.T) {
	fr := newFakeRunner()
	repo := "https://github.com/org/role-a.git"
	fr.outputs["git ls-remote -tq --sort=-version:refname "+repo] = "abc\trefs/tags/v2.0.0"

	content := `---

collections:
  - name: community.general
    version: 8.0.0

roles:
  - src: git+` + repo + `
    version: v1.0.0
`
	filePath := writeTemp(t, content)
	p := New(fr)

	entries, _, colls, extras, mapForm, err := p.ParseFile(filePath)
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}
	if err := os.Chmod(filePath, 0o200); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	if err := p.UpdateFile(entries, colls, extras, mapForm, filePath, nil); err != nil {
		t.Fatalf("UpdateFile() error = %v", err)
	}
	if err := os.Chmod(filePath, 0o600); err != nil {
		t.Fatalf("chmod back: %v", err)
	}

	out, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("reading updated file: %v", err)
	}
	if !strings.Contains(string(out), "community.general") {
		t.Errorf("UpdateFile() ate collections when the file was unreadable at write time:\n%s", out)
	}
}

func TestUpdateFileV1ListFormStaysList(t *testing.T) {
	fr := newFakeRunner()
	repo := "https://github.com/org/role-a.git"
	fr.outputs["git ls-remote -tq --sort=-version:refname "+repo] = "abc\trefs/tags/v2.0.0"

	// V1 list form: no roles: key, no collections:
	content := `- src: git+` + repo + `
  version: v1.0.0
`
	filePath := writeTemp(t, content)
	p := New(fr)

	entries, _, colls, extras, mapForm, err := p.ParseFile(filePath)
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}
	if mapForm {
		t.Errorf("mapForm = true, want false for v1 list form")
	}
	if len(colls) != 0 {
		t.Errorf("colls len = %d, want 0 for v1 list form", len(colls))
	}

	if err := p.UpdateFile(entries, colls, extras, mapForm, filePath, nil); err != nil {
		t.Fatalf("UpdateFile() error = %v", err)
	}

	out, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("reading updated file: %v", err)
	}
	got := string(out)

	// Should NOT have roles: key injected
	if strings.Contains(got, "roles:") {
		t.Errorf("UpdateFile() injected roles: key into v1 list file:\n%s", got)
	}
	// Should not have collections: key either
	if strings.Contains(got, "collections:") {
		t.Errorf("UpdateFile() injected collections: key into v1 list file:\n%s", got)
	}
}
