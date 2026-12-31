package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/journey"
)

func init() { pele.Register(journey.Diagram) }
