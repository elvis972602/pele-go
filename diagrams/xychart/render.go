// Package xychart implements XY charts.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package xychart

import (
	"math"
	"strings"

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
	xyTick      = 4.0
	xySwatch    = 12.0
	xyRow       = 26.0
	xyLegendGap = 24.0
	xyLimit     = 1e300
)

type mark struct {
	at    float64
	label text.Label
}

func cfgOn(cfg core.Config, key string, fallback bool) bool {
	if b, ok := types.ConfigBool(cfg, key); ok {
		return b
	}
	return fallback
}

func cfgDimension(cfg core.Config, key string, fallback float64) float64 {
	if v, ok := types.ConfigNumber(cfg, key); ok && v > 0 {
		return jsmath.Round(math.Min(math.Max(v, 100), 4000))
	}
	return fallback
}

func clampFinite(v float64, has bool) (float64, bool) {
	if !has || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false
	}
	return math.Min(math.Max(v, -xyLimit), xyLimit), true
}

func widestMark(marks []mark) float64 {
	w := 0.0
	for _, m := range marks {
		if m.label.Width > w {
			w = m.label.Width
		}
	}
	return w
}

func alignedLabel(label text.Label, x, y float64, anchor string) string {
	if len(label.Lines) == 1 && len(label.Lines[0]) == 1 {
		sp := label.Lines[0][0]
		if !sp.HasIcon && sp.Math == nil && sp.Style == 0 {
			return `<text x="` + svg.Num(x) + `" y="` + svg.Num(y+label.Size*0.35) + `" text-anchor="` + anchor + `">` + svg.Esc(sp.Text) + `</text>`
		}
	}
	cx := x
	if anchor == "start" {
		cx += label.Width / 2
	} else if anchor == "end" {
		cx -= label.Width / 2
	}
	return svg.LabelSVG(label, cx, y, "", nil)
}

