package installer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/etkecc/agru/internal/models"
)

func TestInstallRoleCallsGitInOrder(t *testing.T) {
	tmpDir := t.TempDir()
	rolesPath := filepath.Join(tmpDir, "roles")
	if err := os.MkdirAll(rolesPath, 0o700); err != nil {
		t.Fatal(err)
	}

	commitSHA := "abc123def456abc123def456abc123def456abc12"
	calledCmds := []string{}

	// Use a callback runner so tar can simulate directory creation
	inst := &Installer{
		runner: &callbackRunner{fn: func(command, _ string) (string, error) {
			calledCmds = append(calledCmds, command)
			if strings.HasPrefix(command, "git rev-parse HEAD") {
				return commitSHA, nil
			}
			if strings.HasPrefix(command, "tar -xf") {
				// Simulate tar extracting the archive: create role dir structure
				if err := os.MkdirAll(filepath.Join(rolesPath, "my-role", "meta"), 0o700); err != nil {
					return "", err
				}
			}
			return "", nil
		}},
		fsys:      os.DirFS(rolesPath),
		rolesPath: rolesPath,
		cleanup:   false,
	}

	entry := &models.Entry{}
	entry.Name = "my-role"
	entry.Src = "git+https://github.com/org/my-role.git"
	entry.Version = "v1.0.0"

	ok, _, err := inst.installRole(entry)
	if err != nil {
		t.Fatalf("installRole() error = %v", err)
	}
	if !ok {
		t.Error("installRole() = false, want true for new installation")
	}

	called := func(prefix string) bool {
		for _, c := range calledCmds {
			if strings.HasPrefix(c, prefix) {
				return true
			}
		}
		return false
	}
	for _, expectedCmd := range []string{"git clone", "git rev-parse HEAD", "git archive", "tar -xf"} {
		if !called(expectedCmd) {
			t.Errorf("installRole() should have called %q, called: %v", expectedCmd, calledCmds)
		}
	}
}

func TestInstallRoleAlreadyUpToDate(t *testing.T) {
	commitSHA := "abc123def456abc123def456abc123def456abc12"

	fsys := fstest.MapFS{
		"my-role/meta/.galaxy_install_info": &fstest.MapFile{
			Data: fmt.Appendf(nil, "install_commit: %s\nversion: v1.0.0\n", commitSHA),
		},
	}

	fr := newFakeRunner()
	fr.outputs["git clone"] = ""
	fr.outputs["git rev-parse HEAD"] = commitSHA

	inst := &Installer{
		runner:    fr,
		fsys:      fsys,
		rolesPath: t.TempDir(),
		cleanup:   false,
	}

	entry := &models.Entry{}
	entry.Name = "my-role"
	entry.Src = "git+https://github.com/org/my-role.git"
	entry.Version = "v1.0.0"

	ok, _, err := inst.installRole(entry)
	if err != nil {
		t.Fatalf("installRole() error = %v", err)
	}
	if ok {
		t.Error("installRole() = true, want false when already up to date (same commit SHA)")
	}
	if fr.called("git archive") {
		t.Error("installRole() should not call git archive when already up to date")
	}
}

