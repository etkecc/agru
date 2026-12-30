package installer

import (
	"errors"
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
	var colls models.Collections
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

func TestExtractCollectionMarksTargetBeforeExtraction(t *testing.T) {
	collPath := t.TempDir()
	entry := newCollection(t, "3.13.0")
	galaxy := map[string]any{"namespace": "community", "name": "docker", "version": "3.13.0"}
	meta := &collectionMeta{Namespace: "community", Name: "docker", Meta: galaxy}
	target := entry.GetPath(collPath)
	marker := filepath.Join(target, installMarkerName)

	interrupted := &Installer{runner: &callbackRunner{fn: func(command, _ string) (string, error) {
		if strings.HasPrefix(command, "tar -xf") {
			return "", errors.New("simulated interruption")
		}
		return "", nil
	}}}
	if err := interrupted.extractCollection(entry, meta, nil, target, "archive.tar"); err == nil {
		t.Fatal("extractCollection() with a failing tar = nil, want an error")
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("interrupted extraction left no install marker behind: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "MANIFEST.json")); !os.IsNotExist(err) {
		t.Errorf("interrupted extraction left a manifest, which reads as installed: stat err = %v", err)
	}
	if err := RemoveCollectionDir(target); err != nil {
		t.Fatalf("interrupted install left a dir that cannot be replaced: %v", err)
	}

	ok := &Installer{runner: &callbackRunner{fn: func(command, _ string) (string, error) {
		if strings.HasPrefix(command, "tar -xf") {
			if err := os.WriteFile(filepath.Join(target, "galaxy.yml"), []byte("namespace: community\n"), 0o600); err != nil {
				return "", err
			}
		}
		return "", nil
	}}}
	if err := ok.extractCollection(entry, meta, nil, target, "archive.tar"); err != nil {
		t.Fatalf("extractCollection() error = %v", err)
	}
	info, err := models.ParseManifest(mustRead(t, filepath.Join(target, "MANIFEST.json")))
	if err != nil {
		t.Fatalf("extracted manifest is unreadable: %v", err)
	}
	if info["version"] != "3.13.0" {
		t.Errorf("manifest version = %v, want 3.13.0", info["version"])
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("successful extraction left the install marker behind: stat err = %v", err)
	}
	if got := dirMode(t, target); got != 0o700 {
		t.Errorf("collection dir mode = %o, want 700", got)
	}
	if got := dirMode(t, filepath.Dir(target)); got != 0o755 {
		t.Errorf("namespace dir mode = %o, want 755", got)
	}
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
	var colls models.Collections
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
		"galaxy.yml":                "namespace: community\nname: library_inventory_filtering_v1\nversion: 1.1.5\nauthors:\n  - Felix\n",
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

func TestInstallCollectionArbitraryBasenameMultiCollection(t *testing.T) {
	repo := collectionGitRepo(t, "repo_name", map[string]string{
		"collectionA/galaxy.yml": "namespace: community\nname: alpha\nversion: 0.1.0\n",
		"collectionA/alpha.txt":  "alpha\n",
		"collectionB/galaxy.yml": "namespace: community\nname: beta\nversion: 0.2.0\n",
		"collectionB/beta.txt":   "beta\n",
		"empty/README.md":        "no metadata\n",
	}, "1.2.3")
	inst, collPath := newCollectionInstaller(t)
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo, "1.2.3"), nil); err != nil {
		t.Fatalf("InstallMissing() error = %v", err)
	}
	for _, want := range []struct{ name, file string }{
		{"alpha", "alpha.txt"},
		{"beta", "beta.txt"},
	} {
		target := installedCollectionDir(collPath, want.name)
		if _, err := os.Stat(filepath.Join(target, want.file)); err != nil {
			t.Errorf("installed %s missing %s: %v", want.name, want.file, err)
		}
		info := readInstalledManifest(t, collPath, want.name)
		if info["name"] != want.name || info["version"] != "1.2.3" {
			t.Errorf("manifest for %s = %v/%v, want %s/1.2.3", want.name, info["name"], info["version"], want.name)
		}
	}
	if _, err := os.Stat(installedCollectionDir(collPath, "repo_name")); !os.IsNotExist(err) {
		t.Errorf("repo basename path was created: %v", err)
	}
	if _, err := os.Stat(installedCollectionDir(collPath, "empty")); !os.IsNotExist(err) {
		t.Errorf("metadata-less subdir was installed: %v", err)
	}
	installed := inst.GetInstalledCollections(nil)
	if len(installed) != 2 || installed[0].GetFQCN() != "community.alpha" || installed[1].GetFQCN() != "community.beta" {
		t.Fatalf("GetInstalledCollections() = %v, want community.alpha and community.beta", installed)
	}
}

func TestInstallCollectionFragmentSelectsSubdir(t *testing.T) {
	repo := collectionGitRepo(t, "multi_repo", map[string]string{
		"namespace/collectionA/galaxy.yml": "namespace: community\nname: alpha\nversion: 1.0.0\n",
		"namespace/collectionA/a.txt":      "a\n",
		"namespace/collectionB/galaxy.yml": "namespace: community\nname: beta\nversion: 1.0.0\n",
		"namespace/collectionB/b.txt":      "b\n",
	}, "1.0.0")
	inst, collPath := newCollectionInstaller(t)
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo+"#/namespace/collectionA/", "1.0.0"), nil); err != nil {
		t.Fatalf("InstallMissing() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(installedCollectionDir(collPath, "alpha"), "a.txt")); err != nil {
		t.Errorf("fragment collection alpha not installed: %v", err)
	}
	if _, err := os.Stat(installedCollectionDir(collPath, "beta")); !os.IsNotExist(err) {
		t.Errorf("unselected sibling beta was installed: %v", err)
	}
}

