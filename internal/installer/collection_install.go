package installer

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sync"

	"github.com/etkecc/agru/internal/models"
)

// installCollectionFiles clones a collection repo, discovers collections, and extracts each into collections path.
func (i *Installer) installCollectionFiles(
	entry *models.Collection,
) ([]*collectionInstallResult, string, error) {
	display := entry.GetFQCN()
	repoURL := entry.GetRepoURL()
	if err := models.ValidateGitArg(repoURL); err != nil {
		return nil, "", fmt.Errorf("invalid collection repo URL %q: %w", repoURL, err)
	}
	if entry.Version != "" {
		if err := models.ValidateGitArg(entry.Version); err != nil {
			return nil, "", fmt.Errorf("invalid collection version %q: %w", entry.Version, err)
		}
	}

	tmpdir, err := os.MkdirTemp("", "agru-coll-*")
	if err != nil {
		return nil, "", fmt.Errorf("creating tmp dir: %w", err)
	}
	tmpfile := tmpdir + ".tar"
	if i.cleanup {
		defer i.cleanupCollection(tmpdir, tmpfile)
	}

	logLine := fmt.Sprintf("[%s] cloning %s @ %s", display, repoURL, i.orHead(entry.Version))
	if err := i.cloneCollectionRepo(entry, repoURL, tmpdir); err != nil {
		return nil, logLine, err
	}
	if err := i.verifyRoleTree(tmpdir); err != nil {
		return nil, logLine, fmt.Errorf("unsafe collection content: %w", err)
	}

	metas, err := i.discoverCollections(tmpdir, entry.GetFragment())
	if err != nil {
		return nil, logLine, err
	}
	expected := i.expectedCollectionFQCNs(entry, metas)
	results := make([]*collectionInstallResult, 0, len(metas))
	for _, meta := range metas {
		if err := os.Remove(tmpfile); err != nil && !os.IsNotExist(err) {
			res := &collectionInstallResult{FQCN: meta.fqcn(), Err: fmt.Errorf("removing temp archive: %w", err)}
			results = append(results, res)
			continue
		}
		results = append(results, i.installDiscovered(entry, meta, expected, tmpdir, tmpfile))
	}
	return results, logLine, nil
}

// expectedCollectionFQCNs returns the full collection set recorded for full-repo requirements.
func (i *Installer) expectedCollectionFQCNs(
	entry *models.Collection,
	metas []*collectionMeta,
) []string {
	if entry.GetFragment() != "" {
		return nil
	}
	fqcns := make([]string, 0, len(metas))
	for _, meta := range metas {
		fqcns = append(fqcns, meta.fqcn())
	}
	return fqcns
}

// cloneCollectionRepo clones a collection repo and checks out a pinned commit when needed.
func (i *Installer) cloneCollectionRepo(entry *models.Collection, repoURL, tmpdir string) error {
	out, err := i.runCloneArgs(i.collectionCloneArgs(repoURL, entry.Version, tmpdir), 0)
	if err != nil {
		return fmt.Errorf("cloning repo: %w\n%s", err, out)
	}
	// >=40 clones check out the default branch; switch to the pinned ref so identity and checks match git archive.
	if len(entry.Version) >= 40 {
		out, err = i.runner.RunArgs([]string{"git", "checkout", "-q", entry.Version}, tmpdir)
		if err != nil {
			return fmt.Errorf("checking out pinned version: %w\n%s", err, out)
		}
	}
	return nil
}

// installDiscovered installs one metadata-discovered collection from the cloned repo.
func (i *Installer) installDiscovered(
	entry *models.Collection,
	meta *collectionMeta,
	expected []string,
	cloneDir,
	tmpfile string,
) *collectionInstallResult {
	unlock := i.lockCollectionTarget(meta.fqcn())
	defer unlock()
	res := &collectionInstallResult{FQCN: meta.fqcn()}
	target := path.Join(i.collPath, "ansible_collections", meta.Namespace, meta.Name)
	installed := models.NewResolvedCollection(meta.Namespace, meta.Name, entry.Version)
	res.OldVersion = installed.GetInstalledVersion(i.collFS)
	if entry.Version != "" && res.OldVersion == entry.Version {
		if len(expected) > 0 {
			res.Err = i.writeCollectionManifest(entry, meta.Meta, expected, target)
		}
		return res
	}

	if meta.Subdir != "" {
		sourceDir := filepath.Join(cloneDir, filepath.FromSlash(meta.Subdir))
		if err := i.verifyRoleTree(sourceDir); err != nil {
			res.Err = fmt.Errorf("unsafe collection content: %w", err)
			return res
		}
	}

	archiveRef := i.orHead(entry.Version)
	if meta.Subdir != "" {
		archiveRef += ":" + meta.Subdir
	}
	archiveArgs := []string{"git", "archive", "--output=" + tmpfile, archiveRef}
	if _, err := i.runner.RunArgs(archiveArgs, cloneDir); err != nil {
		res.Err = fmt.Errorf("archiving repo: %w", err)
		return res
	}
	if err := i.extractCollection(entry, meta, expected, target, tmpfile); err != nil {
		res.Err = err
		return res
	}
	res.Installed = true
	return res
}

// lockCollectionTarget serializes installs resolving to the same canonical FQCN.
func (i *Installer) lockCollectionTarget(fqcn string) func() {
	i.collLocksMu.Lock()
	if i.collLocks == nil {
		i.collLocks = make(map[string]*sync.Mutex)
	}
	lock, ok := i.collLocks[fqcn]
	if !ok {
		lock = &sync.Mutex{}
		i.collLocks[fqcn] = lock
	}
	i.collLocksMu.Unlock()
	lock.Lock()
	return lock.Unlock
}

// CollFS returns the filesystem used for reading collection metadata.
func (i *Installer) CollFS() fs.FS {
	return i.collFS
}
