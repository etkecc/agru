package models

import (
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// File structure represents requirements.yml file
type File []*Entry

// FileMap structure represents requirements.yml file with roles key
type FileMap struct {
	Roles       []*Entry    `yaml:"roles,omitempty"`
	Collections Collections `yaml:"collections,omitempty"`
	// Rest keeps any other unmodeled top-level block verbatim, so -u round-trips them.
	Rest map[string]yaml.Node `yaml:",inline"`
}

// Sort entries by name
func (r File) Sort() {
	slices.SortFunc(r, func(a, b *Entry) int {
		return strings.Compare(a.GetName(), b.GetName())
	})
}

// Deduplicate removes duplicate entries by name, keeping the first occurrence
func (r File) Deduplicate() File {
	seen := make(map[string]bool)
	result := File{}
	for _, entry := range r {
		name := entry.GetName()
		if !seen[name] {
			seen[name] = true
			result = append(result, entry)
		}
	}
	return result
}

// RolesLen returns the number of roles without include directive
func (r File) RolesLen() int {
	size := 0
	for _, entry := range r {
		if entry.Include == "" { // only roles without include directive
			size++
		}
	}
	return size
}

// Slice returns the slice of roles from of RequirementsFileMap
func (rfm *FileMap) Slice() File {
	return rfm.Roles
}
