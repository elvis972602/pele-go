package requirement

import (
	"math"
	"slices"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/layout"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const (
	reqNodeSep        = 40.0
	reqEdgeSep        = 16.0
	reqRankSep        = 56.0
	reqPadX           = 14.0
	reqPadY           = 10.0
	reqRowGap         = 2.0
	reqColumnGap      = 12.0
	reqMinWidth       = 120.0
	reqNameWrap       = 280.0
	reqValueWrap      = 240.0
	reqLoop           = 26.0
	reqContainsRadius = 6.0
	reqArrowLength    = 9.0
	reqArrowHalf      = 4.5
	reqEndStep        = 28.0
	reqEndMargin      = 14.0
)

var reDefaultClassPrefix = jsstr.Regexp(`^default\s?`)

type reqRow struct {
	key    text.Label
	value  text.Label
	height float64
}

type nodeView struct {
	node       graphNode
	style      svg.ResolvedStyle
	kind       text.Label
	name       text.Label
	rows       []reqRow
	keyWidth   float64
	headHeight float64
	w          float64
	h          float64
}

func restyle(label text.Label, bits int, measurer core.TextMeasurer) text.Label {
	if bits == 0 || len(label.Lines) == 0 {
		return label
	}
	width := 0.0
	widths := make([]float64, len(label.Lines))
	lines := make([][]text.Span, len(label.Lines))
	for i, line := range label.Lines {
		total := 0.0
		spans := make([]text.Span, len(line))
		for j, sp := range line {
			st := sp.Style | bits
			w := sp.Width
			if !sp.HasIcon && sp.Math == nil {
				w = measurer.Width(sp.Text, label.Size, st)
			}
			total += w
			sp.Style = st
			sp.Width = w
			spans[j] = sp
		}
		widths[i] = total
		if total > width {
			width = total
		}
		lines[i] = spans
	}
	label.Lines = lines
	label.Widths = widths
	label.Width = width
	return label
}

func startText(label text.Label, x, top float64, attrs string, rc *types.RenderContext) string {
	shared := svg.SharedStyle(label)
	var body, mathOut strings.Builder
	for i, line := range label.Lines {
		middle := top + text.LineMiddle(label, i)
		if text.HasMath(line) {
			mathOut.WriteString(svg.LabelSVG(text.LabelLine(label, i), x+label.Widths[i]/2, middle, attrs, rc.Icons))
			continue
		}
		y := middle + label.Size*0.35
		first := true
		for _, sp := range line {
			if sp.HasIcon || sp.Text == "" {
				continue
			}
			body.WriteString("<tspan")
			if first {
				body.WriteString(` x="` + svg.Num(x) + `" y="` + svg.Num(y) + `"`)
			}
			body.WriteString(svg.SpanStyle(sp.Style &^ shared))
			body.WriteByte('>')
			body.WriteString(svg.Esc(sp.Text))
			body.WriteString("</tspan>")
			first = false
		}
	}
	if body.Len() == 0 {
		return mathOut.String()
	}
	return `<text` + svg.TextStyle(attrs, shared) + ` text-anchor="start" xml:space="preserve">` + body.String() + `</text>` + mathOut.String()
}

func containsMarker(x, y, dx, dy float64) string {
	r := reqContainsRadius
	cx := x - dx*r
	cy := y - dy*r
	return `<circle class="pele-marker" cx="` + svg.Num(cx) + `" cy="` + svg.Num(cy) + `" r="` + svg.Num(r) + `"/>` +
		`<path class="pele-marker" d="M` + svg.Num(cx-dx*r) + `,` + svg.Num(cy-dy*r) +
		`L` + svg.Num(cx+dx*r) + `,` + svg.Num(cy+dy*r) +
		`M` + svg.Num(cx+dy*r) + `,` + svg.Num(cy-dx*r) +
		`L` + svg.Num(cx-dy*r) + `,` + svg.Num(cy+dx*r) + `"/>`
}

func arrowMarker(x, y, dx, dy float64) string {
	bx := x - dx*reqArrowLength
	by := y - dy*reqArrowLength
	return `<path class="pele-marker" d="M` + svg.Num(bx-dy*reqArrowHalf) + `,` + svg.Num(by+dx*reqArrowHalf) +
		`L` + svg.Num(x) + `,` + svg.Num(y) +
		`L` + svg.Num(bx+dy*reqArrowHalf) + `,` + svg.Num(by-dx*reqArrowHalf) + `" stroke-linejoin="round"/>`
}

