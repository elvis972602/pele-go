// Package radar implements radar charts.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package radar

import (
	"math"
	"regexp"
	"strconv"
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
	tRadarColon = iota
	tRadar
	tShowLegend
	tGraticule
	tCurve
	tTicks
	tAxis
	tMax
	tMin
	tColon
	tComma
	tOpen
	tClose
	tOpenBrace
	tCloseBrace
	tGraticuleValue
	tBoolean
	tAccDescr
	tAccTitle
	tTitle
	tNumber
	tString
	tID
	tNewline
)

func scanDigits(src string, at int) int {
	end := at
	for end < len(src) && src[end] >= '0' && src[end] <= '9' {
		end++
	}
	return end
}

func radarNumberScanner() common.Scanner {
	runFrom, runEnd := 0, 0
	return func(src string, at, _ int) int {
		if at < runFrom || at >= runEnd {
			runFrom = at
			runEnd = scanDigits(src, at)
		}
		whole := runEnd
		if whole == at {
			return -1
		}
		dot := whole < len(src) && src[whole] == '.'
		if dot {
			fraction := scanDigits(src, whole+1)
			length := fraction - whole - 1
			if length > 0 && (fraction >= len(src) || src[fraction] != '.') {
				return fraction
			}
			if length > 1 {
				return fraction - 1
			}
		}
		if src[at] == '0' {
			return at + 1
		}
		if !dot {
			return whole
		}
		if whole-1 > at {
			return whole - 1
		}
		return -1
	}
}

var (
	reBlock    = jsstr.Regexp(`^[\t ]*accDescr\s*\{`)
	reNameRest = jsstr.Regexp(`^[-\w]*\w`)
	reID       = jsstr.Regexp(`^[\w]([-\w]*\w)?`)
	reGrat     = jsstr.Regexp(`^(?:circle|polygon)`)
	reBool     = jsstr.Regexp(`^(?:true|false)`)
	reLeadWS   = jsstr.Regexp(`^\s+`)
	reLineLead = jsstr.Regexp(`\n\s+`)
)

func radarAccDescrScanner() common.Scanner {
	lastBrace := -2
	return func(src string, at, _ int) int {
		if loc := reBlock.FindStringIndex(src[at:]); loc != nil && loc[0] == 0 {
			if lastBrace == -2 {
				lastBrace = strings.LastIndexByte(src, '}')
			}
			if at+loc[1] > lastBrace {
				return -1
			}
		}
		return common.MatchAccDescr(src, at)
	}
}

func optionValueMatcher(pattern *regexp.Regexp, option int) common.Scanner {
	return func(src string, at, previous int) int {
		loc := pattern.FindStringIndex(src[at:])
		if loc == nil || loc[0] != 0 {
			return -1
		}
		end := at + loc[1]
		if previous == option {
			return end
		}
		if reNameRest.MatchString(src[end:]) {
			return -1
		}
		return end
	}
}

var tokID = &common.TokenType{Name: "ID", Pattern: reID}

func word(text string) *common.TokenType {
	return &common.TokenType{Name: text, Literal: text, Longer: []*common.TokenType{tokID}}
}

func mark(text string) *common.TokenType {
	return &common.TokenType{Name: text, Literal: text}
}

var tokRadar = func() *common.TokenType {
	kw := common.Keyword("radar-beta")
	kw.Longer = []*common.TokenType{tokID}
	return kw
}()

var radarTokens = []*common.TokenType{
	mark("radar-beta:"),
	tokRadar,
	word("showLegend"),
	word("graticule"),
	word("curve"),
	word("ticks"),
	word("axis"),
	word("max"),
	word("min"),
	mark(":"),
	mark(","),
	mark("["),
	mark("]"),
	mark("{"),
	mark("}"),
	{Name: "GRATICULE", Match: optionValueMatcher(reGrat, tGraticule), First: "cp"},
	{Name: "BOOLEAN", Match: optionValueMatcher(reBool, tShowLegend), First: "tf"},
	{Name: "ACC_DESCR", Scanner: radarAccDescrScanner, First: "\t a"},
	common.TokAccTitle,
	common.TitleBefore(`[-\w]*\w`),
	{Name: "NUMBER", Scanner: radarNumberScanner, First: "0123456789"},
	common.TokString,
	tokID,
	common.TokNewline,
	common.TokWhitespace,
	common.TokYAML,
	common.TokDirective,
	common.TokSingleLineComment,
}

