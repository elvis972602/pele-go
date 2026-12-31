package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/agentflow"
)

func init() { pele.Register(agentflow.Diagram) }
