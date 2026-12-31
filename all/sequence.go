package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/sequence"
)

func init() { pele.Register(sequence.Diagram) }
