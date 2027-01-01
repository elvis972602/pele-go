package core

import (
	"slices"
	"time"

	"github.com/elvis972602/pele-go/scene"
)

// Text styles passed to TextMeasurer.Width. They can be combined with |.
const (
	StyleBold      = 1
	StyleItalic    = 2
	StyleMono      = 4
	StyleSub       = 8  // rendered at size / 1.2
	StyleSup       = 16 // rendered at size / 1.2
	StyleUnderline = 32
)

// TextMeasurer measures text for layout. Width returns the width in pixels of
// text at the given font size in pixels. style is a combination of the Style
// constants. A TextMeasurer that is used by several goroutines must be safe for
// concurrent use.
type TextMeasurer interface {
	Width(text string, size float64, style int) float64
}

// IconResolver returns the inner SVG markup of an icon with a 24x24 view box,
// or "" if the icon is unknown. The markup is inserted without filtering.
type IconResolver func(name string) string

// MathMarkup is a typeset formula. Width and Height are in pixels.
type MathMarkup struct {
	SVG string
	// HTML is used instead of SVG if IsHTML is true. The page must include the
	// stylesheet of the typesetter.
	HTML   string
	IsHTML bool
	Width  float64
	Height float64
}

// MathResolver typesets a TeX formula at the given font size in pixels. tex does
// not include the $$ delimiters. It returns nil if the formula cannot be
// typeset. The markup is inserted without filtering.
type MathResolver func(tex string, size float64) *MathMarkup

// MonospacePart identifies diagram text that can use the monospace font.
type MonospacePart string

// Values for Options.Monospace.
const (
	MonospaceMembers    MonospacePart = "members"    // class members
	MonospaceAttributes MonospacePart = "attributes" // entity attributes
	MonospaceFiles      MonospacePart = "files"      // names in tree views
	MonospaceMessages   MonospacePart = "messages"   // sequence diagram messages
)

// Options configures parsing and rendering. The zero value uses the defaults.
type Options struct {
	// Registry contains the diagram types that can be detected and parsed. The
	// default is DefaultRegistry. Rendering a Parsed diagram does not use it.
	Registry *Registry

	// Measurer measures labels. The default uses the character widths of Arial.
	Measurer TextMeasurer
	// FontFamily and FontFamilyMono are the CSS font families used unless
	// --pele-font or --pele-font-mono is set. They should match Measurer. The
	// defaults are sans-serif and monospace.
	FontFamily     string
	FontFamilyMono string
	// Monospace selects text that uses the monospace font.
	Monospace []MonospacePart
	// FontSize is the font size in pixels. The default is 16.
	FontSize float64

	// Theme sets the colors of the diagram. The default is to use the CSS variables
	// of the page, which are not available to an SVG that is used as an image.
	Theme *Theme
	// DarkTheme overrides Theme if the preferred color scheme is dark. It requires
	// ThemeStylesheet, and is ignored by ColorValues and in scenes.
	DarkTheme *Theme
	// Colors selects how colors are written. The default is ColorVariables.
	Colors ColorFormat
	// ThemePlacement selects where the variables of a theme are set. The default is
	// ThemeStylesheet if DarkTheme is set, and ThemeAttribute otherwise. It is
	// ignored by ColorValues.
	ThemePlacement ThemePlacement

	// IDPrefix is the prefix of element IDs in the SVG. Set it to a different
	// value for each diagram on a page. The default is "pele".
	IDPrefix string
	// Responsive allows the SVG to shrink to the width of its container. The
	// default is true unless the diagram sets useMaxWidth to false.
	Responsive *bool
	// MaxWidth is the available width in pixels. Diagram types that support it
	// use a narrower layout if necessary. Zero means no limit.
	MaxWidth float64
	// AutoDirection allows a horizontal diagram to be laid out vertically if it
	// is wider than MaxWidth and MaxWidth is less than DirectionBreakpoint. The
	// defaults are true and 640.
	AutoDirection       *bool
	DirectionBreakpoint float64
	// Padding is the space around the diagram in pixels. The default is 8.
	Padding *float64

	// Limit and OutputLimit are the maximum lengths of the source and the SVG in
	// UTF-16 code units. The defaults are 50,000 and 4,000,000.
	Limit       int
	OutputLimit int
	// MaxEdges is the maximum number of edges in a flowchart, swimlane or
	// agentflow diagram. The default is 5,000.
	MaxEdges int

	// LinkSchemes and ImageSchemes are the URL schemes allowed in addition to
	// relative URLs. The defaults are http, https, mailto and tel for links, and
	// http and https for images.
	LinkSchemes  []string
	ImageSchemes []string
	// Links and Images enable links and images. The default is true.
	Links  *bool
	Images *bool
	// LinkRel is the rel attribute of links. The default is "noopener". An empty
	// string omits the attribute.
	LinkRel *string

	// Icons and Math provide icons and formulas. The default is none.
	Icons IconResolver
	Math  MathResolver
	// Config is the base configuration. Settings in the diagram override it.
	Config Config

	// Now is the current time and Location the time zone for gantt charts. The
	// defaults are time.Now and time.Local.
	Now      *time.Time
	Location *time.Location

	// EnhancedLayout tries other node orders to reduce edge crossings in
	// flowcharts, and separates overlapping edge labels. It is not part of
	// upstream Pele.
	EnhancedLayout bool
	// Orthogonal draws flowchart edges as rounded steps unless the diagram
	// specifies a curve. It is not part of upstream Pele.
	Orthogonal bool
}

// HasMonospace reports whether Monospace contains part.
func (o *Options) HasMonospace(part MonospacePart) bool {
	return slices.Contains(o.Monospace, part)
}

// EffectivePadding returns Padding or its default.
func (o *Options) EffectivePadding() float64 {
	if o != nil && o.Padding != nil {
		return *o.Padding
	}
	return 8
}

// EffectiveFontSize returns FontSize or its default.
func (o *Options) EffectiveFontSize() float64 {
	if o != nil && o.FontSize > 0 {
		return o.FontSize
	}
	return 16
}

// EffectiveIDPrefix returns IDPrefix or its default.
func (o *Options) EffectiveIDPrefix() string {
	if o != nil && o.IDPrefix != "" {
		return o.IDPrefix
	}
	return "pele"
}

// EffectiveAutoDirection returns AutoDirection or its default.
func (o *Options) EffectiveAutoDirection() bool {
	return o == nil || o.AutoDirection == nil || *o.AutoDirection
}

// EffectiveNow returns Now or the current time.
func (o *Options) EffectiveNow() time.Time {
	if o != nil && o.Now != nil {
		return *o.Now
	}
	return time.Now()
}

// LinkInfo describes a link in a diagram.
type LinkInfo = scene.LinkInfo
