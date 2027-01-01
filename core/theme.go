package core

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Theme contains the colors and other styles of a diagram. Each field sets a CSS
// variable. Empty fields leave the variable unset, so that it has the value from
// the page or its default.
//
// Colors are CSS colors and can refer to variables of the page, such as
// var(--brand), unless Options.Colors is ColorValues. Styles in the source of a
// diagram override the theme. Fonts affect the layout and are set by
// Options.FontFamily.
type Theme struct {
	// Background is the color of the page behind the diagram (--pele-bg). It is
	// used for text on series colors and for gaps around edges. The background of
	// the SVG is transparent.
	Background string
	// Foreground is the color of text (--pele-fg).
	Foreground string
	// ForegroundOnLight and ForegroundOnDark are the colors of text on light and
	// dark fills set by the diagram (--pele-fg-on-light, --pele-fg-on-dark).
	ForegroundOnLight string
	ForegroundOnDark  string
	// Muted is the color of secondary text (--pele-muted).
	Muted string
	// Line is the color of edges and arrowheads (--pele-line).
	Line string
	// Surface is the fill of nodes (--pele-surface).
	Surface string
	// SurfaceAlt is the fill of subgraphs (--pele-surface-alt).
	SurfaceAlt string
	// Border is the color of the borders of nodes and subgraphs (--pele-border).
	Border string
	// Accent is the color of highlights (--pele-accent).
	Accent string
	// Critical is the color of critical tasks and high priorities
	// (--pele-critical).
	Critical string
	// Series contains the colors of charts and categories (--pele-series-1 to
	// --pele-series-8).
	Series [8]string

	// TitleWeight, HeadingWeight and BoldWeight are the CSS font weights of titles,
	// headings and bold text (--pele-title-weight, --pele-heading-weight and
	// --pele-bold-weight).
	TitleWeight   string
	HeadingWeight string
	BoldWeight    string
	// Radius is the corner radius of rounded shapes in pixels (--pele-radius).
	Radius *float64
}

// LightTheme returns a theme with the default values of all fields.
func LightTheme() *Theme {
	radius := 4.0
	return &Theme{
		Background:        "#fff",
		Foreground:        "#1f1f1f",
		ForegroundOnLight: "#1f1f1f",
		ForegroundOnDark:  "#fff",
		Muted:             "#6e6e6e",
		Line:              "#1f1f1f",
		Surface:           "#f3f3f3",
		SurfaceAlt:        "#e6e6e6",
		Border:            "#8a8a8a",
		Accent:            "#5b7bd5",
		Critical:          "#e45756",
		Series: [8]string{
			"#4c78a8", "#f58518", "#54a24b", "#e45756",
			"#72b7b2", "#eeca3b", "#b279a2", "#9d755d",
		},
		TitleWeight:   "bold",
		HeadingWeight: "bold",
		BoldWeight:    "bold",
		Radius:        &radius,
	}
}

// DarkTheme returns a theme for dark pages. Fields that do not differ from the
// defaults are empty.
func DarkTheme() *Theme {
	return &Theme{
		Background: "#0d1117",
		Foreground: "#e6edf3",
		Muted:      "#9198a1",
		Line:       "#9198a1",
		Surface:    "#151b23",
		SurfaceAlt: "#212830",
		Border:     "#3d444d",
		Accent:     "#4493f8",
	}
}

// ColorFormat selects how the elements of an SVG specify their colors.
type ColorFormat string

// Values for Options.Colors.
const (
	// ColorVariables writes references to CSS variables, such as var(--pele-fg).
	// The colors can be changed without rendering the diagram again.
	ColorVariables ColorFormat = "variables"
	// ColorValues writes the values of the variables, for software that does not
	// support CSS variables. The colors in Options.Theme must be color names or
	// hexadecimal, rgb() or hsl() colors.
	ColorValues ColorFormat = "values"
)

// ThemePlacement selects where the variables of a theme are set in an SVG.
type ThemePlacement string

// Values for Options.ThemePlacement.
const (
	// ThemeAttribute sets the variables in the style attribute of the root
	// element.
	ThemeAttribute ThemePlacement = "attribute"
	// ThemeStylesheet sets the variables in a style element. The rules do not
	// affect diagrams with other themes on the same page.
	ThemeStylesheet ThemePlacement = "stylesheet"
)

var (
	themeColor  = regexp.MustCompile(`^[\w \t\r\n#%.,+\-/()]+$`)
	themeWeight = regexp.MustCompile(`^(?:normal|bold|bolder|lighter|\d{1,4})$`)
)

// CSS returns the CSS declarations of t, such as
// "--pele-bg:#fff;--pele-fg:#1f1f1f", for use in the stylesheet of a page. It
// returns an error if a value is invalid.
func (t *Theme) CSS() (string, error) {
	if t == nil {
		return "", nil
	}
	var out []string
	var err error
	set := func(name, field, value string, valid bool) {
		if value == "" {
			return
		}
		if !valid && err == nil {
			err = fmt.Errorf("pele: invalid value %q for Theme.%s", value, field)
		}
		out = append(out, "--pele-"+name+":"+strings.TrimSpace(value))
	}
	color := func(name, field, value string) { set(name, field, value, validColor(value)) }
	weight := func(name, field, value string) { set(name, field, value, themeWeight.MatchString(value)) }

	color("bg", "Background", t.Background)
	color("fg", "Foreground", t.Foreground)
	color("fg-on-light", "ForegroundOnLight", t.ForegroundOnLight)
	color("fg-on-dark", "ForegroundOnDark", t.ForegroundOnDark)
	color("muted", "Muted", t.Muted)
	color("line", "Line", t.Line)
	color("surface", "Surface", t.Surface)
	color("surface-alt", "SurfaceAlt", t.SurfaceAlt)
	color("border", "Border", t.Border)
	color("accent", "Accent", t.Accent)
	color("critical", "Critical", t.Critical)
	for i, c := range t.Series {
		color("series-"+strconv.Itoa(i+1), fmt.Sprintf("Series[%d]", i), c)
	}
	weight("title-weight", "TitleWeight", t.TitleWeight)
	weight("heading-weight", "HeadingWeight", t.HeadingWeight)
	weight("bold-weight", "BoldWeight", t.BoldWeight)
	if t.Radius != nil {
		r := *t.Radius
		set("radius", "Radius", strconv.FormatFloat(r, 'f', -1, 64)+"px", r >= 0 && !math.IsInf(r, 0))
	}
	if err != nil {
		return "", err
	}
	return strings.Join(out, ";"), nil
}

// validColor reports whether s is safe to use in a declaration. It does not check
// that s is a color.
func validColor(s string) bool {
	if !themeColor.MatchString(s) || strings.TrimSpace(s) == "" {
		return false
	}
	depth := 0
	for _, c := range s {
		switch c {
		case '(':
			depth++
		case ')':
			if depth--; depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}
