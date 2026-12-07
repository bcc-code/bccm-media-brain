package model

import (
	"github.com/bcc-media/mediabrain/internal/asset"
	"github.com/bcc-media/mediabrain/internal/db/sqlc"
)

// AssetConnection is written by hand, not generated, so that it carries the filter its page
// was read with: totalCount counts with that filter, and only when a query selects it.
type AssetConnection struct {
	Nodes    []*sqlc.Asset `json:"nodes"`
	PageInfo *PageInfo     `json:"pageInfo"`
	Filter   asset.Filter  `json:"-"`
}
