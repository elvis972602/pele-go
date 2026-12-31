package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/venn"
)

func init() { pele.Register(venn.Diagram) }