type axisAst struct {
	name     string
	label    string
	hasLabel bool
}

type entryAst struct {
	axis    string
	hasAxis bool
	value   float64
}

type curveAst struct {
	name     string
	label    string
	hasLabel bool
	entries  []entryAst
}

type optionAst struct {
	name    string
	boolVal bool
	numVal  float64
	strVal  string
}

type radarAst struct {
	title    string
	accTitle string
	accDescr string
	axes     []axisAst
	curves   []curveAst
	options  []optionAst
}

// Axis is a single axis of a radar chart.
type Axis struct {
	Name  string
	Label string
}

// Curve is a single data series of a radar chart.
type Curve struct {
	Name    string
	Label   string
	Entries []float64
}

// Options holds radar chart options.
type Options struct {
	ShowLegend bool
	Ticks      float64
	HasMax     bool
	Max        float64
	Min        float64
	Graticule  string
}

// Model is a parsed radar chart.
//
// It corresponds to RadarModel in upstream Pele.
type Model struct {
	Title    string
	AccTitle string
	AccDescr string
	Axes     []Axis
	Curves   []Curve
	Options  Options
}

const maxTicks = 32

func invalid(message string) error {
	return perr.Of("radar", perr.New(message, core.ErrSemantic))
}

func parseRadar(src string, origin *srcpos.Origin) (radarAst, error) {
	toks, err := common.Tokenize(src, radarTokens, "radar", origin)
	if err != nil {
		return radarAst{}, err
	}
	r := common.NewReader(toks, radarTokens, "radar", origin)
	var ast radarAst

	newlines := func() {
		for r.Kind() == tNewline {
			r.I++
		}
	}
	endOfLine := func() {
		if r.Kind() == -1 {
			return
		}
		if r.Kind() != tNewline {
			r.Fail("a line break or the end of input")
		}
		newlines()
	}
	readLabel := func() (string, bool) {
		if !r.Accept(tOpen) {
			return "", false
		}
		txt := common.StringValue(r.Expect(tString))
		r.Expect(tClose)
		return txt, true
	}
	readEntry := func(detailed bool) entryAst {
		if !detailed {
			v, _ := strconv.ParseFloat(r.Expect(tNumber), 64)
			return entryAst{value: v}
		}
		axis := r.Expect(tID)
		r.Accept(tColon)
		v, _ := strconv.ParseFloat(r.Expect(tNumber), 64)
		return entryAst{axis: axis, hasAxis: true, value: v}
	}
	readCurve := func() curveAst {
		name := r.Expect(tID)
		lbl, hasLbl := readLabel()
		node := curveAst{name: name, label: lbl, hasLabel: hasLbl}
		r.Expect(tOpenBrace)
		newlines()
		if r.Kind() != tNumber && r.Kind() != tID {
			r.Fail("a number or an axis name")
		}
		detailed := r.Kind() == tID
		node.entries = append(node.entries, readEntry(detailed))
		for r.Accept(tComma) {
			newlines()
			node.entries = append(node.entries, readEntry(detailed))
		}
		newlines()
		r.Expect(tCloseBrace)
		return node
	}
	readAxis := func() axisAst {
		name := r.Expect(tID)
		lbl, hasLbl := readLabel()
		return axisAst{name: name, label: lbl, hasLabel: hasLbl}
	}
	readOption := func() optionAst {
		kind := r.Kind()
		name := r.Take()
		opt := optionAst{name: name}
		if kind == tShowLegend {
			opt.boolVal = r.Expect(tBoolean) == "true"
		} else if kind == tGraticule {
			opt.strVal = r.Expect(tGraticuleValue)
		} else {
			v, _ := strconv.ParseFloat(r.Expect(tNumber), 64)
			opt.numVal = v
		}
		return opt
	}
	isOption := func() bool {
		k := r.Kind()
		return k == tShowLegend || k == tTicks || k == tMax || k == tMin || k == tGraticule
	}

	newlines()
	if !r.Accept(tRadarColon) {
		r.Expect(tRadar)
		r.Accept(tColon)
	}
	newlines()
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
		case tAxis:
			r.I++
			for {
				ast.axes = append(ast.axes, readAxis())
				if !r.Accept(tComma) {
					break
				}
			}
		case tCurve:
			r.I++
			for {
				ast.curves = append(ast.curves, readCurve())
				if !r.Accept(tComma) {
					break
				}
			}
		default:
			if !isOption() {
				r.Fail("an axis, a curve, an option, a title, or a line break")
			}
			ast.options = append(ast.options, readOption())
			for r.Accept(tComma) {
				if !isOption() {
					r.Fail("an option")
				}
				ast.options = append(ast.options, readOption())
			}
		}
	}
	return ast, nil
}

