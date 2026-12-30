package parser

import (
	"fmt"

	"gopkg.in/yaml.v3"

	"github.com/etkecc/agru/internal/models"
)

// parseMapForm decodes map-form requirements.yml into roles, collections and extras.
func (p *Parser) parseMapForm(
	fileb []byte,
	filePath string,
) (models.File, models.Collections, map[string]yaml.Node, error) {
	reqMap := models.FileMap{}
	if err := yaml.Unmarshal(fileb, &reqMap); err != nil {
		return nil, nil, nil, fmt.Errorf("unmarshalling yaml %s: %w", filePath, err)
	}
	colls := reqMap.Collections.Deduplicate()
	colls.Sort()
	return reqMap.Slice(), colls, reqMap.Rest, nil
}
