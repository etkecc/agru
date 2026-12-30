package models

import "testing"

func TestCollectionParseManifest(t *testing.T) {
	data := []byte(`{"collection_info": {"namespace": "community", "name": "docker", ` +
		`"version": "3.13.0"}, "format": "1.0.0"}`)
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
