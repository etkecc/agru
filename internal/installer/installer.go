package installer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/etkecc/go-kit/workpool"

	"github.com/etkecc/agru/internal/models"
	"github.com/etkecc/agru/internal/runner"
)

const (
	// RetriesMax is the maximum number of retries for git clone operations
	RetriesMax = 5
	// RetryStepDelay is the delay between retry attempts (exponential backoff)
	RetryStepDelay = 1 * time.Second
)

var ignoredVersions = map[string]bool{
	"main":   true,
	"master": true,
}

// Progress represents the installation status of a single role.
type Progress struct {
	Name       string
	Version    string
	OldVersion string
	Status     string // "active" | "done" | "skipped" | "error"
	Log        string // verbose log line (non-empty only when verbose mode is on)
	Err        error
}

// Installer installs and manages Ansible roles and collections from a requirements.yml file.
type Installer struct {
	runner      runner.Runner
	fsys        fs.FS
	rolesPath   string
	collPath    string
	collFS      fs.FS
	limit       int
	cleanup     bool
	collLocksMu sync.Mutex
	collLocks   map[string]*sync.Mutex
}

// New creates a new Installer
func New(r runner.Runner, rolesPath, collectionsPath string, limit int, cleanup bool) *Installer {
	return &Installer{
		runner:    r,
		fsys:      os.DirFS(rolesPath),
		rolesPath: rolesPath,
		collPath:  collectionsPath,
		collFS:    os.DirFS(collectionsPath),
		limit:     limit,
		cleanup:   cleanup,
	}
}

// FS returns the filesystem used for reading role metadata
func (i *Installer) FS() fs.FS {
	return i.fsys
}

// InstallMissing writes roles and collections missing or outdated; closes progress (if non-nil) when done.
func (i *Installer) InstallMissing(
	entries models.File,
	colls models.Collections,
	progress chan<- *Progress,
) error {
	if progress != nil {
		defer close(progress)
	}
	if err := i.bootstrapRoles(); err != nil {
		return err
	}
	// create ansible_collections only when agru has a collection to install; runs without one never write to collPath
	if slices.ContainsFunc(colls, func(c *models.Collection) bool { return c.Unsupported() == "" }) {
		if err := i.bootstrapCollections(); err != nil {
			return err
		}
	}
	// refresh fsys and collFS, then snapshot locally.
	i.fsys = os.DirFS(i.rolesPath)
	i.collFS = os.DirFS(i.collPath)

	wp := i.newWorkpool(entries.RolesLen() + len(colls))
	mu := sync.Mutex{}
	changes := models.UpdatedItems{}
	errs := []error{}
	i.submitRoles(wp, entries, i.fsys, &mu, &changes, &errs, progress)
	i.submitCollections(wp, colls, &mu, &changes, &errs, progress)
	wp.Run()

	i.fsys = os.DirFS(i.rolesPath)
	i.collFS = os.DirFS(i.collPath)

	if len(errs) == 0 {
		return nil
	}
	errStrs := make([]string, 0, len(errs))
	for _, err := range errs {
		errStrs = append(errStrs, err.Error())
	}
	return errors.New(strings.Join(errStrs, "\n"))
}

// newWorkpool creates a workpool with a limit derived from the total item count.
func (i *Installer) newWorkpool(totalItems int) *workpool.WorkPool {
	limit := i.limit
	if limit == 0 {
		limit = totalItems
	}
	if limit < 1 {
		limit = 1
	}
	return workpool.New(limit)
}

// submitRoles submits role install jobs to the workpool.
func (i *Installer) submitRoles(
	wp *workpool.WorkPool,
	entries models.File,
	fsys fs.FS,
	mu *sync.Mutex,
	changes *models.UpdatedItems,
	errs *[]error,
	progress chan<- *Progress,
) {
	for _, entry := range entries {
		if entry.Include != "" || entry.Unsupported() != "" {
			if entry.Unsupported() != "" && progress != nil {
				progress <- &Progress{Name: entry.GetName(), Status: "unsupported", Log: entry.Unsupported()}
			}
			continue
		}
		wp.Do(func() {
			i.installEntry(entry, fsys, mu, changes, errs, progress)
		})
	}
}

