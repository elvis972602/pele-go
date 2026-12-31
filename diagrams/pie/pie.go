// Package pie implements pie charts.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package pie

import (
	"fmt"
	"math"
	"strconv"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const (
	tShowData = iota
	tPie
	tColon
	tNumber
	tAccDescr
	tAccTitle
	tTitle
	tString
	tNewline
)

func scanDigits(src string, from int) int {
	i := from
	for i < len(src) && src[i] >= '0' && src[i] <= '9' {
		i++
	}
	return i
}

func pieNumberScanner() common.Scanner {
	from, end, fraction := 0, 0, -1
	return func(src string, p, _ int) int {
		at := p
		if at < len(src) && src[at] == '-' {
			at++
		}
		if at < from || at >= end {
			from = at
			end = scanDigits(src, at)
			fraction = -1
			if end > at && end < len(src) && src[end] == '.' {
				stop := scanDigits(src, end+1)
				length := stop - end - 1
				if length > 0 && (stop >= len(src) || src[stop] != '.') {
					fraction = stop
				} else if length > 1 {
					fraction = stop - 1
				}
			}
		}
		if end == at {
			return -1
		}
		if fraction >= 0 {
			return fraction
		}
		if src[at] == '0' {
			if at+1 < len(src) && src[at+1] == '.' {
				return -1
			}
			return at + 1
		}
		if end >= len(src) || src[end] != '.' {
			return end
		}
		if end-1 > at {
			return end - 1
		}
		return -1
	}
}

var pieTokens = []*common.TokenType{
	common.Keyword("showData"),
	common.Keyword("pie"),
	{Name: ":", Literal: ":"},
	{Name: "NUMBER_PIE", Scanner: pieNumberScanner, First: "-0123456789"},
	common.TokAccDescr,
	common.TokAccTitle,
	common.TokTitle,
	common.TokString,
	common.TokNewline,
	common.TokWhitespace,
	common.TokYAML,
	common.TokDirective,
	common.TokSingleLineComment,
}

type pieSection struct {
	label string
	value float64
}

type pieAst struct {
	showData bool
	title    string
	accTitle string
	accDescr string
	sections []pieSection
}

// Model is a parsed pie chart.
//
// It corresponds to PieModel in upstream Pele.
type Model struct {
	Title    string
	AccTitle string
	AccDescr string
	ShowData bool
	Sections *core.Map[string, float64]
}

var (
	reLeadWS   = jsstr.Regexp(`^\s+`)
	reLineLead = jsstr.Regexp(`\n\s+`)
)

func parsePie(src string, origin *srcpos.Origin) (pieAst, error) {
	toks, err := common.Tokenize(src, pieTokens, "pie", origin)
	if err != nil {
		return pieAst{}, err
	}
	r := common.NewReader(toks, pieTokens, "pie", origin)
	var ast pieAst

	endOfLine := func() {
		if r.Kind() == -1 {
			return
		}
		if r.Kind() != tNewline {
			r.Fail("a line break or the end of input")
		}
		for r.Kind() == tNewline {
			r.I++
		}
	}

	for r.Kind() == tNewline {
		r.I++
	}
	r.Expect(tPie)
	ast.showData = r.Accept(tShowData)
	for r.Kind() != -1 {
		switch r.Kind() {
		case tNewline:
			r.I++
		case tAccDescr:
			ast.accDescr = common.AccDescrValue(r.Take())
			endOfLine()
		case tAccTitle:
			ast.accTitle = common.AccTitleValue(r.Take())
			endOfLine()
		case tTitle:
			ast.title = common.TitleValue(r.Take())
			endOfLine()
		case tString:
			label := common.StringValue(r.Take())
			r.Expect(tColon)
			valStr := r.Expect(tNumber)
			val, _ := strconv.ParseFloat(valStr, 64)
			ast.sections = append(ast.sections, pieSection{label: label, value: val})
			endOfLine()
		default:
			r.Fail("a section, a title, or a line break")
		}
	}
	return ast, nil
}

func buildPie(ast pieAst, title string) (*Model, error) {
	sections := core.NewMap[string, float64]()
	for _, s := range ast.sections {
		if s.value < 0 {
			return nil, perr.Of("pie", perr.New(
				fmt.Sprintf("\"%s\" has invalid value: %s. Negative values are not allowed in pie charts. All slice values must be >= 0.",
					s.label, jsstr.FormatNumber(s.value)),
				core.ErrSemantic,
			))
		}
		if !sections.Has(s.label) {
			sections.Set(s.label, s.value)
		}
	}
	t := ast.title
	if t == "" {
		t = title
	}
	accT := ""
	if ast.accTitle != "" {
		accT = reLeadWS.ReplaceAllString(ast.accTitle, "")
	}
	accD := ""
	if ast.accDescr != "" {
		accD = reLineLead.ReplaceAllString(ast.accDescr, "\n")
	}
	return &Model{
		Title:    t,
		AccTitle: accT,
		AccDescr: accD,
		ShowData: ast.showData,
		Sections: sections,
	}, nil
}

const (
	pieRadius  = 120.0
	pieSwatch  = 12.0
	pieRow     = 26.0
	pieGap     = 32.0
	pieOutside = 28.0
)

func piePoint(angle, radius float64) string {
	return svg.Num(math.Sin(angle)*radius) + "," + svg.Num(-math.Cos(angle)*radius)
}

func pieSlice(start, end, outer, inner float64) string {
	if end-start >= math.Pi*2-1e-9 {
		ring := func(r float64, sweep int) string {
			sw := strconv.Itoa(sweep)
			return `M0,` + svg.Num(-r) + `A` + svg.Num(r) + `,` + svg.Num(r) + ` 0 1 ` + sw + ` 0,` + svg.Num(r) + `A` + svg.Num(r) + `,` + svg.Num(r) + ` 0 1 ` + sw + ` 0,` + svg.Num(-r) + `Z`
		}
		out := ring(outer, 1)
		if inner > 0 {
			out += ring(inner, 0)
		}
		return out
	}
	large := "0"
	if end-start > math.Pi {
		large = "1"
	}
	if inner <= 0 {
		return `M0,0L` + piePoint(start, outer) + `A` + svg.Num(outer) + `,` + svg.Num(outer) + ` 0 ` + large + ` 1 ` + piePoint(end, outer) + `Z`
	}
	return `M` + piePoint(start, outer) + `A` + svg.Num(outer) + `,` + svg.Num(outer) + ` 0 ` + large + ` 1 ` + piePoint(end, outer) +
		`L` + piePoint(end, inner) + `A` + svg.Num(inner) + `,` + svg.Num(inner) + ` 0 ` + large + ` 0 ` + piePoint(start, inner) + `Z`
}

func toFixed0(v float64) string {
	return strconv.FormatInt(int64(jsmath.Round(v)), 10)
}

func drawPie(model *Model, config core.Config, rc *types.RenderContext, radius float64, tight bool) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()

	pieCfg := types.ConfigRecord(config, "pie")
	textPosition := 0.75
	if pos, ok := types.ConfigNumber(pieCfg, "textPosition"); ok && pos >= 0 && pos <= 1 {
		textPosition = pos
	}
	inner := 0.0
	if hole, ok := types.ConfigNumber(pieCfg, "donutHole"); ok && hole > 0 && hole <= 0.9 {
		inner = hole * radius
	}
	placed := "right"
	if lp, ok := types.ConfigGet(pieCfg, "legendPosition"); ok && lp != nil {
		if s, ok := lp.(string); ok {
			placed = s
		}
	}
	legendPosition := placed
	if tight && (placed == "left" || placed == "right") {
		legendPosition = "bottom"
	}

	entries := model.Sections.Entries()
	sum := 0.0
	for _, e := range entries {
		sum += e.Value
	}

	legend := make([]text.Label, len(entries))
	legendWidth := 0.0
	for i, e := range entries {
		raw := e.Key
		if model.ShowData {
			raw = e.Key + " [" + jsstr.FormatNumber(e.Value) + "]"
		}
		lbl := text.LayoutLabel(raw, true, false, measurer, small, 4000, 0, rc)
		legend[i] = lbl
		if lbl.Width > legendWidth {
			legendWidth = lbl.Width
		}
	}
	if len(legend) > 0 {
		legendWidth += pieSwatch + 8
	}
	legendHeight := float64(len(legend)) * pieRow

	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, common.TitleRoom(rc), text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 16
	}

	shares := make([]float64, len(entries))
	narrow := make([]bool, len(entries))
	anyNarrow := false
	for i, e := range entries {
		share := 0.0
		if sum > 0 {
			share = e.Value / sum
		}
		if share*100 >= 1 && toFixed0(share*100) != "0" {
			shares[i] = share
		}
		if shares[i] > 0 && shares[i] < 0.5 {
			chord := 2 * radius * textPosition * math.Sin(shares[i]*math.Pi)
			if chord < measurer.Width(toFixed0(shares[i]*100)+"%", small, 0)+6 {
				narrow[i] = true
				anyNarrow = true
			}
		}
	}
	margin := 0.0
	if anyNarrow {
		margin = pieOutside
	}

	side := ""
	if legendPosition == "left" || legendPosition == "right" || legendPosition == "center" {
		side = legendPosition
	}
	stacked := legendPosition == "top" || legendPosition == "bottom"
	diameter := (radius + margin) * 2
	width := diameter
	height := diameter
	if side == "left" || side == "right" {
		if legendWidth > 0 {
			width += pieGap + legendWidth
		}
		height = math.Max(height, legendHeight)
	} else if stacked {
		width = math.Max(width, legendWidth)
		if legendHeight > 0 {
			height += 20 + legendHeight
		}
	}
	width = math.Max(width, title.Width)

	var cx float64
	if side == "left" {
		cx = pad + legendWidth + pieGap + diameter/2
	} else if side == "right" {
		cx = pad + diameter/2
	} else {
		cx = pad + width/2
	}
	bodyTop := pad + titleHeight
	var cy float64
	if legendPosition == "top" {
		cy = bodyTop + legendHeight + 20 + diameter/2
	} else if stacked {
		cy = bodyTop + diameter/2
	} else {
		cy = bodyTop + height/2
	}

	slicesOut, labelsOut, outsideOut := svg.NewLayer(rc), svg.NewLayer(rc), svg.NewLayer(rc)
	angle := 0.0
	rim := radius + pieOutside/2
	type placedLbl struct{ x, y, width float64 }
	var placedOutside []placedLbl
	clearOutside := func(x, y, w float64) bool {
		for _, o := range placedOutside {
			if !(math.Abs(x-o.x) >= (w+o.width)/2+2 || math.Abs(y-o.y) >= small+2) {
				return false
			}
		}
		return true
	}
	for index, e := range entries {
		share := shares[index]
		if share == 0 {
			continue
		}
		end := angle + share*math.Pi*2
		slicesOut.Element("path", ` class="pele-slice" data-id="`+svg.EscText(e.Key)+`" d="`+pieSlice(angle, end, radius, inner)+`" fill="`+svg.SeriesColor(index)+`"`)
		mid := (angle + end) / 2
		txt := toFixed0(share*100) + "%"
		if narrow[index] {
			w := measurer.Width(txt, small, 0)
			at := mid
			for step := 0; step < 360 && !clearOutside(math.Sin(at)*rim, -math.Cos(at)*rim, w); step++ {
				at += 2 / rim
			}
			x := math.Sin(at) * rim
			y := -math.Cos(at) * rim
			placedOutside = append(placedOutside, placedLbl{x, y, w})
			outsideOut.Text(` x="`+svg.Num(x)+`" y="`+svg.Num(y+small*0.35)+`"`, txt)
		} else {
			r := radius * textPosition
			labelsOut.Text(` x="`+svg.Num(math.Sin(mid)*r)+`" y="`+svg.Num(-math.Cos(mid)*r+small*0.35)+`"`+svg.SeriesInkFill(rc, index), txt)
		}
		angle = end
	}
	if slicesOut.Len() == 0 {
		slicesOut.Element("circle", ` class="pele-slice" r="`+svg.Num(radius)+`" fill="none" stroke="var(--_b)"`)
	}

	legendOut := svg.NewLayer(rc)
	var lx, ly float64
	switch side {
	case "right":
		lx = cx + diameter/2 + pieGap
		ly = bodyTop + (height-legendHeight)/2
	case "left":
		lx = pad
		ly = bodyTop + (height-legendHeight)/2
	case "center":
		lx = cx - legendWidth/2
		ly = cy - legendHeight/2
	default:
		lx = pad + (width-legendWidth)/2
		if legendPosition == "top" {
			ly = bodyTop
		} else {
			ly = bodyTop + diameter + 20
		}
	}
	for index, lbl := range legend {
		y := ly + float64(index)*pieRow + pieRow/2
		legendOut.Begin(` class="pele-legend-item" data-id="` + svg.EscText(entries[index].Key) + `"`)
		legendOut.Rect(lx, y-pieSwatch/2, pieSwatch, pieSwatch, 2, ` fill="`+svg.SeriesColor(index)+`"`)
		legendOut.Label(lbl, lx+pieSwatch+8+lbl.Width/2, y, "", nil)
		legendOut.End()
	}

	totalWidth := int(math.Ceil(width + 2*pad))
	totalHeight := int(math.Ceil(height + titleHeight + 2*pad))
	smallStr := svg.Num(small)
	content := svg.NewLayer(rc)
	content.Label(title, float64(totalWidth)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	content.Group(` class="pele-slices" transform="translate(`+svg.Num(cx)+`,`+svg.Num(cy)+`)" stroke="var(--_bg)" stroke-width="1" stroke-linejoin="round"`, slicesOut)
	if labelsOut.Len() > 0 {
		content.Group(` class="pele-slice-labels" transform="translate(`+svg.Num(cx)+`,`+svg.Num(cy)+`)" font-size="`+smallStr+`" text-anchor="middle" fill="var(--_bg)"`, labelsOut)
	}
	if outsideOut.Len() > 0 {
		content.Group(` class="pele-slice-labels" transform="translate(`+svg.Num(cx)+`,`+svg.Num(cy)+`)" font-size="`+smallStr+`" text-anchor="middle"`, outsideOut)
	}
	if legendOut.Len() > 0 {
		content.Group(` class="pele-legend" font-size="`+smallStr+`"`, legendOut)
	}

	return content.Document("pie", totalWidth, totalHeight, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil)
}

func renderPie(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
	return common.FitWidth(rc, pieRadius*2, 140, func(diameter float64, tight bool) core.Rendered {
		return drawPie(model, config, rc, diameter/2, tight)
	}), nil
}

// Diagram is the pie chart type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypePie,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		ast, err := parsePie(in.Source, origin)
		if err != nil {
			return nil, err
		}
		return buildPie(ast, in.Title)
	},
	Render: renderPie,
}
