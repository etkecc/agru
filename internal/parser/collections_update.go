package parser

import (
	"github.com/etkecc/agru/internal/models"
)

// collectionCheckItems builds version-check items for collection entries.
func (p *Parser) collectionCheckItems(colls models.Collections) []*checkItem {
	items := make([]*checkItem, 0, len(colls))
	for _, col := range colls {
		items = append(items, &checkItem{
			display: col.GetFQCN(),
			src:     col.GetRepoURL(),
			version: col.Version,
			notice:  col.Unsupported(),
			setVer:  func(v string) { col.Version = v },
		})
	}
	return items
}
