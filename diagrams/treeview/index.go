// Package treeview implements tree views.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package treeview

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/types"
)

// Diagram is the treeView diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeTreeView,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		ast, err := readTreeView(in.Source, origin)
		if err != nil {
			return nil, err
		}
		return buildTreeView(ast, in.Title), nil
	},
	Render: func(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
		return renderTreeView(model, config, rc), nil
	},
}
