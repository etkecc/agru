package installer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/etkecc/agru/internal/models"
)

// collectionMeta is one collection discovered in a cloned git repository.
type collectionMeta struct {
	Namespace string
	Name      string
	Version   string
	Meta      map[string]any
	Subdir    string
}

// fqcn returns the collection's canonical namespace.name.
func (m *collectionMeta) fqcn() string {
	return m.Namespace + "." + m.Name
}

// discoverCollections finds collections in a clone root or its fragment/subdirectories.
func (i *Installer) discoverCollections(cloneDir, fragment string) ([]*collectionMeta, error) {
	root, err := i.collectionSearchRoot(cloneDir, fragment)
	if err != nil {
		return nil, err
	}
	if i.hasCollectionMeta(root) {
		meta, err := i.readCollectionMeta(root, cloneDir)
		if err != nil {
			return nil, err
		}
		return []*collectionMeta{meta}, nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("reading collection repo: %w", err)
	}
	metas := make([]*collectionMeta, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		subdir := filepath.Join(root, entry.Name())
		if !i.hasCollectionMeta(subdir) {
			continue
		}
		meta, err := i.readCollectionMeta(subdir, cloneDir)
		if err != nil {
			return nil, err
		}
		metas = append(metas, meta)
	}
	if len(metas) == 0 {
		return nil, errors.New("not an ansible collection repository (galaxy.yml or MANIFEST.json missing)")
	}
	slices.SortFunc(metas, func(a, b *collectionMeta) int { return strings.Compare(a.fqcn(), b.fqcn()) })
	return metas, nil
}

// collectionSearchRoot resolves the clone dir or a validated fragment directory inside it.
func (i *Installer) collectionSearchRoot(cloneDir, fragment string) (string, error) {
	if fragment == "" {
		return cloneDir, nil
	}
	if !fs.ValidPath(fragment) || fragment == "." {
		return "", fmt.Errorf("invalid collection subdirectory %q", fragment)
	}
	rootAbs, err := filepath.Abs(cloneDir)
	if err != nil {
		return "", fmt.Errorf("resolving clone path: %w", err)
	}
	rootPhys, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return "", fmt.Errorf("resolving clone path: %w", err)
	}
	target := filepath.Join(rootAbs, filepath.FromSlash(fragment))
	targetPhys, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", fmt.Errorf("collection subdirectory %q: %w", fragment, err)
	}
	rel, err := filepath.Rel(rootPhys, targetPhys)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", errors.New("collection subdirectory escapes repository")
	}
	fi, err := os.Stat(targetPhys)
	if err != nil {
		return "", fmt.Errorf("collection subdirectory %q: %w", fragment, err)
	}
	if !fi.IsDir() {
		return "", errors.New("collection subdirectory is not a directory")
	}
	return targetPhys, nil
}

// collectionMetaFile picks the metadata file ansible prefers: MANIFEST.json, then galaxy.yml.
func (i *Installer) collectionMetaFile(dir string) string {
	manifest := filepath.Join(dir, "MANIFEST.json")
	if fi, err := os.Lstat(manifest); err == nil && fi.Mode().IsRegular() {
		return manifest
	}
	galaxy := filepath.Join(dir, "galaxy.yml")
	if fi, err := os.Lstat(galaxy); err == nil && fi.Mode().IsRegular() {
		return galaxy
	}
	return ""
}

// hasCollectionMeta reports whether dir contains a supported collection metadata file.
func (i *Installer) hasCollectionMeta(dir string) bool {
	return i.collectionMetaFile(dir) != ""
}