func TestInstallCollectionFragmentNamespaceInstallsAll(t *testing.T) {
	repo := collectionGitRepo(t, "multi_repo_ns", map[string]string{
		"namespace/collectionA/galaxy.yml": "namespace: community\nname: alpha\nversion: 1.0.0\n",
		"namespace/collectionB/galaxy.yml": "namespace: community\nname: beta\nversion: 1.0.0\n",
	}, "1.0.0")
	inst, collPath := newCollectionInstaller(t)
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo+"#/namespace/", "1.0.0"), nil); err != nil {
		t.Fatalf("InstallMissing() error = %v", err)
	}
	for _, name := range []string{"alpha", "beta"} {
		if _, err := os.Stat(installedCollectionDir(collPath, name)); err != nil {
			t.Errorf("fragment namespace collection %s not installed: %v", name, err)
		}
	}
}

func TestInstallCollectionReadsManifestJSONMetadata(t *testing.T) {
	manifest := `{"collection_info":{"namespace":"community","name":"from_manifest","version":"2.0.0","authors":["someone"]},"format":"1.0.0"}`
	repo := collectionGitRepo(t, "repo_manifest", map[string]string{
		"MANIFEST.json": manifest,
		"README.md":     "readme\n",
	}, "2.0.0")
	inst, collPath := newCollectionInstaller(t)
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo, "2.0.0"), nil); err != nil {
		t.Fatalf("InstallMissing() error = %v", err)
	}
	info := readInstalledManifest(t, collPath, "from_manifest")
	if info["namespace"] != "community" || info["name"] != "from_manifest" || info["version"] != "2.0.0" {
		t.Errorf("manifest metadata = %v/%v@%v, want community/from_manifest@2.0.0", info["namespace"], info["name"], info["version"])
	}
}

func TestInstallCollectionRejectsInvalidMetadataIdentity(t *testing.T) {
	repo := collectionGitRepo(t, "bad_repo", map[string]string{
		"galaxy.yml": "namespace: ../evil\nname: coll\nversion: 1.0.0\n",
	}, "1.0.0")
	inst, _ := newCollectionInstaller(t)
	err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo, "1.0.0"), nil)
	if err == nil || !strings.Contains(err.Error(), "invalid collection metadata") {
		t.Fatalf("InstallMissing() = %v, want invalid collection metadata error", err)
	}
}

