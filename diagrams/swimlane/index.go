// Package swimlane implements swimlane diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package swimlane

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/diagrams/flowchart"
	"github.com/elvis972602/pele-go/internal/builtin"
)

// Model is a parsed swimlane diagram. It is the same type as flowchart.Model.
//
// It corresponds to SwimlaneModel in upstream Pele.
type Model = flowchart.Model

// Diagram is the swimlane diagram type.
var Diagram *core.Diagram = builtin.Swimlane
