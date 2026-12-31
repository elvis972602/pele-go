package svg

import (
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/types"
)

type paletteSpec struct {
	prefix string
	first  int
	repeat bool
}

var paletteSpecs = map[core.DiagramType]paletteSpec{
	core.TypePie:      {prefix: "pie", first: 1},
	core.TypeGitGraph: {prefix: "git", first: 0},
	core.TypeTimeline: {prefix: "cScale", first: 0},
	core.TypeRadar:    {prefix: "cScale", first: 0},
	core.TypeTreemap:  {prefix: "cScale", first: 0},
	core.TypeMindmap:  {prefix: "cScale", first: 1},
	core.TypeVenn:     {prefix: "venn", first: 1, repeat: true},
}

const paletteSlots = 8

var (
	reSafeColorChars = jsstr.Regexp(`^[\w\s#%.,+\-/()]{1,200}$`)
	reSafeFunc       = jsstr.Regexp(`([\w-]*)\s*\(`)
	reSafeVar        = jsstr.Regexp(`(?i)var\(\s*([\w-]*)`)
)

var allowedColorFunctions = map[string]bool{
	"rgb":        true,
	"rgba":       true,
	"hsl":        true,
	"hsla":       true,
	"hwb":        true,
	"lab":        true,
	"lch":        true,
	"oklab":      true,
	"oklch":      true,
	"color":      true,
	"color-mix":  true,
	"light-dark": true,
	"var":        true,
}

func safeColor(v any) (string, bool) {
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	color := jsstr.Trim(s)
	if !reSafeColorChars.MatchString(color) {
		return "", false
	}
	if !strings.ContainsRune(color, '(') {
		if PlainColor(color) {
			return color, true
		}
		return "", false
	}
	depth := 0
	for i := 0; i < len(color); i++ {
		if color[i] == '(' {
			depth++
		} else if color[i] == ')' {
			depth--
			if depth < 0 {
				return "", false
			}
		}
	}
	if depth != 0 {
		return "", false
	}
	for _, m := range reSafeFunc.FindAllStringSubmatch(color, -1) {
		if !allowedColorFunctions[strings.ToLower(m[1])] {
			return "", false
		}
	}
	for _, m := range reSafeVar.FindAllStringSubmatch(color, -1) {
		if !strings.HasPrefix(m[1], "--pele-") {
			return "", false
		}
	}
	return color, true
}

func splitColorList(value string) []any {
	var parts []any
	depth := 0
	start := 0
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, jsstr.Trim(value[start:i]))
				start = i + 1
			}
		}
	}
	parts = append(parts, jsstr.Trim(value[start:]))
	return parts
}

func paletteEntries(typ core.DiagramType, vars core.Config) ([]any, bool) {
	if vars == nil {
		return nil, false
	}
	if typ == core.TypeXYChart {
		xy := types.ConfigRecord(vars, "xyChart")
		if list, ok := types.ConfigString(xy, "plotColorPalette"); ok {
			return splitColorList(list), true
		}
		return nil, false
	}
	spec, ok := paletteSpecs[typ]
	if !ok {
		return nil, false
	}
	var list []any
	for i := 0; i < paletteSlots; i++ {
		v, _ := types.ConfigGet(vars, spec.prefix+strconv.Itoa(spec.first+i))
		if spec.repeat {
			if v == nil || v == "" {
				continue
			}
		}
		list = append(list, v)
	}
	return list, spec.repeat
}

// BuildPalette resolves --pele-series-* overrides from Mermaid themeVariables.
func BuildPalette(typ core.DiagramType, config core.Config) core.Palette {
	vars := types.ConfigRecord(config, "themeVariables")
	list, repeat := paletteEntries(typ, vars)
	if len(list) == 0 {
		return core.Palette{}
	}
	var style strings.Builder
	var inks [8]string
	for i := 0; i < paletteSlots; i++ {
		if !repeat && i >= len(list) {
			break
		}
		color, ok := safeColor(list[i%len(list)])
		if !ok {
			continue
		}
		style.WriteString(";--pele-series-")
		style.WriteString(strconv.Itoa(i + 1))
		style.WriteByte(':')
		style.WriteString(color)
		inks[i] = Ink(";fill:"+color, "")
	}
	if style.Len() == 0 {
		return core.Palette{}
	}
	return core.Palette{Style: Esc(style.String()), Inks: inks}
}

// SeriesInkFill returns ` fill="..."` when the active palette overrides series contrast ink.
func SeriesInkFill(rc *types.RenderContext, index int) string {
	if rc == nil {
		return ""
	}
	color := rc.Palette.Inks[((index%paletteSlots)+paletteSlots)%paletteSlots]
	if color == "" {
		return ""
	}
	return ` fill="` + color + `"`
}
