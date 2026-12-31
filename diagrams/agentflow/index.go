// Package agentflow implements agentflow diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package agentflow

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/types"
)

// Diagram is the agentflow diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type:         core.TypeAgentflow,
	KeepComments: true,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		flow := types.ConfigRecord(in.Config, "flowchart")
		inheritDir, _ := types.ConfigBool(flow, "inheritDir")
		dir, _ := types.ConfigString(in.Config, "direction")
		db := newModel(modelOptions{
			InheritDir: inheritDir,
			Direction:  dir,
			LineOffset: in.LineOffset,
			Source:     in.Source,
			Origin:     origin,
			MaxEdges:   in.MaxEdges,
		})
		if in.Title != "" {
			db.Title = in.Title
			db.HasTitle = true
		}
		parseAgentflow(in.Source, db, origin)
		agentGraph(db, in.Config)
		return db, nil
	},
	Render: func(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
		return renderAgentflow(model, config, rc), nil
	},
}
