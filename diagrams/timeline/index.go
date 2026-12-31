// Package timeline implements timelines.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package timeline

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// Diagram is the timeline diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeTimeline,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		db := newModel()
		db.Title = in.Title
		parseTimeline(in.Source, db, origin)
		return db, nil
	},
	Render: renderTimeline,
}
