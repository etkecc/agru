package installer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sync"

	"github.com/etkecc/agru/internal/models"
)

// installMarkerName is the file agru drops into a collection dir while it is being replaced.
const installMarkerName = ".agru-install-marker"

// collectionInstallResult reports the outcome for one collection discovered in a repo.
type collectionInstallResult struct {
	FQCN       string
	OldVersion string
	Installed  bool
	Err        error
}

// installCollection executes a single collection requirement install inside the workpool goroutine.
func (i *Installer) installCollection(entry *models.Collection, repoIndex *repoIndexCache, mu *sync.Mutex, changes *models.UpdatedItems, errs *[]error, progress chan<- Progress) {
	display := entry.GetFQCN()
	if progress != nil {
		progress <- Progress{Name: display, Version: entry.Version, Status: "active"}
	}

	if i.skipInstalledCollection(entry, repoIndex, mu, progress) {
		return
	}

	results, logLine, err := i.installCollectionFiles(entry)
	mu.Lock()
	defer mu.Unlock()
	if err != nil {
		*errs = append(*errs, fmt.Errorf("installing collection %s@%s: %w", display, entry.Version, err))
		if progress != nil {
			progress <- Progress{Name: display, Version: entry.Version, Status: "error", Log: logLine, Err: err}
		}
		return
	}

	changeVersion := entry.Version
	if changeVersion == "" {
		changeVersion = "HEAD"
	}
	for _, res := range results {
		if res.Err != nil {
			i.recordCollectionError(res, entry.Version, logLine, errs, progress)
			continue
		}
		if res.Installed && !ignoredVersions[changeVersion] {
			*changes = changes.Add(res.FQCN, res.OldVersion, changeVersion)
		}
		i.recordCollectionResult(res, entry.Version, logLine, progress)
	}
}

// recordCollectionError appends one discovered collection install error and emits its progress.
func (i *Installer) recordCollectionError(res *collectionInstallResult, version, logLine string, errs *[]error, progress chan<- Progress) {
	*errs = append(*errs, fmt.Errorf("installing collection %s@%s: %w", res.FQCN, version, res.Err))
	if progress != nil {
		progress <- Progress{Name: res.FQCN, Version: version, Status: "error", Log: logLine, Err: res.Err}
	}
}

// recordCollectionResult emits done or skipped progress for one discovered collection.
func (i *Installer) recordCollectionResult(res *collectionInstallResult, version, logLine string, progress chan<- Progress) {
	if progress == nil {
		return
	}
	if res.Installed {
		progress <- Progress{Name: res.FQCN, Version: version, OldVersion: res.OldVersion, Status: "done", Log: logLine}
		return
	}
	progress <- Progress{Name: res.FQCN, Version: version, Status: "skipped"}
}

// installCollectionFiles clones a collection repo, discovers collections, and extracts each into collections path.
func (i *Installer) installCollectionFiles(entry *models.Collection) ([]*collectionInstallResult, string, error) {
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

	logLine := fmt.Sprintf("[%s] cloning %s @ %s", display, repoURL, orHead(entry.Version))
	if err := i.cloneCollectionRepo(entry, repoURL, tmpdir); err != nil {
		return nil, logLine, err
	}
	if err := verifyRoleTree(tmpdir); err != nil {
		return nil, logLine, fmt.Errorf("unsafe collection content: %w", err)
	}

	metas, err := i.discoverCollections(tmpdir, entry.GetFragment())
	if err != nil {
		return nil, logLine, err
	}
	expected := expectedCollectionFQCNs(entry, metas)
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
func expectedCollectionFQCNs(entry *models.Collection, metas []*collectionMeta) []string {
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
	out, err := i.runCloneArgs(collectionCloneArgs(repoURL, entry.Version, tmpdir), 0)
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
func (i *Installer) installDiscovered(entry *models.Collection, meta *collectionMeta, expected []string, cloneDir, tmpfile string) *collectionInstallResult {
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
		if err := verifyRoleTree(sourceDir); err != nil {
			res.Err = fmt.Errorf("unsafe collection content: %w", err)
			return res
		}
	}

	archiveRef := orHead(entry.Version)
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

// writeCollectionManifest replaces MANIFEST.json in target with the generated manifest.
func (i *Installer) writeCollectionManifest(entry *models.Collection, meta map[string]any, expected []string, target string) error {
	manifestPath := path.Join(target, "MANIFEST.json")
	if err := os.Remove(manifestPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing existing MANIFEST.json: %w", err)
	}
	manifestData, err := entry.GenerateManifest(meta, expected)
	if err != nil {
		return fmt.Errorf("generating manifest: %w", err)
	}
	if err := os.WriteFile(manifestPath, manifestData, 0o600); err != nil {
		return fmt.Errorf("writing MANIFEST.json: %w", err)
	}
	return nil
}

// extractCollection replaces an installed collection with the archive, marked as agru's while it runs.
func (i *Installer) extractCollection(entry *models.Collection, meta *collectionMeta, expected []string, target, tmpfile string) error {
	if err := RemoveCollectionDir(target); err != nil {
		return err
	}
	if err := os.MkdirAll(path.Dir(target), 0o755); err != nil {
		return fmt.Errorf("creating target dir: %w", err)
	}
	if err := os.Mkdir(target, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("creating target dir: %w", err)
	}
	marker := path.Join(target, installMarkerName)
	if err := os.WriteFile(marker, []byte(meta.fqcn()), 0o600); err != nil {
		return fmt.Errorf("writing install marker: %w", err)
	}
	tarArgs := []string{"tar", "-xf", tmpfile}
	if _, err := i.runner.RunArgs(tarArgs, target); err != nil {
		return fmt.Errorf("extracting archive: %w", err)
	}
	if err := i.writeCollectionManifest(entry, meta.Meta, expected, target); err != nil {
		return err
	}
	if err := os.Remove(marker); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing install marker: %w", err)
	}
	return nil
}

// CollFS returns the filesystem used for reading collection metadata.
func (i *Installer) CollFS() fs.FS {
	return i.collFS
}

// bootstrapCollections creates the collections path if it doesn't exist.
func (i *Installer) bootstrapCollections() error {
	cp := path.Join(i.collPath, "ansible_collections")
	_, err := os.Stat(cp)
	if err != nil && os.IsNotExist(err) {
		if mkerr := os.MkdirAll(cp, 0o755); mkerr != nil {
			return fmt.Errorf("creating collections path: %w", mkerr)
		}
	}
	return nil
}

// cleanupCollection removes all temporary dirs and files created during collection installation.
func (i *Installer) cleanupCollection(tmpdir, tmpfile string) {
	os.RemoveAll(tmpdir)
	os.Remove(tmpfile)
}

// orHead returns "HEAD" when version is empty, otherwise the version.
func orHead(v string) string {
	if v == "" {
		return "HEAD"
	}
	return v
}

// collectionCloneArgs builds a safe argv slice for git clone of a collection repo.
func collectionCloneArgs(repoURL, version, tmpdir string) []string {
	args := []string{"git", "clone", "-q", "--depth", "1"}
	if version != "" {
		if len(version) >= 40 {
			args = append(args, "-c", "remote.origin.fetch=+"+version+":refs/remotes/origin/"+version)
		} else {
			args = append(args, "-b", version)
		}
	}
	return append(args, "--", repoURL, tmpdir)
}
