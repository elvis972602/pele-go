// Package cynefin implements Cynefin diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package cynefin

import (
	"math"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const (
	tKeywordColon = iota
	tKeyword
	tArrow
	tColon
	tDomain
	tAccDescr
	tAccTitle
	tTitle
	tString
	tNewline
)

var reDomain = jsstr.Regexp(`^(?:complex|complicated|clear|chaotic|confusion)`)

var cynefinTokens = []*common.TokenType{
	{Name: "cynefin-beta:", Literal: "cynefin-beta:"},
	common.Keyword("cynefin-beta"),
	{Name: "-->", Literal: "-->"},
	{Name: ":", Literal: ":"},
	{Name: "DOMAIN_NAME", Pattern: reDomain},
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

type domainBlockAst struct {
	domain string
	items  []string
}

type transitionAst struct {
	from  string
	to    string
	label string
}

type cynefinAst struct {
	title       string
	accTitle    string
	accDescr    string
	domains     []domainBlockAst
	transitions []transitionAst
}

// Domain represents a Cynefin domain and its items.
type Domain struct {
	Name  string
	Items []string
}

// Transition represents a directed transition between domains.
type Transition struct {
	From  string
	To    string
	Label string
}

// Model is a parsed Cynefin diagram.
//
// It corresponds to CynefinModel in upstream Pele.
type Model struct {
	Title       string
	AccTitle    string
	AccDescr    string
	Domains     *core.Map[string, *Domain]
	Transitions []Transition
}

var (
	reLeadWS   = jsstr.Regexp(`^\s+`)
	reLineLead = jsstr.Regexp(`\n\s+`)
)

func parseCynefin(src string, origin *srcpos.Origin) (cynefinAst, error) {
	toks, err := common.Tokenize(src, cynefinTokens, "cynefin", origin)
	if err != nil {
		return cynefinAst{}, err
	}
	r := common.NewReader(toks, cynefinTokens, "cynefin", origin)
	var ast cynefinAst

	skipLines := func() {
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
		skipLines()
	}

	skipLines()
	if r.Kind() != tKeyword && r.Kind() != tKeywordColon {
		r.Fail("'cynefin-beta'")
	}
	r.I++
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
		case tDomain:
			name := r.Take()
			if r.Accept(tArrow) {
				tr := transitionAst{from: name, to: r.Expect(tDomain)}
				if r.Accept(tColon) {
					tr.label = common.StringValue(r.Expect(tString))
				}
				endOfLine()
				ast.transitions = append(ast.transitions, tr)
				break
			}
			block := domainBlockAst{domain: name}
			skipLines()
			for r.Kind() == tString {
				block.items = append(block.items, common.StringValue(r.Take()))
				skipLines()
			}
			ast.domains = append(ast.domains, block)
		default:
			r.Fail("a domain, a transition, a title, or a line break")
		}
	}
	return ast, nil
}