// readCollectionMeta parses and validates one collection's metadata from galaxy.yml or MANIFEST.json.
func (i *Installer) readCollectionMeta(dir, cloneRoot string) (*collectionMeta, error) {
	metaFile := i.collectionMetaFile(dir)
	data, err := os.ReadFile(metaFile)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", metaFile, err)
	}
	meta, err := i.parseCollectionMeta(metaFile, data)
	if err != nil {
		return nil, err
	}
	ns, name := models.MetadataIdentity(meta)
	if !models.IsValidIdentifier(ns) || !models.IsValidIdentifier(name) {
		return nil, fmt.Errorf("invalid collection metadata in %s: namespace=%q name=%q", dir, ns, name)
	}
	rootPhys, err := filepath.EvalSymlinks(cloneRoot)
	if err != nil {
		return nil, fmt.Errorf("resolving clone root %s: %w", cloneRoot, err)
	}
	dirPhys, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, fmt.Errorf("resolving collection subdir %s: %w", dir, err)
	}
	rel, err := filepath.Rel(rootPhys, dirPhys)
	if err != nil {
		return nil, fmt.Errorf("resolving collection subdir %s: %w", dir, err)
	}
	subdir := ""
	if rel != "." {
		subdir = filepath.ToSlash(rel)
	}
	return &collectionMeta{
		Namespace: ns,
		Name:      name,
		Version:   models.MetadataVersion(meta),
		Meta:      meta,
		Subdir:    subdir,
	}, nil
}

// parseCollectionMeta unmarshals galaxy.yml or MANIFEST.json into a common metadata map.
func (i *Installer) parseCollectionMeta(metaFile string, data []byte) (map[string]any, error) {
	if filepath.Base(metaFile) == "MANIFEST.json" {
		info, err := models.ParseManifest(data)
		if err != nil {
			return nil, fmt.Errorf("parsing %s: %w", metaFile, err)
		}
		return map[string]any{"collection_info": info}, nil
	}
	meta := map[string]any{}
	if err := yaml.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", metaFile, err)
	}
	return meta, nil
}

// GetInstalledCollections scans installed collection manifests under the collections path.
func (i *Installer) GetInstalledCollections(_ models.Collections) models.Collections {
	if i.collPath == "" || i.collFS == nil {
		return nil
	}
	namespaces, err := fs.ReadDir(i.collFS, "ansible_collections")
	if err != nil {
		return nil
	}
	installed := make(models.Collections, 0)
	for _, nsEntry := range namespaces {
		if !nsEntry.IsDir() || !models.IsValidIdentifier(nsEntry.Name()) {
			continue
		}
		installed = append(installed, i.installedCollectionsInNamespace(nsEntry.Name())...)
	}
	installed.Sort()
	return installed
}

// installedCollectionsInNamespace scans all valid installed collections under one namespace.
func (i *Installer) installedCollectionsInNamespace(namespace string) models.Collections {
	nsPath := path.Join("ansible_collections", namespace)
	colls, err := fs.ReadDir(i.collFS, nsPath)
	if err != nil {
		return nil
	}
	installed := make(models.Collections, 0, len(colls))
	for _, collEntry := range colls {
		if !collEntry.IsDir() || !models.IsValidIdentifier(collEntry.Name()) {
			continue
		}
		c := i.readInstalledCollection(nsPath, namespace, collEntry.Name())
		if c != nil {
			installed = append(installed, c)
		}
	}
	return installed
}

// readInstalledCollection parses one installed collection manifest, requiring path/identity agreement.
func (i *Installer) readInstalledCollection(nsPath, namespace, coll string) *models.Collection {
	collection, _ := i.readInstalledCollectionDocument(nsPath, namespace, coll)
	return collection
}

// readInstalledCollectionDocument parses one installed collection manifest and its agru metadata.
func (i *Installer) readInstalledCollectionDocument(
	nsPath,
	namespace,
	coll string,
) (*models.Collection, *models.Manifest) {
	manifestPath := path.Join(nsPath, coll, "MANIFEST.json")
	data, err := fs.ReadFile(i.collFS, manifestPath)
	if err != nil {
		return nil, nil
	}
	doc, err := models.ParseManifestDocument(data)
	if err != nil {
		return nil, nil
	}
	ns, name := models.MetadataIdentity(doc.Info)
	if ns != namespace || name != coll {
		return nil, nil
	}
	version := models.MetadataVersion(doc.Info)
	if version == "" {
		return nil, nil
	}
	return models.NewResolvedCollection(ns, name, version), doc
}
