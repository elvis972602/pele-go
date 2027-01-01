// Package pele renders Mermaid diagrams to SVG, or to a scene of vector
// primitives. It is an unofficial port of Pele
// (https://github.com/obsidianmd/pele).
//
// # Diagram types
//
// Diagram types must be registered before use. Importing package all registers
// all of them:
//
//	import _ "github.com/elvis972602/pele-go/all"
//
// To include only some types, register them individually:
//
//	pele.Register(flowchart.Diagram, pie.Diagram)
//
// Register adds types to DefaultRegistry, which the whole program shares. To use
// a separate set of types, create a Registry and pass it in Options:
//
//	registry := pele.NewRegistry(diagrams.All()...)
//	result, err := pele.Render(src, pele.Options{Registry: registry})
//
// # Models
//
// Parse returns a Parsed diagram, which can be rendered several times. The type
// of Parsed.Model is a pointer to the Model type of the diagram package, such as
// *pie.Model. The package name is the DiagramType in lower case, except for:
//
//	TypeGitGraph       git
//	TypeQuadrantChart  quadrant
//
// The model of a swimlane diagram is a *flowchart.Model.
//
// # Custom diagram types
//
// To modify a built-in type, copy its Diagram, replace Parse or Render, and
// register the copy. The replacement can call the original function.
//
// To add a type, register a Diagram with a Detect function. Detect functions
// are called in the order of registration, before the built-in keywords are
// matched. Render only needs to return SVG.
package pele

import (
	"slices"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/engine"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/scene"
)

// UpstreamVersion is the version of Pele that this package is a port of.
const UpstreamVersion = "1.13.0"

// Aliases for the types of package core.
type (
	// Options configures parsing and rendering.
	Options = core.Options
	// Config is a Mermaid configuration.
	Config = core.Config
	// Parsed is a parsed diagram.
	Parsed = core.Parsed
	// LinkInfo describes a link in a diagram.
	LinkInfo = core.LinkInfo
	// DiagramType identifies a diagram type.
	DiagramType = core.DiagramType
	// MermaidType is the name that Mermaid uses for a diagram type.
	MermaidType = core.MermaidType
	// Error describes a problem with the source of a diagram.
	Error = core.Error
	// ErrorCode classifies an Error.
	ErrorCode = core.ErrorCode
	// TextMeasurer measures text for layout.
	TextMeasurer = core.TextMeasurer
	// MonospacePart identifies diagram text that can use the monospace font.
	MonospacePart = core.MonospacePart
	// IconResolver returns the markup of an icon.
	IconResolver = core.IconResolver
	// MathResolver typesets a TeX formula.
	MathResolver = core.MathResolver
	// MathMarkup is a typeset formula.
	MathMarkup = core.MathMarkup
	// Registry is a set of diagram types.
	Registry = core.Registry
	// Theme contains the colors and other styles of a diagram.
	Theme = core.Theme
	// ColorFormat selects how the elements of an SVG specify their colors.
	ColorFormat = core.ColorFormat
	// ThemePlacement selects where the variables of a theme are set in an SVG.
	ThemePlacement = core.ThemePlacement
	// Diagram implements a diagram type.
	Diagram = core.Diagram
	// ParseInput is the input of Diagram.Parse.
	ParseInput = core.ParseInput
	// RenderInput is the input of Diagram.Render.
	RenderInput = core.RenderInput
	// Rendered is the output of Diagram.Render.
	Rendered = core.Rendered
	// Palette contains the series colors of a diagram.
	Palette = core.Palette
)

// Error codes.
const (
	ErrUnsupportedDiagram = core.ErrUnsupportedDiagram
	ErrSyntax             = core.ErrSyntax
	ErrSemantic           = core.ErrSemantic
	ErrLimit              = core.ErrLimit
)

// Text styles passed to TextMeasurer.Width. They can be combined with |.
const (
	StyleBold      = core.StyleBold
	StyleItalic    = core.StyleItalic
	StyleMono      = core.StyleMono
	StyleSub       = core.StyleSub // rendered at size / 1.2
	StyleSup       = core.StyleSup // rendered at size / 1.2
	StyleUnderline = core.StyleUnderline
)

// Values for Options.Monospace.
const (
	MonospaceMembers    = core.MonospaceMembers    // class members
	MonospaceAttributes = core.MonospaceAttributes // entity attributes
	MonospaceFiles      = core.MonospaceFiles      // names in tree views
	MonospaceMessages   = core.MonospaceMessages   // sequence diagram messages
)

// Values for Options.Colors.
const (
	ColorVariables = core.ColorVariables // references to CSS variables
	ColorValues    = core.ColorValues    // literal values
)

// Values for Options.ThemePlacement.
const (
	ThemeAttribute  = core.ThemeAttribute  // style attribute of the root element
	ThemeStylesheet = core.ThemeStylesheet // style element in the SVG
)

