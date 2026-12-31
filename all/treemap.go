package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/treemap"
)

func init() { pele.Register(treemap.Diagram) }
