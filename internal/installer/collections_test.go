package installer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/etkecc/agru/internal/models"
	"github.com/etkecc/agru/internal/runner"
)

// newCollection builds a git-sourced collection entry the way requirements.yml parsing does.
func newCollection(t *testing.T, version string) *models.Collection {
	t.Helper()
	doc := "- name: git+https://github.com/ansible-collections/community.docker\n"
	if version != "" {
		doc += "  version: " + version + "\n"
	}
	colls := models.Collections{}
	if err := yaml.Unmarshal([]byte(doc), &colls); err != nil {
		t.Fatalf("parsing collection fixture: %v", err)
	}
	if len(colls) != 1 {
		t.Fatalf("got %d collections, want 1", len(colls))
	}
	return colls[0]
}

// dirMode returns the permission bits of p.
func dirMode(t *testing.T, p string) os.FileMode {
	t.Helper()
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatalf("stat %s: %v", p, err)
	}
	return fi.Mode().Perm()
}

// mustRead returns the contents of p or fails the test.
func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("reading %s: %v", p, err)
	}
	return data
}

// newCollectionInstaller builds a real-command installer rooted in temp roles and collections paths.
func newCollectionInstaller(t *testing.T) (inst *Installer, collPath string) {
	t.Helper()
	root := t.TempDir()
	collPath = filepath.Join(root, "collections")
	inst = New(runner.New(), filepath.Join(root, "roles"), collPath, 0, true)
	return inst, collPath
}

// repoURLPlaceholder is replaced with a local repo's file URL in test fixtures.
const repoURLPlaceholder = "{{repoURL}}"

// collectionGitRepo creates a local tagged git repo named dirName under a temp dir.
func collectionGitRepo(t *testing.T, dirName string, files map[string]string, tag string) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), dirName)
	repoURL := "file://" + repo
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	for rel, content := range files {
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		content = strings.ReplaceAll(content, repoURLPlaceholder, repoURL)
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	runCollectionGit(t, repo, "init", "-q")
	runCollectionGit(t, repo, "config", "user.email", "test@example.com")
	runCollectionGit(t, repo, "config", "user.name", "test")
	runCollectionGit(t, repo, "config", "commit.gpgsign", "false")
	runCollectionGit(t, repo, "config", "tag.gpgsign", "false")
	runCollectionGit(t, repo, "add", ".")
	runCollectionGit(t, repo, "commit", "-qm", "init")
	runCollectionGit(t, repo, "tag", tag)
	return "git+file://" + repo
}

// runCollectionGit runs a git command in dir and fails on error.
func runCollectionGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// parseCollectionEntry parses one git-backed collection requirement.
func parseCollectionEntry(t *testing.T, name, version string) models.Collections {
	t.Helper()
	doc := fmt.Sprintf("- name: %q\n  type: git\n  version: %q\n", name, version)
	colls := models.Collections{}
	if err := yaml.Unmarshal([]byte(doc), &colls); err != nil {
		t.Fatalf("parsing collection fixture: %v", err)
	}
	if len(colls) != 1 {
		t.Fatalf("got %d collections, want 1", len(colls))
	}
	return colls
}

// installedCollectionDir returns the canonical installed path for community/name.
func installedCollectionDir(collPath, name string) string {
	return filepath.Join(collPath, "ansible_collections", "community", name)
}

// readInstalledManifest returns the generated MANIFEST.json collection_info for community/name.
func readInstalledManifest(t *testing.T, collPath, name string) map[string]any {
	t.Helper()
	data := mustRead(t, filepath.Join(installedCollectionDir(collPath, name), "MANIFEST.json"))
	info, err := models.ParseManifest(data)
	if err != nil {
		t.Fatalf("parsing installed manifest: %v", err)
	}
	return info
}

func TestInstallCollectionUsesMetadataIdentity(t *testing.T) {
	repo := collectionGitRepo(t, "community.library_inventory_filtering", map[string]string{
		"galaxy.yml": "namespace: community\nname: library_inventory_filtering_v1\n" +
			"version: 1.1.5\nauthors:\n  - Felix\n",
		"README.md":                 "readme\n",
		"plugins/modules/filter.py": "print('ok')\n",
	}, "1.1.5")
	inst, collPath := newCollectionInstaller(t)
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo, "1.1.5"), nil); err != nil {
		t.Fatalf("InstallMissing() error = %v", err)
	}
	target := installedCollectionDir(collPath, "library_inventory_filtering_v1")
	if _, err := os.Stat(filepath.Join(target, "plugins", "modules", "filter.py")); err != nil {
		t.Fatalf("installed collection missing module file: %v", err)
	}
	info := readInstalledManifest(t, collPath, "library_inventory_filtering_v1")
	if info["namespace"] != "community" || info["name"] != "library_inventory_filtering_v1" {
		t.Errorf("manifest identity = %v/%v, want community/library_inventory_filtering_v1", info["namespace"], info["name"])
	}
	if info["version"] != "1.1.5" {
		t.Errorf("manifest version = %v, want 1.1.5", info["version"])
	}
	if _, ok := info["authors"]; !ok {
		t.Errorf("manifest lost authors metadata: %v", info)
	}
	basenamePath := installedCollectionDir(collPath, "library_inventory_filtering")
	if _, err := os.Stat(basenamePath); !os.IsNotExist(err) {
		t.Errorf("basename-derived collection path exists: %v", err)
	}
	installed := inst.GetInstalledCollections(nil)
	if len(installed) != 1 || installed[0].GetFQCN() != "community.library_inventory_filtering_v1" {
		t.Fatalf("GetInstalledCollections() = %v, want community.library_inventory_filtering_v1", installed)
	}
}

func TestInstallCollectionSkipsUpToDateMetadataIdentity(t *testing.T) {
	repo := collectionGitRepo(t, "community.library_inventory_filtering", map[string]string{
		"galaxy.yml": "namespace: community\nname: library_inventory_filtering_v1\nversion: 1.1.5\n",
	}, "1.1.5")
	inst, _ := newCollectionInstaller(t)
	colls := parseCollectionEntry(t, repo, "1.1.5")
	if err := inst.InstallMissing(models.File{}, colls, nil); err != nil {
		t.Fatalf("first InstallMissing() error = %v", err)
	}
	progress := make(chan *Progress, 16)
	second := parseCollectionEntry(t, repo, "1.1.5")
	if err := inst.InstallMissing(models.File{}, second, progress); err != nil {
		t.Fatalf("second InstallMissing() error = %v", err)
	}
	skipped, done := false, false
	for pr := range progress {
		if pr.Status == "skipped" && pr.Name == "community.library_inventory_filtering_v1" {
			skipped = true
		}
		if pr.Status == "done" {
			done = true
		}
	}
	if !skipped || done {
		t.Errorf("second install skipped=%v done=%v, want skipped canonical fqcn and no done", skipped, done)
	}
}
