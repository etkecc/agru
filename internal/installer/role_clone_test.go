package installer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/etkecc/agru/internal/models"
)

func TestInstallRoleWithoutVersionArchivesHEAD(t *testing.T) {
	tmpDir := t.TempDir()
	rolesPath := filepath.Join(tmpDir, "roles")
	if err := os.MkdirAll(rolesPath, 0o700); err != nil {
		t.Fatal(err)
	}

	commitSHA := strings.Repeat("b", 40)
	calledCmds := []string{}
	inst := &Installer{
		runner: &callbackRunner{fn: func(command, _ string) (string, error) {
			calledCmds = append(calledCmds, command)
			if strings.HasPrefix(command, "git rev-parse HEAD") {
				return commitSHA, nil
			}
			if strings.HasPrefix(command, "tar -xf") {
				if err := os.MkdirAll(filepath.Join(rolesPath, "head-role", "meta"), 0o700); err != nil {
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
	entry.Name = "head-role"
	entry.Src = "git+https://github.com/org/head-role.git"

	ok, _, err := inst.installRole(entry)
	if err != nil {
		t.Fatalf("installRole() error = %v", err)
	}
	if !ok {
		t.Error("installRole() = false, want true for new installation")
	}

	cloneCmd, archiveCmd := "", ""
	for _, command := range calledCmds {
		if strings.HasPrefix(command, "git clone") {
			cloneCmd = command
		}
		if strings.HasPrefix(command, "git archive") {
			archiveCmd = command
		}
	}
	if strings.Contains(cloneCmd, " -b ") {
		t.Errorf("installRole() without version should not use -b flag, clone cmd: %q", cloneCmd)
	}
	if !strings.HasSuffix(archiveCmd, " HEAD") {
		t.Errorf("installRole() without version should archive HEAD, archive cmd: %q", archiveCmd)
	}
}

func TestInstallRoleCommitSHAVersion(t *testing.T) {
	tmpDir := t.TempDir()
	rolesPath := filepath.Join(tmpDir, "roles")
	if err := os.MkdirAll(rolesPath, 0o700); err != nil {
		t.Fatal(err)
	}

	commitSHA := strings.Repeat("a", 40) // 40-char SHA triggers commit-mode clone
	calledCmds := []string{}

	inst := &Installer{
		runner: &callbackRunner{fn: func(command, _ string) (string, error) {
			calledCmds = append(calledCmds, command)
			if strings.HasPrefix(command, "git rev-parse HEAD") {
				return commitSHA, nil
			}
			if strings.HasPrefix(command, "tar -xf") {
				if err := os.MkdirAll(filepath.Join(rolesPath, "sha-role", "meta"), 0o700); err != nil {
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
	entry.Name = "sha-role"
	entry.Src = "git+https://github.com/org/sha-role.git"
	entry.Version = commitSHA

	_, _, err := inst.installRole(entry)
	if err != nil {
		t.Fatalf("installRole() error = %v", err)
	}

	cloneCmd := ""
	for _, c := range calledCmds {
		if strings.HasPrefix(c, "git clone") {
			cloneCmd = c
			break
		}
	}
	if !strings.Contains(cloneCmd, "remote.origin.fetch") {
		t.Errorf("installRole() with SHA version should use remote.origin.fetch, clone cmd: %q", cloneCmd)
	}
	if strings.Contains(cloneCmd, " -b ") {
		t.Errorf("installRole() with SHA version should not use -b flag, clone cmd: %q", cloneCmd)
	}
}
