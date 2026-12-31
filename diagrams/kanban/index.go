// Package kanban implements kanban boards.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package kanban

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// Diagram is the kanban board diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeKanban,
	Math: true,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		db := newModel()
		db.Title = in.Title
		if err := parseKanban(in.Source, db, origin); err != nil {
			return nil, err
		}
		return db, nil
	},
	Render: renderKanban,
}
