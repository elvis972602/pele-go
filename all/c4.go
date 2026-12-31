package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/c4"
)

func init() { pele.Register(c4.Diagram) }
