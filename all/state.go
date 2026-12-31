package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/state"
)

func init() { pele.Register(state.Diagram) }
