package core

import (
	"github.com/elvis972602/pele-go/internal/draw"
	"github.com/elvis972602/pele-go/internal/link"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// Other packages in this module access the unexported fields through link.
func init() {
	link.Origin = func(in any) **srcpos.Origin { return &in.(*ParseInput).origin }
	link.State = func(in any) **draw.State { return &in.(*RenderInput).state }
	link.Diagram = func(parsed any) any { return &parsed.(*Parsed).diagram }
	link.Lookup = func(registry any, typ string) (any, any) {
		return registry.(*Registry).lookup(DiagramType(typ))
	}
}
