package models

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/goccy/go-json"
	"gopkg.in/yaml.v3"
)

// Unsupported-reason constants - exact, rendered everywhere.
const (
	ReasonGalaxySource = "galaxy source, git only"
	ReasonCustomSource = "custom source, git only"
	ReasonVersionRange = "version range, exact pin required"
	ReasonExtraKeys    = "unsupported extra keys"
)

// ReasonUnsupportedType formats the unsupported-type reason.
func ReasonUnsupportedType(t string) string { return "unsupported type: " + t + ", git only" }

// Collections is a sorted, deduplicated slice of Collection pointers.
type Collections []*Collection

// Collection represents a single collection entry from requirements.yml.
type Collection struct {
	Name    string `yaml:"name"`              // git URL for supported entries
	Version string `yaml:"version,omitempty"` // exact version or empty
	Type    string `yaml:"type,omitempty"`    // re-emitted only if present in source

	fqcn        string     // cached metadata or basename-derived ns.coll
	ns          string     // namespace hint from basename or metadata
	coll        string     // collection name hint from basename or metadata
	repoURL     string     // git URL without git+ prefix or fragment
	fragment    string     // subdirectory fragment from the git URL, slash-separated
	raw         *yaml.Node // verbatim re-emit for unsupported entries
	unsupported string     // reason, empty = supported
}

// Manifest is a parsed MANIFEST.json document.
type Manifest struct {
	Info map[string]any `json:"collection_info"`
	Agru ManifestAgru   `json:"agru"`
}

// ManifestAgru holds agru-specific install metadata stored in MANIFEST.json.
type ManifestAgru struct {
	Collections []string `json:"collections"`
}

// UnmarshalYAML implements yaml.Unmarshaler for the collections sequence.
func (c *Collections) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.SequenceNode {
		return fmt.Errorf("collections must be a sequence")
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

// MarshalYAML implements yaml.Marshaler for a single collection entry.
func (c *Collection) MarshalYAML() (any, error) { //nolint:unparam // yaml.Marshaler interface
	if c.unsupported != "" {
		return c.raw, nil // verbatim re-emit
	}
	m := map[string]any{
		"name": c.Name,
	}
	if c.Version != "" {
		m["version"] = c.Version
	}
	if c.Type != "" {
		m["type"] = c.Type
	}
	return m, nil
}

// parseMapping decodes a YAML mapping node into the collection fields.
func (c *Collection) parseMapping(node *yaml.Node) {
	var name, version, typeStr string
	extraKeys := false
	for i := 0; i < len(node.Content)-1; i += 2 {
		key := node.Content[i].Value
		val := node.Content[i+1]
		switch key {
		case "name":
			name = val.Value
		case "version":
			version = val.Value
		case "type":
			typeStr = val.Value
		default:
			extraKeys = true
		}
	}

	c.Name = name
	c.Version = version
	c.Type = typeStr

	if extraKeys {
		c.unsupported = ReasonExtraKeys
		c.raw = node
		return
	}
	if !IsGitURL(name) {
		c.unsupported = ReasonGalaxySource
		c.raw = node
		return
	}
	if typeStr != "" && typeStr != "git" {
		c.unsupported = ReasonUnsupportedType(typeStr)
		c.raw = node
		return
	}
	if version != "" && isRangeVersion(version) {
		c.unsupported = ReasonVersionRange
		c.raw = node
		return
	}

	c.initSupported()
}

// initSupported splits the git URL and derives an optional basename identity hint.
func (c *Collection) initSupported() {
	raw := strings.TrimPrefix(c.Name, "git+")
	repoURL, fragment, _ := strings.Cut(raw, "#")
	c.repoURL = repoURL
	c.fragment = strings.Trim(fragment, "/")
	c.initBasenameHint(repoURL)
}

// initBasenameHint derives ns, coll, fqcn from the git URL basename when it looks like ns.coll.
func (c *Collection) initBasenameHint(repoURL string) {
	base := path.Base(repoURL)
	base = strings.TrimSuffix(base, ".git")

	ns, name, ok := strings.Cut(base, ".")
	if !ok || !IsValidIdentifier(ns) || !IsValidIdentifier(name) {
		return
	}
	c.ns = ns
	c.coll = name
	c.fqcn = ns + "." + name
}

// GetFQCN returns the metadata name when known, otherwise the basename hint or repo URL.
func (c *Collection) GetFQCN() string {
	if c.fqcn != "" {
		return c.fqcn
	}
	return c.Name
}

// Unsupported returns the reason this entry is unsupported, empty when supported.
func (c *Collection) Unsupported() string {
	return c.unsupported
}

// Namespace returns the collection namespace.
func (c *Collection) Namespace() string { return c.ns }

// CollectionName returns the collection name (without namespace).
func (c *Collection) CollectionName() string { return c.coll }

// GetRepoURL returns the git URL without the git+ prefix or subdirectory fragment.
func (c *Collection) GetRepoURL() string {
	if c.repoURL != "" {
		return c.repoURL
	}
	raw := strings.TrimPrefix(c.Name, "git+")
	repoURL, _, _ := strings.Cut(raw, "#")
	return repoURL
}

// GetFragment returns the slash-separated subdirectory fragment from the git URL.
func (c *Collection) GetFragment() string {
	if c.fragment != "" {
		return c.fragment
	}
	_, fragment, _ := strings.Cut(c.Name, "#")
	return strings.Trim(fragment, "/")
}

// GetPath returns the filesystem path under collectionsPath.
func (c *Collection) GetPath(collectionsPath string) string {
	if c.ns == "" || c.coll == "" {
		return ""
	}
	return path.Join(collectionsPath, "ansible_collections", c.ns, c.coll)
}

// IsInstalled checks if the collection is installed at the given version.
func (c *Collection) IsInstalled(fsys fs.FS) bool {
	if c.Version == "" || c.ns == "" || c.coll == "" {
		return false // HEAD mode is forced reinstall; missing identity cannot be installed
	}
	rel := path.Join("ansible_collections", c.ns, c.coll, "MANIFEST.json")
	data, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return false
	}
	info, err := ParseManifest(data)
	if err != nil {
		return false
	}
	ns, name := MetadataIdentity(info)
	if ns != c.ns || name != c.coll {
		return false
	}
	ver, ok := info["version"].(string)
	if !ok {
		return false
	}
	return ver == c.Version
}

