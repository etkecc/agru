package parser

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/etkecc/agru/internal/models"
)

// CheckProgress represents a version check result for a single role or collection.
type CheckProgress struct {
	Name   string
	OldVer string
	NewVer string // empty = up to date; non-empty = newer version found
	Notice string // unsupported-entry reason, empty when supported
	Err    error
}

// UpdateFile updates requirements.yml with the latest versions; closes the progress channel (if non-nil) when done.
func (p *Parser) UpdateFile(
	entries models.File,
	colls models.Collections,
	extras map[string]yaml.Node,
	mapForm bool,
	requirementsPath string,
	progress chan<- *CheckProgress,
) error {
	items := make([]*checkItem, 0, len(entries)+len(colls))
	items = append(items, p.roleCheckItems(entries)...)
	items = append(items, p.collectionCheckItems(colls)...)

	_, errs := p.checkItems(items, progress)
	if len(errs) > 0 {
		errStrs := make([]string, 0, len(errs))
		for _, err := range errs {
			errStrs = append(errStrs, err.Error())
		}
		return fmt.Errorf("errors occurred during updating:\n%s", strings.Join(errStrs, "\n"))
	}

	data := any(entries)
	if mapForm || len(colls) > 0 || len(extras) > 0 {
		data = &models.FileMap{Roles: entries, Collections: colls, Rest: extras}
	}
	outb, err := p.marshal(data)
	if err != nil {
		return fmt.Errorf("marshaling yaml: %w", err)
	}
	outb = append([]byte("---\n\n"), outb...) // preserve the separator to make yaml lint happy
	if err := os.WriteFile(requirementsPath, outb, 0o600); err != nil {
		return fmt.Errorf("writing file %s: %w", requirementsPath, err)
	}
	return nil
}

// roleCheckItems builds version-check items for role entries.
func (p *Parser) roleCheckItems(entries models.File) []*checkItem {
	items := make([]*checkItem, 0, len(entries))
	for _, entry := range entries {
		if entry.Include != "" {
			continue
		}
		items = append(items, &checkItem{
			display: entry.GetName(),
			src:     entry.Src,
			version: entry.Version,
			notice:  entry.Unsupported(),
			setVer:  func(v string) { entry.Version = v },
		})
	}
	return items
}

// marshal yaml with proper indentation
func (p *Parser) marshal(v any) ([]byte, error) {
	buf := bytes.Buffer{}
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	enc.Close()
	return buf.Bytes(), nil
}
