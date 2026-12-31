package sequence

import (
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

const colorKeywordsList = "aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue blueviolet brown burlywood " +
	"cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray " +
	"darkgreen darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen " +
	"darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey dodgerblue " +
	"firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green greenyellow grey honeydew " +
	"hotpink indianred indigo ivory khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan " +
	"lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen lightskyblue lightslategray " +
	"lightslategrey lightsteelblue lightyellow lime limegreen linen magenta maroon mediumaquamarine mediumblue " +
	"mediumorchid mediumpurple mediumseagreen mediumslateblue mediumspringgreen mediumturquoise mediumvioletred " +
	"midnightblue mintcream mistyrose moccasin navajowhite navy oldlace olive olivedrab orange orangered orchid " +
	"palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue purple " +
	"rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue " +
	"slateblue slategray slategrey snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white " +
	"whitesmoke yellow yellowgreen transparent currentcolor inherit initial unset revert " +
	"accentcolor accentcolortext activetext buttonborder buttonface buttontext canvas canvastext field fieldtext " +
	"graytext highlight highlighttext linktext mark marktext selecteditem selecteditemtext visitedtext " +
	"activeborder activecaption appworkspace background buttonhighlight buttonshadow captiontext inactiveborder " +
	"inactivecaption inactivecaptiontext infobackground infotext menu menutext scrollbar threeddarkshadow threedface " +
	"threedhighlight threedlightshadow threedshadow window windowframe windowtext"

var (
	colorKeywords map[string]bool
	reColorTerm   = jsstr.Regexp(`(?i)^[+-]?(?:\d+(?:\.\d+)?|\.\d+)(?:e[+-]?\d+)?(%|deg|grad|rad|turn)?$`)
	reSpaces      = jsstr.Regexp(`\s+`)
)

const (
	ckBad = iota
	ckNumber
	ckPercent
	ckAngle
	ckNone
)

func termKind(term string) int {
	if strings.ToLower(term) == "none" {
		return ckNone
	}
	m := reColorTerm.FindStringSubmatch(term)
	if m == nil {
		return ckBad
	}
	if m[1] == "" {
		return ckNumber
	}
	if m[1] == "%" {
		return ckPercent
	}
	return ckAngle
}

func isAlphaTerm(term string, modern bool) bool {
	k := termKind(term)
	return k == ckNumber || k == ckPercent || (modern && k == ckNone)
}

func isColorFunction(color string) bool {
	hsl := strings.HasPrefix(color, "hsl")
	open := strings.IndexByte(color, '(')
	if open < 0 {
		return false
	}
	name := color[:open]
	if name != "rgb" && name != "rgba" && name != "hsl" && name != "hsla" {
		return false
	}
	if len(color) > 120 || strings.IndexByte(color, ')') != len(color)-1 {
		return false
	}
	inner := jsstr.Trim(color[open+1 : len(color)-1])
	var parts []string
	hasAlpha := false
	alpha := ""
	legacy := strings.ContainsRune(inner, ',')
	if legacy {
		raw := strings.Split(inner, ",")
		parts = make([]string, len(raw))
		for i, s := range raw {
			parts[i] = jsstr.Trim(s)
		}
		if len(parts) == 4 {
			hasAlpha = true
			alpha = parts[3]
			parts = parts[:3]
		}
	} else {
		slash := strings.Split(inner, "/")
		if len(slash) > 2 {
			return false
		}
		trimmed := jsstr.Trim(slash[0])
		if trimmed == "" {
			parts = nil
		} else {
			parts = reSpaces.Split(trimmed, -1)
		}
		if len(slash) == 2 {
			hasAlpha = true
			alpha = jsstr.Trim(slash[1])
		}
	}
	if len(parts) != 3 || (hasAlpha && !isAlphaTerm(alpha, !legacy)) {
		return false
	}
	kinds := [3]int{termKind(parts[0]), termKind(parts[1]), termKind(parts[2])}
	if legacy {
		if hsl {
			return (kinds[0] == ckNumber || kinds[0] == ckAngle) && kinds[1] == ckPercent && kinds[2] == ckPercent
		}
		return (kinds[0] == ckNumber || kinds[0] == ckPercent) && kinds[1] == kinds[0] && kinds[2] == kinds[0]
	}
	for i := 0; i < 3; i++ {
		k := kinds[i]
		ok := k == ckNumber || k == ckNone || (hsl && i == 0 && k == ckAngle) || (!(hsl && i == 0) && k == ckPercent)
		if !ok {
			return false
		}
	}
	return true
}

func isCSSColor(color string) bool {
	if strings.ContainsRune(color, '(') {
		return isColorFunction(color)
	}
	if colorKeywords == nil {
		words := strings.Split(colorKeywordsList, " ")
		colorKeywords = make(map[string]bool, len(words))
		for _, w := range words {
			colorKeywords[w] = true
		}
	}
	return colorKeywords[strings.ToLower(color)]
}
