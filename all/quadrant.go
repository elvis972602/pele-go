package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/quadrant"
)

func init() { pele.Register(quadrant.Diagram) }
