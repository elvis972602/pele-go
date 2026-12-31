package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/ishikawa"
)

func init() { pele.Register(ishikawa.Diagram) }
