package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/kanban"
)

func init() { pele.Register(kanban.Diagram) }
