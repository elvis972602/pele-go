// Package mindmap implements mindmaps.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package mindmap

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/types"
)

// Diagram is the mindmap diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeMindmap,
	Math: true,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		db := newModel()
		if in.HasTitle {
			db.Title = in.Title
		}
		if err := common.ParseOutline(in.Source, outline{db}, false, origin); err != nil {
			return nil, err
		}
		return db, nil
	},
	Render: func(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
		return renderMindmap(model, config, rc), nil
	},
}
