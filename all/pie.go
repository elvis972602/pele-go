package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/pie"
)

func init() { pele.Register(pie.Diagram) }
