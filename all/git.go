package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/git"
)

func init() { pele.Register(git.Diagram) }
