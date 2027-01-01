package svg

import (
	"math"
	"strings"
	"sync"

	"github.com/elvis972602/pele-go/internal/csscolor"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

const (
	OnLight = "var(--pele-fg-on-light,#1f1f1f)"
	OnDark  = "var(--pele-fg-on-dark,#fff)"
)

var (
	darkColors = sync.OnceValue(func() map[string]bool {
		names := strings.Split("black blue blueviolet brown crimson darkblue darkcyan darkgreen darkmagenta darkolivegreen darkorchid darkred darkslateblue darkslategray darkviolet dimgray firebrick forestgreen green indigo maroon mediumblue mediumslateblue mediumvioletred midnightblue navy olive purple rebeccapurple royalblue saddlebrown seagreen sienna slateblue steelblue teal", " ")
		m := make(map[string]bool, len(names))
		for _, n := range names {
			m[n] = true
		}
		return m
	})
	lightColors = sync.OnceValue(func() map[string]bool {
		names := strings.Split("aliceblue antiquewhite aqua aquamarine azure beige bisque blanchedalmond burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk cyan darkgoldenrod darkgray darkkhaki darkorange darksalmon darkseagreen darkturquoise deeppink deepskyblue dodgerblue floralwhite fuchsia gainsboro ghostwhite gold goldenrod gray greenyellow honeydew hotpink indianred ivory khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan lightgoldenrodyellow lightgray lightgreen lightpink lightsalmon lightseagreen lightskyblue lightslategray lightsteelblue lightyellow lime limegreen linen magenta mediumaquamarine mediumorchid mediumpurple mediumseagreen mediumspringgreen mediumturquoise mintcream mistyrose moccasin navajowhite oldlace olivedrab orange orangered orchid palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue red rosybrown salmon sandybrown seashell silver skyblue slategray snow springgreen tan thistle tomato turquoise violet wheat white whitesmoke yellow yellowgreen", " ")
		m := make(map[string]bool, len(names))
		for _, n := range names {
			m[n] = true
		}
		return m
	})
)

var (
	reInkFill      = jsstr.Regexp(`[";]fill:([^;"]*)`)
	reInkOpacities = jsstr.Regexp(`[";](?:fill-)?opacity:([^;"]*)`)
)

func linearize(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func luminance(r, g, b float64) float64 {
	return 0.2126*linearize(r) + 0.7152*linearize(g) + 0.0722*linearize(b)
}

var evenLuminance = math.Sqrt(1.05*(luminance(31.0/255.0, 31.0/255.0, 31.0/255.0)+0.05)) - 0.05

// PlainColor reports whether raw is a hex color, CSS named color, transparent, or currentColor.
func PlainColor(raw string) bool {
	value := strings.ToLower(jsstr.Trim(raw))
	name := strings.ReplaceAll(value, "grey", "gray")
	return csscolor.IsHex(value) || darkColors()[name] || lightColors()[name] || value == "transparent" || value == "currentcolor"
}

func parseColorLumAlpha(raw string) (lum, alpha float64, ok bool) {
	value := strings.ToLower(jsstr.Trim(raw))
	name := strings.ReplaceAll(value, "grey", "gray")
	if darkColors()[name] {
		return 0, 1, true
	}
	if lightColors()[name] {
		return 1, 1, true
	}
	r, g, b, alpha, ok := csscolor.Components(value)
	lum = luminance(r, g, b)
	if !ok || math.IsNaN(lum) {
		return 0, 0, false
	}
	return lum, alpha, true
}

func shapeOpacity(shape string) float64 {
	product := 1.0
	for _, m := range reInkOpacities.FindAllStringSubmatch(shape, -1) {
		product *= csscolor.Amount(jsstr.Trim(m[1]), 1)
	}
	return product
}

// Ink chooses contrasting text color for a resolved shape style, or "" if unknown/transparent.
func Ink(shape, textStyle string) string {
	fill := reInkFill.FindStringSubmatch(shape)
	if fill == nil || reInkFill.MatchString(textStyle) {
		return ""
	}
	lum, alpha, ok := parseColorLumAlpha(fill[1])
	if !ok {
		return ""
	}
	if !(alpha*shapeOpacity(shape) >= 0.5) {
		return ""
	}
	if lum > evenLuminance {
		return OnLight
	}
	return OnDark
}

// Paints reports whether shape style paints a visible fill.
func Paints(shape string) bool {
	m := reInkFill.FindStringSubmatch(shape)
	if m == nil {
		return false
	}
	fill := strings.ToLower(jsstr.Trim(m[1]))
	if fill == "" || fill == "none" || fill == "transparent" {
		return false
	}
	scale := shapeOpacity(shape)
	alpha := 1.0
	if _, a, ok := parseColorLumAlpha(fill); ok {
		alpha = a
	}
	if math.IsNaN(scale) {
		scale = 1
	}
	return alpha*scale > 0
}

// InkFill returns ` fill="..."` for contrasting text on style.Shape, falling back to fallback.
func InkFill(style ResolvedStyle, fallback string) string {
	color := Ink(style.Shape, style.Text)
	if color == "" {
		color = fallback
	}
	if color == "" {
		return ""
	}
	return ` fill="` + color + `"`
}
