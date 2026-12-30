package models

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestCollectionBareScalarGitURLSupported(t *testing.T) {
	content := "- git+https://github.com/ansible-collections/community.docker\n"
	colls := Collections{}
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
	colls := Collections{}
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
			colls := Collections{}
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

func TestCollectionRoundTripUnsupportedVerbatim(t *testing.T) {
	input := `- community.general
- name: git+https://github.com/org/ns.coll
  version: ">=3.0.0"
`
	colls := Collections{}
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
	colls := Collections{}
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
