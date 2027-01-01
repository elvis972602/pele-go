// Package all registers all built-in diagram types in the default registry.
// Import it for its side effects:
//
//	import _ "github.com/elvis972602/pele-go/all"
package all

import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams"
)

func init() { pele.Register(diagrams.All()...) }