func buildRadar(ast radarAst, title string) (*Model, error) {
	axes := make([]Axis, len(ast.axes))
	for i, a := range ast.axes {
		lbl := a.name
		if a.hasLabel {
			lbl = a.label
		}
		axes[i] = Axis{Name: a.name, Label: lbl}
	}

	curves := make([]Curve, len(ast.curves))
	for i, c := range ast.curves {
		var entries []float64
		if !c.entries[0].hasAxis {
			entries = make([]float64, len(c.entries))
			for j, e := range c.entries {
				entries[j] = e.value
			}
		} else {
			if len(axes) == 0 {
				return nil, invalid("Axes must be populated before curves for reference entries")
			}
			byAxis := make(map[string]float64, len(c.entries))
			for _, e := range c.entries {
				if e.hasAxis {
					if _, exists := byAxis[e.axis]; !exists {
						byAxis[e.axis] = e.value
					}
				}
			}
			entries = make([]float64, len(axes))
			for j, a := range axes {
				v, ok := byAxis[a.Name]
				if !ok {
					return nil, invalid("Missing entry for axis " + a.Label)
				}
				entries[j] = v
			}
		}
		lbl := c.name
		if c.hasLabel {
			lbl = c.label
		}
		curves[i] = Curve{Name: c.name, Label: lbl, Entries: entries}
	}

	opts := Options{ShowLegend: true, Ticks: 5, Min: 0, Graticule: "circle"}
	for _, o := range ast.options {
		switch o.name {
		case "showLegend":
			opts.ShowLegend = o.boolVal
		case "graticule":
			opts.Graticule = o.strVal
		case "ticks":
			opts.Ticks = o.numVal
		case "max":
			opts.HasMax = true
			opts.Max = o.numVal
		case "min":
			opts.Min = o.numVal
		}
	}
	if opts.Ticks > maxTicks {
		opts.Ticks = maxTicks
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
		Axes:     axes,
		Curves:   curves,
		Options:  opts,
	}, nil
}

const (
	radarSwatch = 12.0
	radarRow    = 26.0
	radarGap    = 24.0
)

type point struct{ x, y float64 }

func radarOption(config core.Config, key string, fallback, minVal, maxVal float64) float64 {
	cfg := types.ConfigRecord(config, "radar")
	if v, ok := types.ConfigNumber(cfg, key); ok && v >= minVal {
		return math.Min(v, maxVal)
	}
	return fallback
}

func relativeRadius(value, minVal, maxVal, radius float64) float64 {
	clipped := math.Min(math.Max(value, minVal), maxVal)
	scaled := radius * (clipped - minVal)
	if !math.IsInf(scaled, 0) && !math.IsNaN(scaled) {
		return scaled / (maxVal - minVal)
	}
	return radius * ((clipped - minVal) / (maxVal - minVal))
}

func closedRoundCurve(points []point, tension float64) string {
	n := len(points)
	var b strings.Builder
	b.WriteString("M" + svg.Num(points[0].x) + "," + svg.Num(points[0].y))
	for i := 0; i < n; i++ {
		p0 := points[(i-1+n)%n]
		p1 := points[i]
		p2 := points[(i+1)%n]
		p3 := points[(i+2)%n]
		b.WriteString(" C" + svg.Num(p1.x+(p2.x-p0.x)*tension) + "," + svg.Num(p1.y+(p2.y-p0.y)*tension) +
			" " + svg.Num(p2.x-(p3.x-p1.x)*tension) + "," + svg.Num(p2.y-(p3.y-p1.y)*tension) +
			" " + svg.Num(p2.x) + "," + svg.Num(p2.y))
	}
	b.WriteString(" Z")
	return b.String()
}

