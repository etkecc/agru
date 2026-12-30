package installer

import (
	"fmt"
	"os"
)

// roleCloneArgs builds a safe argv slice for git clone of a role repo.
func (i *Installer) roleCloneArgs(repo, version, tmpdir string) []string {
	args := []string{"git", "clone", "-q", "--depth", "1"}
	if version != "" {
		if len(version) >= 40 {
			args = append(args, "-c", "remote.origin.fetch=+"+version+":refs/remotes/origin/"+version)
		} else {
			args = append(args, "-b", version)
		}
	}
	return append(args, "--", repo, tmpdir)
}

// cloneRole clones the role repo into a fresh tmpdir and returns the dir, tar path, and HEAD sha.
func (i *Installer) cloneRole(
	name,
	repo,
	version string,
) (tmpdir, tmpfile, sha string, err error) {
	tmpdir, err = os.MkdirTemp("", "agru-"+name+"-*")
	if err != nil {
		return "", "", "", fmt.Errorf("creating tmp dir: %w", err)
	}
	tmpfile = tmpdir + ".tar"
	out, err := i.runCloneArgs(i.roleCloneArgs(repo, version, tmpdir), 0)
	if err != nil {
		return tmpdir, tmpfile, "", fmt.Errorf("cloning repo: %w\n%s", err, out)
	}
	// >=40 clones check out the default branch; switch to the pinned ref so the tree matches git archive.
	if len(version) >= 40 {
		out, err = i.runner.RunArgs([]string{"git", "checkout", "-q", version}, tmpdir)
		if err != nil {
			return tmpdir, tmpfile, "", fmt.Errorf("checking out pinned version: %w\n%s", err, out)
		}
	}
	sha, err = i.runner.RunArgs([]string{"git", "rev-parse", "HEAD"}, tmpdir)
	if err != nil {
		return tmpdir, tmpfile, "", fmt.Errorf("getting commit hash: %w", err)
	}
	return tmpdir, tmpfile, sha, nil
}
