package installer

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/etkecc/agru/internal/models"
	"github.com/etkecc/agru/internal/runner"
)

// countingRunner wraps a runner and counts git clone invocations.
type countingRunner struct {
	inner  runner.Runner
	clones atomic.Int64
}

// RunArgs forwards to the wrapped runner and counts clone calls.
func (r *countingRunner) RunArgs(args []string, dir string) (string, error) {
	if len(args) >= 2 && args[0] == "git" && args[1] == "clone" {
		r.clones.Add(1)
	}
	return r.inner.RunArgs(args, dir)
}

// newCountingCollectionInstaller builds a real-command installer with clone counting.
func newCountingCollectionInstaller(t *testing.T) (*Installer, *countingRunner) {
	t.Helper()
	root := t.TempDir()
	collPath := filepath.Join(root, "collections")
	counter := &countingRunner{inner: runner.New()}
	inst := New(counter, filepath.Join(root, "roles"), collPath, 0, true)
	return inst, counter
}

func TestNormalizeRepoURL(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "https",
			raw:  "https://github.com/grafana/grafana-ansible-collection",
			want: "github.com/grafana/grafana-ansible-collection",
		},
		{
			name: "git plus with .git and trailing slash",
			raw:  "git+https://github.com/grafana/grafana-ansible-collection.git/",
			want: "github.com/grafana/grafana-ansible-collection",
		},
		{
			name: "scp",
			raw:  "git@github.com:grafana/grafana-ansible-collection.git",
			want: "github.com/grafana/grafana-ansible-collection",
		},
		{
			name: "ssh",
			raw:  "ssh://git@github.com/grafana/grafana-ansible-collection.git",
			want: "github.com/grafana/grafana-ansible-collection",
		},
		{
			name: "git protocol lowercase host",
			raw:  "git://GitHub.com/grafana/grafana-ansible-collection",
			want: "github.com/grafana/grafana-ansible-collection",
		},
		{
			name: "file",
			raw:  "git+file:///tmp/repo.git/",
			want: "file:tmp/repo",
		},
		{
			name: "different repo",
			raw:  "https://github.com/grafana/other",
			want: "github.com/grafana/other",
		},
		{
			name: "empty",
			raw:  "",
			want: "",
		},
		{
			name: "garbage",
			raw:  "not a url",
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeRepoURL(tt.raw); got != tt.want {
				t.Errorf("normalizeRepoURL(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestInstallCollectionSkipsArbitraryBasenameViaRepository(t *testing.T) {
	repo := collectionGitRepo(t, "grafana-ansible-collection", map[string]string{
		"galaxy.yml": "namespace: community\nname: grafana\nversion: 6.1.0\nrepository: " + repoURLPlaceholder + "\n",
		"README.md":  "readme\n",
	}, "6.1.0")
	inst, counter := newCountingCollectionInstaller(t)
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo, "6.1.0"), nil); err != nil {
		t.Fatalf("first InstallMissing() error = %v", err)
	}
	if got := counter.clones.Load(); got != 1 {
		t.Fatalf("first install clones = %d, want 1", got)
	}

	progress := make(chan Progress, 16)
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo, "6.1.0"), progress); err != nil {
		t.Fatalf("second InstallMissing() error = %v", err)
	}
	if got := counter.clones.Load(); got != 1 {
		t.Errorf("second install clones = %d, want 1 (no new clone)", got)
	}
	var skipped, done bool
	for pr := range progress {
		if pr.Status == "skipped" && pr.Name == "community.grafana" {
			skipped = true
		}
		if pr.Status == "done" {
			done = true
		}
	}
	if !skipped || done {
		t.Errorf("second install skipped=%v done=%v, want skipped community.grafana and no done", skipped, done)
	}
}

