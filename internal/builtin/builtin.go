// Package builtin creates the core.Diagram values of the built-in diagram types.
package builtin

import (
	"errors"
	"fmt"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/draw"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/types"
)

// DefaultMaxEdges is the default of Options.MaxEdges, as in upstream Pele.
const DefaultMaxEdges = 5000

// Swimlane is set by package flowchart, which implements it.
var Swimlane *core.Diagram

// Spec describes a built-in type with a model of type M. Parse and Render can
// report errors with perr.Throw.
type Spec[M any] struct {
	Type         core.DiagramType
	Section      string
	KeepComments bool
	Math         bool
	Parse        func(in core.ParseInput, origin *srcpos.Origin) (M, error)
	Render       func(model M, config core.Config, rc *types.RenderContext) (core.Rendered, error)
}

// New returns the Diagram for s. Its functions convert thrown errors to returned
// errors and accept input that was not created by package engine.
func New[M any](s Spec[M]) *core.Diagram {
	d := &core.Diagram{Type: s.Type, Section: s.Section, KeepComments: s.KeepComments, Math: s.Math}
	d.Parse = func(in core.ParseInput) (any, error) {
		if !strings.HasSuffix(in.Source, "\n") {
			in.Source += "\n"
		}
		if in.MaxEdges <= 0 {
			in.MaxEdges = DefaultMaxEdges
		}
		in.HasTitle = in.HasTitle || in.Title != ""
		var model M
		err := perr.Recover(func() (err error) {
			model, err = s.Parse(in, types.OriginOf(in))
			return err
		})
		if err != nil {
			return nil, Written(err)
		}
		return model, nil
	}
	d.Render = func(model any, in core.RenderInput) (core.Rendered, error) {
		m, ok := model.(M)
		if !ok {
			return core.Rendered{}, perr.New(fmt.Sprintf("Diagram type %q cannot draw a model of type %T.", s.Type, model), core.ErrSemantic)
		}
		var out core.Rendered
		err := perr.Recover(func() (err error) {
			out, err = s.Render(m, in.Config, context(d, in))
			return err
		})
		if err != nil {
			return core.Rendered{}, Written(err)
		}
		return out, nil
	}
	return d
}

func context(d *core.Diagram, in core.RenderInput) *types.RenderContext {
	state := types.StateOf(in)
	if state == nil {
		// The input was not created by package engine.
		state = &draw.State{}
		if !d.Math {
			in.Options.Math = nil
		}
		if in.Palette == (core.Palette{}) {
			in.Palette = svg.BuildPalette(d.Type, in.Config)
		}
		in = types.WithState(in, state)
	}
	rc := &types.RenderContext{
		WantScene:  state.WantScene,
		Options:    in.Options,
		Responsive: Responsive(d, in.Config, in.Options),
		Palette:    in.Palette,
	}
	if in.Options.Math != nil {
		rc.Math = in.TypesetMath
	}
	if in.Options.Icons != nil {
		rc.Icons = in.Icon
		rc.Options.Icons = in.Icon
	}
	return rc
}

// Responsive returns Options.Responsive, or if it is not set, the useMaxWidth
// setting of the diagram. The default is true.
func Responsive(d *core.Diagram, config core.Config, opts core.Options) bool {
	if opts.Responsive != nil {
		return *opts.Responsive
	}
	section := d.Section
	if section == "" {
		section = string(d.Type)
	}
	fit, set := types.ConfigBool(types.ConfigRecord(config, section), "useMaxWidth")
	return fit || !set
}

// Written restores the original form of encoded entity codes in an error.
func Written(err error) error {
	var pe *core.Error
	if errors.As(err, &pe) {
		pe.Message = entity.WrittenCodes(pe.Message)
		pe.Snippet = entity.WrittenCodes(pe.Snippet)
	}
	return err
}
