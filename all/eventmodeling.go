package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/eventmodeling"
)

func init() { pele.Register(eventmodeling.Diagram) }