func TestInstallCollectionSkipsMultiCollectionViaRepository(t *testing.T) {
	repo := collectionGitRepo(t, "ansible-bundle", map[string]string{
		"alpha/galaxy.yml": "namespace: community\nname: alpha\nversion: 1.0.0\nrepository: " + repoURLPlaceholder + "\n",
		"beta/galaxy.yml":  "namespace: community\nname: beta\nversion: 1.0.0\nrepository: " + repoURLPlaceholder + "\n",
	}, "1.0.0")
	inst, counter := newCountingCollectionInstaller(t)
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo, "1.0.0"), nil); err != nil {
		t.Fatalf("first InstallMissing() error = %v", err)
	}
	progress := make(chan Progress, 32)
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo, "1.0.0"), progress); err != nil {
		t.Fatalf("second InstallMissing() error = %v", err)
	}
	if got := counter.clones.Load(); got != 1 {
		t.Errorf("second install clones = %d, want 1 (no new clone)", got)
	}
	skipped := make(map[string]bool)
	for pr := range progress {
		if pr.Status == "skipped" {
			skipped[pr.Name] = true
		}
	}
	for _, name := range []string{"community.alpha", "community.beta"} {
		if !skipped[name] {
			t.Errorf("second install did not report %s skipped: %v", name, skipped)
		}
	}
}

func TestInstallCollectionFragmentUsesClonePath(t *testing.T) {
	repo := collectionGitRepo(t, "multi_repo", map[string]string{
		"namespace/collectionA/galaxy.yml": "namespace: community\nname: alpha\nversion: 1.0.0\nrepository: " + repoURLPlaceholder + "\n",
		"namespace/collectionB/galaxy.yml": "namespace: community\nname: beta\nversion: 1.0.0\nrepository: " + repoURLPlaceholder + "\n",
	}, "1.0.0")
	inst, counter := newCountingCollectionInstaller(t)
	entryA := repo + "#/namespace/collectionA/"
	entryB := repo + "#/namespace/collectionB/"
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, entryA, "1.0.0"), nil); err != nil {
		t.Fatalf("first InstallMissing() error = %v", err)
	}
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, entryB, "1.0.0"), nil); err != nil {
		t.Fatalf("second InstallMissing() error = %v", err)
	}
	if got := counter.clones.Load(); got != 2 {
		t.Errorf("fragment install clones = %d, want 2", got)
	}
	if _, err := os.Stat(installedCollectionDir(inst.collPath, "beta")); err != nil {
		t.Errorf("switched fragment did not install beta: %v", err)
	}
}

func TestInstallCollectionSkipsWithManifestRepositoryWhenGalaxyMissing(t *testing.T) {
	repo := collectionGitRepo(t, "grafana-ansible-collection", map[string]string{
		"galaxy.yml": "namespace: community\nname: grafana\nversion: 6.1.0\n",
	}, "6.1.0")
	inst, counter := newCountingCollectionInstaller(t)
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo, "6.1.0"), nil); err != nil {
		t.Fatalf("first InstallMissing() error = %v", err)
	}
	if err := inst.InstallMissing(models.File{}, parseCollectionEntry(t, repo, "6.1.0"), nil); err != nil {
		t.Fatalf("second InstallMissing() error = %v", err)
	}
	if got := counter.clones.Load(); got != 1 {
		t.Errorf("clones with manifest repository field = %d, want 1", got)
	}
}

func TestInstallCollectionRestoresMissingSiblingViaManifestSet(t *testing.T) {
	repo := collectionGitRepo(t, "ansible-bundle", map[string]string{
		"alpha/galaxy.yml": "namespace: community\nname: alpha\nversion: 1.0.0\nrepository: " + repoURLPlaceholder + "\n",
		"beta/galaxy.yml":  "namespace: community\nname: beta\nversion: 1.0.0\nrepository: " + repoURLPlaceholder + "\n",
	}, "1.0.0")
	inst, counter := newCountingCollectionInstaller(t)
	entry := parseCollectionEntry(t, repo, "1.0.0")
	if err := inst.InstallMissing(models.File{}, entry, nil); err != nil {
		t.Fatalf("first InstallMissing() error = %v", err)
	}
	betaDir := installedCollectionDir(inst.collPath, "beta")
	if err := os.RemoveAll(betaDir); err != nil {
		t.Fatalf("removing beta: %v", err)
	}
	if err := inst.InstallMissing(models.File{}, entry, nil); err != nil {
		t.Fatalf("second InstallMissing() error = %v", err)
	}
	if got := counter.clones.Load(); got != 2 {
		t.Errorf("clones after deleting sibling = %d, want 2", got)
	}
	if _, err := os.Stat(installedCollectionDir(inst.collPath, "beta")); err != nil {
		t.Errorf("deleted sibling was not restored: %v", err)
	}
	if err := inst.InstallMissing(models.File{}, entry, nil); err != nil {
		t.Fatalf("third InstallMissing() error = %v", err)
	}
	if got := counter.clones.Load(); got != 2 {
		t.Errorf("clones after restoring sibling = %d, want 2", got)
	}
}

