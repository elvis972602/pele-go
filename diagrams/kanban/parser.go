package kanban

import (
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

func parseKanban(src string, db *Model, origin *srcpos.Origin) error {
	return common.ParseOutline(src, outline{db}, true, origin)
}
