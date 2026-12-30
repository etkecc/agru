package installer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"

	"github.com/etkecc/agru/internal/models"
)

const installMarkerName = ".agru-install-marker"

// writeCollectionManifest replaces MANIFEST.json in target with the generated manifest.
func (i *Installer) writeCollectionManifest(
	entry *models.Collection,
	meta map[string]any,
	expected []string,
	target string,
) error {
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
func (i *Installer) extractCollection(
	entry *models.Collection,
	meta *collectionMeta,
	expected []string,
	target,
	tmpfile string,
) error {
	if err := i.removeCollectionDir(target); err != nil {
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
func (i *Installer) orHead(v string) string {
	if v == "" {
		return "HEAD"
	}
	return v
}

// collectionCloneArgs builds a safe argv slice for git clone of a collection repo.
func (i *Installer) collectionCloneArgs(repoURL, version, tmpdir string) []string {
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
