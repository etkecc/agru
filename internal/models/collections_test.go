package models

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"gopkg.in/yaml.v3"
)

func TestCollectionGitURLDerivesNSAndColl(t *testing.T) {
	c := &Collection{Name: "git+https://github.com/ansible-collections/community.docker"}
	c.initSupported()
	if c.ns != "community" || c.coll != "docker" || c.fqcn != "community.docker" {
		t.Errorf("initSupported() ns=%q coll=%q fqcn=%q, want community/docker/community.docker", c.ns, c.coll, c.fqcn)
	}
	if c.Unsupported() != "" {
		t.Errorf("initSupported() unsupported=%q, want empty", c.Unsupported())
	}
}

func TestCollectionBareScalarGitURLSupported(t *testing.T) {
	content := "- git+https://github.com/ansible-collections/community.docker\n"
	var colls Collections
	if err := yaml.Unmarshal([]byte(content), &colls); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}
	if len(colls) != 1 {
		t.Fatalf("got %d collections, want 1", len(colls))
	}
	if colls[0].Unsupported() != "" {
		t.Errorf("unsupported=%q, want empty for git URL scalar", colls[0].Unsupported())
	}
	if colls[0].GetFQCN() != "community.docker" {
		t.Errorf("GetFQCN()=%q, want community.docker", colls[0].GetFQCN())
	}
}

func TestCollectionBareGalaxyNameUnsupported(t *testing.T) {
	content := "- community.general\n"
	var colls Collections
	if err := yaml.Unmarshal([]byte(content), &colls); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}
	if len(colls) != 1 {
		t.Fatalf("got %d collections, want 1", len(colls))
	}
	if colls[0].Unsupported() != ReasonGalaxySource {
		t.Errorf("unsupported=%q, want %q", colls[0].Unsupported(), ReasonGalaxySource)
	}

	// Round-trip: should emit verbatim as scalar
	out, err := yaml.Marshal(colls)
	if err != nil {
		t.Fatalf("Marshal error: %v", err)
	}
	got := strings.TrimSpace(string(out))
	if got != "- community.general" {
		t.Errorf("Marshal = %q, want %q", got, "- community.general")
	}
}

func TestCollectionUnsupportedReasons(t *testing.T) {
	tests := []struct {
		name   string
		yaml   string
		reason string
	}{
		{
			name:   "extra keys (source)",
			yaml:   "- name: git+https://github.com/org/ns.coll\n  source: https://galaxy.ansible.com\n  version: 1.0.0\n",
			reason: ReasonExtraKeys,
		},
		{
			name:   "extra keys (signatures)",
			yaml:   "- name: git+https://github.com/org/ns.coll\n  signatures: []\n",
			reason: ReasonExtraKeys,
		},
		{
			name:   "galaxy source bare name in mapping",
			yaml:   "- name: community.general\n  version: 8.0.0\n",
			reason: ReasonGalaxySource,
		},
		{
			name:   "unsupported type",
			yaml:   "- name: git+https://github.com/org/ns.coll\n  type: url\n",
			reason: ReasonUnsupportedType("url"),
		},
		{
			name:   "version range (>=)",
			yaml:   "- name: git+https://github.com/org/ns.coll\n  version: \">=3.0.0\"\n",
			reason: ReasonVersionRange,
		},
		{
			name:   "version range (comma)",
			yaml:   "- name: git+https://github.com/org/ns.coll\n  version: \">=1.0.0,<2.0.0\"\n",
			reason: ReasonVersionRange,
		},
		{
			name:   "version range (!=)",
			yaml:   "- name: git+https://github.com/org/ns.coll\n  version: \"!=3.0.0\"\n",
			reason: ReasonVersionRange,
		},
		{
			name:   "version range (~=)",
			yaml:   "- name: git+https://github.com/org/ns.coll\n  version: \"~=3.0.0\"\n",
			reason: ReasonVersionRange,
		},
		{
			name:   "version range (*)",
			yaml:   "- name: git+https://github.com/org/ns.coll\n  version: \"*\"\n",
			reason: ReasonVersionRange,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var colls Collections
			if err := yaml.Unmarshal([]byte(tt.yaml), &colls); err != nil {
				t.Fatalf("Unmarshal error: %v", err)
			}
			if len(colls) != 1 {
				t.Fatalf("got %d collections, want 1", len(colls))
			}
			if colls[0].Unsupported() != tt.reason {
				t.Errorf("unsupported=%q, want %q", colls[0].Unsupported(), tt.reason)
			}
		})
	}
}

