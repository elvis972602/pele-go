package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/railroad"
)

func init() { pele.Register(railroad.Diagram) }
