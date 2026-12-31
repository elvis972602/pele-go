package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/wardley"
)

func init() { pele.Register(wardley.Diagram) }
