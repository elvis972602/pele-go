// Package git implements git graphs.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package git

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/types"
)

// Diagram is the gitGraph diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeGitGraph,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		ast, err := parseGit(in.Source, origin)
		if err != nil {
			return nil, err
		}
		return buildGit(ast, in.Config, in.Title, in.HasTitle)
	},
	Render: func(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
		return renderGit(model, config, rc), nil
	},
}
