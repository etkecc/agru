package installer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"gopkg.in/yaml.v3"

	"github.com/etkecc/agru/internal/models"
)

// fakeRunner records calls and returns preset outputs matched by prefix
type fakeRunner struct {
	outputs map[string]string
	errors  map[string]error
	calls   []string
}

// callbackRunner calls a function for each RunArgs invocation
type callbackRunner struct {
	fn func(command, dir string) (string, error)
}

func newFakeRunner() *fakeRunner {
	return &fakeRunner{
		outputs: make(map[string]string),
		errors:  make(map[string]error),
	}
}

func (r *fakeRunner) run(command, _ string) (string, error) {
	r.calls = append(r.calls, command)
	for key, out := range r.outputs {
		if strings.HasPrefix(command, key) {
			return out, r.errors[key]
		}
	}
	return "", nil
}

func (r *fakeRunner) RunArgs(args []string, dir string) (string, error) {
	return r.run(strings.Join(args, " "), dir)
}

func (r *fakeRunner) called(prefix string) bool {
	for _, c := range r.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func (r *callbackRunner) RunArgs(args []string, dir string) (string, error) {
	return r.fn(strings.Join(args, " "), dir)
}

func TestGetInstalled(t *testing.T) {
	fsys := fstest.MapFS{
		"role-a/meta/.galaxy_install_info": &fstest.MapFile{
			Data: []byte("version: v1.0.0\n"),
		},
	}

	inst := &Installer{
		runner:    newFakeRunner(),
		fsys:      fsys,
		rolesPath: "/roles",
	}

	entries := models.File{
		{Name: "role-a", Version: "v1.0.0"},
		{Name: "role-b", Version: "v2.0.0"}, // no install info
		{Name: "role-c", Version: "v3.0.0"}, // not in FS
	}

	installed := inst.GetInstalled(entries)
	if len(installed) != 1 {
		t.Fatalf("GetInstalled() len = %d, want 1", len(installed))
	}
	if installed[0].GetName() != "role-a" {
		t.Errorf("GetInstalled()[0] = %q, want role-a", installed[0].GetName())
	}
}

func TestBootstrapRolesModes(t *testing.T) {
	tmp := t.TempDir()
	inst := &Installer{rolesPath: filepath.Join(tmp, "nested", "roles") + "/"}
	if err := inst.bootstrapRoles(); err != nil {
		t.Fatalf("bootstrapRoles() error = %v", err)
	}
	leaf := filepath.Join(tmp, "nested", "roles")
	fi, err := os.Stat(leaf)
	if err != nil {
		t.Fatalf("roles dir missing: %v", err)
	}
	if got := fi.Mode().Perm(); got != 0o700 {
		t.Errorf("roles dir mode = %o, want 700", got)
	}
	parent, err := os.Stat(filepath.Join(tmp, "nested"))
	if err != nil {
		t.Fatalf("parent dir missing: %v", err)
	}
	if got := parent.Mode().Perm(); got != 0o755 {
		t.Errorf("parent dir mode = %o, want 755", got)
	}
	// second call: an existing dir must neither error nor have its mode changed
	if err := os.Chmod(leaf, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := inst.bootstrapRoles(); err != nil {
		t.Errorf("bootstrapRoles() on existing dir error = %v", err)
	}
	if fi, err = os.Stat(leaf); err != nil || fi.Mode().Perm() != 0o755 {
		t.Errorf("bootstrapRoles() changed an existing dir: mode = %v, err = %v", fi.Mode().Perm(), err)
	}
}

func TestInstallMissingConcurrentNoDatRace(t *testing.T) {
	// Run with -race: 4 concurrent workers install 8 roles in parallel, exercising shared state (i.fsys, changes).
	tmpDir := t.TempDir()
	rolesPath := filepath.Join(tmpDir, "roles")
	if err := os.MkdirAll(rolesPath, 0o700); err != nil {
		t.Fatal(err)
	}

	commitSHA := "abc123def456abc123def456abc123def456abc12"
	inst := &Installer{
		runner: &callbackRunner{fn: func(command, _ string) (string, error) {
			if strings.HasPrefix(command, "git rev-parse HEAD") {
				return commitSHA, nil
			}
			if strings.HasPrefix(command, "tar -xf ") {
				// extract the role name from the archive path pattern "agru-ROLENAME-*.tar" and simulate its meta dir
				parts := strings.Split(command, " ")
				if len(parts) >= 3 {
					archivePath := parts[2]
					base := strings.TrimSuffix(archivePath[strings.LastIndex(archivePath, "agru-")+5:], ".tar")
					// base is "ROLENAME-RANDOMSUFFIX", strip the random suffix
					if idx := strings.LastIndex(base, "-"); idx != -1 {
						roleName := base[:idx]
						metaDir := filepath.Join(rolesPath, roleName, "meta")
						_ = os.MkdirAll(metaDir, 0o700)
					}
				}
			}
			return "", nil
		}},
		fsys:      os.DirFS(rolesPath),
		rolesPath: rolesPath,
		limit:     4,
		cleanup:   false,
	}

	numRoles := 8
	entries := make(models.File, numRoles)
	for idx := range numRoles {
		entries[idx] = &models.Entry{}
		entries[idx].Name = fmt.Sprintf("role-%d", idx)
		entries[idx].Src = fmt.Sprintf("git+https://github.com/org/role-%d.git", idx)
		entries[idx].Version = "v1.0.0"
	}

	if err := inst.InstallMissing(entries, nil, nil); err != nil {
		t.Fatalf("InstallMissing() concurrent error = %v", err)
	}
}

func TestInstallMissingSkipsIncludeEntries(t *testing.T) {
	fr := newFakeRunner()
	inst := &Installer{
		runner:    fr,
		fsys:      fstest.MapFS{},
		rolesPath: t.TempDir(),
		limit:     1,
	}

	// Entry with Include set should be skipped entirely
	entries := models.File{
		{Include: "other-requirements.yml"},
	}

	// bootstrapRoles will try os.Stat on the rolesPath (temp dir exists, so no error)
	err := inst.InstallMissing(entries, nil, nil)
	if err != nil {
		t.Fatalf("InstallMissing() error = %v", err)
	}
	if fr.called("git clone") {
		t.Error("InstallMissing() should not call git clone for include-only entries")
	}
}

func TestInstallMissingWithoutCollectionsLeavesCollectionsPathAlone(t *testing.T) {
	tmp := t.TempDir()
	collPath := filepath.Join(tmp, "collections")
	inst := &Installer{
		runner:    newFakeRunner(),
		fsys:      fstest.MapFS{},
		rolesPath: filepath.Join(tmp, "roles"),
		collPath:  collPath,
		limit:     1,
	}
	if err := inst.InstallMissing(models.File{}, nil, nil); err != nil {
		t.Fatalf("InstallMissing() without collections error = %v", err)
	}
	// a run without collections must not create the collections path, so that such runs work without write access to it
	if _, err := os.Stat(collPath); !os.IsNotExist(err) {
		t.Errorf("InstallMissing() without collections created %s: stat error = %v", collPath, err)
	}
}

func TestInstallMissingWithInstallableCollectionCreatesCollectionsPath(t *testing.T) {
	tmp := t.TempDir()
	collPath := filepath.Join(tmp, "collections")
	fr := newFakeRunner()
	fr.outputs["git clone"] = ""
	fr.errors["git clone"] = errors.New("simulated clone failure")
	inst := &Installer{
		runner:    fr,
		fsys:      fstest.MapFS{},
		rolesPath: filepath.Join(tmp, "roles"),
		collPath:  collPath,
		limit:     1,
		cleanup:   true,
	}
	colls := models.Collections{newCollection(t, "3.13.0")}
	if err := inst.InstallMissing(models.File{}, colls, nil); err == nil {
		t.Fatal("InstallMissing() = nil, want the simulated clone failure")
	}
	collDir := filepath.Join(collPath, "ansible_collections")
	if _, err := os.Stat(collDir); err != nil {
		t.Errorf("InstallMissing() with an installable collection did not create %s: %v", collDir, err)
	}
}

func TestInstallMissingWithOnlySkippedCollectionsLeavesCollectionsPathAlone(t *testing.T) {
	tmp := t.TempDir()
	collPath := filepath.Join(tmp, "collections")
	colls := models.Collections{}
	if err := yaml.Unmarshal([]byte("- name: community.general\n  version: 8.0.0\n"), &colls); err != nil {
		t.Fatalf("parsing collection fixture: %v", err)
	}
	inst := &Installer{
		runner:    newFakeRunner(),
		fsys:      fstest.MapFS{},
		rolesPath: filepath.Join(tmp, "roles"),
		collPath:  collPath,
		limit:     1,
	}
	if err := inst.InstallMissing(models.File{}, colls, nil); err != nil {
		t.Fatalf("InstallMissing() with only skipped collections error = %v", err)
	}
	// agru skips Galaxy-sourced collections, so it has nothing to write to the collections path
	if _, err := os.Stat(collPath); !os.IsNotExist(err) {
		t.Errorf("InstallMissing() with only skipped collections created %s: stat error = %v", collPath, err)
	}
}
