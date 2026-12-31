package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/cynefin"
)

func init() { pele.Register(cynefin.Diagram) }
