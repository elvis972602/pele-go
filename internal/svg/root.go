package svg

import (
	"html"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/drawing"
	"github.com/elvis972602/pele-go/internal/types"
)

// Accessible holds optional accessibility title and description for an SVG root.
type Accessible struct {
	AccTitle string
	AccDescr string
}

var weightVars = [3][2]string{
	{"tw", "title"},
	{"hw", "heading"},
	{"w", "bold"},
}

// Document seals this layout candidate. Both backends share the same
// dimensions, font defaults, series overrides and accessibility metadata.
func (l *Layer) Document(typ string, width, height int, fontSize float64, rc *types.RenderContext, acc Accessible, links []core.LinkInfo) core.Rendered {
	content := l.out.String()
	result := core.Rendered{Width: width, Height: height, Links: links}
	prefix := Esc(rc.Options.EffectiveIDPrefix())
	var head, aria strings.Builder
	if acc.AccTitle != "" {
		head.WriteString(`<title id="` + prefix + `-title">` + EscText(acc.AccTitle) + `</title>`)
		aria.WriteString(` aria-labelledby="` + prefix + `-title"`)
	}
	if acc.AccDescr != "" {
		head.WriteString(`<desc id="` + prefix + `-desc">` + EscText(acc.AccDescr) + `</desc>`)
		aria.WriteString(` aria-describedby="` + prefix + `-desc"`)
	}
	fit := ""
	if rc.Responsive {
		fit = "max-width:100%;height:auto;"
	}
	var weights strings.Builder
	if strings.Contains(content, "var(--_r)") {
		weights.WriteString(";--_r:" + Radius)
	}
	for _, pair := range weightVars {
		if strings.Contains(content, "var(--_"+pair[0]+")") {
			weights.WriteString(";--_" + pair[0] + ":var(--pele-" + pair[1] + "-weight,bold)")
		}
	}
	wStr := strconv.Itoa(width)
	hStr := strconv.Itoa(height)
	fonts := FontStyle(fontSize, rc.Options.FontFamily, rc.Options.FontFamilyMono)
	if l.native && len(l.parents) == 0 {
		result.Scene = drawing.New(fonts+html.UnescapeString(rc.Palette.Style), html.UnescapeString(EscText(acc.AccTitle)), html.UnescapeString(EscText(acc.AccDescr)))
		result.Scene.Root = l.nodes
	}
	result.SVG = `<svg xmlns="http://www.w3.org/2000/svg" class="pele pele-` + typ +
		`" viewBox="0 0 ` + wStr + ` ` + hStr + `" width="` + wStr + `" height="` + hStr +
		`" style="` + fit + RootStyle + weights.String() + Esc(fonts) + rc.Palette.Style +
		`" fill="var(--_fg)" role="graphics-document document" aria-roledescription="` + typ + `"` + aria.String() + `>` +
		head.String() + content + `</svg>`
	if result.Scene != nil {
		result.Scene.RawSVG = result.SVG
	}
	return result
}