func TestCollectionUnusualBasenameUsesMetadataIdentity(t *testing.T) {
	// basename is no longer an identity or path source, so unusual names stay supported
	content := "- name: git+https://x/ns..git\n  version: 1.0.0\n"
	var colls Collections
	if err := yaml.Unmarshal([]byte(content), &colls); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}
	if len(colls) != 1 {
		t.Fatalf("got %d collections, want 1", len(colls))
	}
	if colls[0].Unsupported() != "" {
		t.Errorf("unsupported=%q, want empty", colls[0].Unsupported())
	}
	if colls[0].GetPath("/collections") != "" {
		t.Errorf("GetPath() should be empty without a basename hint, got %q", colls[0].GetPath("/collections"))
	}
}

func TestCollectionFragmentAndRepoURL(t *testing.T) {
	content := "- name: git+https://github.com/org/repo.git#/namespace/collectionA/\n  version: 1.0.0\n"
	var colls Collections
	if err := yaml.Unmarshal([]byte(content), &colls); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}
	if colls[0].Unsupported() != "" {
		t.Fatalf("unsupported=%q, want empty", colls[0].Unsupported())
	}
	if got := colls[0].GetRepoURL(); got != "https://github.com/org/repo.git" {
		t.Errorf("GetRepoURL()=%q, want https://github.com/org/repo.git", got)
	}
	if got := colls[0].GetFragment(); got != "namespace/collectionA" {
		t.Errorf("GetFragment()=%q, want namespace/collectionA", got)
	}
}

func TestCollectionArbitraryBasenameSupported(t *testing.T) {
	content := "- name: git+https://github.com/org/repo_name.git\n  version: 1.0.0\n"
	var colls Collections
	if err := yaml.Unmarshal([]byte(content), &colls); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}
	if colls[0].Unsupported() != "" {
		t.Errorf("unsupported=%q, want empty for arbitrary repo basename", colls[0].Unsupported())
	}
}

func TestCollectionIsInstalled(t *testing.T) {
	c := &Collection{ns: "community", coll: "docker", fqcn: "community.docker", Version: "3.13.0"}

	// Missing manifest -> not installed
	fsys := fstest.MapFS{}
	if c.IsInstalled(fsys) {
		t.Error("IsInstalled() = true, want false for missing manifest")
	}

	// Correct version -> installed
	manifest := `{"collection_info": {"namespace": "community", "name": "docker", "version": "3.13.0"}, "format": "1.0.0"}`
	fsys = fstest.MapFS{
		"ansible_collections/community/docker/MANIFEST.json": &fstest.MapFile{
			Data: []byte(manifest),
		},
	}
	if !c.IsInstalled(fsys) {
		t.Error("IsInstalled() = false, want true for matching version")
	}

	// Wrong manifest identity -> not installed
	badIdentity := `{"collection_info": {"namespace": "other", "name": "coll", "version": "3.13.0"}, "format": "1.0.0"}`
	badFS := fstest.MapFS{
		"ansible_collections/community/docker/MANIFEST.json": &fstest.MapFile{Data: []byte(badIdentity)},
	}
	if c.IsInstalled(badFS) {
		t.Error("IsInstalled() = true, want false for mismatched manifest identity")
	}

	// Wrong version -> not installed
	c.Version = "3.14.0"
	if c.IsInstalled(fsys) {
		t.Error("IsInstalled() = true, want false for version mismatch")
	}

	// Empty version -> always false (HEAD mode)
	c.Version = ""
	if c.IsInstalled(fsys) {
		t.Error("IsInstalled() = true, want false for empty version (HEAD mode)")
	}
}

func TestCollectionGetInstalledVersion(t *testing.T) {
	c := &Collection{ns: "community", coll: "docker", fqcn: "community.docker"}
	manifest := `{"collection_info": {"namespace": "community", "name": "docker", "version": "3.13.0"}, "format": "1.0.0"}`
	fsys := fstest.MapFS{
		"ansible_collections/community/docker/MANIFEST.json": &fstest.MapFile{
			Data: []byte(manifest),
		},
	}
	if v := c.GetInstalledVersion(fsys); v != "3.13.0" {
		t.Errorf("GetInstalledVersion()=%q, want 3.13.0", v)
	}

	// Missing -> empty
	fsys2 := fstest.MapFS{}
	if v := c.GetInstalledVersion(fsys2); v != "" {
		t.Errorf("GetInstalledVersion()=%q, want empty for missing", v)
	}
}

