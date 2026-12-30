package installer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverCollectionsUsesSymlinkSafeSubdir(t *testing.T) {
	root := t.TempDir()
	realRoot := filepath.Join(root, "real")
	if err := os.MkdirAll(filepath.Join(realRoot, "namespace", "collectionA"), 0o755); err != nil {
		t.Fatalf("mkdir real clone: %v", err)
	}
	galaxy := "namespace: community\nname: alpha\nversion: 1.0.0\n"
	if err := os.WriteFile(
		filepath.Join(realRoot, "namespace", "collectionA", "galaxy.yml"),
		[]byte(galaxy),
		0o600,
	); err != nil {
		t.Fatalf("writing galaxy.yml: %v", err)
	}
	linkRoot := filepath.Join(root, "link")
	if err := os.Symlink(realRoot, linkRoot); err != nil {
		t.Fatalf("symlink clone root: %v", err)
	}
	inst := &Installer{}
	metas, err := inst.discoverCollections(linkRoot, "namespace/collectionA")
	if err != nil {
		t.Fatalf("discoverCollections() error = %v", err)
	}
	if len(metas) != 1 || metas[0].Subdir != "namespace/collectionA" {
		t.Fatalf("discoverCollections() = %+v, want subdir namespace/collectionA", metas)
	}
}
