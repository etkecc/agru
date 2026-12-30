package parser

import (
	"fmt"
	"strings"
	"sync"

	"github.com/etkecc/agru/internal/models"
)

var ignoredVersions = map[string]bool{
	"main":   true,
	"master": true,
}

// checkItem is a single version-check item for a role or collection.
type checkItem struct {
	display string // roles: GetName(); collections: GetFQCN()
	src     string // roles: Src; collections: Name
	version string
	notice  string // Unsupported() reason, empty when supported
	setVer  func(string)
}

// checkItems concurrently checks and updates all items, closing progress (if non-nil) when done.
func (p *Parser) checkItems(
	items []*checkItem,
	progress chan<- *CheckProgress,
) (models.UpdatedItems, []error) {
	mu := sync.Mutex{}
	wg := sync.WaitGroup{}
	changes := models.UpdatedItems{}
	errs := []error{}

	for _, item := range items {
		wg.Go(func() { p.checkOneItem(item, &mu, &changes, &errs, progress) })
	}
	wg.Wait()
	if progress != nil {
		close(progress)
	}
	return changes, errs
}

// checkOneItem checks a single item for a newer version and updates it in place.
func (p *Parser) checkOneItem(
	item *checkItem,
	mu *sync.Mutex,
	changes *models.UpdatedItems,
	errs *[]error,
	progress chan<- *CheckProgress,
) {
	// Unsupported entry: emit notice row, no network.
	if item.notice != "" {
		if progress != nil {
			mu.Lock()
			progress <- &CheckProgress{Name: item.display, Notice: item.notice}
			mu.Unlock()
		}
		return
	}

	// Empty version: HEAD semantics, -u never pins it. Emit up-to-date row.
	if item.version == "" {
		if progress != nil {
			mu.Lock()
			progress <- &CheckProgress{Name: item.display, OldVer: ""}
			mu.Unlock()
		}
		return
	}

	// Check for newer version via ls-remote.
	newVersion, err := p.getNewVersion(item.src, item.version)
	mu.Lock()
	defer mu.Unlock()
	if err != nil {
		*errs = append(*errs, fmt.Errorf("getting new version for %s@%s: %w", item.display, item.version, err))
		if progress != nil {
			progress <- &CheckProgress{Name: item.display, OldVer: item.version, Err: err}
		}
		return
	}
	if newVersion != "" {
		*changes = changes.Add(item.display, item.version, newVersion)
		if progress != nil {
			progress <- &CheckProgress{Name: item.display, OldVer: item.version, NewVer: newVersion}
		}
		item.setVer(newVersion)
		return
	}
	if progress != nil {
		progress <- &CheckProgress{Name: item.display, OldVer: item.version}
	}
}

// getNewVersion checks for newer git tag available on the src's remote
func (p *Parser) getNewVersion(src, version string) (string, error) {
	if ignoredVersions[version] {
		return "", nil
	}

	// not a git repo
	if !models.IsGitURL(src) && !strings.HasPrefix(src, "file://") && !strings.HasPrefix(src, "git://") {
		return "", nil
	}

	repo := strings.TrimPrefix(src, "git+")
	if err := models.ValidateGitArg(repo); err != nil {
		return "", fmt.Errorf("invalid role repo URL %q: %w", repo, err)
	}
	tags, err := p.runner.RunArgs([]string{"git", "ls-remote", "-tq", "--sort=-version:refname", repo}, "")
	if err != nil {
		return "", fmt.Errorf("running git ls-remote: %w", err)
	}
	if tags == "" {
		return "", nil
	}

	lastline, _, _ := strings.Cut(tags, "\n")
	tagidx := strings.Index(lastline, "refs/tags/")
	if tagidx == -1 {
		return "", fmt.Errorf("cannot find tag in git ls-remote output, lastline: %s", lastline)
	}
	last := strings.Replace(lastline[tagidx:], "refs/tags/", "", 1)
	// NOTE: very weird case with some github repos, didn't find out why it does that
	last = strings.Replace(last, "^{}", "", 1)
	if last != version {
		return last, nil
	}

	return "", nil
}