func TestInstallCollectionMigratesLegacyManifestProvenance(t *testing.T) {
	repo := collectionGitRepo(t, "grafana-ansible-collection", map[string]string{
		"galaxy.yml": "namespace: community\nname: grafana\nversion: 6.1.0\n",
	}, "6.1.0")
	inst, counter := newCountingCollectionInstaller(t)
	entry := parseCollectionEntry(t, repo, "6.1.0")
	if err := inst.InstallMissing(models.File{}, entry, nil); err != nil {
		t.Fatalf("first InstallMissing() error = %v", err)
	}
	target := installedCollectionDir(inst.collPath, "grafana")
	legacy := `{"collection_info":{"namespace":"community","name":"grafana","version":"6.1.0"},"format":"1.0.0"}`
	if err := os.WriteFile(filepath.Join(target, "MANIFEST.json"), []byte(legacy), 0o600); err != nil {
		t.Fatalf("writing legacy manifest: %v", err)
	}
	if err := inst.InstallMissing(models.File{}, entry, nil); err != nil {
		t.Fatalf("second InstallMissing() error = %v", err)
	}
	if got := counter.clones.Load(); got != 2 {
		t.Errorf("clones while migrating manifest = %d, want 2", got)
	}
	info, err := models.ParseManifest(mustRead(t, filepath.Join(target, "MANIFEST.json")))
	if err != nil {
		t.Fatalf("parsing migrated manifest: %v", err)
	}
	if info["repository"] != strings.TrimPrefix(repo, "git+") {
		t.Errorf("migrated manifest repository = %v, want requirement repo URL", info["repository"])
	}
	if err := inst.InstallMissing(models.File{}, entry, nil); err != nil {
		t.Fatalf("third InstallMissing() error = %v", err)
	}
	if got := counter.clones.Load(); got != 2 {
		t.Errorf("clones after manifest migration = %d, want 2", got)
	}
}

func TestInstalledCollectionFQCNsChecksVersionAndRepository(t *testing.T) {
	root := t.TempDir()
	collPath := filepath.Join(root, "collections")
	target := filepath.Join(collPath, "ansible_collections", "community", "grafana")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatalf("mkdir collection: %v", err)
	}
	manifest := `{"collection_info":{"namespace":"community","name":"grafana","version":"6.1.0"},` +
		`"agru":{"collections":["community.grafana"]},"format":"1.0.0"}`
	if err := os.WriteFile(filepath.Join(target, "MANIFEST.json"), []byte(manifest), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	galaxy := "namespace: community\nname: grafana\nversion: 6.1.0\nrepository: https://github.com/grafana/grafana-ansible-collection\n"
	if err := os.WriteFile(filepath.Join(target, "galaxy.yml"), []byte(galaxy), 0o600); err != nil {
		t.Fatalf("write galaxy.yml: %v", err)
	}
	inst := New(runner.New(), filepath.Join(root, "roles"), collPath, 0, true)
	inst.collFS = os.DirFS(collPath)
	cache := newRepoIndexCache(inst)

	matching := parseCollectionEntry(t, "git+https://github.com/grafana/grafana-ansible-collection.git", "6.1.0")[0]
	if got := inst.installedCollectionFQCNs(matching, cache); len(got) != 1 || got[0] != "community.grafana" {
		t.Errorf("installedCollectionFQCNs(matching) = %v, want [community.grafana]", got)
	}
	mismatch := parseCollectionEntry(t, "git+https://github.com/grafana/grafana-ansible-collection.git", "6.2.0")[0]
	if got := inst.installedCollectionFQCNs(mismatch, cache); len(got) != 0 {
		t.Errorf("installedCollectionFQCNs(version mismatch) = %v, want empty", got)
	}
	otherRepo := parseCollectionEntry(t, "git+https://github.com/grafana/other.git", "6.1.0")[0]
	if got := inst.installedCollectionFQCNs(otherRepo, cache); len(got) != 0 {
		t.Errorf("installedCollectionFQCNs(other repo) = %v, want empty", got)
	}
}
