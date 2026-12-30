package models

import (
	"slices"
	"strings"
)

// UpdatedItem is a struct to hold updated item information
type UpdatedItem struct {
	Role       string
	OldVersion string
	NewVersion string
}

// UpdatedItems is a slice of UpdatedItem
type UpdatedItems []*UpdatedItem

// Add adds a new UpdatedItem to UpdatedItems
func (u UpdatedItems) Add(role, oldVersion, newVersion string) UpdatedItems {
	return append(u, &UpdatedItem{Role: role, OldVersion: oldVersion, NewVersion: newVersion})
}

// String returns a string representation of UpdatedItems
func (u UpdatedItems) String(prefix string) string {
	slices.SortFunc(u, func(a, b *UpdatedItem) int {
		return strings.Compare(a.Role, b.Role)
	})

	msg := strings.Builder{}
	for _, item := range u {
		if item.OldVersion == "" || item.OldVersion == item.NewVersion {
			msg.WriteString("* added ")
			msg.WriteString(item.Role)
			msg.WriteString(" (")
			msg.WriteString(item.NewVersion)
			msg.WriteString(")\n")
			continue
		}
		msg.WriteString("* updated ")
		msg.WriteString(item.Role)
		msg.WriteString(" (")
		msg.WriteString(item.OldVersion)
		msg.WriteString(" -> ")
		msg.WriteString(item.NewVersion)
		msg.WriteString(")\n")
	}
	return prefix + msg.String()
}