func TestCollectionGenerateManifest(t *testing.T) {
	c := &Collection{ns: "community", coll: "docker", fqcn: "community.docker", Version: "3.13.0"}
	galaxy := map[string]any{
		"namespace": "community",
		"name":      "docker",
		"version":   "3.12.0",
		"authors":   []string{"ansible"},
	}

	data, err := c.GenerateManifest(galaxy, nil)
	if err != nil {
		t.Fatalf("GenerateManifest error: %v", err)
	}

	// Should use c.Version (3.13.0) as the pinned version
	if !strings.Contains(string(data), `"version":"3.13.0"`) && !strings.Contains(string(data), `"version": "3.13.0"`) {
		t.Errorf("GenerateManifest should use c.Version (3.13.0), got: %s", data)
	}

	// Empty version should fall back to galaxy version
	c.Version = ""
	data, err = c.GenerateManifest(galaxy, nil)
	if err != nil {
		t.Fatalf("GenerateManifest error: %v", err)
	}
	if !strings.Contains(string(data), `"version":"3.12.0"`) && !strings.Contains(string(data), `"version": "3.12.0"`) {
		t.Errorf("GenerateManifest should fall back to galaxy version (3.12.0), got: %s", data)
	}
}

func TestCollectionsSort(t *testing.T) {
	colls := Collections{
		&Collection{fqcn: "zebra.alpha"},
		&Collection{fqcn: "alpha.beta"},
		&Collection{fqcn: "mango.zulu"},
	}
	colls.Sort()
	expected := []string{"alpha.beta", "mango.zulu", "zebra.alpha"}
	for i, c := range colls {
		if c.GetFQCN() != expected[i] {
			t.Errorf("Sort()[%d] = %q, want %q", i, c.GetFQCN(), expected[i])
		}
	}
}

func TestCollectionsDeduplicate(t *testing.T) {
	colls := Collections{
		&Collection{fqcn: "community.docker", Version: "3.13.0"},
		&Collection{fqcn: "community.general"},
		&Collection{fqcn: "community.docker", Version: "3.14.0"}, // duplicate
	}
	result := colls.Deduplicate()
	if len(result) != 2 {
		t.Fatalf("Deduplicate() len=%d, want 2", len(result))
	}
	// First occurrence kept
	if result[0].Version != "3.13.0" {
		t.Errorf("Deduplicate() kept version %q, want first occurrence 3.13.0", result[0].Version)
	}
}

func TestCollectionParseManifest(t *testing.T) {
	data := []byte(`{"collection_info": {"namespace": "community", "name": "docker", "version": "3.13.0"}, "format": "1.0.0"}`)
	info, err := ParseManifest(data)
	if err != nil {
		t.Fatalf("ParseManifest error: %v", err)
	}
	if info["version"] != "3.13.0" {
		t.Errorf("version=%q, want 3.13.0", info["version"])
	}

	// Missing collection_info -> error
	_, err = ParseManifest([]byte(`{}`))
	if err == nil {
		t.Error("ParseManifest should error on missing collection_info")
	}
}

func TestCollectionGetPath(t *testing.T) {
	c := &Collection{ns: "community", coll: "docker"}
	p := c.GetPath("/collections")
	want := "/collections/ansible_collections/community/docker"
	if p != want {
		t.Errorf("GetPath()=%q, want %q", p, want)
	}

	// Unsupported entry returns empty
	c2 := &Collection{unsupported: ReasonGalaxySource}
	if p2 := c2.GetPath("/collections"); p2 != "" {
		t.Errorf("GetPath()=%q, want empty for unsupported", p2)
	}
}

func TestCollectionRoundTripUnsupportedVerbatim(t *testing.T) {
	input := `- community.general
- name: git+https://github.com/org/ns.coll
  version: ">=3.0.0"
`
	var colls Collections
	if err := yaml.Unmarshal([]byte(input), &colls); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}
	if len(colls) != 2 {
		t.Fatalf("got %d collections, want 2", len(colls))
	}

	out, err := yaml.Marshal(colls)
	if err != nil {
		t.Fatalf("Marshal error: %v", err)
	}
	got := strings.TrimSpace(string(out))
	// Should preserve the unsupported entries verbatim
	if !strings.Contains(got, "community.general") {
		t.Errorf("Marshal lost community.general: %s", got)
	}
	if !strings.Contains(got, ">=3.0.0") {
		t.Errorf("Marshal lost version range: %s", got)
	}
}

