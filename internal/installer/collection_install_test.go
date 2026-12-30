package installer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/etkecc/agru/internal/models"
)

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
	entry := parseCollectionEntry(t, repo+"#/namespace/collectionA/", "1.0.0")
	if err := inst.InstallMissing(models.File{}, entry, nil); err != nil {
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
	entry := parseCollectionEntry(t, repo+"#/namespace/", "1.0.0")
	if err := inst.InstallMissing(models.File{}, entry, nil); err != nil {
		t.Fatalf("InstallMissing() error = %v", err)
	}
	for _, name := range []string{"alpha", "beta"} {
		if _, err := os.Stat(installedCollectionDir(collPath, name)); err != nil {
			t.Errorf("fragment namespace collection %s not installed: %v", name, err)
		}
	}
}

func TestInstallCollectionReadsManifestJSONMetadata(t *testing.T) {
	manifest := `{"collection_info":{"namespace":"community","name":"from_manifest","version":"2.0.0",` +
		`"authors":["someone"]},"format":"1.0.0"}`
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
		t.Errorf("manifest metadata = %v/%v@%v, want community/from_manifest@2.0.0",
			info["namespace"], info["name"], info["version"])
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

func TestInstallCollectionSHAPinUsesPinnedMetadata(t *testing.T) {
	repo := collectionGitRepo(t, "sha_repo", map[string]string{
		"galaxy.yml": "namespace: community\nname: pinned_coll\nversion: 1.0.0\n",
		"pinned.txt": "pinned\n",
	}, "v1.0.0")
	repoDir := strings.TrimPrefix(repo, "git+file://")
	sha := strings.TrimSpace(runCollectionGitOutput(t, repoDir, "rev-parse", "HEAD"))
	if err := os.WriteFile(
		filepath.Join(repoDir, "galaxy.yml"),
		[]byte("namespace: community\nname: hijacked\nversion: 2.0.0\n"),
		0o600,
	); err != nil {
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
