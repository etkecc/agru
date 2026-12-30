package installer

import (
	"os"
	"path/filepath"
	"testing"
)

// collectionDir builds a directory at the canonical ansible_collections layout the guard expects.
func collectionDir(t *testing.T, root, name string) string {
	t.Helper()
	dir := filepath.Join(root, name, "ansible_collections", "community", "docker")
	if err := os.MkdirAll(filepath.Join(dir, "plugins"), 0o755); err != nil {
		t.Fatalf("seeding %s: %v", name, err)
	}
	return dir
}

// writeMarker drops install-marker content into dir, optionally behind a symlink.
func writeMarker(t *testing.T, dir, content string, symlink bool) {
	t.Helper()
	src := filepath.Join(dir, installMarkerName)
	if !symlink {
		if err := os.WriteFile(src, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := os.WriteFile(src+"-target", []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(src+"-target", src); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveCollectionDirGuards(t *testing.T) {
	inst := &Installer{}
	tmp := t.TempDir()
	matching := `{"collection_info":{"namespace":"community","name":"docker","version":"3.13.0"},"format":"1.0.0"}`

	installed := collectionDir(t, tmp, "installed")
	if err := os.WriteFile(filepath.Join(installed, "MANIFEST.json"), []byte(matching), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := inst.removeCollectionDir(installed); err != nil {
		t.Fatalf("removeCollectionDir(installed) error = %v", err)
	}
	if _, err := os.Stat(installed); !os.IsNotExist(err) {
		t.Errorf("collection dir still on disk: stat err = %v", err)
	}

	for _, tt := range []struct {
		name    string
		write   bool
		content string
	}{
		{"no manifest", false, ""},
		{"empty manifest", true, ""},
		{"manifest not json", true, "not json"},
		{"manifest without collection_info", true, `{"format":"1.0.0"}`},
		{"manifest with empty collection_info", true, `{"collection_info":{}}`},
		{"manifest naming another collection", true, `{"collection_info":{"namespace":"other","name":"thing"}}`},
		{"manifest without namespace", true, `{"collection_info":{"name":"docker"}}`},
	} {
		dir := collectionDir(t, tmp, tt.name)
		if tt.write {
			if err := os.WriteFile(filepath.Join(dir, "MANIFEST.json"), []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := inst.removeCollectionDir(dir); err == nil {
			t.Errorf("removeCollectionDir(%s) = nil, want a refusal", tt.name)
		}
		if _, err := os.Stat(filepath.Join(dir, "plugins")); err != nil {
			t.Errorf("%s: refused but the dir is gone: %v", tt.name, err)
		}
	}

	// a symlinked manifest must not count as an installed collection
	symlinked := collectionDir(t, tmp, "symlinked")
	outside := filepath.Join(tmp, "outside.json")
	if err := os.WriteFile(outside, []byte(matching), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(symlinked, "MANIFEST.json")); err != nil {
		t.Fatal(err)
	}
	if err := inst.removeCollectionDir(symlinked); err == nil {
		t.Error("removeCollectionDir(symlinked manifest) = nil, want a refusal")
	}

	// agru's own in-progress marker authorizes replacing a collection it was installing
	marked := collectionDir(t, tmp, "marked")
	if err := os.WriteFile(filepath.Join(marked, installMarkerName), []byte("community.docker"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := inst.removeCollectionDir(marked); err != nil {
		t.Errorf("removeCollectionDir(in-progress collection) error = %v, want nil", err)
	}

	for _, tt := range []struct {
		name    string
		write   bool
		content string
		symlink bool
	}{
		{"marker naming another collection", true, "other.thing", false},
		{"empty marker", true, "", false},
		{"symlinked marker", true, "community.docker", true},
		{"no marker", false, "", false},
	} {
		dir := collectionDir(t, tmp, tt.name)
		if tt.write {
			writeMarker(t, dir, tt.content, tt.symlink)
		}
		if err := inst.removeCollectionDir(dir); err == nil {
			t.Errorf("removeCollectionDir(%s) = nil, want a refusal", tt.name)
		}
		if _, err := os.Stat(filepath.Join(dir, "plugins")); err != nil {
			t.Errorf("%s: refused but the dir is gone: %v", tt.name, err)
		}
	}

	if err := inst.removeCollectionDir(filepath.Join(tmp, "absent")); err != nil {
		t.Errorf("removeCollectionDir(missing dir) = %v, want nil", err)
	}
}

func TestRemoveRoleDirGuards(t *testing.T) {
	inst := &Installer{}
	tmp := t.TempDir()
	role := filepath.Join(tmp, "role-a")
	if err := os.MkdirAll(filepath.Join(role, "meta"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(role, "meta", "main.yml"), []byte("galaxy_info:\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := inst.removeRoleDir(role); err != nil {
		t.Fatalf("removeRoleDir(role) error = %v", err)
	}
	if _, err := os.Stat(role); !os.IsNotExist(err) {
		t.Errorf("role dir still on disk after removal: stat err = %v", err)
	}

	decoy := filepath.Join(tmp, "cache")
	if err := os.MkdirAll(filepath.Join(decoy, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := inst.removeRoleDir(decoy); err == nil {
		t.Error("removeRoleDir(non-role dir) = nil, want a refusal")
	}
	if _, err := os.Stat(filepath.Join(decoy, "sub")); err != nil {
		t.Errorf("refusal still touched the decoy: stat err = %v", err)
	}

	// a symlinked marker or a symlinked meta dir must not pass as role metadata
	outside := filepath.Join(tmp, "outside.yml")
	if err := os.WriteFile(outside, []byte("galaxy_info:\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkedMarker := filepath.Join(tmp, "linked-marker")
	if err := os.MkdirAll(filepath.Join(linkedMarker, "meta"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(linkedMarker, "meta", "main.yml")); err != nil {
		t.Fatal(err)
	}
	if err := inst.removeRoleDir(linkedMarker); err == nil {
		t.Error("removeRoleDir(symlinked marker) = nil, want a refusal")
	}
	linkedMeta := filepath.Join(tmp, "linked-meta")
	if err := os.MkdirAll(linkedMeta, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(linkedMarker, "meta"), filepath.Join(linkedMeta, "meta")); err != nil {
		t.Fatal(err)
	}
	if err := inst.removeRoleDir(linkedMeta); err == nil {
		t.Error("removeRoleDir(symlinked meta dir) = nil, want a refusal")
	}

	// an empty marker is not role metadata either
	emptyMarker := filepath.Join(tmp, "empty-marker")
	if err := os.MkdirAll(filepath.Join(emptyMarker, "meta"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(emptyMarker, "meta", "main.yml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := inst.removeRoleDir(emptyMarker); err == nil {
		t.Error("removeRoleDir(empty marker) = nil, want a refusal")
	}

	if err := inst.removeRoleDir(filepath.Join(tmp, "absent")); err != nil {
		t.Errorf("removeRoleDir(missing dir) = %v, want nil", err)
	}
}
