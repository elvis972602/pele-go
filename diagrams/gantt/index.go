// Package gantt implements gantt charts.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package gantt

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/types"
)

// Diagram is the gantt diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeGantt,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		db := newModel()
		if in.HasTitle {
			db.Title = in.Title
		}
		if sec := types.ConfigRecord(in.Config, "gantt"); sec != nil {
			if mode, ok := types.ConfigString(sec, "displayMode"); ok {
				db.DisplayMode = mode
			}
		}
		if err := parseGantt(in.Source, db, origin); err != nil {
			return nil, err
		}
		return db, nil
	},
	Render: renderGantt,
}
