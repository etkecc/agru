package models

import "testing"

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