func renderXyChart(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
	if len(model.Plots) == 0 {
		return core.Rendered{}, perr.Of("xychart", perr.New("No Plot to render, please provide a plot with some data", core.ErrSemantic))
	}
	chart := types.ConfigRecord(config, "xyChart")
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	tiny := jsmath.Round(size * 0.75)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	natural := cfgDimension(chart, "width", 700)
	width := common.CapWidth(rc, natural, 240, 0)
	height := jsmath.Round(cfgDimension(chart, "height", 500) * math.Max(0.6, width/natural))

	orient := model.Orientation
	if orient == "" {
		orient, _ = types.ConfigString(chart, "chartOrientation")
	}
	horizontal := orient == "horizontal"
	showValues := cfgOn(chart, "showDataLabel", false)
	x := model.XAxis
	plots := model.Plots

	layoutText := func(raw string, has bool, fontSize, maxW float64) text.Label {
		return text.LayoutLabel(raw, has, false, measurer, fontSize, maxW, 0, rc)
	}
	lineHeight := layoutText("0", true, small, 4000).Height
	tinyHeight := layoutText("0", true, tiny, 4000).Height

	title := text.LayoutLabel(model.Title, cfgOn(chart, "showTitle", true) && model.Title != "", false, measurer, size, width-2*pad, text.StyleBold, rc)
	titleSpace := 0.0
	if title.Height > 0 {
		titleSpace = title.Height + 12
	}

	type legendItem struct {
		index int
		label text.Label
	}
	var legend []legendItem
	legendWidth := 0.0
	if cfgOn(chart, "showLegend", true) {
		for index, plot := range plots {
			if plot.Title == "" {
				continue
			}
			lbl := layoutText(plot.Title, true, small, width*0.3)
			legend = append(legend, legendItem{index: index, label: lbl})
			if w := lbl.Width + xySwatch + 8; w > legendWidth {
				legendWidth = w
			}
		}
	}
	legendSpace := 0.0
	if len(legend) > 0 {
		legendSpace = legendWidth + xyLegendGap
	}

	bars := 0
	for _, plot := range plots {
		if plot.Type == "bar" {
			bars++
		}
	}
	lo, loOK := clampFinite(model.YAxis.Min, true)
	if !loOK {
		lo = math.Inf(1)
	}
	hi, hiOK := clampFinite(model.YAxis.Max, true)
	if !hiOK {
		hi = math.Inf(-1)
	}
	exact := model.HasSetYAxis && !math.IsInf(lo, 0) && !math.IsInf(hi, 0) && lo != hi
	if !exact {
		lo = math.Inf(1)
		hi = math.Inf(-1)
		for _, plot := range plots {
			for _, d := range plot.Data {
				v, ok := clampFinite(d.Value, d.HasValue)
				if !ok {
					continue
				}
				if v < lo {
					lo = v
				}
				if v > hi {
					hi = v
				}
			}
		}
		if lo > hi {
			lo, hi = 0, 0
		}
		if bars > 0 {
			lo = math.Min(lo, 0)
			hi = math.Max(hi, 0)
		}
		if lo == hi {
			if lo == 0 {
				hi = 1
			} else {
				lo -= math.Abs(lo) / 2
				hi += math.Abs(hi) / 2
			}
		}
	}

	valueMarks := func(length, spacing float64) []mark {
		step := tickStep(math.Abs(hi-lo), math.Max(2, math.Min(10, math.Floor(length/spacing))))
		if !exact {
			lo = tickValue(step, math.Floor(tickIndex(step, lo)+1e-9))
			hi = tickValue(step, math.Ceil(tickIndex(step, hi)-1e-9))
		}
		vals := ticksBetween(math.Min(lo, hi), math.Max(lo, hi), step)
		out := make([]mark, len(vals))
		for i, v := range vals {
			out[i] = mark{
				at:    (v - lo) / (hi - lo),
				label: layoutText(jsstr.FormatNumber(v), true, small, 4000),
			}
		}
		return out
	}

	count := 1
	if x.Type == AxisBand {
		if len(x.Categories) > 1 {
			count = len(x.Categories)
		}
	} else {
		for _, plot := range plots {
			if len(plot.Data) > count {
				count = len(plot.Data)
			}
		}
	}
	slot := 1.0 / float64(count)
	inset := 0.0
	if x.Type == AxisBand || bars > 0 {
		inset = slot / 2
	}
	x0, x0OK := clampFinite(x.Min, x.Type == AxisLinear)
	x1, x1OK := clampFinite(x.Max, x.Type == AxisLinear)
	ranged := x0OK && x1OK && x0 != x1
	place := func(i, n int) float64 {
		if x.Type == AxisBand {
			return (float64(i) + 0.5) * slot
		}
		frac := 0.5
		if n > 1 {
			frac = float64(i) / float64(n-1)
		} else if ranged {
			frac = 0
		}
		return inset + frac*(1-2*inset)
	}

	categoryConf := types.ConfigRecord(chart, "xAxis")
	valueConf := types.ConfigRecord(chart, "yAxis")
	leftConf, bottomConf := valueConf, categoryConf
	if horizontal {
		leftConf, bottomConf = categoryConf, valueConf
	}
	leftTitleRaw := model.YAxis.Title
	bottomTitleRaw := x.Title
	if horizontal {
		leftTitleRaw, bottomTitleRaw = x.Title, model.YAxis.Title
	}
	leftTitle := layoutText(leftTitleRaw, cfgOn(leftConf, "showTitle", true) && leftTitleRaw != "", small, height*0.8)
	bottomTitle := layoutText(bottomTitleRaw, cfgOn(bottomConf, "showTitle", true) && bottomTitleRaw != "", small, width*0.8)
	leftTick := 0.0
	if cfgOn(leftConf, "showTick", true) {
		leftTick = xyTick
	}
	bottomTick := 0.0
	if cfgOn(bottomConf, "showTick", true) {
		bottomTick = xyTick
	}
	leftLabels := cfgOn(leftConf, "showLabel", true)
	bottomLabels := cfgOn(bottomConf, "showLabel", true)

	wrapAt := math.Max(48, (width-2*pad-64-legendSpace)*slot-8)
	if horizontal {
		wrapAt = width * 0.3
	}
	var categories []text.Label
	if x.Type == AxisBand && cfgOn(categoryConf, "showLabel", true) {
		categories = make([]text.Label, len(x.Categories))
		for i, cat := range x.Categories {
			categories[i] = layoutText(cat, cat != "", small, wrapAt)
		}
	}
	categoryWidth, categoryHeight := 0.0, 0.0
	for _, lbl := range categories {
		if lbl.Width > categoryWidth {
			categoryWidth = lbl.Width
		}
		if lbl.Height > categoryHeight {
			categoryHeight = lbl.Height
		}
	}

	categoryMarks := func(length float64) []mark {
		var marks []mark
		if x.Type == AxisBand {
			need := 8.0
			if len(categories) > 0 {
				if horizontal {
					need = categoryHeight
				} else {
					need = categoryWidth + 12
				}
			}
			every := int(math.Max(1, math.Ceil(need/(length*slot))))
			for i := 0; i < len(x.Categories); i += every {
				var lbl text.Label
				if i < len(categories) {
					lbl = categories[i]
				}
				marks = append(marks, mark{at: (float64(i) + 0.5) * slot, label: lbl})
			}
		} else if ranged {
			spacing := 80.0
			if horizontal {
				spacing = 32
			}
			step := tickStep(math.Abs(x1-x0), math.Max(2, math.Min(10, math.Floor(length/spacing))))
			for _, v := range ticksBetween(math.Min(x0, x1), math.Max(x0, x1), step) {
				marks = append(marks, mark{
					at:    inset + ((v-x0)/(x1-x0))*(1-2*inset),
					label: layoutText(jsstr.FormatNumber(v), true, small, 4000),
				})
			}
		} else if x0OK {
			marks = append(marks, mark{at: 0.5, label: layoutText(jsstr.FormatNumber(x0), true, small, 4000)})
		}
		return marks
	}

	pointLabelWidth, valueWidth := 0.0, 0.0
	for _, plot := range plots {
		for _, lbl := range plot.PointLabels {
			if w := measurer.Width(lbl, tiny, 0); w > pointLabelWidth {
				pointLabelWidth = w
			}
		}
		if showValues && horizontal && plot.Type == "bar" {
			for _, d := range plot.Data {
				s := ""
				if v, ok := clampFinite(d.Value, d.HasValue); ok {
					s = jsstr.FormatNumber(v)
				}
				if w := measurer.Width(s, tiny, 0); w > valueWidth {
					valueWidth = w
				}
			}
		}
	}

	bottomLabelHeight := 0.0
	if bottomLabels {
		if horizontal || x.Type != AxisBand {
			bottomLabelHeight = lineHeight
		} else {
			bottomLabelHeight = categoryHeight
		}
	}
	bottomSpace := bottomTick
	if bottomLabelHeight > 0 {
		bottomSpace += bottomLabelHeight + 4
	}
	if bottomTitle.Height > 0 {
		bottomSpace += bottomTitle.Height + 4
	}
	headroom := 0.0
	if !horizontal {
		if pointLabelWidth > 0 || showValues {
			headroom = tinyHeight + 4
		} else if leftLabels {
			headroom = lineHeight / 2
		}
	}
	top := pad + titleSpace + headroom
	plotHeight := math.Max(1, height-pad-bottomSpace-top)
	bottom := top + plotHeight

	var leftMarks []mark
	if horizontal {
		leftMarks = categoryMarks(plotHeight)
	} else {
		leftMarks = valueMarks(plotHeight, 56)
	}
	leftLabelWidth := 0.0
	if leftLabels {
		leftLabelWidth = widestMark(leftMarks)
	}
	left := pad + leftTick
	if leftTitle.Height > 0 {
		left += leftTitle.Height + 6
	}
	if leftLabelWidth > 0 {
		left += leftLabelWidth + 6
	}
	beside := 0.0
	if pointLabelWidth > 0 {
		beside = pointLabelWidth + 12
	}
	if valueWidth > 0 && valueWidth+8 > beside {
		beside = valueWidth + 8
	}
	reach := 0.0
	if horizontal {
		reach = math.Min(width*0.25, beside)
	}
	plotWidth := math.Max(1, width-pad-left-legendSpace-reach)
	var bottomMarks []mark
	if horizontal {
		bottomMarks = valueMarks(plotWidth, 80)
	} else {
		bottomMarks = categoryMarks(plotWidth)
	}
	if bottomLabels && legendSpace+reach == 0 {
		over := 0.0
		for _, mk := range bottomMarks {
			if o := mk.at*plotWidth + mk.label.Width/2 - plotWidth; o > over {
				over = o
			}
		}
		plotWidth = math.Max(1, plotWidth-over)
	}
	right := left + plotWidth

	px := func(c, v float64) float64 {
		if horizontal {
			return left + v*plotWidth
		}
		return left + c*plotWidth
	}
	py := func(c, v float64) float64 {
		if horizontal {
			return top + c*plotHeight
		}
		return bottom - v*plotHeight
	}
	scale := func(v float64) float64 { return (v - lo) / (hi - lo) }
	clamp01 := func(v float64) float64 { return math.Min(math.Max(v, 0), 1) }

	rule := func(v float64) string {
		if horizontal {
			return `M` + svg.Num(px(0, v)) + `,` + svg.Num(top) + `V` + svg.Num(bottom)
		}
		return `M` + svg.Num(left) + `,` + svg.Num(py(0, v)) + `H` + svg.Num(right)
	}

	var grid, axis strings.Builder
	labels := svg.NewLayer(rc)
	gridMarks := leftMarks
	if horizontal {
		gridMarks = bottomMarks
	}
	for _, mk := range gridMarks {
		grid.WriteString(rule(mk.at))
	}
	if cfgOn(leftConf, "showAxisLine", true) {
		axis.WriteString(`M` + svg.Num(left) + `,` + svg.Num(top) + `V` + svg.Num(bottom))
	}
	if cfgOn(bottomConf, "showAxisLine", true) {
		axis.WriteString(`M` + svg.Num(left) + `,` + svg.Num(bottom) + `H` + svg.Num(right))
	}
	for _, mk := range leftMarks {
		y := bottom - mk.at*plotHeight
		if horizontal {
			y = top + mk.at*plotHeight
		}
		if leftTick > 0 {
			axis.WriteString(`M` + svg.Num(left) + `,` + svg.Num(y) + `h` + svg.Num(-leftTick))
		}
		if leftLabels {
			labels.Raw(alignedLabel(mk.label, left-leftTick-6, y, "end"))
		}
	}
	for _, mk := range bottomMarks {
		at := left + mk.at*plotWidth
		if bottomTick > 0 {
			axis.WriteString(`M` + svg.Num(at) + `,` + svg.Num(bottom) + `v` + svg.Num(bottomTick))
		}
		if bottomLabels {
			labels.Raw(alignedLabel(mk.label, at, bottom+bottomTick+4+mk.label.Height/2, "middle"))
		}
	}

	span := plotWidth * slot
	if horizontal {
		span = plotHeight * slot
	}
	group := span * 0.7
	thickness := group / math.Max(float64(bars), 1)
	gap := 0.0
	if bars > 1 {
		gap = math.Min(2, thickness*0.2)
	}
	base := clamp01(scale(0))
	if bars > 0 && base > 0 && base < 1 {
		axis.WriteString(rule(base))
	}

	series, lines, outside, pointLabels := svg.NewLayer(rc), svg.NewLayer(rc), svg.NewLayer(rc), svg.NewLayer(rc)
	barIdx := 0
	for index, plot := range plots {
		color := svg.SeriesColor(index)
		id := ""
		if plot.Title != "" {
			id = ` data-id="` + svg.EscText(plot.Title) + `"`
		}
		n := len(plot.Data)
		if x.Type == AxisBand && count < n {
			n = count
		}
		if plot.Type == "bar" {
			offset := (float64(barIdx)-float64(bars-1)/2)*thickness - (thickness-gap)/2
			barIdx++
			var rects strings.Builder
			for i := 0; i < n; i++ {
				value, ok := clampFinite(plot.Data[i].Value, plot.Data[i].HasValue)
				if !ok {
					continue
				}
				c := place(i, n)
				v := clamp01(scale(value))
				from := math.Min(base, v)
				to := math.Max(base, v)
				var bx, by, bw, bh float64
				if horizontal {
					bx = px(c, from)
					by = py(c, 0) + offset
					bw = (to - from) * plotWidth
					bh = thickness - gap
				} else {
					bx = px(c, 0) + offset
					by = py(c, to)
					bw = thickness - gap
					bh = (to - from) * plotHeight
				}
				rects.WriteString(`<rect x="` + svg.Num(bx) + `" y="` + svg.Num(by) + `" width="` + svg.Num(bw) + `" height="` + svg.Num(bh) + `"/>`)
				if !showValues {
					continue
				}
				lblStr := jsstr.FormatNumber(value)
				w := measurer.Width(lblStr, tiny, 0)
				out := -1.0
				if v >= base {
					out = 1
				}
				tx := bx + bw/2
				ty := by + bh/2
				anchor := "middle"
				if horizontal {
					if bh < tiny {
						continue
					}
					edge := bx
					if out > 0 {
						edge = bx + bw
					}
					tx = edge + out*6
					if out > 0 {
						anchor = "start"
					} else {
						anchor = "end"
					}
				} else {
					if w+2 > span/float64(bars) {
						continue
					}
					edge := by + bh
					if out > 0 {
						edge = by
					}
					ty = edge - out*(tinyHeight/2+2)
				}
				outside.Text(` x="`+svg.Num(tx)+`" y="`+svg.Num(ty+tiny*0.35)+`" text-anchor="`+anchor+`"`, lblStr)
			}
			series.Begin(` class="pele-series pele-bars"` + id + ` fill="` + color + `"`)
			series.Raw(rects.String())
			series.End()
			continue
		}

		var d, dots strings.Builder
		pen := false
		pc := 0.0
		pv := math.NaN()
		for i := 0; i < n; i++ {
			value, ok := clampFinite(plot.Data[i].Value, plot.Data[i].HasValue)
			if !ok {
				pv = math.NaN()
				continue
			}
			c := place(i, n)
			v := scale(value)
			visible := v >= 0 && v <= 1
			if math.IsNaN(pv) {
				if visible {
					d.WriteString(`M` + svg.Num(px(c, v)) + `,` + svg.Num(py(c, v)))
				}
				pen = visible
			} else {
				dv := v - pv
				t0, t1 := 0.0, 1.0
				if dv != 0 {
					a := -pv / dv
					b := (1 - pv) / dv
					t0 = math.Max(t0, math.Min(a, b))
					t1 = math.Min(t1, math.Max(a, b))
				} else if !visible {
					t0 = 2
				}
				if t0 <= t1 {
					c0 := pc + (c-pc)*t0
					v0 := pv + dv*t0
					c1 := pc + (c-pc)*t1
					v1 := pv + dv*t1
					if !pen || t0 > 0 {
						d.WriteString(`M` + svg.Num(px(c0, v0)) + `,` + svg.Num(py(c0, v0)))
					}
					d.WriteString(`L` + svg.Num(px(c1, v1)) + `,` + svg.Num(py(c1, v1)))
				}
				pen = visible
			}
			pc = c
			pv = v
			if !visible {
				continue
			}
			cx := px(c, v)
			cy := py(c, v)
			if span >= 12 {
				dots.WriteString(`<circle cx="` + svg.Num(cx) + `" cy="` + svg.Num(cy) + `" r="3"/>`)
			}
			if i < len(plot.PointLabels) && plot.PointLabels[i] != "" {
				lbl := layoutText(plot.PointLabels[i], true, tiny, 4000)
				if lbl.Height > 0 {
					half := lbl.Width / 2
					if horizontal {
						pointLabels.Raw(alignedLabel(lbl, cx+10, cy, "start"))
					} else {
						pointLabels.Raw(alignedLabel(lbl, math.Max(math.Min(cx, right-half), left+half), cy-6-lbl.Height/2, "middle"))
					}
				}
			}
		}
		lines.Begin(` class="pele-series pele-line"` + id + ` fill="` + color + `"`)
		if d.Len() > 0 {
			lines.Path(d.String(), ` fill="none" stroke="`+color+`" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"`)
		}
		lines.Raw(dots.String())
		lines.End()
	}

	titles := svg.NewLayer(rc)
	if leftTitle.Height > 0 {
		titles.Begin(` transform="translate(` + svg.Num(pad+leftTitle.Height/2) + `,` + svg.Num(top+plotHeight/2) + `) rotate(-90)"`)
		titles.Label(leftTitle, 0, 0, "", nil)
		titles.End()
	}
	titles.Label(bottomTitle, left+plotWidth/2, height-pad-bottomTitle.Height/2, "", nil)

	legendOut := svg.NewLayer(rc)
	legendHeight := 0.0
	for _, item := range legend {
		legendHeight += math.Max(xyRow, item.label.Height+6)
	}
	ly := top + math.Max(0, (plotHeight-legendHeight)/2)
	lx := right + reach + xyLegendGap
	for _, item := range legend {
		row := math.Max(xyRow, item.label.Height+6)
		if ly+row > height {
			break
		}
		y := ly + row/2
		color := svg.SeriesColor(item.index)
		legendOut.Begin(` class="pele-legend-item" data-id="` + svg.EscText(plots[item.index].Title) + `"`)
		if plots[item.index].Type == "bar" {
			legendOut.Rect(lx, y-xySwatch/2, xySwatch, xySwatch, 2, ` fill="`+color+`"`)
		} else {
			legendOut.Path(`M`+svg.Num(lx)+`,`+svg.Num(y)+`h`+svg.Num(xySwatch), ` stroke="`+color+`" stroke-width="2" stroke-linecap="round"`)
		}
		legendOut.Label(item.label, lx+xySwatch+8+item.label.Width/2, y, "", nil)
		legendOut.End()
		ly += row
	}

	smallStr := svg.Num(small)
	tinyStr := svg.Num(tiny)
	content := svg.NewLayer(rc)
	content.Label(title, width/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	if grid.Len() > 0 {
		content.Element("path", ` class="pele-grid" d="`+grid.String()+`" stroke="var(--_a)"`)
	}
	content.Begin(` class="pele-plot"`)
	content.Append(series)
	content.Append(lines)
	content.End()
	if axis.Len() > 0 {
		content.Element("path", ` class="pele-axis" d="`+axis.String()+`" fill="none" stroke="var(--_b)"`)
	}
	if labels.Len() > 0 {
		content.Group(` class="pele-axis-labels" font-size="`+smallStr+`" fill="var(--_m)"`, labels)
	}
	if titles.Len() > 0 {
		content.Group(` class="pele-axis-titles" font-size="`+smallStr+`"`, titles)
	}
	if outside.Len() > 0 {
		content.Group(` class="pele-data-labels" font-size="`+tinyStr+`"`, outside)
	}
	if pointLabels.Len() > 0 {
		content.Group(` class="pele-point-labels" font-size="`+tinyStr+`"`, pointLabels)
	}
	if legendOut.Len() > 0 {
		content.Group(` class="pele-legend" font-size="`+smallStr+`"`, legendOut)
	}

	wInt, hInt := int(width), int(height)
	return content.Document("xychart", wInt, hInt, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil), nil
}

// Diagram is the xychart diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type:    core.TypeXYChart,
	Section: "xyChart",
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		db := newModel()
		if in.Title != "" {
			db.setDiagramTitle(in.Title)
		}
		if err := parseXyChart(in.Source, db, origin); err != nil {
			return nil, err
		}
		return db, nil
	},
	Render: renderXyChart,
}
