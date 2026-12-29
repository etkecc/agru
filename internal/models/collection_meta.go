package models

import "strings"

// MetadataIdentity returns namespace and collection name from galaxy.yml or MANIFEST.json metadata.
func MetadataIdentity(meta map[string]any) (namespace, name string) {
	if ci, ok := meta["collection_info"].(map[string]any); ok {
		return stringField(ci, "namespace"), stringField(ci, "name")
	}
	return stringField(meta, "namespace"), stringField(meta, "name")
}

// MetadataVersion returns the version string from galaxy.yml or MANIFEST.json metadata.
func MetadataVersion(meta map[string]any) string {
	if ci, ok := meta["collection_info"].(map[string]any); ok {
		return stringField(ci, "version")
	}
	return stringField(meta, "version")
}

// stringField reads a string field from a metadata map.
func stringField(meta map[string]any, key string) string {
	value, ok := meta[key].(string)
	if !ok {
		return ""
	}
	return value
}

// SplitFQCN splits namespace.name into its parts when both are valid identifiers.
func SplitFQCN(fqcn string) (namespace, name string, ok bool) {
	namespace, name, ok = strings.Cut(fqcn, ".")
	if !ok || !IsValidIdentifier(namespace) || !IsValidIdentifier(name) {
		return "", "", false
	}
	return namespace, name, true
}

// NewResolvedCollection builds a collection with an identity resolved from metadata or installed layout.
func NewResolvedCollection(namespace, name, version string) *Collection {
	fqcn := namespace + "." + name
	return &Collection{Name: fqcn, Version: version, ns: namespace, coll: name, fqcn: fqcn}
}

// IsValidIdentifier reports whether s matches [a-zA-Z0-9_]+.
func IsValidIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return true
}