// GetInstalledVersion returns the installed version from MANIFEST.json.
func (c *Collection) GetInstalledVersion(fsys fs.FS) string {
	if c.ns == "" || c.coll == "" {
		return ""
	}
	rel := path.Join("ansible_collections", c.ns, c.coll, "MANIFEST.json")
	data, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return ""
	}
	info, err := ParseManifest(data)
	if err != nil {
		return ""
	}
	ver, _ := info["version"].(string) //nolint:errcheck // type assertion discarding ok is safe; empty string on mismatch
	return ver
}

// GenerateManifest creates MANIFEST.json bytes from collection metadata, using metadata identity as canonical.
func (c *Collection) GenerateManifest(galaxy map[string]any, expectedCollections []string) ([]byte, error) {
	ns, name := MetadataIdentity(galaxy)
	if ns == "" {
		ns = c.ns
	}
	if name == "" {
		name = c.coll
	}
	version := c.Version
	if version == "" {
		version = MetadataVersion(galaxy)
	}

	info := map[string]any{
		"namespace": ns,
		"name":      name,
		"version":   version,
	}
	copyGalaxyFields(galaxy, info)
	if repoURL := c.GetRepoURL(); repoURL != "" {
		info["repository"] = repoURL
	}

	manifest := map[string]any{
		"collection_info": info,
		"format":          "1.0.0",
	}
	if len(expectedCollections) > 0 {
		manifest["agru"] = ManifestAgru{Collections: expectedCollections}
	}
	return json.Marshal(manifest)
}

// copyGalaxyFields copies galaxy metadata into info, excluding version/namespace/name.
func copyGalaxyFields(galaxy, info map[string]any) {
	if ci, ok := galaxy["collection_info"]; ok {
		if m, ok := ci.(map[string]any); ok {
			for k, v := range m {
				if k != "namespace" && k != "name" && k != "version" {
					info[k] = v
				}
			}
		}
		return
	}
	for k, v := range galaxy {
		if k != "namespace" && k != "name" && k != "version" {
			info[k] = v
		}
	}
}

// ParseManifestDocument parses MANIFEST.json into its collection_info and agru metadata.
func ParseManifestDocument(data []byte) (*Manifest, error) {
	var doc Manifest
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Info == nil {
		return nil, errors.New("MANIFEST.json missing collection_info")
	}
	return &doc, nil
}

// ParseManifest parses a MANIFEST.json and returns the collection_info map.
func ParseManifest(data []byte) (map[string]any, error) {
	doc, err := ParseManifestDocument(data)
	if err != nil {
		return nil, err
	}
	return doc.Info, nil
}

// requirementKey identifies a requirements entry, including a distinct subdirectory fragment.
func (c *Collection) requirementKey() string {
	if fragment := c.GetFragment(); fragment != "" {
		return c.GetRepoURL() + "#" + fragment
	}
	return c.GetFQCN()
}

// Sort sorts collections by requirement identity.
func (c Collections) Sort() {
	sort.Slice(c, func(i, j int) bool {
		return c[i].requirementKey() < c[j].requirementKey()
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

// isRangeVersion checks if a version string is a range (unsupported) vs an exact pin.
func isRangeVersion(v string) bool {
	if v == "" {
		return false
	}
	if strings.HasPrefix(v, "!=") {
		return true
	}
	return strings.ContainsAny(v, "><,*!|~")
}