// Built-in diagram types.
const (
	TypeFlowchart     = core.TypeFlowchart
	TypeSequence      = core.TypeSequence
	TypeClass         = core.TypeClass
	TypeState         = core.TypeState
	TypeER            = core.TypeER
	TypePie           = core.TypePie
	TypeGantt         = core.TypeGantt
	TypeGitGraph      = core.TypeGitGraph
	TypeMindmap       = core.TypeMindmap
	TypeTimeline      = core.TypeTimeline
	TypeJourney       = core.TypeJourney
	TypeXYChart       = core.TypeXYChart
	TypeQuadrantChart = core.TypeQuadrantChart
	TypeRequirement   = core.TypeRequirement
	TypeC4            = core.TypeC4
	TypeSankey        = core.TypeSankey
	TypeBlock         = core.TypeBlock
	TypePacket        = core.TypePacket
	TypeKanban        = core.TypeKanban
	TypeArchitecture  = core.TypeArchitecture
	TypeRadar         = core.TypeRadar
	TypeTreemap       = core.TypeTreemap
	TypeInfo          = core.TypeInfo
	TypeAgentflow     = core.TypeAgentflow
	TypeUsecase       = core.TypeUsecase
	TypeRailroad      = core.TypeRailroad
	TypeTreeView      = core.TypeTreeView
	TypeVenn          = core.TypeVenn
	TypeCynefin       = core.TypeCynefin
	TypeWardley       = core.TypeWardley
	TypeSwimlane      = core.TypeSwimlane
	TypeIshikawa      = core.TypeIshikawa
	TypeEventmodeling = core.TypeEventmodeling
)

// Result is a rendered diagram. Width and Height are in pixels.
type Result struct {
	Type        DiagramType
	MermaidType MermaidType
	SVG         string
	Width       int
	Height      int
	Links       []LinkInfo
}

// Scene decodes the SVG into a scene. If the SVG is not needed, RenderScene is
// faster.
func (r Result) Scene() (*scene.Scene, error) {
	return scene.BuildFromSVG(r.SVG, scene.Meta{
		Type:        string(r.Type),
		MermaidType: string(r.MermaidType),
		Width:       r.Width,
		Height:      r.Height,
		Links:       slices.Clone(r.Links),
	})
}

// MetricsMeasurer is the default TextMeasurer. It uses the character widths of
// Arial and does not depend on installed fonts.
var MetricsMeasurer TextMeasurer = text.MetricsMeasurer

// LightTheme returns a theme with the default values of all fields.
func LightTheme() *Theme { return core.LightTheme() }

// DarkTheme returns a theme for dark pages. Fields that do not differ from the
// defaults are empty.
func DarkTheme() *Theme { return core.DarkTheme() }

// NewConfig returns an empty Config.
func NewConfig() Config { return core.NewConfig() }

// DecodeEntities decodes HTML entities and the encoded entity codes in
// ParseInput.Source. The result is not escaped.
func DecodeEntities(s string) string { return core.DecodeEntities(s) }

// NewRegistry returns a registry that contains the given diagram types. It
// panics in the same cases as Register.
func NewRegistry(list ...*Diagram) *Registry { return core.NewRegistry(list...) }

// DefaultRegistry returns the registry that is used if Options.Registry is not
// set.
func DefaultRegistry() *Registry { return core.DefaultRegistry() }

// Register adds diagram types to DefaultRegistry. It replaces types that are
// already registered. Later changes to a Diagram do not affect the registered
// type.
//
// Register panics if Type, Parse or Render is not set, or if Detect is not set
// for a type that is not built in.
func Register(list ...*Diagram) { core.DefaultRegistry().Register(list...) }

// Registered reports whether a diagram type is registered in DefaultRegistry.
func Registered(t DiagramType) bool { return core.DefaultRegistry().Registered(t) }

// DetectType returns the diagram type of src, or "" if it is not recognized. It
// uses the Registry option.
func DetectType(src string, opts ...Options) DiagramType {
	return engine.DetectType(src, first(opts))
}

// Supports reports whether the diagram type of src is recognized and registered.
// It uses the Registry option.
func Supports(src string, opts ...Options) bool {
	return engine.Supports(src, first(opts))
}

func first(opts []Options) Options {
	if len(opts) > 0 {
		return opts[0]
	}
	return Options{}
}

// Parse parses a diagram, which can then be rendered several times. It uses the
// Registry, Limit, MaxEdges and Config options.
func Parse(src string, opts ...Options) (*Parsed, error) {
	return engine.Parse(src, first(opts))
}

// Render renders a diagram to SVG. Errors in the source are of type *Error.
func Render(src string, opts ...Options) (Result, error) {
	r, err := engine.Render(src, first(opts))
	if err != nil {
		return Result{}, err
	}
	return Result{
		Type:        r.Type,
		MermaidType: r.MermaidType,
		SVG:         r.SVG,
		Width:       r.Width,
		Height:      r.Height,
		Links:       r.Links,
	}, nil
}

// RenderParsed renders a parsed diagram to SVG.
func RenderParsed(parsed *Parsed, opts ...Options) (Result, error) {
	r, err := engine.RenderModel(parsed, first(opts))
	if err != nil {
		return Result{}, err
	}
	return Result{
		Type:        r.Type,
		MermaidType: r.MermaidType,
		SVG:         r.SVG,
		Width:       r.Width,
		Height:      r.Height,
		Links:       r.Links,
	}, nil
}

// RenderScene renders a diagram to a scene.
func RenderScene(src string, opts ...Options) (*scene.Scene, error) {
	parsed, err := Parse(src, opts...)
	if err != nil {
		return nil, err
	}
	return RenderParsedScene(parsed, opts...)
}

// RenderParsedScene renders a parsed diagram to a scene. If Options.Theme is set,
// the colors in the scene are written as with ColorValues.
func RenderParsedScene(parsed *Parsed, opts ...Options) (*scene.Scene, error) {
	r, err := engine.RenderDrawing(parsed, first(opts))
	if err != nil || r.Scene != nil {
		return r.Scene, err
	}
	// Icons, formulas and custom diagram types can provide only SVG.
	return scene.BuildFromSVG(r.SVG, scene.Meta{Type: string(r.Type), MermaidType: string(r.MermaidType), Width: r.Width, Height: r.Height, Links: slices.Clone(r.Links)})
}