func TestCollectionScalarGitURLRoundTrip(t *testing.T) {
	input := `- git+https://github.com/ansible-collections/community.docker
`
	var colls Collections
	if err := yaml.Unmarshal([]byte(input), &colls); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}
	if len(colls) != 1 {
		t.Fatalf("got %d collections, want 1", len(colls))
	}
	if colls[0].Unsupported() != "" {
		t.Fatalf("unsupported=%q, want empty", colls[0].Unsupported())
	}

	// Supported scalar becomes a map on round-trip
	out, err := yaml.Marshal(colls)
	if err != nil {
		t.Fatalf("Marshal error: %v", err)
	}
	got := string(out)
	if !strings.Contains(got, "name:") {
		t.Errorf("Marshal should emit map form, got: %s", got)
	}
}

func TestEntryUnsupported(t *testing.T) {
	e := &Entry{unsupported: "not a git source"}
	if e.Unsupported() != "not a git source" {
		t.Errorf("Unsupported()=%q, want not a git source", e.Unsupported())
	}
	e2 := &Entry{}
	if e2.Unsupported() != "" {
		t.Errorf("Unsupported()=%q, want empty", e2.Unsupported())
	}
}

func TestGenerateManifestUsesMetadataIdentity(t *testing.T) {
	c := &Collection{ns: "community", coll: "library_inventory_filtering", fqcn: "community.library_inventory_filtering", Version: "1.1.5"}
	galaxy := map[string]any{
		"namespace": "community",
		"name":      "library_inventory_filtering_v1",
		"version":   "1.1.5",
		"authors":   []string{"Felix"},
	}
	data, err := c.GenerateManifest(galaxy, nil)
	if err != nil {
		t.Fatalf("GenerateManifest error: %v", err)
	}
	info, err := ParseManifest(data)
	if err != nil {
		t.Fatalf("ParseManifest error: %v", err)
	}
	if info["namespace"] != "community" || info["name"] != "library_inventory_filtering_v1" {
		t.Errorf("manifest identity = %v/%v, want community/library_inventory_filtering_v1", info["namespace"], info["name"])
	}
	if info["version"] != "1.1.5" {
		t.Errorf("manifest version = %v, want 1.1.5", info["version"])
	}
}

func TestGenerateManifestFromCollectionInfoMetadata(t *testing.T) {
	c := &Collection{Version: "2.0.0"}
	meta := map[string]any{"collection_info": map[string]any{
		"namespace": "community",
		"name":      "from_manifest",
		"version":   "1.0.0",
		"authors":   []string{"someone"},
	}}
	data, err := c.GenerateManifest(meta, nil)
	if err != nil {
		t.Fatalf("GenerateManifest error: %v", err)
	}
	info, err := ParseManifest(data)
	if err != nil {
		t.Fatalf("ParseManifest error: %v", err)
	}
	if info["namespace"] != "community" || info["name"] != "from_manifest" || info["version"] != "2.0.0" {
		t.Errorf("manifest identity = %v/%v@%v, want community/from_manifest@2.0.0", info["namespace"], info["name"], info["version"])
	}
	if _, ok := info["authors"]; !ok {
		t.Errorf("manifest lost authors: %v", info)
	}
}

func TestGenerateManifestRecordsSourceMetadata(t *testing.T) {
	c := &Collection{Name: "git+https://github.com/grafana/grafana-ansible-collection.git#/sub", Version: "6.1.0"}
	c.initSupported()
	galaxy := map[string]any{
		"namespace":  "grafana",
		"name":       "grafana",
		"version":    "6.1.0",
		"repository": "https://upstream.example/other",
	}
	data, err := c.GenerateManifest(galaxy, []string{"grafana.grafana"})
	if err != nil {
		t.Fatalf("GenerateManifest error: %v", err)
	}
	doc, err := ParseManifestDocument(data)
	if err != nil {
		t.Fatalf("ParseManifestDocument error: %v", err)
	}
	if got := doc.Info["repository"]; got != "https://github.com/grafana/grafana-ansible-collection.git" {
		t.Errorf("manifest repository = %v, want requirement repo URL", got)
	}
	if !slices.Equal(doc.Agru.Collections, []string{"grafana.grafana"}) {
		t.Errorf("manifest agru collections = %v, want [grafana.grafana]", doc.Agru.Collections)
	}
}

func TestSplitFQCN(t *testing.T) {
	ns, name, ok := SplitFQCN("community.library_inventory_filtering_v1")
	if !ok || ns != "community" || name != "library_inventory_filtering_v1" {
		t.Errorf("SplitFQCN() = %q, %q, %v", ns, name, ok)
	}
	for _, bad := range []string{"community", "community..docker", "../x", "community.docker.extra", "community-docker"} {
		if _, _, ok := SplitFQCN(bad); ok {
			t.Errorf("SplitFQCN(%q) ok = true, want false", bad)
		}
	}
}
