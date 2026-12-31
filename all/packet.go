package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/packet"
)

func init() { pele.Register(packet.Diagram) }
