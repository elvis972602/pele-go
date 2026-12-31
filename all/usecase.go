package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/usecase"
)

func init() { pele.Register(usecase.Diagram) }