// submitCollections submits collection install jobs to the workpool.
func (i *Installer) submitCollections(
	wp *workpool.WorkPool,
	colls models.Collections,
	mu *sync.Mutex,
	changes *models.UpdatedItems,
	errs *[]error,
	progress chan<- *Progress,
) {
	repoIndex := i.newRepoIndexCache()
	for _, col := range colls {
		if col.Unsupported() != "" {
			if progress != nil {
				progress <- &Progress{Name: col.GetFQCN(), Status: "unsupported", Log: col.Unsupported()}
			}
			continue
		}
		wp.Do(func() {
			i.installCollection(col, repoIndex, mu, changes, errs, progress)
		})
	}
}

// installEntry executes a single role install inside the workpool goroutine.
func (i *Installer) installEntry(
	entry *models.Entry,
	fsys fs.FS,
	mu *sync.Mutex,
	changes *models.UpdatedItems,
	errs *[]error,
	progress chan<- *Progress,
) {
	if progress != nil {
		progress <- &Progress{Name: entry.GetName(), Version: entry.Version, Status: "active"}
	}
	oldVersion, installed, logLine, err := i.processEntry(entry, fsys)
	mu.Lock()
	defer mu.Unlock()
	if err != nil {
		*errs = append(*errs, err)
		if progress != nil {
			progress <- &Progress{Name: entry.GetName(), Version: entry.Version, Status: "error", Log: logLine, Err: err}
		}
		return
	}
	if installed && !ignoredVersions[entry.Version] {
		*changes = changes.Add(entry.GetName(), oldVersion, entry.Version)
	}
	if progress == nil {
		return
	}
	if installed {
		progress <- &Progress{
			Name: entry.GetName(), Version: entry.Version, OldVersion: oldVersion,
			Status: "done", Log: logLine,
		}
	} else {
		progress <- &Progress{Name: entry.GetName(), Version: entry.Version, Status: "skipped"}
	}
}

// processEntry checks and installs a single role, returning its prior version, whether it changed, and a log line.
func (i *Installer) processEntry(
	entry *models.Entry,
	fsys fs.FS,
) (oldVersion string, installed bool, logLine string, err error) {
	if entry.IsInstalled(fsys) {
		return "", false, "", nil
	}
	existingInfo, infoErr := entry.GetInstallInfo(fsys)
	oldVersion = ""
	if infoErr == nil {
		oldVersion = existingInfo.Version
	}
	ok, logLine, err := i.installRole(entry)
	if err != nil {
		return "", false, logLine, fmt.Errorf("installing %s@%s: %w", entry.GetName(), entry.Version, err)
	}
	return oldVersion, ok, logLine, nil
}

// GetInstalled returns all roles that are already installed
func (i *Installer) GetInstalled(entries models.File) models.File {
	installed := models.File{}
	for _, entry := range entries {
		info, err := entry.GetInstallInfo(i.fsys)
		if err != nil {
			continue
		}
		if info.Version != "" {
			installed = append(installed, entry)
		}
	}
	return installed
}

// bootstrapRoles creates the roles dir (0700, it can hold secrets) and its missing parents (0755).
func (i *Installer) bootstrapRoles() error {
	dir := path.Clean(i.rolesPath)
	if err := os.MkdirAll(path.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("creating roles path: %w", err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("creating roles path: %w", err)
	}
	return nil
}

// cleanupRole removes all temporary dirs and files created during role installation
func (i *Installer) cleanupRole(tmpdir, tmpfile string) {
	os.RemoveAll(tmpdir)
	os.Remove(tmpfile)
}
