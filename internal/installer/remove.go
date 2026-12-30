package installer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/etkecc/agru/internal/models"
)

// removeCollectionDir removes an installed collection dir, refusing to touch anything that is not one.
func (i *Installer) removeCollectionDir(dir string) error {
	if _, err := os.Lstat(dir); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat %s: %w", dir, err)
	}
	if !i.isCollectionDir(dir) {
		return fmt.Errorf("refusing to remove %s: not an installed collection "+
			"(no MANIFEST.json naming it), remove it manually first", dir)
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("removing collection dir %s: %w", dir, err)
	}
	return nil
}

// isCollectionDir reports whether dir holds that collection, installed or marked as agru's own.
func (i *Installer) isCollectionDir(dir string) bool {
	dir = filepath.Clean(dir)
	ns := filepath.Base(filepath.Dir(dir))
	coll := filepath.Base(dir)
	if data, ok := i.readRegularFile(filepath.Join(dir, "MANIFEST.json")); ok {
		if info, err := models.ParseManifest(data); err == nil {
			manifestNS, nsok := info["namespace"].(string)
			manifestColl, collok := info["name"].(string)
			if nsok && collok && manifestNS == ns && manifestColl == coll {
				return true
			}
		}
	}
	data, ok := i.readRegularFile(filepath.Join(dir, installMarkerName))
	return ok && strings.TrimSpace(string(data)) == ns+"."+coll
}

// readRegularFile reads p only when it is a non-symlinked, non-empty regular file.
func (i *Installer) readRegularFile(p string) ([]byte, bool) {
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
		return nil, false
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	return data, true
}

// removeRoleDir removes an installed role dir, refusing to touch anything that is not one.
func (i *Installer) removeRoleDir(dir string) error {
	if _, err := os.Lstat(dir); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat %s: %w", dir, err)
	}
	if !i.isRoleDir(dir) {
		return fmt.Errorf("refusing to remove %s: not a role "+
			"(no meta/main.yml or meta/.galaxy_install_info), remove it manually first", dir)
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("removing role dir %s: %w", dir, err)
	}
	return nil
}

// isRoleDir reports whether dir carries role metadata written by ansible or agru.
func (i *Installer) isRoleDir(dir string) bool {
	if i.assertRegularDir(filepath.Join(dir, "meta")) != nil {
		return false
	}
	for _, marker := range []string{"main.yml", "main.yaml", ".galaxy_install_info"} {
		fi, err := os.Lstat(filepath.Join(dir, "meta", marker))
		if err == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
			return true
		}
	}
	return false
}
