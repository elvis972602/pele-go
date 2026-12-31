package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/flowchart"
)

func init() { pele.Register(flowchart.Diagram) }
