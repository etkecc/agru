package models

import (
	"errors"

	"github.com/goccy/go-json"
)

// Manifest is a parsed MANIFEST.json document.
type Manifest struct {
	Info map[string]any `json:"collection_info"`
	Agru ManifestAgru   `json:"agru"`
}

// ManifestAgru holds agru-specific install metadata stored in MANIFEST.json.
type ManifestAgru struct {
	Collections []string `json:"collections"`
}

// ParseManifestDocument parses MANIFEST.json into its collection_info and agru metadata.
func ParseManifestDocument(data []byte) (*Manifest, error) {
	doc := Manifest{}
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
