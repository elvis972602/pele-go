package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/sankey"
)

func init() { pele.Register(sankey.Diagram) }
