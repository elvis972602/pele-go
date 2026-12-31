// Package class implements class diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package class

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/types"
)

// Diagram is the class diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeClass,
	Math: true,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		db := newModel()
		if in.Title != "" {
			db.Title = in.Title
			db.HasTitle = true
		}
		parseClassDiagram(in.Source, db, origin)
		return db, nil
	},
	Render: func(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
		return renderClass(model, config, rc), nil
	},
}
