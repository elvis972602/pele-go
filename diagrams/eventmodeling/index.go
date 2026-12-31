// Package eventmodeling implements event models.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package eventmodeling

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// Diagram is the eventmodeling diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type:         core.TypeEventmodeling,
	KeepComments: true,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		ast, err := parseEventModel(in.Source, origin)
		if err != nil {
			return nil, err
		}
		return buildEventModel(ast, in.Title)
	},
	Render: renderEventModel,
}
