package parser

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/etkecc/agru/internal/models"
	"github.com/etkecc/agru/internal/runner"
)

const maxIncludeDepth = 2

// Parser parses and updates Ansible Galaxy requirements.yml files.
type Parser struct {
	runner runner.Runner
}

// New creates a new Parser with the given runner
func New(r runner.Runner) *Parser {
	return &Parser{runner: r}
}

//nolint:gocritic // 6 results by design, matches 4 parsed concerns
func (p *Parser) ParseFile(
	filePath string,
) (main, additional models.File, colls models.Collections, extras map[string]yaml.Node, mapForm bool, err error) {
	return p.parseFile(filePath, 0)
}

//nolint:gocritic // 6 results by design
func (p *Parser) parseFile(
	filePath string,
	depth int,
) (main, additional models.File, colls models.Collections, extras map[string]yaml.Node, mapForm bool, err error) {
	fileb, err := os.ReadFile(filePath)
	if err != nil {
		return nil, nil, nil, nil, false, fmt.Errorf("reading file %s: %w", filePath, err)
	}
	req := models.File{}
	if err := yaml.Unmarshal(fileb, &req); err != nil {
		parsedReq, parsedColls, parsedExtras, parseErr := p.parseMapForm(fileb, filePath)
		if parseErr != nil {
			return nil, nil, nil, nil, false, parseErr
		}
		req = parsedReq
		colls = parsedColls
		extras = parsedExtras
		mapForm = true
	}
	req = req.Deduplicate()
	req.Sort()

	// Flag unsupported role entries for both list and map forms
	for _, entry := range req {
		if entry.Include != "" {
			continue
		}
		if entry.Src != "" && !models.IsGitURL(entry.Src) {
			entry.SetUnsupported("not a git source")
		}
	}

	additional, err = p.parseAdditionalFile(req, depth)
	if err != nil {
		return nil, nil, nil, nil, false, fmt.Errorf("parsing additional file: %w", err)
	}

	return req, additional, colls, extras, mapForm, nil
}

// parseAdditionalFile parses additional requirements.yml files referenced via include
func (p *Parser) parseAdditionalFile(req models.File, depth int) (models.File, error) {
	additional := make([]*models.Entry, 0)
	for _, entry := range req {
		if entry.Include == "" {
			continue
		}
		if depth+1 > maxIncludeDepth {
			return nil, fmt.Errorf("include depth exceeded (max %d levels)", maxIncludeDepth)
		}
		additionalLvl1, additionalLvl2, _, _, _, err := p.parseFile(entry.Include, depth+1)
		if err != nil {
			return nil, err
		}
		additional = append(additional, additionalLvl1...)
		additional = append(additional, additionalLvl2...)
	}

	return additional, nil
}

// MergeFiles merges all requirements.yml entries into one deduplicated slice.
func (p *Parser) MergeFiles(mainReq models.File, additionalReqs ...models.File) models.File {
	uniq := make(map[string]*models.Entry, 0)
	for _, entry := range mainReq {
		uniq[entry.GetName()] = entry
	}
	additionalEntries := make(models.File, 0, len(additionalReqs))
	for _, additionalReq := range additionalReqs {
		additionalEntries = append(additionalEntries, additionalReq...)
	}

	for _, entry := range additionalEntries {
		if _, ok := uniq[entry.GetName()]; !ok {
			uniq[entry.GetName()] = entry
		}
	}

	entries := make(models.File, 0, len(uniq))
	for _, entry := range uniq {
		entries = append(entries, entry)
	}
	entries.Sort()

	return entries
}
