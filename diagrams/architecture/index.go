// Package architecture implements architecture diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package architecture

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/types"
)

// Diagram is the architecture diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeArchitecture,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		db := newModel(origin)
		if in.Title != "" {
			db.Title = in.Title
			db.HasTitle = true
		}
		populate(parseArchitecture(in.Source, origin), db)
		return db, nil
	},
	Render: func(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
		return renderArchitecture(model, config, rc), nil
	},
}
