package installer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/etkecc/agru/internal/models"
)

func TestDeleteRemovesRole(t *testing.T) {
	dir := t.TempDir()
	roleDir := filepath.Join(dir, "role-a")
	if err := os.MkdirAll(filepath.Join(roleDir, "meta"), 0o755); err != nil {
		t.Fatalf("seeding role dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(roleDir, "meta", "main.yml"), []byte("galaxy_info:\n"), 0o600); err != nil {
		t.Fatalf("seeding role meta: %v", err)
	}
	inst := New(newFakeRunner(), dir, filepath.Join(dir, "collections"), 0, true)
	entries := models.File{{Name: "role-a"}}
	if err := inst.Delete(entries, "role-a"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := os.Stat(roleDir); !os.IsNotExist(err) {
		t.Errorf("delete left role dir on disk: stat err = %v", err)
	}
}

func TestDeleteRefusesNonRoleDir(t *testing.T) {
	dir := t.TempDir()
	decoy := filepath.Join(dir, "role-a")
	if err := os.MkdirAll(filepath.Join(decoy, "sub"), 0o755); err != nil {
		t.Fatalf("seeding decoy dir: %v", err)
	}
	inst := New(newFakeRunner(), dir, filepath.Join(dir, "collections"), 0, true)
	entries := models.File{{Name: "role-a"}}
	if err := inst.Delete(entries, "role-a"); err == nil {
		t.Fatal("Delete() of a non-role dir: want error, got nil")
	}
	if _, err := os.Stat(filepath.Join(decoy, "sub")); err != nil {
		t.Errorf("delete refused but removed the dir anyway: stat err = %v", err)
	}
}

func TestDeleteRejectsInvalidRoleName(t *testing.T) {
	dir := t.TempDir()
	inst := New(newFakeRunner(), dir, filepath.Join(dir, "collections"), 0, true)
	entries := models.File{{Name: "../bad"}}
	if err := inst.Delete(entries, "../bad"); err == nil {
		t.Fatal("Delete() with an invalid role name: want error, got nil")
	}
}

func TestDeleteCollection(t *testing.T) {
	dir := t.TempDir()
	collPath := filepath.Join(dir, "collections")
	collDir := filepath.Join(collPath, "ansible_collections", "community", "docker")
	if err := os.MkdirAll(collDir, 0o755); err != nil {
		t.Fatalf("seeding collection dir: %v", err)
	}
	manifest := `{"collection_info":{"namespace":"community","name":"docker","version":"3.13.0"},"format":"1.0.0"}`
	if err := os.WriteFile(filepath.Join(collDir, "MANIFEST.json"), []byte(manifest), 0o600); err != nil {
		t.Fatalf("seeding collection manifest: %v", err)
	}
	inst := New(newFakeRunner(), dir, collPath, 0, true)
	if err := inst.Delete(nil, "community.docker"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := os.Stat(collDir); !os.IsNotExist(err) {
		t.Errorf("delete left collection dir on disk: stat err = %v", err)
	}
}

func TestDeleteRefusesNonCollectionDir(t *testing.T) {
	dir := t.TempDir()
	collPath := filepath.Join(dir, "collections")
	collDir := filepath.Join(collPath, "ansible_collections", "community", "docker")
	if err := os.MkdirAll(filepath.Join(collDir, "plugins"), 0o755); err != nil {
		t.Fatalf("seeding decoy dir: %v", err)
	}
	inst := New(newFakeRunner(), dir, collPath, 0, true)
	if err := inst.Delete(nil, "community.docker"); err == nil {
		t.Fatal("Delete() of a non-collection dir: want error, got nil")
	}
	if _, err := os.Stat(filepath.Join(collDir, "plugins")); err != nil {
		t.Errorf("delete refused but removed the dir anyway: stat err = %v", err)
	}
}

func TestDeleteCollectionByResolvedFQCN(t *testing.T) {
	dir := t.TempDir()
	collPath := filepath.Join(dir, "collections")
	collDir := filepath.Join(collPath, "ansible_collections", "community", "library_inventory_filtering_v1")
	if err := os.MkdirAll(collDir, 0o755); err != nil {
		t.Fatalf("seeding collection dir: %v", err)
	}
	manifest := `{"collection_info":{"namespace":"community","name":"library_inventory_filtering_v1",` +
		`"version":"1.1.5"},"format":"1.0.0"}`
	if err := os.WriteFile(filepath.Join(collDir, "MANIFEST.json"), []byte(manifest), 0o600); err != nil {
		t.Fatalf("seeding collection manifest: %v", err)
	}
	inst := New(newFakeRunner(), dir, collPath, 0, true)
	if err := inst.Delete(nil, "community.library_inventory_filtering_v1"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := os.Stat(collDir); !os.IsNotExist(err) {
		t.Errorf("delete left resolved collection dir on disk: stat err = %v", err)
	}
}

func TestDeleteUnknownName(t *testing.T) {
	dir := t.TempDir()
	inst := New(newFakeRunner(), dir, filepath.Join(dir, "collections"), 0, true)
	if err := inst.Delete(nil, "community.missing"); err == nil {
		t.Fatal("Delete() of an unknown name: want error, got nil")
	}
}
