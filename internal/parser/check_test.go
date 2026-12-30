package parser

import (
	"strings"
	"testing"

	"github.com/etkecc/agru/internal/models"
)

func TestGetNewVersionSkipsIgnored(t *testing.T) {
	p := New(newFakeRunner())

	for _, version := range []string{"main", "master"} {
		newVer, err := p.getNewVersion("git+https://github.com/org/role.git", version)
		if err != nil {
			t.Errorf("getNewVersion(%q) error = %v", version, err)
		}
		if newVer != "" {
			t.Errorf("getNewVersion(%q) = %q, want empty (ignored version)", version, newVer)
		}
	}
}

func TestGetNewVersionSkipsNonGit(t *testing.T) {
	p := New(newFakeRunner())
	newVer, err := p.getNewVersion("https://example.com/role.tar.gz", "v1.0.0")
	if err != nil {
		t.Errorf("getNewVersion() error = %v", err)
	}
	if newVer != "" {
		t.Errorf("getNewVersion() = %q, want empty for non-git src", newVer)
	}
}

func TestGetNewVersionReturnsNewTag(t *testing.T) {
	fr := newFakeRunner()
	repo := "https://github.com/org/role.git"
	cmd := "git ls-remote -tq --sort=-version:refname " + repo
	fr.outputs[cmd] = "abc123\trefs/tags/v2.0.0\ndef456\trefs/tags/v1.0.0"

	p := New(fr)
	newVer, err := p.getNewVersion("git+"+repo, "v1.0.0")
	if err != nil {
		t.Fatalf("getNewVersion() error = %v", err)
	}
	if newVer != "v2.0.0" {
		t.Errorf("getNewVersion() = %q, want v2.0.0", newVer)
	}
}

func TestGetNewVersionSameVersion(t *testing.T) {
	fr := newFakeRunner()
	repo := "https://github.com/org/role.git"
	cmd := "git ls-remote -tq --sort=-version:refname " + repo
	fr.outputs[cmd] = "abc123\trefs/tags/v1.0.0"

	p := New(fr)
	newVer, err := p.getNewVersion("git+"+repo, "v1.0.0")
	if err != nil {
		t.Fatalf("getNewVersion() error = %v", err)
	}
	if newVer != "" {
		t.Errorf("getNewVersion() = %q, want empty when already at latest", newVer)
	}
}

func TestGetNewVersionHandlesCurlyBrace(t *testing.T) {
	fr := newFakeRunner()
	repo := "https://github.com/org/role.git"
	cmd := "git ls-remote -tq --sort=-version:refname " + repo
	// Some GitHub repos append ^{} to tag refs
	fr.outputs[cmd] = "abc123\trefs/tags/v2.0.0^{}\ndef456\trefs/tags/v1.0.0"

	p := New(fr)
	newVer, err := p.getNewVersion("git+"+repo, "v1.0.0")
	if err != nil {
		t.Fatalf("getNewVersion() error = %v", err)
	}
	if newVer != "v2.0.0" {
		t.Errorf("getNewVersion() = %q, want v2.0.0 (^{} stripped)", newVer)
	}
}

func TestGetNewVersionRejectsSpaceInRepo(t *testing.T) {
	p := New(newFakeRunner())
	_, err := p.getNewVersion("git+https://example.com/x.git extra", "v1.0.0")
	if err == nil || !strings.Contains(err.Error(), "space") {
		t.Fatalf("getNewVersion() = %v, want space rejection", err)
	}
}

func TestCheckProgressNoticeFlow(t *testing.T) {
	fr := newFakeRunner()
	repo := "https://github.com/org/role-a.git"
	fr.outputs["git ls-remote -tq --sort=-version:refname "+repo] = "abc\trefs/tags/v2.0.0"

	content := `---
collections:
  - community.general
  - name: git+https://github.com/ansible-collections/community.docker
    version: 3.13.0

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

	ch := make(chan *CheckProgress, 10)
	if err := p.UpdateFile(entries, colls, extras, mapForm, filePath, ch); err != nil {
		t.Fatalf("UpdateFile() error = %v", err)
	}

	seen := []*CheckProgress{}
	for pr := range ch {
		seen = append(seen, pr)
	}

	// Should have 3 items: 1 notice (community.general) + 1 bump (community.docker) + 1 bump (role-a)
	if len(seen) != 3 {
		t.Fatalf("expected 3 progress events, got %d: %+v", len(seen), seen)
	}

	// Find the notice
	foundNotice := false
	for _, pr := range seen {
		if pr.Notice != "" {
			foundNotice = true
			if pr.Name != "community.general" {
				t.Errorf("notice name = %q, want community.general", pr.Name)
			}
			if pr.Notice != models.ReasonGalaxySource {
				t.Errorf("notice = %q, want %q", pr.Notice, models.ReasonGalaxySource)
			}
		}
	}
	if !foundNotice {
		t.Error("expected a notice progress event")
	}
}