func spreadEnds(cnodes []layout.CNode, cedges []layout.CEdge, views []nodeView) {
	type endRef struct {
		route  []float64
		at     int
		toward float64
	}
	sides := make(map[int][]endRef)
	for i := range cedges {
		edge := &cedges[i]
		route := edge.Route
		if edge.Src == edge.Dst || len(route) < 6 {
			continue
		}
		for _, at := range [2]int{0, len(route) - 3} {
			node := edge.Dst
			next := at - 3
			if at == 0 {
				node = edge.Src
				next = 3
			}
			c := cnodes[node]
			dx := route[at] - c.X
			dy := route[at+1] - c.Y
			var side int
			switch {
			case math.Abs(math.Abs(dy)-c.H/2) < 0.5:
				if dy < 0 {
					side = 0
				} else {
					side = 2
				}
			case math.Abs(math.Abs(dx)-c.W/2) < 0.5:
				if dx < 0 {
					side = 3
				} else {
					side = 1
				}
			default:
				continue
			}
			key := node*4 + side
			toward := route[next+1]
			if side%2 == 0 {
				toward = route[next]
			}
			sides[key] = append(sides[key], endRef{route: route, at: at, toward: toward})
		}
	}
	for key, list := range sides {
		if len(list) < 2 {
			continue
		}
		node := key >> 2
		vertical := key%2 == 1
		span := views[node].w - 2*reqEndMargin
		if vertical {
			span = views[node].h - 2*reqEndMargin
		}
		step := math.Max(0, math.Min(reqEndStep, span/float64(len(list)-1)))
		slices.SortStableFunc(list, func(a, b endRef) int {
			if a.toward < b.toward {
				return -1
			}
			if a.toward > b.toward {
				return 1
			}
			return 0
		})
		for j, e := range list {
			offset := (float64(j) - float64(len(list)-1)/2) * step
			if vertical {
				e.route[e.at+1] = cnodes[node].Y + offset
			} else {
				e.route[e.at] = cnodes[node].X + offset
			}
		}
	}
}

// renderRequirement renders a parsed requirement diagram to SVG.
func renderRequirement(db *Model, _ core.Config, rc *types.RenderContext) core.Rendered {
	if !common.RunsAcross(db.Direction) {
		return drawRequirement(db, rc, false)
	}
	return common.TurnToFit(rc, func(down bool) core.Rendered {
		return drawRequirement(db, rc, down)
	})
}

