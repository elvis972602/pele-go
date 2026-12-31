// Package c4 implements C4 diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package c4

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/types"
)

// Diagram is the C4 diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeC4,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		db := newModel()
		if in.Title != "" {
			db.Title = in.Title
			db.HasTitle = true
		}
		parseC4(in.Source, db, origin)
		return db, nil
	},
	Render: func(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
		return renderC4(model, config, rc), nil
	},
}
