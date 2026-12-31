package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/gantt"
)

func init() { pele.Register(gantt.Diagram) }
