// Package quadrant implements quadrant charts.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package quadrant

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// Diagram is the quadrantChart diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeQuadrantChart,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		db := newModel()
		if in.HasTitle {
			db.Title = in.Title
		}
		if err := parseQuadrant(in.Source, db, origin); err != nil {
			return nil, err
		}
		return db, nil
	},
	Render: renderQuadrant,
}
