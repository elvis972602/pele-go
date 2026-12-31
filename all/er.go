package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/er"
)

func init() { pele.Register(er.Diagram) }
