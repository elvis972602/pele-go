package core

import (
	"fmt"

	"github.com/elvis972602/pele-go/internal/draw"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/scene"
)

// Diagram implements a diagram type.
//
// To modify a built-in type, copy its Diagram, replace Parse or Render, and
// register the copy.
type Diagram struct {
	Type DiagramType
	// Detect reports whether src is a diagram of this type. Front matter,
	// directives, comments and leading white space are removed from src. Detect
	// is required for types that are not built in, and takes precedence over
	// the built-in keywords.
	Detect func(src string) bool
	// Section is the configuration key of this type. The default is Type.
	Section string
	// KeepComments keeps %% comments in ParseInput.Source.
	KeepComments bool
	// Math enables Options.Math for this type.
	Math bool

	// Parse returns the model of a diagram. The model can be of any type.
	Parse func(in ParseInput) (any, error)
	// Render renders a model returned by Parse. It must not modify the model
	// and must be safe for concurrent use.
	Render func(model any, in RenderInput) (Rendered, error)
}

// ParseInput is the input of Diagram.Parse.
type ParseInput struct {
	// Source is the preprocessed source. It ends with a newline. Entity codes
	// such as #35; and #quot; are encoded and can be decoded with
	// DecodeEntities.
	Source string
	// Config is Options.Config merged with the configuration in the diagram. It
	// must not be modified.
	Config Config
	// Title is the title in the front matter, if HasTitle is true.
	Title    string
	HasTitle bool
	// LineOffset is the number of front matter lines removed before Source.
	LineOffset int
	// MaxEdges is Options.MaxEdges. Zero means the default.
	MaxEdges int

	origin *srcpos.Origin
}

// SyntaxError returns an error at a byte offset in Source. The position in the
// error refers to the original source.
func (in ParseInput) SyntaxError(offset int, message string) *Error {
	at := srcpos.Locate(in.origin, in.Source, offset)
	return &Error{
		Message: fmt.Sprintf("Parse error on line %d:\n%s\n%s", at.Line, at.Snippet, message),
		Code:    ErrSyntax,
		Line:    at.Line,
		Column:  at.Column,
		Snippet: at.Snippet,
	}
}

// RenderInput is the input of Diagram.Render. A wrapper can modify Options
// before it calls the Render function of a built-in type.
type RenderInput struct {
	Config Config
	// Options are the options passed by the caller. Measurer and Responsive are
	// always set. Math is nil unless Diagram.Math is true.
	Options Options
	Palette Palette

	state *draw.State
}

// Icon returns the markup of an icon from Options.Icons, or "".
func (in RenderInput) Icon(name string) string {
	if in.Options.Icons == nil {
		return ""
	}
	return in.Options.Icons(entity.DecodeEntities(name))
}

// TypesetMath returns a formula typeset by Options.Math, or nil.
func (in RenderInput) TypesetMath(tex string, size float64) *MathMarkup {
	if in.Options.Math == nil {
		return nil
	}
	return sized(in.Options.Math(tex, size))
}

func sized(m *MathMarkup) *MathMarkup {
	if m != nil && m.Width > 0 && m.Height > 0 {
		return m
	}
	return nil
}

// Palette contains the series colors set by the configuration of the diagram.
type Palette struct {
	// Style contains declarations of --pele-series-1 to --pele-series-8 for the
	// style attribute of the root element. If it is not empty, it starts with a
	// semicolon. It is escaped.
	Style string
	// Inks are the text colors for use on each series color, or "" for the
	// default.
	Inks [8]string
}

// Rendered is the output of Diagram.Render. Width and Height are in pixels.
type Rendered struct {
	SVG    string
	Width  int
	Height int
	Links  []LinkInfo
	// Scene is optional. If it is nil or SVG was modified after rendering,
	// RenderScene decodes SVG instead.
	Scene *scene.Scene
}

// Parsed is a parsed diagram. It can be rendered several times and is safe for
// concurrent use as long as it is not modified.
type Parsed struct {
	Type        DiagramType
	MermaidType MermaidType
	// Model is the value returned by Diagram.Parse. For built-in types it is a
	// pointer to the Model type of the diagram package, such as *pie.Model.
	Model  any
	Config Config

	diagram *Diagram
}

// DecodeEntities decodes HTML entities and the encoded entity codes in
// ParseInput.Source. The result is not escaped.
func DecodeEntities(s string) string { return entity.DecodeEntities(s) }
