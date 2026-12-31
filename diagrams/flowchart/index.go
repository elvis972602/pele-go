// Package flowchart implements flowcharts.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package flowchart

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/types"
)

// Diagram is the flowchart diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type:  core.TypeFlowchart,
	Math:  true,
	Parse: parse,
	Render: func(db *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
		return renderFlowchart(db, config, rc, nil), nil
	},
}

func parse(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
	flow := types.ConfigRecord(in.Config, "flowchart")
	inheritDir, _ := types.ConfigBool(flow, "inheritDir")
	db := newModel(modelOptions{InheritDir: inheritDir, MaxEdges: in.MaxEdges})
	db.Title = in.Title
	parseFlowchart(in.Source, db, origin)
	return db, nil
}
