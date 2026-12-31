// Package state implements state diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package state

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/types"
)

// Diagram is the state diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeState,
	Math: true,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		db := newModel()
		if in.Title != "" {
			db.Title = in.Title
		}
		parseState(in.Source, db, origin)
		return db, nil
	},
	Render: func(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
		return renderState(model, config, rc), nil
	},
}