func drawRequirement(db *Model, rc *types.RenderContext, turned bool) core.Rendered {
	graph := buildRequirementGraph(db)
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()

	index := make(map[string]int, len(graph.nodes))
	views := make([]nodeView, 0, len(graph.nodes))
	cnodes := make([]layout.CNode, 0, len(graph.nodes))

	for _, node := range graph.nodes {
		style := svg.ResolveStyle(node.cssStyles)
		base := 0
		if style.Bold {
			base |= text.StyleBold
		}
		if style.Italic {
			base |= text.StyleItalic
		}
		nameSize := size
		bodySize := small
		if style.HasFontSize {
			nameSize = style.FontSize
			bodySize = style.FontSize
		}
		kindText := "Element"
		if node.requirement != nil {
			kindText = node.requirement.Type
		}
		kind := restyle(text.LayoutLabel("«"+kindText+"»", true, false, measurer, bodySize, 4000, 0, rc), base, measurer)
		name := restyle(text.LayoutLabel(node.id, true, true, measurer, nameSize, reqNameWrap, 0, rc), base|text.StyleBold, measurer)

		var fields [][2]string
		if node.requirement != nil {
			fields = [][2]string{
				{"ID", node.requirement.RequirementID},
				{"Text", node.requirement.Text},
				{"Risk", node.requirement.Risk},
				{"Verification", node.requirement.VerifyMethod},
			}
		} else {
			fields = [][2]string{
				{"Type", node.element.Type},
				{"Doc Ref", node.element.DocRef},
			}
		}
		var rows []reqRow
		keyWidth := 0.0
		valueWidth := 0.0
		bodyHeight := 0.0
		for _, f := range fields {
			if f[1] == "" {
				continue
			}
			kLbl := restyle(text.LayoutLabel(f[0], true, false, measurer, bodySize, 4000, 0, rc), base, measurer)
			vLbl := restyle(text.LayoutLabel(f[1], true, true, measurer, bodySize, reqValueWrap, 0, rc), base, measurer)
			h := math.Max(kLbl.Height, vLbl.Height)
			rows = append(rows, reqRow{key: kLbl, value: vLbl, height: h})
			keyWidth = math.Max(keyWidth, kLbl.Width)
			valueWidth = math.Max(valueWidth, vLbl.Width)
			bodyHeight += h + reqRowGap
		}
		if len(rows) > 0 {
			bodyHeight += 2*reqPadY - reqRowGap
		}
		headHeight := 2*reqPadY + kind.Height + name.Height
		bodyW := 0.0
		if len(rows) > 0 {
			bodyW = keyWidth + reqColumnGap + valueWidth + 2*reqPadX
		}
		w := math.Max(reqMinWidth, math.Max(math.Max(kind.Width, name.Width)+2*reqPadX, bodyW))
		if _, exists := index[node.id]; !exists {
			index[node.id] = len(views)
		}
		c := layout.NewCNode(w, headHeight+bodyHeight, -1)
		c.Seq = len(views)
		views = append(views, nodeView{
			node:       node,
			style:      style,
			kind:       kind,
			name:       name,
			rows:       rows,
			keyWidth:   keyWidth,
			headHeight: headHeight,
			w:          w,
			h:          headHeight + bodyHeight,
		})
		cnodes = append(cnodes, c)
	}

	rootDir := layout.Direction(graph.direction)
	if turned {
		rootDir = layout.DirTB
	}
	sideways := rootDir == layout.DirLR || rootDir == layout.DirRL

	var cedges []layout.CEdge
	var edgeLabels []text.Label
	var drawn []graphEdge
	for _, edge := range graph.edges {
		if !edge.hasStart || !edge.hasEnd {
			continue
		}
		src, okSrc := index[edge.start]
		dst, okDst := index[edge.end]
		if !okSrc || !okDst {
			continue
		}
		label := text.LayoutLabel("«"+edge.typ+"»", true, false, measurer, small, 4000, 0, rc)
		if src == dst {
			if sideways {
				cnodes[src].H += 2 * (reqLoop + label.Height + 8)
			} else {
				cnodes[src].W += 2 * (reqLoop + label.Width + 12)
			}
		}
		drawn = append(drawn, edge)
		edgeLabels = append(edgeLabels, label)
		cedges = append(cedges, layout.CEdge{
			Src:    src,
			Dst:    dst,
			Minlen: 1,
			LabelW: label.Width + 12,
			LabelH: label.Height + 4,
		})
	}

	res := layout.CompoundLayout(cnodes, cedges, rootDir, layout.LayeredOptions{
		NodeSep: reqNodeSep,
		EdgeSep: reqEdgeSep,
		RankSep: reqRankSep,
		PortSep: 20,
	})

	spreadEnds(cnodes, cedges, views)

	title := svg.TitleLabel(db.Title, db.HasTitle, measurer, size, 4000, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 12
	}
	inner := math.Max(res.Width, title.Width)
	ox := pad + (inner-res.Width)/2
	oy := pad + titleHeight
	width := int(math.Ceil(inner + 2*pad))
	height := int(math.Ceil(res.Height + titleHeight + 2*pad))

	nodesOut := svg.NewLayer(rc)
	for i := range views {
		view := &views[i]
		w, h, style := view.w, view.h, view.style
		color := svg.InkFill(style, "")
		muted := color
		if muted == "" {
			muted = ` fill="var(--_m)"`
		}
		left := -w / 2
		top := -h / 2
		var body strings.Builder
		body.WriteString(`<rect x="` + svg.Num(left) + `" y="` + svg.Num(top) + `" width="` + svg.Num(w) + `" height="` + svg.Num(h) + `" fill="var(--_s)" stroke="var(--_b)"` + svg.ApplyRounded(style.Shape) + `/>`)
		body.WriteString(svg.LabelSVG(view.kind, 0, top+reqPadY+view.kind.Height/2,
			` class="pele-stereotype" font-size="`+svg.Num(view.kind.Size)+`"`+muted+style.Text, rc.Icons))
		body.WriteString(svg.LabelSVG(view.name, 0, top+reqPadY+view.kind.Height+view.name.Height/2,
			` class="pele-label" font-size="`+svg.Num(view.name.Size)+`" font-weight="var(--_hw)"`+color+style.Text, rc.Icons))
		if len(view.rows) > 0 {
			divider := top + view.headHeight
			body.WriteString(`<path class="pele-divider" d="M` + svg.Num(left) + `,` + svg.Num(divider) + `H` + svg.Num(-left) + `" stroke="var(--_b)"` + style.Line + `/>`)
			y := divider + reqPadY
			var rowsOut strings.Builder
			for _, row := range view.rows {
				rowsOut.WriteString(startText(row.key, left+reqPadX, y, ` class="pele-field"`+muted+style.Text, rc))
				rowsOut.WriteString(startText(row.value, left+reqPadX+view.keyWidth+reqColumnGap, y, ` class="pele-value"`+color+style.Text, rc))
				y += row.height + reqRowGap
			}
			body.WriteString(`<g class="pele-fields" font-size="` + svg.Num(view.rows[0].key.Size) + `">` + rowsOut.String() + `</g>`)
		}
		nodeKind := "pele-element"
		if view.node.requirement != nil {
			nodeKind = "pele-requirement"
		}
		cls := svg.ClassNames(reDefaultClassPrefix.ReplaceAllString(view.node.cssClasses, ""))
		nodesOut.Begin(` class="pele-node ` + nodeKind + cls + `" data-id="` + svg.EscText(view.node.id) + `" transform="translate(` + svg.Num(cnodes[i].X+ox) + `,` + svg.Num(cnodes[i].Y+oy) + `)"`)
		nodesOut.Raw(body.String())
		nodesOut.End()
	}

	edgesOut, labelsOut := svg.NewLayer(rc), svg.NewLayer(rc)
	loopSeen := make(map[int]int)
	for i := range cedges {
		ce := &cedges[i]
		edge := drawn[i]
		label := edgeLabels[i]
		startTrim := 0.0
		if edge.contains {
			startTrim = 2 * reqContainsRadius
		}
		var path svg.EdgePath
		labelX := ce.LabelX + ox
		labelY := ce.LabelY + oy
		if ce.Src == ce.Dst {
			view := &views[ce.Src]
			cx := cnodes[ce.Src].X + ox
			cy := cnodes[ce.Src].Y + oy
			k := loopSeen[ce.Src]
			loopSeen[ce.Src] = k + 1
			half := view.h / 2
			if sideways {
				half = view.w / 2
			}
			spread := math.Min(half-4, 12+float64(k)*6)
			reach := reqLoop + float64(k)*8
			at := func(out, along float64) string {
				if sideways {
					return svg.Num(cx+along) + "," + svg.Num(cy+view.h/2+out)
				}
				return svg.Num(cx+view.w/2+out) + "," + svg.Num(cy+along)
			}
			pull := reach / 0.75
			path = svg.EdgePath{
				D: "M" + at(startTrim, -spread) + "C" + at(pull, -spread) + " " + at(pull, spread) + " " + at(0, spread),
			}
			if sideways {
				path.Sx, path.Sy, path.Sdx, path.Sdy = cx-spread, cy+view.h/2, 0, -1
				path.Ex, path.Ey, path.Edx, path.Edy = cx+spread, cy+view.h/2, 0, -1
				labelX = cx
				labelY = cy + view.h/2 + reach + 4 + ce.LabelH/2
			} else {
				path.Sx, path.Sy, path.Sdx, path.Sdy = cx+view.w/2, cy-spread, -1, 0
				path.Ex, path.Ey, path.Edx, path.Edy = cx+view.w/2, cy+spread, -1, 0
				labelX = cx + view.w/2 + reach + 4 + ce.LabelW/2
				labelY = cy
			}
		} else {
			route := make([]float64, len(ce.Route))
			copy(route, ce.Route)
			for k := 0; k < len(route); k += 3 {
				route[k] += ox
				route[k+1] += oy
			}
			path = svg.RoutePath(route, "", startTrim, 0, -1, -1)
		}
		edgeClass := "arrow"
		dash := ` stroke-dasharray="5 4"`
		marker := arrowMarker(path.Ex, path.Ey, path.Edx, path.Edy)
		if edge.contains {
			edgeClass = "contains"
			dash = ""
			marker = containsMarker(path.Sx, path.Sy, path.Sdx, path.Sdy)
		}
		edgesOut.Begin(` class="pele-edge pele-relationship-` + edgeClass + `" data-id="` + svg.EscText(edge.id) + `"`)
		edgesOut.RoutedPath(path, dash)
		edgesOut.Raw(marker)
		edgesOut.End()
		labelsOut.EdgeLabel(edge.id, label, labelX, labelY, "", rc.Icons)
	}

	content := svg.NewLayer(rc)
	content.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, rc.Icons)
	if edgesOut.Len() > 0 {
		content.Group(` class="pele-edges" fill="none" stroke="var(--_l)" stroke-linecap="round"`, edgesOut)
	}
	if labelsOut.Len() > 0 {
		content.Group(` class="pele-edge-labels" font-size="`+svg.Num(small)+`" fill="var(--_m)"`, labelsOut)
	}
	content.Group(` class="pele-nodes"`, nodesOut)

	return content.Document("requirement", width, height, size, rc, svg.Accessible{AccTitle: db.AccTitle, AccDescr: db.AccDescr}, nil)
}
