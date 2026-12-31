// Package sequence implements sequence diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package sequence

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/types"
)

// Diagram is the sequence diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeSequence,
	Math: true,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		seqCfg := types.ConfigRecord(in.Config, "sequence")
		opts := modelOptions{}
		if b, ok := types.ConfigBool(in.Config, "wrap"); ok {
			opts.Wrap = &b
		}
		if b, ok := types.ConfigBool(seqCfg, "wrap"); ok && b {
			opts.SequenceWrap = true
		}
		db := newModel(opts)
		if in.Title != "" {
			db.setDiagramTitle(in.Title)
		}
		if err := parseSequence(in.Source, db, origin); err != nil {
			return nil, err
		}
		return db, nil
	},
	Render: func(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
		return renderSequence(model, config, rc), nil
	},
}