func buildCynefin(ast cynefinAst, title string) *Model {
	domains := core.NewMap[string, *Domain]()
	for _, b := range ast.domains {
		items := make([]string, len(b.items))
		copy(items, b.items)
		domains.Set(b.domain, &Domain{Name: b.domain, Items: items})
	}
	var transitions []Transition
	for _, tr := range ast.transitions {
		if tr.from != tr.to {
			transitions = append(transitions, Transition{From: tr.from, To: tr.to, Label: tr.label})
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
		Title:       t,
		AccTitle:    accT,
		AccDescr:    accD,
		Domains:     domains,
		Transitions: transitions,
	}
}

// mulberry32, one step.
func seededRandom(seed int32) float64 {
	t := uint32(seed) + 0x6d2b79f5
	t = (t ^ (t >> 15)) * (t | 1)
	t ^= t + (t^(t>>7))*(t|61)
	return float64(t^(t>>14)) / 4294967296.0
}

func hashString(str string) int32 {
	var hash int32
	for _, r := range jsstr.EncodeUTF16(str) {
		hash = (hash << 5) - hash + int32(r)
	}
	return hash
}

func resolveSeed(configured float64, hasConfigured bool, id string) int32 {
	if hasConfigured && !math.IsNaN(configured) && !math.IsInf(configured, 0) && configured != 0 {
		return int32(int64(configured))
	}
	return hashString(id)
}

type waveOptions struct {
	segments     int
	vertical     bool
	pointStep    int32
	controlStep  int32
	controlShift int32
	pinStart     bool
	pinEnd       bool
}

var (
	foldWave    = waveOptions{segments: 4, vertical: true, pointStep: 17, controlStep: 31, controlShift: 7, pinEnd: true}
	horizonWest = waveOptions{segments: 4, vertical: false, pointStep: 23, controlStep: 37, controlShift: 11, pinEnd: true}
	horizonEast = waveOptions{segments: 4, vertical: false, pointStep: 23, controlStep: 37, controlShift: 11, pinStart: true}
)

func wave(from, to, center float64, seed int32, amplitude float64, o waveOptions) []float64 {
	step := (to - from) / float64(o.segments)
	along := make([]float64, o.segments+1)
	across := make([]float64, o.segments+1)
	for i := 0; i <= o.segments; i++ {
		pinned := (i == 0 && o.pinStart) || (i == o.segments && o.pinEnd)
		along[i] = from + float64(i)*step
		if pinned {
			across[i] = center
		} else {
			across[i] = center + seededRandom(seed+int32(i)*o.pointStep)*amplitude*2 - amplitude
		}
	}
	var out []float64
	if o.vertical {
		out = append(out, across[0], along[0])
	} else {
		out = append(out, along[0], across[0])
	}
	for i := 0; i < o.segments; i++ {
		mid := (along[i] + along[i+1]) / 2
		sign := 1.0
		if i%2 != 0 {
			sign = -1
		}
		offset := amplitude * 1.5 * sign * seededRandom(seed+int32(i)*o.controlStep+o.controlShift)
		if o.vertical {
			out = append(out, across[i]+offset, mid, across[i+1]-offset, mid, across[i+1], along[i+1])
		} else {
			out = append(out, mid, across[i]+offset, mid, across[i+1]-offset, along[i+1], across[i+1])
		}
	}
	return out
}

func cliff(cx, top, bottom, amplitude float64) []float64 {
	h := bottom - top
	return []float64{
		cx, top,
		cx + amplitude, top + h*0.2, cx - amplitude*1.5, top + h*0.55, cx + amplitude*0.5, top + h*0.75,
		cx - amplitude, top + h*0.85, cx + amplitude*0.3, top + h*0.95, cx, bottom,
	}
}

func forward(curve []float64) string {
	var b strings.Builder
	for i := 2; i < len(curve); i += 6 {
		b.WriteString("C" + svg.Num(curve[i]) + "," + svg.Num(curve[i+1]) + " " + svg.Num(curve[i+2]) + "," + svg.Num(curve[i+3]) + " " + svg.Num(curve[i+4]) + "," + svg.Num(curve[i+5]))
	}
	return b.String()
}

func backward(curve []float64) string {
	var b strings.Builder
	for i := len(curve) - 6; i >= 2; i -= 6 {
		b.WriteString("C" + svg.Num(curve[i+2]) + "," + svg.Num(curve[i+3]) + " " + svg.Num(curve[i]) + "," + svg.Num(curve[i+1]) + " " + svg.Num(curve[i-2]) + "," + svg.Num(curve[i-1]))
	}
	return b.String()
}

func curvePath(curve []float64) string {
	return "M" + svg.Num(curve[0]) + "," + svg.Num(curve[1]) + forward(curve)
}

func ellipsePath(cx, cy, rx, ry float64) string {
	r := svg.Num(rx) + "," + svg.Num(ry)
	return "M" + svg.Num(cx-rx) + "," + svg.Num(cy) + "A" + r + " 0 1,1 " + svg.Num(cx+rx) + "," + svg.Num(cy) + "A" + r + " 0 1,1 " + svg.Num(cx-rx) + "," + svg.Num(cy) + "Z"
}

type quadSpec struct {
	name  string
	col   int
	row   int
	color int
}

var quadrants = [4]quadSpec{
	{"complex", 0, 0, 0},
	{"complicated", 1, 0, 1},
	{"chaotic", 0, 1, 3},
	{"clear", 1, 1, 2},
}

const confusionColor = 4

var domainMeta = map[string][3]string{
	"complex":     {"Complex", "Probe → Sense → Respond", "Emergent Practices"},
	"complicated": {"Complicated", "Sense → Analyse → Respond", "Good Practices"},
	"clear":       {"Clear", "Sense → Categorise → Respond", "Best Practices"},
	"chaotic":     {"Chaotic", "Act → Sense → Respond", "Novel Practices"},
	"confusion":   {"Confusion", "", "Disorder"},
}

const (
	maxConfusionItems = 3
	itemMaxWidth      = 200.0
	itemPadX          = 10.0
	itemPadY          = 4.0
	itemGap           = 6.0
	headGap           = 10.0
	margin            = 20.0
	clearance         = 10.0
)

type badgeItem struct {
	text     string
	label    text.Label
	w, h     float64
	overflow bool
}

type blockItem struct {
	name      string
	title     text.Label
	subtitles []text.Label
	badges    []badgeItem
	w, h      float64
	cx, cy    float64
}

func setting(cfg core.Config, key string, fallback, minV, maxV float64) (float64, bool) {
	sub := types.ConfigRecord(cfg, "cynefin")
	if v, ok := types.ConfigNumber(sub, key); ok && v >= minV && v <= maxV {
		return v, true
	}
	return fallback, false
}

func renderCynefin(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.8125)
	itemSize := jsmath.Round(size * 0.875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	icons := rc.Icons
	showDescriptions := true
	if sub := types.ConfigRecord(config, "cynefin"); sub != nil {
		if b, ok := types.ConfigBool(sub, "showDomainDescriptions"); ok {
			showDescriptions = b
		}
	}
	amplitude, _ := setting(config, "boundaryAmplitude", 8, 0, 50)
	seedVal, hasSeed := setting(config, "seed", 0, -1e15, 1e15)
	seed := resolveSeed(seedVal, hasSeed, rc.Options.EffectiveIDPrefix())
	itemLine := jsmath.Round(itemSize * 1.5)

	makeBadge := func(txt string, overflow bool) badgeItem {
		lbl := text.LayoutLabel(txt, true, false, measurer, itemSize, itemMaxWidth, 0, rc)
		return badgeItem{
			text:     txt,
			label:    lbl,
			w:        lbl.Width + 2*itemPadX,
			h:        math.Max(lbl.Height, itemLine) + 2*itemPadY,
			overflow: overflow,
		}
	}

	makeBlock := func(name string) *blockItem {
		meta := domainMeta[name]
		title := text.LayoutLabel(meta[0], true, false, measurer, size, 4000, text.StyleBold, rc)
		var subtitles []text.Label
		if showDescriptions {
			for _, txt := range [2]string{meta[1], meta[2]} {
				if txt != "" {
					subtitles = append(subtitles, text.LayoutLabel(txt, true, false, measurer, small, 4000, text.StyleItalic, rc))
				}
			}
		}
		var items []string
		if d, ok := model.Domains.Get(name); ok && d != nil {
			items = d.Items
		}
		shown := len(items)
		if name == "confusion" && shown > maxConfusionItems {
			shown = maxConfusionItems
		}
		var badges []badgeItem
		for i := 0; i < shown; i++ {
			badges = append(badges, makeBadge(items[i], false))
		}
		if shown < len(items) {
			more := len(items) - shown
			badges = append(badges, makeBadge("+"+svg.Num(float64(more))+" more", true))
		}
		w := title.Width
		h := title.Height
		for _, s := range subtitles {
			w = math.Max(w, s.Width)
			h += s.Height
		}
		if len(badges) > 0 {
			h += headGap - itemGap
		}
		for _, b := range badges {
			w = math.Max(w, b.w)
			h += itemGap + b.h
		}
		return &blockItem{name: name, title: title, subtitles: subtitles, badges: badges, w: w, h: h}
	}

	qBlocks := make([]*blockItem, 4)
	for i, q := range quadrants {
		qBlocks[i] = makeBlock(q.name)
	}
	confusion := makeBlock("confusion")
	rx := math.Max(88, confusion.w*0.71+8)
	ry := math.Max(64, confusion.h*0.71+6)

	cfgW, _ := setting(config, "width", 640, 100, 10000)
	cfgH, _ := setting(config, "height", 440, 100, 10000)
	quadW := cfgW / 2
	quadH := cfgH / 2
	for _, b := range qBlocks {
		quadW = math.Max(quadW, b.w+2*margin)
		quadH = math.Max(quadH, b.h+2*margin)
	}
	for _, b := range qBlocks {
		dx := (quadW - b.w) / 2
		dy := (quadH - b.h) / 2
		ex := dx / (rx + clearance)
		ey := dy / (ry + clearance)
		if ex*ex+ey*ey >= 1 {
			continue
		}
		wider := b.w + 2*(rx+clearance)
		taller := b.h + 2*(ry+clearance)
		if wider*quadH <= quadW*taller {
			quadW = math.Max(quadW, wider)
		} else {
			quadH = math.Max(quadH, taller)
		}
	}

	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, 4000, text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 12
	}
	width := 2 * quadW
	height := 2 * quadH
	x0 := pad
	y0 := pad + titleHeight
	cx := x0 + quadW
	cy := y0 + quadH
	right := x0 + width
	bottom := y0 + height

	fold := wave(y0, cy, cx, seed, amplitude, foldWave)
	west := wave(x0, cx, cy, seed+100, amplitude, horizonWest)
	east := wave(cx, right, cy, seed+200, amplitude, horizonEast)
	drop := cliff(cx, cy, bottom, width*0.03)
	at := func(curve []float64, end bool) string {
		if end {
			return svg.Num(curve[len(curve)-2]) + "," + svg.Num(curve[len(curve)-1])
		}
		return svg.Num(curve[0]) + "," + svg.Num(curve[1])
	}

	regions := map[string]string{
		"complex":     "M" + svg.Num(x0) + "," + svg.Num(y0) + "L" + at(fold, false) + forward(fold) + backward(west) + "Z",
		"complicated": "M" + at(fold, false) + "L" + svg.Num(right) + "," + svg.Num(y0) + "L" + at(east, true) + backward(east) + backward(fold) + "Z",
		"chaotic":     "M" + at(west, false) + forward(west) + forward(drop) + "L" + svg.Num(x0) + "," + svg.Num(bottom) + "Z",
		"clear":       "M" + at(east, false) + forward(east) + "L" + svg.Num(right) + "," + svg.Num(bottom) + "L" + at(drop, true) + backward(drop) + "Z",
	}

	fills := svg.NewLayer(rc)
	for _, q := range quadrants {
		fills.Element("path", ` class="pele-cynefin-region" data-id="`+q.name+`" d="`+regions[q.name]+`" fill="`+svg.SeriesColor(q.color)+`" fill-opacity="0.14"`)
	}
	boundaries := `<g class="pele-cynefin-boundaries" fill="none" stroke="var(--_b)" stroke-dasharray="6 3">` +
		`<path d="` + curvePath(fold) + `"/><path d="` + curvePath(west) + `"/><path d="` + curvePath(east) + `"/>` +
		`<path class="pele-cynefin-cliff" d="` + curvePath(drop) + `" stroke="var(--_l)" stroke-width="2" stroke-dasharray="none" stroke-linecap="round"/></g>`
	oval := ellipsePath(cx, cy, rx, ry)
	ellipse := `<path d="` + oval + `" fill="var(--_bg)"/>` +
		`<path class="pele-cynefin-region" data-id="confusion" d="` + oval + `" fill="` + svg.SeriesColor(confusionColor) + `" fill-opacity="0.18" stroke="var(--_b)" stroke-dasharray="4 2"/>`

	smallStr := svg.Num(small)
	itemSizeStr := svg.Num(itemSize)
	drawBlock := func(b *blockItem) string {
		y := b.cy - b.h/2
		var out strings.Builder
		out.WriteString(svg.LabelSVG(b.title, b.cx, y+b.title.Height/2, ` class="pele-label" font-weight="var(--_hw)"`, nil))
		y += b.title.Height
		for _, s := range b.subtitles {
			out.WriteString(svg.LabelSVG(s, b.cx, y+s.Height/2, ` class="pele-cynefin-subtitle" font-size="`+smallStr+`" font-style="italic" fill="var(--_m)"`, nil))
			y += s.Height
		}
		y += headGap - itemGap
		for _, item := range b.badges {
			y += itemGap
			cls := ` class="pele-node"`
			idAttr := ` data-id="` + svg.EscText(item.text) + `"`
			dash := ""
			lblFill := ""
			if item.overflow {
				cls = ` class="pele-node pele-cynefin-overflow"`
				idAttr = ""
				dash = ` stroke-dasharray="3 2"`
				lblFill = ` fill="var(--_m)"`
			}
			out.WriteString(`<g` + cls + idAttr + `>` +
				`<rect x="` + svg.Num(b.cx-item.w/2) + `" y="` + svg.Num(y) + `" width="` + svg.Num(item.w) + `" height="` + svg.Num(item.h) +
				`" fill="var(--_bg)" stroke="var(--_b)"` + dash + svg.Rounded + `/>` +
				svg.LabelSVG(item.label, b.cx, y+item.h/2, ` class="pele-label" font-size="`+itemSizeStr+`"`+lblFill, icons) +
				`</g>`)
			y += item.h
		}
		return `<g class="pele-cynefin-domain" data-id="` + b.name + `">` + out.String() + `</g>`
	}

	blocks := make(map[string]*blockItem, 5)
	domains := svg.NewLayer(rc)
	for i, q := range quadrants {
		b := qBlocks[i]
		b.cx = x0 + quadW*(float64(q.col)+0.5)
		b.cy = y0 + quadH*(float64(q.row)+0.5)
		blocks[q.name] = b
		domains.Raw(drawBlock(b))
	}
	confusion.cx = cx
	confusion.cy = cy
	blocks["confusion"] = confusion
	domains.Raw(drawBlock(confusion))

	inside := func(b *blockItem, x, y float64) bool {
		if b == confusion {
			ex := (x - cx) / (rx + 4)
			ey := (y - cy) / (ry + 4)
			return ex*ex+ey*ey <= 1
		}
		return math.Abs(x-b.cx) <= b.w/2+8 && math.Abs(y-b.cy) <= b.h/2+8
	}

	edges := svg.NewLayer(rc)
	seen := make(map[string]int)
	for _, tr := range model.Transitions {
		from := blocks[tr.From]
		to := blocks[tr.To]
		if from == nil || to == nil || from == to {
			continue
		}
		key := tr.From + " " + tr.To
		if tr.From > tr.To {
			key = tr.To + " " + tr.From
		}
		repeat := seen[key]
		seen[key] = repeat + 1

		dx := to.cx - from.cx
		dy := to.cy - from.cy
		l := math.Hypot(dx, dy)
		if l == 0 {
			l = 1
		}
		mx := (from.cx + to.cx) / 2
		my := (from.cy + to.cy) / 2
		outward := -1.0
		if -dy*(mx-cx)+dx*(my-cy) >= 0 {
			outward = 1
		}
		nx := (-dy / l) * outward
		ny := (dx / l) * outward
		diagonal := from != confusion && to != confusion && math.Abs(dx) > 1 && math.Abs(dy) > 1
		bow := l * 0.15
		if diagonal {
			bow = 2 * (math.Hypot(rx*nx, ry*ny) + 16)
		}
		bow += float64(repeat) * 56
		px := mx + nx*bow
		py := my + ny*bow
		point := func(t float64) (float64, float64) {
			u := 1 - t
			return u*u*from.cx + 2*u*t*px + t*t*to.cx, u*u*from.cy + 2*u*t*py + t*t*to.cy
		}
		crossing := func(b *blockItem, lo, hi float64, leaving bool) float64 {
			for i := 0; i < 16; i++ {
				mid := (lo + hi) / 2
				x, y := point(mid)
				if inside(b, x, y) == leaving {
					lo = mid
				} else {
					hi = mid
				}
			}
			return (lo + hi) / 2
		}
		const steps = 48
		i := 1
		for i <= steps {
			x, y := point(float64(i) / steps)
			if !inside(from, x, y) {
				break
			}
			i++
		}
		if i > steps {
			continue
		}
		t0 := crossing(from, float64(i-1)/steps, float64(i)/steps, true)
		for i <= steps {
			x, y := point(float64(i) / steps)
			if inside(to, x, y) {
				break
			}
			i++
		}
		t1 := 1.0
		if i <= steps {
			t1 = crossing(to, float64(i-1)/steps, float64(i)/steps, false)
		}
		sx, sy := point(t0)
		ex, ey := point(t1)
		blossom := func(a, b, c float64) float64 {
			return (1-t0)*(1-t1)*a + ((1-t0)*t1+t0*(1-t1))*b + t0*t1*c
		}
		qx := blossom(from.cx, px, to.cx)
		qy := blossom(from.cy, py, to.cy)
		el := math.Hypot(ex-qx, ey-qy)
		if el == 0 {
			el = 1
		}
		ux := (ex - qx) / el
		uy := (ey - qy) / el
		head := svg.Marker("arrow_point", ex, ey, ux, uy, "var(--_l)", "")
		trim := svg.MarkerTrim("arrow_point")
		ex -= ux * trim
		ey -= uy * trim

		lblStr := ""
		if tr.Label != "" {
			lbl := text.LayoutLabel(tr.Label, true, false, measurer, small, itemMaxWidth, 0, rc)
			lx, ly := point((t0 + t1) / 2)
			away := (math.Abs(nx)*lbl.Width)/2 + (math.Abs(ny)*lbl.Height)/2 + 6
			half := lbl.Width/2 + 4
			tx := math.Min(math.Max(lx+nx*away, x0+half), math.Max(right-half, x0+half))
			lblStr = svg.LabelSVG(lbl, tx, ly+ny*away, ` class="pele-edge-label" font-size="`+smallStr+`"`, icons)
		}
		edges.Begin(` class="pele-edge" data-id="` + tr.From + `-` + tr.To + `"`)
		edges.Path(`M`+svg.Num(sx)+`,`+svg.Num(sy)+`Q`+svg.Num(qx)+`,`+svg.Num(qy)+` `+svg.Num(ex)+`,`+svg.Num(ey), ` fill="none" stroke="var(--_l)"`)
		edges.Raw(head)
		edges.Raw(lblStr)
		edges.End()
	}

	totalWidth := int(math.Ceil(math.Max(width, title.Width) + 2*pad))
	totalHeight := int(math.Ceil(height + titleHeight + 2*pad))
	content := svg.NewLayer(rc)
	content.Label(title, x0+width/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	content.Group(` class="pele-cynefin-regions"`, fills)
	content.Raw(boundaries)
	content.Raw(ellipse)
	content.Append(domains)
	if edges.Len() > 0 {
		content.Group(` class="pele-edges"`, edges)
	}

	return content.Document("cynefin", totalWidth, totalHeight, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil), nil
}

// Diagram is the cynefin diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeCynefin,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		ast, err := parseCynefin(in.Source, origin)
		if err != nil {
			return nil, err
		}
		return buildCynefin(ast, in.Title), nil
	},
	Render: renderCynefin,
}
