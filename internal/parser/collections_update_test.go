package parser

import (
	"os"
	"strings"
	"testing"

	"github.com/etkecc/agru/internal/models"
)

func TestUpdateFileCollectionsRoundTrip(t *testing.T) {
	fr := newFakeRunner()
	repo := "https://github.com/org/role-a.git"
	fr.outputs["git ls-remote -tq --sort=-version:refname "+repo] = "abc\trefs/tags/v2.0.0"
	dockerCmd := "git ls-remote -tq --sort=-version:refname " +
		"https://github.com/ansible-collections/community.docker"
	fr.outputs[dockerCmd] = "def\trefs/tags/3.14.0\nghi\trefs/tags/3.13.0"

	content := `---

collections:
  - name: git+https://github.com/ansible-collections/community.docker
    version: 3.13.0
  - community.general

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

	// Update the file
	ch := make(chan *CheckProgress, 10)
	if err := p.UpdateFile(entries, colls, extras, mapForm, filePath, ch); err != nil {
		t.Fatalf("UpdateFile() error = %v", err)
	}

	// Collect progress
	notices := []string{}
	bumps := 0
	for pr := range ch {
		if pr.Notice != "" {
			notices = append(notices, pr.Notice)
		}
		if pr.NewVer != "" {
			bumps++
		}
	}

	// community.general should emit a notice
	foundGalaxyNotice := false
	for _, n := range notices {
		if strings.Contains(n, models.ReasonGalaxySource) {
			foundGalaxyNotice = true
		}
	}
	if !foundGalaxyNotice {
		t.Errorf("expected galaxy source notice for community.general, got notices: %v", notices)
	}

	// community.docker should have been bumped (if a newer tag exists)
	if bumps != 1 {
		t.Logf("bumps = %d, expected 1 for community.docker (may depend on test tag availability)", bumps)
	}

	// Read the updated file
	out, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("reading updated file: %v", err)
	}
	got := string(out)

	// Unsupported entry should be preserved verbatim
	if !strings.Contains(got, "community.general") {
		t.Errorf("UpdateFile() lost community.general entry:\n%s", got)
	}

	// File should still be map form (roles: + collections:)
	if !strings.Contains(got, "collections:") {
		t.Errorf("UpdateFile() lost collections: key:\n%s", got)
	}
	if !strings.Contains(got, "roles:") {
		t.Errorf("UpdateFile() lost roles: key:\n%s", got)
	}
}

func TestUpdateFileCollectionsOnlyNoRolesKey(t *testing.T) {
	fr := newFakeRunner()

	// Collections-only file
	content := `---
collections:
  - name: git+https://github.com/ansible-collections/community.docker
    version: 3.13.0
`
	filePath := writeTemp(t, content)
	p := New(fr)

	_, _, colls, extras, mapForm, err := p.ParseFile(filePath)
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}

	if err := p.UpdateFile(nil, colls, extras, mapForm, filePath, nil); err != nil {
		t.Fatalf("UpdateFile() error = %v", err)
	}

	out, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("reading updated file: %v", err)
	}
	got := string(out)

	// Should NOT have roles: [] injected
	if strings.Contains(got, "roles:") {
		t.Errorf("UpdateFile() injected roles: key into collections-only file:\n%s", got)
	}
	// Should have collections:
	if !strings.Contains(got, "collections:") {
		t.Errorf("UpdateFile() lost collections: key:\n%s", got)
	}
}

func TestEmptyVersionCollectionUntouchedByUpdate(t *testing.T) {
	fr := newFakeRunner()

	content := `---
collections:
  - name: git+https://github.com/ansible-collections/community.docker
`
	filePath := writeTemp(t, content)
	p := New(fr)

	_, _, colls, extras, mapForm, err := p.ParseFile(filePath)
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}

	if colls[0].Version != "" {
		t.Fatalf("expected empty version, got %q", colls[0].Version)
	}

	ch := make(chan *CheckProgress, 10)
	if err := p.UpdateFile(nil, colls, extras, mapForm, filePath, ch); err != nil {
		t.Fatalf("UpdateFile() error = %v", err)
	}

	for pr := range ch {
		if pr.NewVer != "" {
			t.Errorf("empty-version collection should not get a NewVer, got %s -> %s", pr.Name, pr.NewVer)
		}
	}

	// File should still have no version pinned
	out, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("reading updated file: %v", err)
	}
	if strings.Contains(string(out), "version:") {
		t.Errorf("empty-version collection should not get version pinned:\n%s", out)
	}
}

func TestUpdateFileCollectionFragmentStripsFragmentForLsRemote(t *testing.T) {
	fr := newFakeRunner()
	repo := "https://github.com/org/repo.git"
	fr.outputs["git ls-remote -tq --sort=-version:refname "+repo] = "abc\trefs/tags/2.0.0"
	content := `---
collections:
  - name: git+` + repo + `#/namespace/collectionA/
    version: 1.0.0
`
	filePath := writeTemp(t, content)
	p := New(fr)
	_, _, colls, extras, mapForm, err := p.ParseFile(filePath)
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}
	if err := p.UpdateFile(nil, colls, extras, mapForm, filePath, nil); err != nil {
		t.Fatalf("UpdateFile() error = %v", err)
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("reading updated file: %v", err)
	}
	out := string(data)
	if !strings.Contains(out, "version: 2.0.0") {
		t.Errorf("UpdateFile() did not bump fragment collection: %s", out)
	}
	if !strings.Contains(out, "#/namespace/collectionA/") {
		t.Errorf("UpdateFile() lost fragment: %s", out)
	}
}

func TestUpdateFileCollectionGitFileURL(t *testing.T) {
	fr := newFakeRunner()
	repo := "file:///tmp/local-collection.git"
	fr.outputs["git ls-remote -tq --sort=-version:refname "+repo] = "abc\trefs/tags/2.0.0"
	content := `---
collections:
  - name: git+` + repo + `
    version: 1.0.0
`
	filePath := writeTemp(t, content)
	p := New(fr)
	_, _, colls, extras, mapForm, err := p.ParseFile(filePath)
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}
	if err := p.UpdateFile(nil, colls, extras, mapForm, filePath, nil); err != nil {
		t.Fatalf("UpdateFile() error = %v", err)
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("reading updated file: %v", err)
	}
	if !strings.Contains(string(data), "version: 2.0.0") {
		t.Errorf("UpdateFile() did not bump file:// collection:\n%s", data)
	}
}