func polygonPoints(points []point) string {
	var b strings.Builder
	for i, p := range points {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(svg.Num(p.x) + "," + svg.Num(p.y))
	}
	return b.String()
}

func renderRadar(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
	natural := radarOption(config, "width", 320, 1, 4000)
	return common.FitWidth(rc, natural, 160, func(width float64, tight bool) core.Rendered {
		height := (radarOption(config, "height", 320, 1, 4000) * width) / natural
		return drawRadar(model, config, rc, width, height, tight)
	}), nil
}

func drawRadar(model *Model, config core.Config, rc *types.RenderContext, width, height float64, tight bool) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()

	axisScale := radarOption(config, "axisScaleFactor", 1, 0, 10)
	labelFactor := radarOption(config, "axisLabelFactor", 1.05, 0, 10)
	tension := radarOption(config, "curveTension", 0.17, 0, 1)
	radius := math.Min(width, height) / 2

	axes := model.Axes
	curves := model.Curves
	ticks := model.Options.Ticks
	graticule := model.Options.Graticule
	minVal := model.Options.Min
	count := len(axes)

	unit := make([]point, count)
	for i := range axes {
		angle := (2*math.Pi*float64(i))/float64(count) - math.Pi/2
		unit[i] = point{x: math.Cos(angle), y: math.Sin(angle)}
	}

	maxVal := model.Options.Max
	if !model.Options.HasMax {
		maxVal = math.Inf(-1)
		for _, c := range curves {
			for _, v := range c.Entries {
				if v > maxVal {
					maxVal = v
				}
			}
		}
	}

	x0 := -width/2 - radarOption(config, "marginLeft", 16, 0, 2000)
	x1 := width/2 + radarOption(config, "marginRight", 16, 0, 2000)
	y0 := -height/2 - radarOption(config, "marginTop", 16, 0, 2000)
	y1 := height/2 + radarOption(config, "marginBottom", 16, 0, 2000)

	grid := svg.NewLayer(rc)
	for i := 0; float64(i) < ticks; i++ {
		r := math.Min(radius, (radius*float64(i+1))/ticks)
		if graticule == "circle" {
			grid.Element("circle", ` r="`+svg.Num(r)+`"`)
		} else {
			pts := make([]point, len(unit))
			for j, u := range unit {
				pts[j] = point{x: u.x * r, y: u.y * r}
			}
			grid.Element("polygon", ` points="`+polygonPoints(pts)+`"`)
		}
	}

	var spokes strings.Builder
	labels := svg.NewLayer(rc)
	for i, u := range unit {
		reach := radius * axisScale
		spokes.WriteString(`M0,0L` + svg.Num(u.x*reach) + `,` + svg.Num(u.y*reach))
		lbl := text.LayoutLabel(axes[i].Label, true, false, measurer, small, 4000, 0, rc)
		at := radius*labelFactor + 6
		cx := u.x * at
		if u.x > 0.01 {
			cx += lbl.Width / 2
		} else if u.x < -0.01 {
			cx -= lbl.Width / 2
		}
		cy := u.y * at
		if u.y > 0.01 {
			cy += lbl.Height / 2
		} else if u.y < -0.01 {
			cy -= lbl.Height / 2
		}
		labels.Begin(` class="pele-axis-label" data-id="` + svg.EscText(axes[i].Name) + `"`)
		labels.Label(lbl, cx, cy, "", nil)
		labels.End()
		x0 = math.Min(x0, cx-lbl.Width/2)
		x1 = math.Max(x1, cx+lbl.Width/2)
		y0 = math.Min(y0, cy-lbl.Height/2)
		y1 = math.Max(y1, cy+lbl.Height/2)
	}

	shapes := svg.NewLayer(rc)
	for index, c := range curves {
		if len(c.Entries) != count {
			continue
		}
		pts := make([]point, count)
		for i, v := range c.Entries {
			r := relativeRadius(v, minVal, maxVal, radius)
			safe := 0.0
			if !math.IsInf(r, 0) && !math.IsNaN(r) {
				safe = r
			}
			pts[i] = point{x: unit[i].x * safe, y: unit[i].y * safe}
		}
		color := svg.SeriesColor(index)
		attrs := ` class="pele-curve" data-id="` + svg.EscText(c.Name) + `" fill="` + color + `" stroke="` + color + `"`
		if graticule == "circle" {
			shapes.Element("path", attrs+` d="`+closedRoundCurve(pts, tension)+`"`)
		} else {
			shapes.Element("polygon", attrs+` points="`+polygonPoints(pts)+`"`)
		}
	}

	var legend []text.Label
	if model.Options.ShowLegend {
		legend = make([]text.Label, len(curves))
		for i, c := range curves {
			legend[i] = text.LayoutLabel(c.Label, true, false, measurer, small, 4000, 0, rc)
		}
	}
	legendWidth := 0.0
	for _, lbl := range legend {
		if lbl.Width > legendWidth {
			legendWidth = lbl.Width
		}
	}
	legendHeight := float64(len(legend)) * radarRow
	legendX := x1 + radarGap
	legendTop := -legendHeight / 2
	if tight {
		legendX = -(radarSwatch + 8 + legendWidth) / 2
		legendTop = y1 + radarGap/2
	}
	if len(legend) > 0 && tight {
		x0 = math.Min(x0, legendX)
		x1 = math.Max(x1, -legendX)
		y1 = legendTop + legendHeight
	} else if len(legend) > 0 {
		x1 = legendX + radarSwatch + 8 + legendWidth
		y0 = math.Min(y0, -legendHeight/2)
		y1 = math.Max(y1, legendHeight/2)
	}
	legendOut := svg.NewLayer(rc)
	for index, lbl := range legend {
		y := legendTop + float64(index)*radarRow + radarRow/2
		color := svg.SeriesColor(index)
		legendOut.Begin(` class="pele-legend-item" data-id="` + svg.EscText(curves[index].Name) + `"`)
		legendOut.Rect(legendX, y-radarSwatch/2, radarSwatch, radarSwatch, 2, ` fill="`+color+`" fill-opacity="0.4" stroke="`+color+`"`)
		legendOut.Label(lbl, legendX+radarSwatch+8+lbl.Width/2, y, "", nil)
		legendOut.End()
	}

	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, common.TitleRoom(rc), text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 8
	}
	bodyWidth := math.Max(x1-x0, title.Width)
	totalWidth := int(math.Ceil(bodyWidth + 2*pad))
	totalHeight := int(math.Ceil(y1 - y0 + titleHeight + 2*pad))
	origin := `translate(` + svg.Num(pad+(bodyWidth-(x1-x0))/2-x0) + `,` + svg.Num(pad+titleHeight-y0) + `)`
	smallStr := svg.Num(small)

	content := svg.NewLayer(rc)
	content.Label(title, float64(totalWidth)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	content.Begin(` transform="` + origin + `"`)
	if grid.Len() > 0 {
		content.Group(` class="pele-graticule" fill="none" stroke="var(--_a)"`, grid)
	}
	if spokes.Len() > 0 {
		content.Element("path", ` class="pele-axes" d="`+spokes.String()+`" fill="none" stroke="var(--_b)"`)
	}
	if shapes.Len() > 0 {
		content.Group(` class="pele-curves" fill-opacity="0.2" stroke-width="1.5" stroke-linejoin="round"`, shapes)
	}
	if labels.Len() > 0 {
		content.Group(` class="pele-axis-labels" font-size="`+smallStr+`"`, labels)
	}
	if legendOut.Len() > 0 {
		content.Group(` class="pele-legend" font-size="`+smallStr+`"`, legendOut)
	}
	content.End()

	return content.Document("radar", totalWidth, totalHeight, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil)
}

// Diagram is the radar chart type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeRadar,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		ast, err := parseRadar(in.Source, origin)
		if err != nil {
			return nil, err
		}
		return buildRadar(ast, in.Title)
	},
	Render: renderRadar,
}
