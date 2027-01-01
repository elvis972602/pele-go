// Package link provides access to unexported fields of types in package core.
// Package core sets the functions during initialization.
package link

import (
	"github.com/elvis972602/pele-go/internal/draw"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

var (
	// Origin returns the field of a *core.ParseInput.
	Origin func(in any) **srcpos.Origin
	// State returns the field of a *core.RenderInput.
	State func(in any) **draw.State
	// Diagram returns the field of a *core.Parsed, a **core.Diagram.
	Diagram func(parsed any) any
	// Lookup returns the *core.Diagram that a *core.Registry has for a type, and
	// a []*core.Diagram with the registered diagrams that have a Detect function.
	Lookup func(registry any, typ string) (diagram, extensions any)
)
