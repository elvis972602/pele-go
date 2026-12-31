package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/swimlane"
)

func init() { pele.Register(swimlane.Diagram) }
