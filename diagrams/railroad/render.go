package railroad

import (
	"math"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const (
	kindTerminal = iota
	kindNonTerminal
	kindSpecial
	kindSequence
	kindChoice
	kindBypass
	kindLoop
	kindFolded
)

type box struct {
	kind  int
	width float64
	up    float64
	down  float64
	kids  []*box
	text  string
	id    string
	reach float64
}

type metrics struct {
	measurer core.TextMeasurer
	size     float64
	padding  float64
	height   float64
	gap      float64
	sep      float64
	arc      float64
}

const (
	rrLead      = 12.0
	rrHeadGap   = 6.0
	rrRuleGap   = 18.0
	rrCountSize = 12.0
	rrArrow     = 7.0
)

func rrOption(config core.Config, key string, fallback, maxV float64) float64 {
	sub := types.ConfigRecord(config, "railroad")
	if v, ok := types.ConfigNumber(sub, key); ok && v >= 0 {
		return math.Min(v, maxV)
	}
	return fallback
}

var (
	reControl = jsstr.Regexp(`[\n\r\t]`)
	reSpaces  = jsstr.Regexp(`^ +$`)
)

func shown(s string) string {
	if strings.Contains(s, "¶ß") {
		s = entity.DecodeEntities(strings.ReplaceAll(s, "&", "&amp;"))
	}
	return reControl.ReplaceAllStringFunc(s, func(c string) string {
		switch c {
		case "\n":
			return `\n`
		case "\r":
			return `\r`
		default:
			return `\t`
		}
	})
}

func reverseBoxes(list []*box, from int) {
	for i, j := from, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
}

func reverseFloats(list []float64, from int) {
	for i, j := from, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
}

func even(v float64) float64 {
	return math.Ceil(v/2) * 2
}

func leafBox(kind int, txt, id string, style int, m *metrics) *box {
	half := m.height / 2
	width := math.Max(even(m.measurer.Width(txt, m.size, style)+2*m.padding), m.height)
	return &box{kind: kind, width: width, up: half, down: half, text: txt, id: id}
}

func countLabel(minV int, maxV float64) string {
	if math.IsInf(maxV, 1) && minV <= 1 {
		return ""
	}
	fmtVal := func(v float64) string {
		if !math.IsInf(v, 0) && !math.IsNaN(v) {
			return strconv.FormatInt(int64(v), 10)
		}
		return "∞"
	}
	if float64(minV) == maxV {
		return fmtVal(float64(minV)) + "×"
	}
	if math.IsInf(maxV, 1) {
		return "≥" + fmtVal(float64(minV)) + "×"
	}
	if minV == 0 {
		return "≤" + fmtVal(maxV) + "×"
	}
	return fmtVal(float64(minV)) + "–" + fmtVal(maxV) + "×"
}

func below(offset float64, above, branch *box, m *metrics) float64 {
	return math.Max(offset+above.down+m.sep+branch.up, 2*m.arc)
}

func bypassBox(kid *box, m *metrics) *box {
	reach := math.Max(kid.up+m.sep, 2*m.arc)
	return &box{kind: kindBypass, width: kid.width + 4*m.arc, up: reach, down: kid.down, kids: []*box{kid}, reach: reach}
}

func foldNode(root *Node, build func(n *Node, kids []*box) *box) *box {
	nodes := []*Node{root}
	lists := [][]*Node{root.children()}
	done := [][]*box{nil}
	for {
		top := len(nodes) - 1
		results := done[top]
		if len(results) < len(lists[top]) {
			child := lists[top][len(results)]
			nodes = append(nodes, child)
			lists = append(lists, child.children())
			done = append(done, nil)
		} else {
			val := build(nodes[top], results)
			if top == 0 {
				return val
			}
			nodes = nodes[:top]
			lists = lists[:top]
			done = done[:top]
			done[top-1] = append(done[top-1], val)
		}
	}
}

func measure(root *Node, m *metrics, room float64) *box {
	budgets := make(map[*Node]float64)
	if !math.IsInf(room, 1) {
		type item struct {
			n *Node
			w float64
		}
		pending := []item{{root, room}}
		for i := 0; i < len(pending); i++ {
			it := pending[i]
			budgets[it.n] = it.w
			around := 0.0
			switch it.n.Type {
			case NodeChoice, NodeOptional:
				around = 4 * m.arc
			case NodeRepetition:
				if it.n.Min == 0 {
					around = 6 * m.arc
				} else {
					around = 2 * m.arc
				}
			case NodeSequence:
				around = 6 * m.arc
			}
			for _, child := range it.n.children() {
				pending = append(pending, item{child, math.Max(40, it.w-around)})
			}
		}
	}
	return foldNode(root, func(n *Node, kids []*box) *box {
		r := math.Inf(1)
		if b, ok := budgets[n]; ok {
			r = b
		}
		switch n.Type {
		case NodeTerminal:
			t := shown(n.Value)
			if reSpaces.MatchString(t) {
				t = strings.Repeat("␣", len(t))
			}
			return leafBox(kindTerminal, t, "", text.StyleMono, m)
		case NodeNonTerminal:
			return leafBox(kindNonTerminal, shown(n.Name), n.Name, 0, m)
		case NodeSpecial:
			return leafBox(kindSpecial, "? "+shown(n.Text)+" ?", "", text.StyleItalic, m)
		case NodeSequence:
			w := math.Max(0, float64(len(kids)-1)) * m.gap
			up, down := 0.0, 0.0
			for _, kid := range kids {
				w += kid.width
				up = math.Max(up, kid.up)
				down = math.Max(down, kid.down)
			}
			seq := &box{kind: kindSequence, width: w, up: up, down: down, kids: kids}
			if w <= r || len(kids) < 2 {
				return seq
			}
			var rows []*box
			var row []*box
			rowW := 0.0
			flush := func() {
				rup, rdown := 0.0, 0.0
				for _, kid := range row {
					rup = math.Max(rup, kid.up)
					rdown = math.Max(rdown, kid.down)
				}
				rows = append(rows, &box{kind: kindSequence, width: rowW, up: rup, down: rdown, kids: row})
				row = nil
				rowW = 0
			}
			limit := math.Max(40, r-6*m.arc)
			for _, kid := range kids {
				if len(row) > 0 && rowW+m.gap+kid.width > limit {
					flush()
				}
				if len(row) > 0 {
					rowW += m.gap
				}
				rowW += kid.width
				row = append(row, kid)
			}
			flush()
			if len(rows) < 2 {
				return seq
			}
			foldedW, offset := 0.0, 0.0
			for i, rw := range rows {
				foldedW = math.Max(foldedW, rw.width)
				if i > 0 {
					offset += rows[i-1].down + math.Max(m.sep, 2*m.arc) + rw.up
				}
			}
			return &box{kind: kindFolded, width: foldedW + 6*m.arc, up: rows[0].up, down: offset + rows[len(rows)-1].down, kids: rows}
		case NodeChoice:
			inner, offset := 0.0, 0.0
			for i, kid := range kids {
				inner = math.Max(inner, kid.width)
				if i > 0 {
					offset = below(offset, kids[i-1], kid, m)
				}
			}
			up, down := 0.0, 0.0
			if len(kids) > 0 {
				up = kids[0].up
				down = offset + kids[len(kids)-1].down
			}
			return &box{kind: kindChoice, width: inner + 4*m.arc, up: up, down: down, kids: kids}
		case NodeOptional:
			return bypassBox(kids[0], m)
		default: // NodeRepetition
			kid := kids[0]
			if n.Min == 1 && n.Max == 1 {
				return kid
			}
			txt := countLabel(n.Min, n.Max)
			reach := math.Max(kid.down+m.sep, 2*m.arc)
			lblW := 0.0
			if txt != "" {
				lblW = even(m.measurer.Width(txt, rrCountSize, 0))
			}
			extra := rrArrow/2 + 1
			if txt != "" {
				extra = rrCountSize + 6
			}
			loop := &box{
				kind:  kindLoop,
				width: math.Max(kid.width, lblW) + 2*m.arc,
				up:    kid.up,
				down:  reach + extra,
				kids:  []*box{kid},
				text:  txt,
				reach: reach,
			}
			if n.Min == 0 {
				return bypassBox(loop, m)
			}
			return loop
		}
	})
}

func renderRailroad(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
	return common.Tighten(rc, func(tight bool) core.Rendered {
		return draw(model, config, rc, tight)
	}), nil
}

func draw(model *Model, config core.Config, rc *types.RenderContext, tight bool) core.Rendered {
	base := rc.Options.EffectiveFontSize()
	fontSize := rrOption(config, "fontSize", 0, 200)
	size := fontSize
	if size == 0 {
		size = jsmath.Round(base * 0.875)
	}
	headSize := fontSize
	if headSize == 0 {
		headSize = base
	}
	padding := rrOption(config, "padding", -1, 200)
	lineHeight := jsmath.Round(size * 1.5)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	padVal := padding
	if padVal < 0 {
		padVal = 12
	}
	hExtra := 2 * padding
	if padding < 0 {
		hExtra = 9
	}
	gap := rrOption(config, "horizontalSeparation", 16, 500)
	if tight && gap > 12 {
		gap = 12
	}
	arc := rrOption(config, "arcRadius", 10, 200)
	if tight && arc > 6 {
		arc = 6
	}
	m := &metrics{
		measurer: measurer,
		size:     size,
		padding:  padVal,
		height:   even(lineHeight + hExtra),
		gap:      gap,
		sep:      rrOption(config, "verticalSeparation", 10, 500),
		arc:      arc,
	}
	showMarkers := true
	if sub := types.ConfigRecord(config, "railroad"); sub != nil {
		if b, ok := types.ConfigBool(sub, "showMarkers"); ok {
			showMarkers = b
		}
	}
	radius := 0.0
	if showMarkers {
		radius = rrOption(config, "markerRadius", 4, 50)
	}
	strokeWidth := rrOption(config, "strokeWidth", 0, 20)
	stroke := ""
	if strokeWidth > 0 {
		stroke = ` stroke-width="` + svg.Num(strokeWidth) + `"`
	}
	pad := rc.Options.EffectivePadding()

	A := svg.Num(arc)
	turn := func(sweep, dx, dy string) string {
		return "a" + A + "," + A + " 0 0 " + sweep + " " + dx + A + "," + dy + A
	}
	eastToSouth := turn("1", "", "")
	southToEast := turn("0", "", "")
	eastToNorth := turn("0", "", "-")
	northToEast := turn("1", "", "-")
	loopDown := turn("0", "-", "")
	loopUp := turn("0", "-", "-")

	titleMaxW := 4000.0
	if tight {
		titleMaxW = common.TitleRoom(rc)
	}
	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, base, titleMaxW, text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 16
	}
	headHeight := jsmath.Round(headSize * 1.5)
	textShift := size * 0.35
	boxTop := m.height / 2

	var track, arrows, nodes strings.Builder
	line := func(x1, y, x2 float64) {
		if x2 > x1 {
			track.WriteString("M" + svg.Num(x1) + "," + svg.Num(y) + "H" + svg.Num(x2))
		}
	}

	place := func(root *box, left, baseline float64) {
		boxes := []*box{root}
		at := []float64{left, baseline}
		for len(boxes) > 0 {
			b := boxes[len(boxes)-1]
			boxes = boxes[:len(boxes)-1]
			y := at[len(at)-1]
			x := at[len(at)-2]
			at = at[:len(at)-2]
			kids := b.kids
			right := x + b.width
			switch b.kind {
			case kindSequence:
				kx := right
				for i := len(kids) - 1; i >= 0; i-- {
					kx -= kids[i].width
					boxes = append(boxes, kids[i])
					at = append(at, kx, y)
					if i > 0 {
						line(kx-m.gap, y, kx)
					}
					kx -= m.gap
				}
			case kindFolded:
				start := x + 2*arc
				from := len(boxes)
				offset := 0.0
				line(x, y, start)
				for i, kid := range kids {
					ky := y + offset
					boxes = append(boxes, kid)
					at = append(at, ky, start)
					if i+1 < len(kids) {
						next := kids[i+1]
						nextOffset := offset + kid.down + math.Max(m.sep, 2*arc) + next.up
						mid := y + offset + kid.down + math.Max(m.sep, 2*arc)/2
						track.WriteString("M" + svg.Num(start+kid.width) + "," + svg.Num(ky) + "H" + svg.Num(right-2*arc) + "V" + svg.Num(mid) + "H" + svg.Num(x+arc) + "V" + svg.Num(y+nextOffset) + "H" + svg.Num(start))
						arrows.WriteString("M" + svg.Num(start-rrArrow) + "," + svg.Num(y+nextOffset-rrArrow/2) + "l" + svg.Num(rrArrow) + "," + svg.Num(rrArrow/2) + "l" + svg.Num(-rrArrow) + "," + svg.Num(rrArrow/2) + "z")
						offset = nextOffset
					} else {
						track.WriteString("M" + svg.Num(start+kid.width) + "," + svg.Num(ky) + "H" + svg.Num(right-arc) + "V" + svg.Num(y) + "H" + svg.Num(right))
					}
				}
				reverseBoxes(boxes, from)
				reverseFloats(at, 2*from)
			case kindChoice:
				inner := b.width - 4*arc
				railIn := x + arc
				railOut := right - arc
				from := len(boxes)
				offset := 0.0
				for i, kid := range kids {
					if i > 0 {
						offset = below(offset, kids[i-1], kid, m)
					}
					ky := y + offset
					kx := x + 2*arc + (inner-kid.width)/2
					last := i == len(kids)-1
					if i == 0 {
						line(x, y, kx)
						line(kx+kid.width, y, right)
					} else {
						if last {
							track.WriteString("M" + svg.Num(x) + "," + svg.Num(y) + eastToSouth + "V" + svg.Num(ky-arc))
						} else {
							track.WriteString("M" + svg.Num(railIn) + "," + svg.Num(ky-arc))
						}
						track.WriteString(southToEast)
						if kx > railIn+arc {
							track.WriteString("H" + svg.Num(kx))
						}
						track.WriteString("M" + svg.Num(kx+kid.width) + "," + svg.Num(ky))
						if kx > railIn+arc {
							track.WriteString("H" + svg.Num(railOut-arc))
						}
						track.WriteString(eastToNorth)
						if last {
							track.WriteString("V" + svg.Num(y+arc) + northToEast)
						}
					}
					boxes = append(boxes, kid)
					at = append(at, ky, kx)
				}
				reverseBoxes(boxes, from)
				reverseFloats(at, 2*from)
			case kindBypass:
				kid := kids[0]
				kx := x + 2*arc
				line(x, y, kx)
				line(kx+kid.width, y, right)
				track.WriteString("M" + svg.Num(x) + "," + svg.Num(y) + eastToNorth + "V" + svg.Num(y-b.reach+arc) + northToEast + "H" + svg.Num(right-2*arc) + eastToSouth + "V" + svg.Num(y-arc) + southToEast)
				boxes = append(boxes, kid)
				at = append(at, kx, y)
			case kindLoop:
				kid := kids[0]
				kx := x + (b.width-kid.width)/2
				loopY := y + b.reach
				middle := x + b.width/2
				line(x, y, kx)
				line(kx+kid.width, y, right)
				track.WriteString("M" + svg.Num(x+arc) + "," + svg.Num(y) + loopDown + "V" + svg.Num(loopY-arc) + southToEast + "H" + svg.Num(right-arc) + eastToNorth + "V" + svg.Num(y+arc) + loopUp)
				arrows.WriteString("M" + svg.Num(middle-rrArrow/2) + "," + svg.Num(loopY) + "l" + svg.Num(rrArrow) + "," + svg.Num(-rrArrow/2) + "v" + svg.Num(rrArrow) + "z")
				if b.text != "" {
					nodes.WriteString(`<text class="pele-edge-label pele-count" x="` + svg.Num(middle) + `" y="` + svg.Num(loopY+rrCountSize+3) + `" font-size="` + svg.Num(rrCountSize) + `" fill="var(--_m)">` + svg.Esc(b.text) + `</text>`)
				}
				boxes = append(boxes, kid)
				at = append(at, kx, y)
			default:
				txt := b.text
				space := ""
				if strings.HasPrefix(txt, " ") || strings.HasSuffix(txt, " ") || strings.Contains(txt, "  ") {
					space = ` xml:space="preserve"`
				}
				shape := `<rect x="` + svg.Num(x) + `" y="` + svg.Num(y-boxTop) + `" width="` + svg.Num(b.width) + `" height="` + svg.Num(m.height) + `"`
				lbl := `<text x="` + svg.Num(x+b.width/2) + `" y="` + svg.Num(y+textShift) + `"` + space
				switch b.kind {
				case kindTerminal:
					nodes.WriteString(`<g class="pele-node pele-terminal">` + shape + ` rx="` + svg.Num(boxTop) + `" fill="var(--_s)" stroke="var(--_b)"` + stroke + `/>` + lbl + ` font-family="` + svg.FontMono + `">` + svg.Esc(txt) + `</text></g>`)
				case kindNonTerminal:
					nodes.WriteString(`<g class="pele-node pele-nonterminal" data-id="` + svg.EscText(b.id) + `">` + shape + ` fill="var(--_bg)" stroke="var(--_b)"` + stroke + svg.Rounded + `/>` + lbl + `>` + svg.Esc(txt) + `</text></g>`)
				default:
					inner := txt
					if len(inner) >= 4 {
						inner = inner[2 : len(inner)-2]
					}
					nodes.WriteString(`<g class="pele-node pele-special">` + shape + ` fill="var(--_bg)" stroke="var(--_b)" stroke-dasharray="4 3"` + stroke + svg.Rounded + `/>` +
						lbl + ` font-style="italic"><tspan fill="var(--_m)">? </tspan>` + svg.Esc(inner) + `<tspan fill="var(--_m)"> ?</tspan></text></g>`)
				}
			}
		}
	}

	rulesOut := svg.NewLayer(rc)
	width := title.Width
	top := pad + titleHeight
	bottom := pad + title.Height
	headSizeStr := svg.Num(headSize)
	for _, rule := range model.Rules {
		room := math.Inf(1)
		if tight {
			maxW := rc.Options.MaxWidth
			if !(maxW > 0) {
				maxW = 320
			}
			room = math.Max(80, maxW-2*pad-4*radius-2*rrLead-1)
		}
		b := measure(rule.Definition, m, room)
		name := shown(rule.Name)
		baseline := top + headHeight + rrHeadGap + b.up
		start := pad + 2*radius
		left := start + rrLead
		end := left + b.width + rrLead
		track.Reset()
		arrows.Reset()
		nodes.Reset()
		line(start, baseline, left)
		line(left+b.width, baseline, end)
		place(b, left, baseline)
		markers := ""
		if radius > 0 {
			rStr := svg.Num(radius)
			bStr := svg.Num(baseline)
			markers = `<circle class="pele-marker pele-start" cx="` + svg.Num(pad+radius) + `" cy="` + bStr + `" r="` + rStr + `" fill="var(--_l)"/>` +
				`<circle class="pele-marker pele-end" cx="` + svg.Num(end+radius) + `" cy="` + bStr + `" r="` + rStr + `" fill="var(--_l)"/>`
		}
		rulesOut.Begin(` class="pele-rule" data-id="` + svg.EscText(rule.Name) + `"`)
		rulesOut.Text(` class="pele-rule-name" x="`+svg.Num(pad)+`" y="`+svg.Num(top+headHeight/2+headSize*0.35)+`" font-size="`+headSizeStr+`" font-weight="var(--_hw)" text-anchor="start"`, svg.Esc(name))
		rulesOut.Element("path", ` class="pele-edge pele-track" d="`+track.String()+`" fill="none" stroke="var(--_l)"`+stroke)
		if arrows.Len() > 0 {
			rulesOut.Element("path", ` class="pele-marker" d="`+arrows.String()+`" fill="var(--_l)"`)
		}
		rulesOut.Raw(markers)
		rulesOut.Raw(nodes.String())
		rulesOut.End()
		width = math.Max(width, end+2*radius-pad)
		width = math.Max(width, measurer.Width(name, headSize, text.StyleBold))
		bottom = baseline + b.down
		top = bottom + m.sep + rrRuleGap
	}

	totalWidth := int(math.Ceil(width + 2*pad))
	totalHeight := int(math.Ceil(bottom + pad))
	content := svg.NewLayer(rc)
	content.Label(title, float64(totalWidth)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	if rulesOut.Len() > 0 {
		content.Group(` class="pele-rules" transform="translate(0.5,0.5)" font-size="`+svg.Num(size)+`" text-anchor="middle"`, rulesOut)
	}
	return content.Document("railroad", totalWidth, totalHeight, base, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil)
}
