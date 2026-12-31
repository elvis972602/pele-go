package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/mindmap"
)

func init() { pele.Register(mindmap.Diagram) }
