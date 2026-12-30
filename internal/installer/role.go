package installer

import (
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/etkecc/agru/internal/models"
)

// installRole writes the specific role version to the target roles dir, returning whether it installed and a log line.
func (i *Installer) installRole(entry *models.Entry) (installed bool, log string, err error) {
	name := entry.GetName()
	if !models.IsValidRoleName(name) {
		return false, "", fmt.Errorf("invalid role name %q", name)
	}

	repo := strings.Replace(entry.Src, "git+", "", 1)

	// Validate URL and version: no spaces, no leading dash (RCE guard).
	if err := models.ValidateGitArg(repo); err != nil {
		return false, "", fmt.Errorf("invalid role repo URL %q: %w", repo, err)
	}
	if entry.Version != "" {
		if err := models.ValidateGitArg(entry.Version); err != nil {
			return false, "", fmt.Errorf("invalid role version %q: %w", entry.Version, err)
		}
	}

	logLine := fmt.Sprintf("[%s] cloning %s @ %s", name, repo, entry.Version)
	tmpdir, tmpfile, sha, err := i.cloneRole(name, repo, entry.Version)
	if i.cleanup {
		defer i.cleanupRole(tmpdir, tmpfile)
	}
	if err != nil {
		return false, logLine, err
	}
	logLine = fmt.Sprintf("[%s] cloned %s @ %s (sha: %s)", name, repo, entry.Version, sha)

	// check if the role is already installed
	cachedInfo, infoErr := entry.GetInstallInfo(i.fsys)
	installedCommit := ""
	if infoErr == nil {
		installedCommit = cachedInfo.InstallCommit
	}
	if sha != "" && installedCommit != "" && sha == installedCommit {
		return false, logLine, nil
	}

	// SHA-pinned clones check out HEAD, so the archive tree may differ; the write sink is guarded by assertRegularDir.
	if err := i.verifyRoleTree(tmpdir); err != nil {
		return false, logLine, fmt.Errorf("unsafe role content: %w", err)
	}

	// create archive from the cloned source
	archiveArgs := []string{
		"git", "archive", "--prefix=" + name + "/", "--output=" + tmpfile,
		i.orHead(entry.Version),
	}
	out, err := i.runner.RunArgs(archiveArgs, tmpdir)
	if err != nil {
		return false, logLine, fmt.Errorf("archiving repo: %w\n%s", err, out)
	}

	// remove existing role directory to ensure stale files from previous versions are cleaned up
	if err := i.removeRoleDir(path.Join(i.rolesPath, name)); err != nil {
		return false, logLine, err
	}

	// extract the archive into roles path
	tarArgs := []string{"tar", "-xf", tmpfile}
	out, err = i.runner.RunArgs(tarArgs, i.rolesPath)
	if err != nil {
		return false, logLine, fmt.Errorf("extracting archive: %w\n%s", err, out)
	}

	// write install info file
	if err := i.writeRoleInstallInfo(name, entry, sha); err != nil {
		return false, logLine, err
	}

	return true, logLine, nil
}

// writeRoleInstallInfo validates the meta dir and writes .galaxy_install_info under it.
func (i *Installer) writeRoleInstallInfo(name string, entry *models.Entry, sha string) error {
	if err := i.assertRegularDir(path.Join(i.rolesPath, name, "meta")); err != nil {
		return fmt.Errorf("refusing to write install info: %w", err)
	}
	infoPath := path.Join(i.rolesPath, name, "meta", ".galaxy_install_info")
	// Remove first: unlinks a repo-supplied symlink without following it, like the collection manifest write.
	if err := os.Remove(infoPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing existing install info: %w", err)
	}
	outb, err := entry.GenerateInstallInfo(sha)
	if err != nil {
		return fmt.Errorf("generating install info: %w", err)
	}
	if err := os.WriteFile(infoPath, outb, 0o600); err != nil {
		return fmt.Errorf("writing install info: %w", err)
	}
	return nil
}