func TestInstallRoleRejectsEscapingSymlink(t *testing.T) {
	tmpDir := t.TempDir()
	rolesPath := filepath.Join(tmpDir, "roles")
	if err := os.MkdirAll(rolesPath, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(tmpDir, "outside")
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(outside, ".galaxy_install_info")
	sentinelText := "sentinel do not touch"
	if err := os.WriteFile(sentinel, []byte(sentinelText), 0o600); err != nil {
		t.Fatal(err)
	}

	commitSHA := strings.Repeat("c", 40)
	tarCalled := false
	inst := &Installer{
		runner: &callbackRunner{fn: func(command, _ string) (string, error) {
			if strings.HasPrefix(command, "git clone") {
				// last word of the joined command is the clone target tmpdir
				parts := strings.Split(command, " ")
				if err := os.Symlink(outside, filepath.Join(parts[len(parts)-1], "meta")); err != nil {
					return "", err
				}
				return "", nil
			}
			if strings.HasPrefix(command, "git rev-parse HEAD") {
				return commitSHA, nil
			}
			if strings.HasPrefix(command, "tar -xf") {
				tarCalled = true
			}
			return "", nil
		}},
		fsys:      os.DirFS(rolesPath),
		rolesPath: rolesPath,
		cleanup:   false,
	}

	entry := &models.Entry{}
	entry.Name = "evil-role"
	entry.Src = "git+https://github.com/org/evil-role.git"
	entry.Version = "v1.0.0"

	_, _, err := inst.installRole(entry)
	if err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("installRole() = %v, want escaping symlink error", err)
	}

	got, readErr := os.ReadFile(sentinel)
	if readErr != nil || string(got) != sentinelText {
		t.Errorf("sentinel changed: readErr=%v content=%q", readErr, string(got))
	}
	if _, statErr := os.Stat(filepath.Join(rolesPath, "evil-role")); !os.IsNotExist(statErr) {
		t.Errorf("installRole() created roles dir for rejected role: stat err = %v", statErr)
	}
	if tarCalled {
		t.Error("installRole() ran tar after rejecting the role")
	}
}

func TestInstallRoleRejectsBadName(t *testing.T) {
	tmpDir := t.TempDir()
	rolesPath := filepath.Join(tmpDir, "roles")
	if err := os.MkdirAll(rolesPath, 0o700); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(rolesPath, "sibling.txt")
	if err := os.WriteFile(sibling, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	calls := []string{}
	inst := &Installer{
		runner: &callbackRunner{fn: func(command, _ string) (string, error) {
			calls = append(calls, command)
			return "", nil
		}},
		fsys:      os.DirFS(rolesPath),
		rolesPath: rolesPath,
	}

	entry := &models.Entry{}
	entry.Name = ".."
	entry.Src = "git+https://github.com/org/bad.git"
	entry.Version = "v1.0.0"

	_, _, err := inst.installRole(entry)
	if err == nil || !strings.Contains(err.Error(), "invalid role name") {
		t.Fatalf("installRole() = %v, want invalid role name error", err)
	}
	if _, statErr := os.Stat(sibling); statErr != nil {
		t.Errorf("sibling.txt disappeared: %v", statErr)
	}
	for _, c := range calls {
		if strings.HasPrefix(c, "git") || strings.HasPrefix(c, "tar") {
			t.Errorf("installRole() ran a command for a rejected name: %q", c)
		}
	}
}

func TestInstallRoleFailedCloneCleansTmpDir(t *testing.T) {
	rolesPath := filepath.Join(t.TempDir(), "roles")
	if err := os.MkdirAll(rolesPath, 0o700); err != nil {
		t.Fatal(err)
	}
	count := func() int {
		entries, _ := os.ReadDir(os.TempDir())
		n := 0
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "agru-leak-role-") {
				n++
			}
		}
		return n
	}
	before := count()
	inst := &Installer{
		runner: &callbackRunner{fn: func(command, _ string) (string, error) {
			if strings.HasPrefix(command, "git clone") {
				return "", errors.New("exit status 128")
			}
			return "", nil
		}},
		fsys:      os.DirFS(rolesPath),
		rolesPath: rolesPath,
		cleanup:   true,
	}

	entry := &models.Entry{}
	entry.Name = "leak-role"
	entry.Src = "git+https://github.com/org/leak-role.git"
	entry.Version = "v1.0.0"

	_, _, err := inst.installRole(entry)
	if err == nil {
		t.Fatal("installRole() = nil, want clone error")
	}
	if after := count(); after != before {
		t.Errorf("failed clone leaked tmp dirs: before=%d after=%d", before, after)
	}
}
