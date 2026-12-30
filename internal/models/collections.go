package models

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Unsupported-reason constants - exact, rendered everywhere.
const (
	ReasonGalaxySource = "galaxy source, git only"
	ReasonCustomSource = "custom source, git only"
	ReasonVersionRange = "version range, exact pin required"
	ReasonExtraKeys    = "unsupported extra keys"
)

// Collections is a sorted, deduplicated slice of Collection pointers.
type Collections []*Collection

// ReasonUnsupportedType formats the unsupported-type reason.
func ReasonUnsupportedType(t string) string { return "unsupported type: " + t + ", git only" }

// UnmarshalYAML implements yaml.Unmarshaler for the collections sequence.
func (c *Collections) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.SequenceNode {
		return errors.New("collections must be a sequence")
	}
	*c = make(Collections, 0, len(value.Content))
	for _, item := range value.Content {
		col := &Collection{}
		switch item.Kind {
		case yaml.ScalarNode:
			col.Name = item.Value
			if IsGitURL(item.Value) {
				col.initSupported()
			} else {
				col.unsupported = ReasonGalaxySource
				col.raw = item
			}
		case yaml.MappingNode:
			col.parseMapping(item)
		default:
			return fmt.Errorf("unsupported YAML node kind %d in collections sequence", item.Kind)
		}
		*c = append(*c, col)
	}
	return nil
}

// MarshalYAML implements yaml.Marshaler for the collections sequence.
func (c Collections) MarshalYAML() (any, error) { //nolint:unparam // yaml.Marshaler interface
	out := make([]any, 0, len(c))
	for _, col := range c {
		out = append(out, col)
	}
	return out, nil
}

// Sort sorts collections by requirement identity.
func (c Collections) Sort() {
	slices.SortFunc(c, func(a, b *Collection) int {
		return strings.Compare(a.requirementKey(), b.requirementKey())
	})
}

// Deduplicate removes duplicate requirements entries, keeping the first occurrence.
func (c Collections) Deduplicate() Collections {
	seen := make(map[string]bool)
	result := make(Collections, 0, len(c))
	for _, col := range c {
		key := col.requirementKey()
		if !seen[key] {
			seen[key] = true
			result = append(result, col)
		}
	}
	return result
}

// IsGitURL checks if a string looks like a git URL (https, http, git+, git@, ssh).
func IsGitURL(s string) bool {
	return strings.HasPrefix(s, "git+") ||
		strings.HasPrefix(s, "git@") ||
		strings.HasPrefix(s, "https://") ||
		strings.HasPrefix(s, "http://") ||
		strings.HasPrefix(s, "ssh://")
}