func TestInstallCollectionRejectsFragmentEscape(t *testing.T) {
	repo := collectionGitRepo(t, "escape_repo", map[string]string{
		"galaxy.yml": "namespace: community\nname: escape\nversion: 1.0.0\n",
	}, "1.0.0")
	inst, collPath := newCollectionInstaller(t)
	err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo+"#/../outside", "1.0.0"), nil)
	if err == nil || !strings.Contains(err.Error(), "invalid collection subdirectory") {
		t.Fatalf("InstallMissing() = %v, want invalid collection subdirectory error", err)
	}
	if _, statErr := os.Stat(installedCollectionDir(collPath, "escape")); !os.IsNotExist(statErr) {
		t.Errorf("escaping fragment still installed a collection: %v", statErr)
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
	progress := make(chan Progress, 16)
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo, "1.1.5"), progress); err != nil {
		t.Fatalf("second InstallMissing() error = %v", err)
	}
	var skipped, done bool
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

func TestInstallCollectionSHAPinUsesPinnedMetadata(t *testing.T) {
	repo := collectionGitRepo(t, "sha_repo", map[string]string{
		"galaxy.yml": "namespace: community\nname: pinned_coll\nversion: 1.0.0\n",
		"pinned.txt": "pinned\n",
	}, "v1.0.0")
	repoDir := strings.TrimPrefix(repo, "git+file://")
	sha := strings.TrimSpace(runCollectionGitOutput(t, repoDir, "rev-parse", "HEAD"))
	if err := os.WriteFile(filepath.Join(repoDir, "galaxy.yml"), []byte("namespace: community\nname: hijacked\nversion: 2.0.0\n"), 0o600); err != nil {
		t.Fatalf("rewriting galaxy.yml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "default.txt"), []byte("default\n"), 0o600); err != nil {
		t.Fatalf("writing default branch file: %v", err)
	}
	runCollectionGit(t, repoDir, "add", ".")
	runCollectionGit(t, repoDir, "commit", "-qm", "default branch change")
	inst, collPath := newCollectionInstaller(t)
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo, sha), nil); err != nil {
		t.Fatalf("InstallMissing() error = %v", err)
	}
	target := installedCollectionDir(collPath, "pinned_coll")
	if _, err := os.Stat(filepath.Join(target, "pinned.txt")); err != nil {
		t.Fatalf("pinned collection missing pinned.txt: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "default.txt")); !os.IsNotExist(err) {
		t.Errorf("pinned collection got default branch file: %v", err)
	}
	if _, err := os.Stat(installedCollectionDir(collPath, "hijacked")); !os.IsNotExist(err) {
		t.Errorf("default branch metadata installed under hijacked identity: %v", err)
	}
	info := readInstalledManifest(t, collPath, "pinned_coll")
	if info["name"] != "pinned_coll" || info["version"] != sha {
		t.Errorf("manifest = %v/%v@%v, want pinned_coll/%v", info["namespace"], info["name"], info["version"], sha)
	}
}

func TestInstallCollectionConcurrentDuplicateTargets(t *testing.T) {
	repo := collectionGitRepo(t, "monorepo", map[string]string{
		"ns/collectionA/galaxy.yml": "namespace: community\nname: alpha\nversion: 1.0.0\n",
		"ns/collectionA/alpha.txt":  "alpha\n",
	}, "1.0.0")
	inst, collPath := newCollectionInstaller(t)
	colls := parseCollectionEntry(t, repo+"#/ns/", "1.0.0")
	colls = append(colls, parseCollectionEntry(t, repo+"#/ns/collectionA/", "1.0.0")...)
	if err := inst.InstallMissing(models.File{}, colls, nil); err != nil {
		t.Fatalf("InstallMissing() concurrent duplicate target error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(installedCollectionDir(collPath, "alpha"), "alpha.txt")); err != nil {
		t.Errorf("concurrent duplicate install lost collection content: %v", err)
	}
	info := readInstalledManifest(t, collPath, "alpha")
	if info["name"] != "alpha" || info["version"] != "1.0.0" {
		t.Errorf("manifest = %v/%v@%v, want alpha/1.0.0", info["namespace"], info["name"], info["version"])
	}
}

// runCollectionGitOutput runs a git command and returns trimmed stdout.
func runCollectionGitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v output: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}
