package svg

import (
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/elvis972602/pele-go/internal/jsmath"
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
	reHexColor     = jsstr.Regexp(`(?i)^#(?:[\da-f]{3,4}|[\da-f]{6}|[\da-f]{8})$`)
	reColorFunc    = jsstr.Regexp(`(?i)^(rgba?|hsla?)\(([^()]*)\)$`)
	reColorNumber  = jsstr.Regexp(`(?i)^[+-]?(?:\d+(?:\.\d+)?|\.\d+)(?:e[+-]?\d+)?(%|deg|grad|rad|turn)?$`)
	reCommaSplit   = jsstr.Regexp(`\s*,\s*`)
	reSpaceSplit   = jsstr.Regexp(`\s+`)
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

func colorAmount(raw string, full float64) float64 {
	m := reColorNumber.FindStringSubmatch(raw)
	if m == nil || (m[1] != "" && m[1] != "%") {
		return math.NaN()
	}
	denom := full
	if m[1] == "%" {
		denom = 100
	}
	return jsmath.Clamp(jsstr.ParseFloat(raw)/denom, 0, 1)
}

func colorHue(raw string) float64 {
	m := reColorNumber.FindStringSubmatch(raw)
	if m == nil || m[1] == "%" {
		return math.NaN()
	}
	n := jsstr.ParseFloat(raw)
	switch strings.ToLower(m[1]) {
	case "turn":
		return n * 360
	case "rad":
		return (n * 180) / math.Pi
	case "grad":
		return n * 0.9
	default:
		return n
	}
}

func colorArgs(body string, hsl bool) []string {
	legacy := strings.ContainsRune(body, ',')
	var mainPart, alpha string
	hasAlpha := false
	if legacy {
		mainPart = body
	} else {
		parts := strings.Split(body, "/")
		if len(parts) > 2 {
			return nil
		}
		mainPart = parts[0]
		if len(parts) == 2 {
			alpha = parts[1]
			hasAlpha = true
		}
	}
	trimmed := jsstr.Trim(mainPart)
	var list []string
	if legacy {
		list = reCommaSplit.Split(trimmed, -1)
		if len(list) < 3 || len(list) > 4 {
			return nil
		}
	} else {
		list = reSpaceSplit.Split(trimmed, -1)
		if len(list) != 3 {
			return nil
		}
	}
	if hasAlpha {
		list = append(list, jsstr.Trim(alpha))
	}
	if !legacy {
		for i, c := range list {
			if c == "none" {
				list[i] = "0"
			}
		}
		return list
	}
	start := 0
	if hsl {
		start = 1
	}
	percent := 0
	for i := start; i < 3; i++ {
		if strings.HasSuffix(list[i], "%") {
			percent++
		}
	}
	expected := 3
	if hsl {
		expected = 2
	}
	if percent == expected || (!hsl && percent == 0) {
		return list
	}
	return nil
}

// PlainColor reports whether raw is a hex color, CSS named color, transparent, or currentColor.
func PlainColor(raw string) bool {
	value := strings.ToLower(jsstr.Trim(raw))
	name := strings.ReplaceAll(value, "grey", "gray")
	return reHexColor.MatchString(value) || darkColors()[name] || lightColors()[name] || value == "transparent" || value == "currentcolor"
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
	r, g, b, alpha, ok := parseComponents(value)
	lum = luminance(r, g, b)
	if !ok || math.IsNaN(lum) {
		return 0, 0, false
	}
	return lum, alpha, true
}

// ParseColor returns the components of a hexadecimal, rgb() or hsl() color, from 0
// to 1. It does not support color names.
func ParseColor(raw string) (r, g, b, alpha float64, ok bool) {
	return parseComponents(strings.ToLower(jsstr.Trim(raw)))
}

func parseComponents(value string) (r, g, b, alpha float64, ok bool) {
	if reHexColor.MatchString(value) {
		digits := value[1:]
		if len(digits) < 6 {
			var expanded strings.Builder
			for i := 0; i < len(digits); i++ {
				expanded.WriteByte(digits[i])
				expanded.WriteByte(digits[i])
			}
			digits = expanded.String()
		}
		hexCh := func(i int) float64 {
			v, _ := strconv.ParseUint(digits[2*i:2*i+2], 16, 8)
			return float64(v) / 255.0
		}
		a := 1.0
		if len(digits) == 8 {
			a = hexCh(3)
		}
		return hexCh(0), hexCh(1), hexCh(2), a, true
	}
	fn := reColorFunc.FindStringSubmatch(value)
	if fn == nil {
		return 0, 0, 0, 0, false
	}
	hsl := strings.HasPrefix(fn[1], "hsl")
	list := colorArgs(fn[2], hsl)
	if list == nil {
		return 0, 0, 0, 0, false
	}
	a := 1.0
	if len(list) == 4 {
		a = colorAmount(list[3], 1)
	}
	if !hsl {
		r = colorAmount(list[0], 255)
		g = colorAmount(list[1], 255)
		b = colorAmount(list[2], 255)
	} else {
		h := math.Mod(math.Mod(colorHue(list[0]), 360)+360, 360) / 30
		s := colorAmount(list[1], 100)
		l := colorAmount(list[2], 100)
		amp := s * math.Min(l, 1-l)
		ch := func(k float64) float64 {
			t := math.Mod(k+h, 12)
			return l - amp*math.Max(-1, math.Min(t-3, math.Min(9-t, 1)))
		}
		r, g, b = ch(0), ch(8), ch(4)
	}
	return r, g, b, a, !math.IsNaN(r + g + b + a)
}

func shapeOpacity(shape string) float64 {
	product := 1.0
	for _, m := range reInkOpacities.FindAllStringSubmatch(shape, -1) {
		product *= colorAmount(jsstr.Trim(m[1]), 1)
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
