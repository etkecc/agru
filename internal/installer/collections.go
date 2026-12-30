package installer

import (
	"fmt"
	"sync"

	"github.com/etkecc/agru/internal/models"
)

// collectionInstallResult reports the outcome for one collection discovered in a repo.
type collectionInstallResult struct {
	FQCN       string
	OldVersion string
	Installed  bool
	Err        error
}

// installCollection executes a single collection requirement install inside the workpool goroutine.
func (i *Installer) installCollection(
	entry *models.Collection,
	repoIndex *repoIndexCache,
	mu *sync.Mutex,
	changes *models.UpdatedItems,
	errs *[]error,
	progress chan<- *Progress,
) {
	display := entry.GetFQCN()
	if progress != nil {
		progress <- &Progress{Name: display, Version: entry.Version, Status: "active"}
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
			progress <- &Progress{Name: display, Version: entry.Version, Status: "error", Log: logLine, Err: err}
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
func (i *Installer) recordCollectionError(
	res *collectionInstallResult,
	version,
	logLine string,
	errs *[]error,
	progress chan<- *Progress,
) {
	*errs = append(*errs, fmt.Errorf("installing collection %s@%s: %w", res.FQCN, version, res.Err))
	if progress != nil {
		progress <- &Progress{Name: res.FQCN, Version: version, Status: "error", Log: logLine, Err: res.Err}
	}
}

// recordCollectionResult emits done or skipped progress for one discovered collection.
func (i *Installer) recordCollectionResult(
	res *collectionInstallResult,
	version,
	logLine string,
	progress chan<- *Progress,
) {
	if progress == nil {
		return
	}
	if res.Installed {
		progress <- &Progress{Name: res.FQCN, Version: version, OldVersion: res.OldVersion, Status: "done", Log: logLine}
		return
	}
	progress <- &Progress{Name: res.FQCN, Version: version, Status: "skipped"}
}
