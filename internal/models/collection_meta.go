package models

import "strings"

// MetadataIdentity returns namespace and collection name from galaxy.yml or MANIFEST.json metadata.
func MetadataIdentity(meta map[string]any) (namespace, name string) {
	fields := meta
	if ci, ok := meta["collection_info"].(map[string]any); ok {
		fields = ci
	}
	ns, nsOK := fields["namespace"].(string)
	collectionName, nameOK := fields["name"].(string)
	if !nsOK {
		ns = ""
	}
	if !nameOK {
		collectionName = ""
	}
	return ns, collectionName
}

// MetadataVersion returns the version string from galaxy.yml or MANIFEST.json metadata.
func MetadataVersion(meta map[string]any) string {
	fields := meta
	if ci, ok := meta["collection_info"].(map[string]any); ok {
		fields = ci
	}
	version, ok := fields["version"].(string)
	if !ok {
		return ""
	}
	return version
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
