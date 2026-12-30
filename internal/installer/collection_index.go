package installer

import (
	"io/fs"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/etkecc/agru/internal/models"
)

// installedRepoEntry is one installed collection and its recorded repo collection set.
type installedRepoEntry struct {
	collection *models.Collection
	expected   []string
}

// installedRepoIndex maps normalized repository URLs to installed collections.
type installedRepoIndex map[string][]installedRepoEntry

// repoIndexCache builds the installed repository index at most once per install run.
type repoIndexCache struct {
	load func() installedRepoIndex
}

// newRepoIndexCache creates a lazy repository index for one install run.
func newRepoIndexCache(inst *Installer) *repoIndexCache {
	return &repoIndexCache{load: sync.OnceValue(inst.buildInstalledRepoIndex)}
}

// get returns the lazily built installed repository index.
func (c *repoIndexCache) get() installedRepoIndex {
	return c.load()
}

// skipInstalledCollection reports and skips requirements already installed at their pinned version.
func (i *Installer) skipInstalledCollection(entry *models.Collection, cache *repoIndexCache, mu *sync.Mutex, progress chan<- Progress) bool {
	fqcns := i.installedCollectionFQCNs(entry, cache)
	if len(fqcns) == 0 {
		return false
	}
	if progress != nil {
		mu.Lock()
		for _, fqcn := range fqcns {
			progress <- Progress{Name: fqcn, Version: entry.Version, Status: "skipped"}
		}
		mu.Unlock()
	}
	return true
}

// installedCollectionFQCNs returns installed FQCNs matching a requirement's pinned version.
func (i *Installer) installedCollectionFQCNs(entry *models.Collection, cache *repoIndexCache) []string {
	if entry.Version == "" {
		return nil
	}
	if entry.GetFragment() == "" && entry.Namespace() != "" && entry.IsInstalled(i.collFS) {
		return []string{entry.GetFQCN()}
	}
	if cache == nil || entry.GetFragment() != "" {
		return nil
	}
	matches := cache.get()[normalizeRepoURL(entry.GetRepoURL())]
	if len(matches) == 0 {
		return nil
	}
	expected := matches[0].expected
	if len(expected) == 0 {
		return nil
	}
	installed := make(map[string]string, len(matches))
	for _, match := range matches {
		if !slices.Equal(match.expected, expected) || match.collection.Version != entry.Version {
			return nil
		}
		installed[match.collection.GetFQCN()] = match.collection.Version
	}
	fqcns := make([]string, 0, len(expected))
	for _, fqcn := range expected {
		if installed[fqcn] != entry.Version {
			return nil
		}
		fqcns = append(fqcns, fqcn)
	}
	return fqcns
}

// buildInstalledRepoIndex scans installed collections and indexes them by recorded repository.
func (i *Installer) buildInstalledRepoIndex() installedRepoIndex {
	index := make(installedRepoIndex)
	if i.collPath == "" || i.collFS == nil {
		return index
	}
	namespaces, err := fs.ReadDir(i.collFS, "ansible_collections")
	if err != nil {
		return index
	}
	for _, nsEntry := range namespaces {
		if !nsEntry.IsDir() || !models.IsValidIdentifier(nsEntry.Name()) {
			continue
		}
		i.addNamespaceToRepoIndex(index, nsEntry.Name())
	}
	return index
}

// addNamespaceToRepoIndex adds every installed collection under one namespace to index.
func (i *Installer) addNamespaceToRepoIndex(index installedRepoIndex, namespace string) {
	nsPath := path.Join("ansible_collections", namespace)
	colls, err := fs.ReadDir(i.collFS, nsPath)
	if err != nil {
		return
	}
	for _, collEntry := range colls {
		if !collEntry.IsDir() || !models.IsValidIdentifier(collEntry.Name()) {
			continue
		}
		collDir := path.Join(nsPath, collEntry.Name())
		collection, doc := i.readInstalledCollectionDocument(nsPath, namespace, collEntry.Name())
		if collection == nil || doc == nil {
			continue
		}
		repo := ""
		if value, ok := doc.Info["repository"].(string); ok {
			repo = value
		}
		if repo == "" {
			repo = i.readInstalledGalaxyRepository(collDir)
		}
		key := normalizeRepoURL(repo)
		if key == "" {
			continue
		}
		entry := installedRepoEntry{collection: collection, expected: doc.Agru.Collections}
		index[key] = append(index[key], entry)
	}
}

// readInstalledGalaxyRepository reads repository from an installed collection's galaxy.yml.
func (i *Installer) readInstalledGalaxyRepository(collDir string) string {
	data, err := fs.ReadFile(i.collFS, path.Join(collDir, "galaxy.yml"))
	if err != nil {
		return ""
	}
	var meta struct {
		Repository string `yaml:"repository"`
	}
	if err := yaml.Unmarshal(data, &meta); err != nil {
		return ""
	}
	return meta.Repository
}

// normalizeRepoURL reduces common git URL forms to a comparable host/path key.
func normalizeRepoURL(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "git+")
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		return normalizeSCPRepoURL(raw)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	repoPath := cleanRepoPath(parsed.Path)
	if repoPath == "" {
		return ""
	}
	if parsed.Scheme == "file" || parsed.Host == "" {
		if parsed.Scheme != "file" {
			return ""
		}
		return "file:" + repoPath
	}
	return strings.ToLower(parsed.Host) + "/" + repoPath
}

// normalizeSCPRepoURL handles git@host:owner/repo style URLs.
func normalizeSCPRepoURL(raw string) string {
	_, rest, ok := strings.Cut(raw, "@")
	if !ok {
		return ""
	}
	host, repoPath, ok := strings.Cut(rest, ":")
	if !ok || host == "" || strings.Contains(host, "/") {
		return ""
	}
	repoPath = cleanRepoPath(repoPath)
	if repoPath == "" {
		return ""
	}
	return strings.ToLower(host) + "/" + repoPath
}

// cleanRepoPath trims slashes and the optional .git suffix from a repo path.
func cleanRepoPath(raw string) string {
	repoPath := strings.Trim(raw, "/")
	repoPath = strings.TrimSuffix(repoPath, ".git")
	return strings.TrimSuffix(repoPath, "/")
}
