package installer

import (
	"fmt"
	"os"
	"path"

	"github.com/etkecc/agru/internal/models"
)

// Delete removes the named installed role or collection.
func (i *Installer) Delete(entries models.File, name string) error {
	// Roles first (win on collision)
	for _, entry := range entries {
		if entry.GetName() != name {
			continue
		}
		if !models.IsValidRoleName(entry.GetName()) {
			return fmt.Errorf("invalid role name %q", entry.GetName())
		}
		return i.removeRoleDir(path.Join(i.rolesPath, entry.GetName()))
	}
	// Collections use metadata-driven FQCNs, so delete directly from the installed layout.
	if ns, coll, ok := models.SplitFQCN(name); ok {
		c := models.NewResolvedCollection(ns, coll, "")
		target := c.GetPath(i.collPath)
		if _, err := os.Lstat(target); err == nil {
			return i.removeCollectionDir(target)
		}
	}
	return fmt.Errorf("%q is not in the requirements files", name)
}
