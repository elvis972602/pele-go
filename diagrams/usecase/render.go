package usecase

import (
	"math"
	"slices"
	"strconv"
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
	ucNodeSep    = 32.0
	ucEdgeSep    = 16.0
	ucRankSep    = 72.0
	ucGroupPad   = 20.0
	ucLoop       = 26.0
	ucFigureW    = 40.0
	ucFigureH    = 60.0
	ucFigureGap  = 6.0
	ucTabPad     = 6.0
	ucCellPad    = 10.0
	ucRowPad     = 8.0
	ucFold       = 9.0
	ucExtension  = 12.0
	ucPortGap    = 14.0
	ucShapeAttrs = ` fill="var(--_s)" stroke="var(--_b)"`
)

const (
	kindActor = iota
	kindEllipse
	kindBox
	kindJSON
	kindBoundary
)

var (
	reDefaultPrefix = jsstr.Regexp(`^default\s?`)
	reRelPrefix     = jsstr.Regexp(`^default relationship relationship-\S+\s?`)
	reLiteralChars  = jsstr.Regexp(`[&<>\\]`)
)

type ucView struct {
	node       usecaseGraphNode
	kind       int
	style      svg.ResolvedStyle
	label      text.Label
	stereotype text.Label
	w          float64
	h          float64
	rows       [][2]text.Label
	keyW       float64
	headH      float64
	loops      int
}

func numberOption(config core.Config, key string, fallback float64) float64 {
	sec := types.ConfigRecord(config, "usecase")
	if v, ok := types.ConfigNumber(sec, key); ok && v > 0 {
		return math.Min(v, 2000)
	}
	return fallback
}

func literal(s string) string {
	return reLiteralChars.ReplaceAllStringFunc(s, func(m string) string {
		return "&#" + strconv.Itoa(int(m[0])) + ";"
	})
}

func ucText(raw string, hasRaw, markdown bool, measurer core.TextMeasurer, size, wrap float64, base int, rc *types.RenderContext) text.Label {
	if hasRaw && raw != "" && !markdown {
		raw = literal(raw)
	}
	return text.LayoutLabel(raw, hasRaw, markdown, measurer, size, wrap, base, rc)
}

func ucAnchor(view *ucView, c *layout.CNode, side int, along float64) (float64, float64) {
	sign := -1.0
	if side == 1 || side == 2 {
		sign = 1.0
	}
	upright := side == 1 || side == 3
	reach := view.h / 2
	if upright {
		reach = view.w / 2
	}
	middle := 0.0
	switch view.kind {
	case kindActor:
		if upright {
			reach = ucFigureW/2 + 3
			middle = (ucFigureH - view.h) / 2
		} else {
			reach += 2
		}
	case kindEllipse:
		span := view.w / 2
		if upright {
			span = view.h / 2
		}
		ratio := along / span
		reach *= math.Sqrt(math.Max(1-ratio*ratio, 0))
	}
	if upright {
		return c.X + sign*reach, c.Y + middle + along
	}
	return c.X + along, c.Y + sign*reach
}

func ucSideLength(view *ucView, side int) float64 {
	upright := side == 1 || side == 3
	if view.kind == kindActor {
		if upright {
			return ucFigureH * 0.5
		}
		return ucFigureW * 0.6
	}
	length := view.w
	if upright {
		length = view.h
	}
	if view.kind == kindEllipse {
		return length * 0.6
	}
	return length - 16
}

func attachEnds(cedges []layout.CEdge, cnodes []layout.CNode, views []ucView) {
	type endRef struct {
		route  []float64
		at     int
		toward float64
	}
	sides := make(map[int][]endRef)
	add := func(index int, route []float64, at, next int) {
		c := &cnodes[index]
		if c.IsGroup {
			return
		}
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
			return
		}
		key := index*4 + side
		sides[key] = append(sides[key], endRef{route: route, at: at, toward: route[next+(side&1)]})
	}
	for i := range cedges {
		e := &cedges[i]
		last := len(e.Route) - 3
		if e.Src == e.Dst || last < 3 {
			continue
		}
		add(e.Src, e.Route, 0, 3)
		add(e.Dst, e.Route, last, last-3)
	}
	for key, ends := range sides {
		index := key >> 2
		side := key & 3
		view := &views[index]
		step := 0.0
		if len(ends) > 1 {
			step = math.Min(ucPortGap, ucSideLength(view, side)/float64(len(ends)-1))
		}
		slices.SortStableFunc(ends, func(a, b endRef) int {
			if a.toward < b.toward {
				return -1
			}
			if a.toward > b.toward {
				return 1
			}
			return 0
		})
		for i, end := range ends {
			x, y := ucAnchor(view, &cnodes[index], side, (float64(i)-float64(len(ends)-1)/2)*step)
			end.route[end.at] = x
			end.route[end.at+1] = y
		}
	}
}

func extensionMarker(x, y, dx, dy float64, color string) string {
	bx := x - dx*ucExtension
	by := y - dy*ucExtension
	half := ucExtension * 0.5
	return `<path class="pele-marker" d="M` + svg.Num(x) + `,` + svg.Num(y) +
		`L` + svg.Num(bx-dy*half) + `,` + svg.Num(by+dx*half) +
		`L` + svg.Num(bx+dy*half) + `,` + svg.Num(by-dx*half) +
		`Z" fill="var(--_bg)" stroke="` + color + `" stroke-linejoin="round"/>`
}

func ucTrim(typ string) float64 {
	if typ == "extension" {
		return ucExtension
	}
	return svg.MarkerTrim(typ)
}

func ucMark(typ string, x, y, dx, dy float64, color, stroke string) string {
	if typ == "extension" {
		return extensionMarker(x, y, dx, dy, color)
	}
	return svg.Marker(typ, x, y, dx, dy, color, stroke)
}

func actorFigure(view *ucView, icons core.IconResolver) string {
	node := &view.node
	shape := view.style.Shape
	line := ` fill="none" stroke="var(--_b)"` + view.style.Line
	head := -21.0
	radius := 9.0
	var out string
	switch node.actorType {
	case "hollow":
		radius = 8
		out = `<circle cy="-21" r="8" fill="var(--_bg)" stroke="var(--_b)"` + shape + `/>` +
			`<path d="M-20,-9H20V0H5.5L20,15.5L12,25.5L0,12L-12,25.5L-20,15.5L-5.5,0H-20Z" fill="var(--_bg)" stroke="var(--_b)" stroke-linejoin="round"` + shape + `/>`
	case "awesome":
		out = `<path d="M0,-30A11,11 0 1 1 0,-8A11,11 0 1 1 0,-30ZM-20,25C-20,9 -12,-3 0,-3C12,-3 20,9 20,25C20,28 18,30 15,30H-15C-18,30 -20,28 -20,25Z" fill="var(--_b)"` + shape + `/>`
	case "icon":
		head = -14
		radius = 12
		inner := ""
		if icons != nil {
			inner = icons(node.icon)
		}
		out = `<rect x="-22" y="-26" width="44" height="44"` + svg.ApplyRounded(ucShapeAttrs+shape) + `/>` +
			`<svg class="pele-icon" data-icon="` + svg.EscText(node.icon) + `" x="-14" y="-18" width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`
	default:
		out = `<circle cy="-21" r="9"` + ucShapeAttrs + shape + `/><path d="M0,-12V10M-14,-3H14M0,10L-12,30M0,10L12,30"` + line + `/>`
	}
	if node.business {
		out += `<path class="pele-business" d="M` + svg.Num(0.12*radius) + `,` + svg.Num(head+0.99*radius) +
			`L` + svg.Num(0.92*radius) + `,` + svg.Num(head-0.39*radius) + `"` + line + `/>`
	}
	return out
}

func ucTitleX(c *layout.CNode, width float64, crossings svg.Crossings) float64 {
	xs, ok := crossings[int(jsmath.Round(c.Y-c.H/2))]
	if width == 0 || !ok {
		return c.X
	}
	left := c.X - c.W/2 + 6
	right := c.X + c.W/2 - 6
	var cuts []float64
	for _, x := range xs {
		if x > left && x < right {
			cuts = append(cuts, x)
		}
	}
	slices.Sort(cuts)
	cuts = append(cuts, right)
	need := width/2 + 6
	best := c.X
	bestOff := math.Inf(1)
	widest := 0.0
	from := left
	for _, cut := range cuts {
		if cut-from >= 2*need {
			x := math.Min(math.Max(c.X, from+need), cut-need)
			if math.Abs(x-c.X) < bestOff {
				bestOff = math.Abs(x - c.X)
				best = x
			}
		} else if math.IsInf(bestOff, 1) && cut-from > widest {
			widest = cut - from
			best = (from + cut) / 2
		}
		from = cut
	}
	return best
}

func ucLeftLabel(label text.Label, x, cy float64, attrs string, icons core.IconResolver) string {
	if len(label.Lines) < 2 {
		return svg.LabelSVG(label, x+label.Width/2, cy, attrs, icons)
	}
	var out strings.Builder
	for i := range label.Lines {
		out.WriteString(svg.LabelSVG(text.LabelLine(label, i), x+label.Widths[i]/2, cy-label.Height/2+text.LineMiddle(label, i), attrs, icons))
	}
	return out.String()
}

// renderUsecase renders a parsed use case diagram to SVG.
func renderUsecase(model *Model, config core.Config, rc *types.RenderContext) core.Rendered {
	if !common.RunsAcross(model.Direction) {
		return drawUsecase(model, config, rc, false)
	}
	return common.TurnToFit(rc, func(down bool) core.Rendered {
		return drawUsecase(model, config, rc, down)
	})
}

func drawUsecase(model *Model, config core.Config, rc *types.RenderContext, turned bool) core.Rendered {
	graph := buildUsecaseGraph(model)
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	tiny := jsmath.Round(size * 0.8125)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	icons := rc.Icons
	rootDir := layout.Direction(model.Direction)
	if turned {
		rootDir = layout.DirTB
	}
	sideways := rootDir == layout.DirLR || rootDir == layout.DirRL

	index := make(map[string]int, len(graph.nodes))
	views := make([]ucView, 0, len(graph.nodes))
	cnodes := make([]layout.CNode, 0, len(graph.nodes))
	for i, n := range graph.nodes {
		index[n.id] = i
	}

	for _, node := range graph.nodes {
		decls := node.cssCompiledStyles
		if len(node.cssStyles) > 0 {
			decls = append(slices.Clone(node.cssCompiledStyles), node.cssStyles...)
		}
		style := svg.ResolveStyle(decls)
		base := 0
		if style.Bold {
			base |= text.StyleBold
		}
		if style.Italic {
			base |= text.StyleItalic
		}
		fontSize := size
		if style.HasFontSize {
			fontSize = style.FontSize
		}
		markdown := node.labelType == "markdown"
		stereoText := ""
		if node.stereotype != "" {
			stereoText = "«" + node.stereotype + "»"
		}
		stereo := ucText(stereoText, stereoText != "", false, measurer, tiny, 200, base, rc)
		view := ucView{node: node, kind: kindBox, style: style, label: stereo, stereotype: stereo}
		var c layout.CNode
		if node.isGroup {
			view.kind = kindBoundary
			view.label = ucText(node.label, true, markdown, measurer, fontSize, 4000, base, rc)
			titleH := view.label.Height
			c = layout.NewCNode(0, 0, -1)
			c.IsGroup = true
			c.PadX = ucGroupPad
			c.PadBottom = ucGroupPad
			if node.boundaryType == "package" {
				c.PadTop = titleH + 2*ucTabPad + 16
			} else if titleH > 0 {
				c.PadTop = titleH + 16
			} else {
				c.PadTop = ucGroupPad
			}
			c.MinW = view.label.Width + 2*ucGroupPad
		} else {
			switch {
			case node.hasJSONRows:
				view.kind = kindJSON
				view.label = ucText(node.label, true, false, measurer, fontSize, 4000, base|text.StyleBold, rc)
				valueW := 0.0
				for _, row := range node.jsonRows {
					kLbl := ucText(row.key, row.key != "", false, measurer, small, 4000, base, rc)
					vLbl := ucText(row.value, row.value != "", false, measurer, small, 260, base, rc)
					view.rows = append(view.rows, [2]text.Label{kLbl, vLbl})
					view.keyW = math.Max(view.keyW, kLbl.Width)
					valueW = math.Max(valueW, vLbl.Width)
					view.h += math.Max(kLbl.Height, math.Max(vLbl.Height, jsmath.Round(small*1.5))) + ucRowPad
				}
				if view.keyW > 0 {
					view.keyW += 2 * ucCellPad
				}
				view.headH = math.Max(view.label.Height, jsmath.Round(fontSize*1.5)) + ucRowPad
				rowW := 0.0
				if len(view.rows) > 0 {
					rowW = view.keyW + valueW + 2*ucCellPad
				}
				view.w = math.Max(view.label.Width+2*ucCellPad, math.Max(rowW, 72))
				view.h += view.headH
			case node.actorType != "":
				view.kind = kindActor
				view.label = ucText(node.label, true, markdown, measurer, fontSize, 140, base, rc)
				view.w = math.Max(ucFigureW, math.Max(view.label.Width, stereo.Width))
				view.h = ucFigureH + ucFigureGap + stereo.Height + view.label.Height
			default:
				ls := fontSize
				if node.shape == "note" {
					ls = small
				}
				view.label = ucText(node.label, true, markdown, measurer, ls, 180, base, rc)
				tw := math.Max(view.label.Width, stereo.Width)
				th := view.label.Height + stereo.Height
				switch node.shape {
				case "usecaseEllipse", "usecaseBusiness":
					view.kind = kindEllipse
					extra := 4.0
					if node.business {
						extra = 16.0
					}
					view.w = math.Max(tw+2*node.padding+extra, 88)
					view.h = math.Max(th+28, 48)
				case "note":
					view.w = tw + 2*node.padding + 6
					view.h = th + 18
				default:
					view.w = math.Max(tw+2*node.padding+12, 80)
					view.h = math.Max(th+24, 44)
				}
			}
			c = layout.NewCNode(view.w, view.h, -1)
		}
		c.Seq = len(views)
		views = append(views, view)
		cnodes = append(cnodes, c)
	}
	for i, n := range graph.nodes {
		if n.parentID != "" {
			if pi, ok := index[n.parentID]; ok {
				cnodes[i].Parent = pi
			}
		}
	}

	var cedges []layout.CEdge
	var edgeLabels []text.Label
	var drawn []usecaseGraphEdge
	for _, edge := range graph.edges {
		src, okSrc := index[edge.start]
		dst, okDst := index[edge.end]
		if !okSrc || !okDst {
			continue
		}
		semantic := edge.relationshipType == "include" || edge.relationshipType == "extend"
		lblText := edge.label
		hasLbl := edge.hasLabel
		if semantic {
			lblText = "«" + edge.label + "»"
			hasLbl = true
		}
		label := ucText(lblText, hasLbl, edge.labelType == "markdown", measurer, small, 200, 0, rc)
		if src == dst {
			views[src].loops++
			if sideways {
				extra := 0.0
				if label.Height > 0 {
					extra = label.Height + 8
				}
				cnodes[src].H += 2 * (ucLoop + extra)
			} else {
				extra := 0.0
				if label.Width > 0 {
					extra = label.Width + 12
				}
				cnodes[src].W += 2 * (ucLoop + extra)
			}
		}
		drawn = append(drawn, edge)
		edgeLabels = append(edgeLabels, label)
		lw, lh := 0.0, 0.0
		if label.Width > 0 {
			lw = label.Width + 12
		}
		if label.Height > 0 {
			lh = label.Height + 4
		}
		cedges = append(cedges, layout.CEdge{Src: src, Dst: dst, Minlen: edge.minlen, LabelW: lw, LabelH: lh})
	}

	res := layout.CompoundLayout(cnodes, cedges, rootDir, layout.LayeredOptions{
		NodeSep: numberOption(config, "nodeSpacing", ucNodeSep),
		EdgeSep: ucEdgeSep,
		RankSep: numberOption(config, "rankSpacing", ucRankSep),
		PortSep: 20,
	})

	title := svg.TitleLabel(model.Title, model.HasTitle, measurer, size, 4000, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 12
	}
	inner := math.Max(res.Width, title.Width)
	ox := pad + (inner-res.Width)/2
	oy := pad + titleHeight
	layout.ShiftLayout(cnodes, cedges, ox, oy)
	width := int(math.Ceil(inner + 2*pad))
	height := int(math.Ceil(res.Height + titleHeight + 2*pad))

	crossings := make(svg.Crossings)
	for i := range cedges {
		svg.MarkCrossings(crossings, cedges[i].Route)
	}
	attachEnds(cedges, cnodes, views)

	clusters, nodesOut := svg.NewLayer(rc), svg.NewLayer(rc)
	var fills []svg.Fill
	for i := range views {
		view := &views[i]
		c := &cnodes[i]
		node := &view.node
		cls := svg.ClassNames(reDefaultPrefix.ReplaceAllString(node.cssClasses, ""))
		id := svg.EscText(node.id)
		textAttrs := view.style.Text
		shape := view.style.Shape
		color := svg.InkFill(view.style, "")
		muted := color
		if muted == "" {
			muted = ` fill="var(--_m)"`
		}
		w, h := view.w, view.h

		if view.kind == kindBoundary {
			x := c.X - c.W/2
			y := c.Y - c.H/2
			if svg.Paints(shape) {
				fills = append(fills, svg.Fill{Box: [4]float64{x, y, x + c.W, y + c.H}, Shape: shape})
			}
			opacity := ` fill-opacity="0.5"`
			if svg.SetsFill(shape) {
				opacity = ""
			}
			box := ` fill="var(--_a)"` + opacity + ` stroke="var(--_b)"` + shape
			titleAttrs := ` class="pele-cluster-label"` + muted + textAttrs
			var body string
			if node.boundaryType == "package" {
				tabW := math.Min(view.label.Width+2*ucTabPad+8, c.W)
				tabH := view.label.Height + 2*ucTabPad
				body = `<rect class="pele-boundary-tab" x="` + svg.Num(x) + `" y="` + svg.Num(y) + `" width="` + svg.Num(tabW) + `" height="` + svg.Num(tabH) + `"` + box + `/>` +
					`<rect x="` + svg.Num(x) + `" y="` + svg.Num(y+tabH) + `" width="` + svg.Num(c.W) + `" height="` + svg.Num(c.H-tabH) + `"` + box + `/>` +
					svg.LabelSVG(view.label, x+tabW/2, y+tabH/2, titleAttrs, icons)
			} else {
				body = `<rect x="` + svg.Num(x) + `" y="` + svg.Num(y) + `" width="` + svg.Num(c.W) + `" height="` + svg.Num(c.H) + `"` + svg.ApplyRounded(box) + `/>` +
					svg.LabelSVG(view.label, ucTitleX(c, view.label.Width, crossings), y+8+view.label.Height/2, titleAttrs, icons)
			}
			clusters.Begin(` class="pele-cluster pele-boundary` + cls + `" data-id="` + id + `"`)
			clusters.Raw(body)
			clusters.End()
			continue
		}

		var body, kind string
		switch view.kind {
		case kindActor:
			kind = "pele-actor"
			top := -h / 2
			stereoY := top + ucFigureH + ucFigureGap + view.stereotype.Height/2
			body = `<g class="pele-actor-figure" transform="translate(0,` + svg.Num(top+ucFigureH/2) + `)">` + actorFigure(view, icons) + `</g>` +
				svg.LabelSVG(view.stereotype, 0, stereoY, ` class="pele-stereotype" font-size="`+svg.Num(tiny)+`" fill="var(--_m)"`, icons) +
				svg.LabelSVG(view.label, 0, h/2-view.label.Height/2, ` class="pele-label"`+textAttrs, icons)
		case kindJSON:
			kind = "pele-json"
			x0 := -w / 2
			y := -h/2 + view.headH
			var cells strings.Builder
			lines := "M" + svg.Num(x0) + "," + svg.Num(y) + "H" + svg.Num(x0+w)
			if view.keyW > 0 {
				lines += "M" + svg.Num(x0+view.keyW) + "," + svg.Num(y) + "V" + svg.Num(h/2)
			}
			for _, pair := range view.rows {
				kLbl, vLbl := pair[0], pair[1]
				rowH := math.Max(kLbl.Height, math.Max(vLbl.Height, jsmath.Round(small*1.5))) + ucRowPad
				cells.WriteString(svg.LabelSVG(kLbl, x0+ucCellPad+kLbl.Width/2, y+rowH/2, ` class="pele-json-key"`+muted, icons))
				cells.WriteString(ucLeftLabel(vLbl, x0+view.keyW+ucCellPad, y+rowH/2, ` class="pele-json-value"`+color+textAttrs, icons))
				y += rowH
			}
			body = `<rect x="` + svg.Num(x0) + `" y="` + svg.Num(-h/2) + `" width="` + svg.Num(w) + `" height="` + svg.Num(h) + `"` + svg.ApplyRounded(ucShapeAttrs+shape) + `/>` +
				`<path class="pele-json-lines" d="` + lines + `" fill="none" stroke="var(--_b)"` + view.style.Line + `/>` +
				svg.LabelSVG(view.label, 0, -h/2+view.headH/2, ` class="pele-label" font-weight="var(--_hw)"`+color+textAttrs, icons) +
				`<g font-size="` + svg.Num(small) + `">` + cells.String() + `</g>`
		default:
			labelY := view.stereotype.Height / 2
			var outline string
			switch {
			case view.kind == kindEllipse:
				kind = "pele-usecase"
				outline = `<ellipse rx="` + svg.Num(w/2) + `" ry="` + svg.Num(h/2) + `"` + ucShapeAttrs + shape + `/>`
				if node.business {
					from := w/2 - 15
					to := w/2 - 5
					arc := func(at float64) float64 {
						r := at / (w / 2)
						return (h / 2) * math.Sqrt(1-r*r)
					}
					outline += `<path class="pele-business" d="M` + svg.Num(from) + `,` + svg.Num(arc(from)) + `L` + svg.Num(to) + `,` + svg.Num(-arc(to)) + `" fill="none" stroke="var(--_b)"` + view.style.Line + `/>`
				}
			case node.shape == "note":
				kind = "pele-note"
				r, b := w/2, h/2
				outline = `<path d="M` + svg.Num(-r) + `,` + svg.Num(-b) + `H` + svg.Num(r-ucFold) + `L` + svg.Num(r) + `,` + svg.Num(ucFold-b) + `V` + svg.Num(b) + `H` + svg.Num(-r) + `Z" fill="var(--_a)" stroke="var(--_b)" stroke-linejoin="round"` + shape + `/>` +
					`<path d="M` + svg.Num(r-ucFold) + `,` + svg.Num(-b) + `V` + svg.Num(ucFold-b) + `H` + svg.Num(r) + `" fill="none" stroke="var(--_b)" stroke-linejoin="round"` + view.style.Line + `/>`
			default:
				kind = "pele-usecase"
				outline = `<rect x="` + svg.Num(-w/2) + `" y="` + svg.Num(-h/2) + `" width="` + svg.Num(w) + `" height="` + svg.Num(h) + `"` + svg.ApplyRounded(ucShapeAttrs+shape) + `/>`
			}
			noteFS := ""
			if node.shape == "note" {
				noteFS = ` font-size="` + svg.Num(small) + `"`
			}
			body = outline +
				svg.LabelSVG(view.stereotype, 0, -view.label.Height/2, ` class="pele-stereotype" font-size="`+svg.Num(tiny)+`"`+muted, icons) +
				svg.LabelSVG(view.label, 0, labelY, ` class="pele-label"`+noteFS+color+textAttrs, icons)
		}
		nodesOut.Begin(` class="pele-node ` + kind + cls + `" data-id="` + id + `" transform="translate(` + svg.Num(c.X) + `,` + svg.Num(c.Y) + `)"`)
		nodesOut.Raw(body)
		nodesOut.End()
	}

	var casings strings.Builder
	edgesOut, labelsOut := svg.NewLayer(rc), svg.NewLayer(rc)
	loopSeen := make(map[int]int)
	for i := range cedges {
		ce := &cedges[i]
		edge := drawn[i]
		label := edgeLabels[i]
		var style *svg.ResolvedStyle
		if len(edge.style) > 0 || len(edge.cssCompiledStyles) > 0 {
			st := svg.ResolveStyle(append(slices.Clone(edge.cssCompiledStyles), edge.style...))
			style = &st
		}
		startType := edge.arrowTypeStart
		endType := edge.arrowTypeEnd
		var path svg.EdgePath
		if ce.Src == ce.Dst {
			c := &cnodes[ce.Src]
			view := &views[ce.Src]
			k := loopSeen[ce.Src]
			loopSeen[ce.Src] = k + 1
			side := 1
			if sideways {
				side = 2
			}
			spread := math.Min(ucSideLength(view, side)/2, 8+float64(k)*6)
			reach := ucLoop + float64(k)*8
			ax, ay := ucAnchor(view, c, side, -spread)
			bx, by := ucAnchor(view, c, side, spread)
			l := math.Hypot(reach, spread)
			if l == 0 {
				l = 1
			}
			ux, uy := reach/l, spread/l
			if sideways {
				ux, uy = spread/l, reach/l
			}
			st, et := ucTrim(startType), ucTrim(endType)
			outPt := func(x, y, sign, far float64) string {
				off := 0.0
				if far != 0 {
					off = sign * spread
				}
				if sideways {
					return svg.Num(x+off) + "," + svg.Num(y+far)
				}
				return svg.Num(x+far) + "," + svg.Num(y+off)
			}
			sx, sy := ax+ux*st, ay-uy*st
			sdx, sdy := -ux, uy
			if sideways {
				sx, sy = ax-ux*st, ay+uy*st
				sdx, sdy = ux, -uy
			}
			ex, ey := bx+ux*et, by+uy*et
			path = svg.EdgePath{
				D:   "M" + svg.Num(sx) + "," + svg.Num(sy) + "C" + outPt(ax, ay, -1, reach) + " " + outPt(bx, by, 1, reach) + " " + svg.Num(ex) + "," + svg.Num(ey),
				Sx:  ax,
				Sy:  ay,
				Sdx: sdx,
				Sdy: sdy,
				Ex:  bx,
				Ey:  by,
				Edx: -ux,
				Edy: -uy,
			}
			if sideways {
				ce.LabelX = c.X
				ce.LabelY = math.Max(ay, by) + reach*0.75 + 6 + label.Height/2
			} else {
				ce.LabelX = math.Max(ax, bx) + reach*0.75 + 8 + label.Width/2
				ce.LabelY = c.Y
			}
		} else {
			if len(ce.Route) < 6 {
				continue
			}
			path = svg.RoutePath(ce.Route, "", ucTrim(startType), ucTrim(endType), -1, -1)
		}
		lineAttr := ""
		strokeAttr := ""
		if style != nil {
			lineAttr = style.Line
			if style.HasStroke {
				strokeAttr = style.Stroke
			}
		}
		fu := svg.FillUnder(path.D, []float64{path.Sx, path.Sy, path.Ex, path.Ey}, fills, path.Tokens)
		over := ""
		if fu.Fill != nil {
			over = svg.EdgeInk(fu.Fill, lineAttr)
		}
		color := over
		if color == "" {
			if strokeAttr != "" {
				color = svg.Esc(strokeAttr)
			} else {
				color = "var(--_l)"
			}
		}
		if (fu.Crosses || fu.Fill != nil) && over == "" {
			bg := "var(--_bg)"
			casings.WriteString(svg.Casing(path.D, ucMark(startType, path.Sx, path.Sy, path.Sdx, path.Sdy, bg, bg)+ucMark(endType, path.Ex, path.Ey, path.Edx, path.Edy, bg, bg), lineAttr, false))
		}
		dashes := ""
		switch {
		case edge.internal:
			dashes = "2 3"
		case edge.pattern == "dotted":
			dashes = "5 4"
		case edge.animate:
			dashes = "9 5"
		}
		marks := ucMark(startType, path.Sx, path.Sy, path.Sdx, path.Sdy, color, "") + ucMark(endType, path.Ex, path.Ey, path.Edx, path.Edy, color, "")
		if fu.Fill != nil && over != "" {
			marks = svg.HollowOn(marks, fu.Fill)
		}
		dashAttr := ""
		if dashes != "" {
			dashAttr = ` stroke-dasharray="` + dashes + `"`
		}
		strokeTag := ""
		if over != "" {
			strokeTag = ` stroke="` + over + `"`
		}
		cls := svg.ClassNames(reRelPrefix.ReplaceAllString(edge.classes, ""))
		edgesOut.Begin(` class="pele-edge pele-` + edge.relationshipType + cls + `" data-id="` + svg.EscText(edge.id) + `"` + strokeTag + lineAttr)
		edgesOut.RoutedPath(path, dashAttr)
		edgesOut.Raw(marks)
		edgesOut.End()
		if label.Width > 0 {
			semantic := edge.relationshipType == "include" || edge.relationshipType == "extend"
			lattrs := ""
			if semantic {
				lattrs = ` fill="var(--_m)"`
			}
			if style != nil {
				lattrs += style.Text
			}
			labelsOut.EdgeLabel(edge.id, label, ce.LabelX, ce.LabelY, lattrs, icons)
		}
	}

	content := svg.NewLayer(rc)
	content.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, icons)
	if clusters.Len() > 0 {
		content.Group(` class="pele-clusters"`, clusters)
	}
	content.Raw(svg.CasingsSVG(casings.String()))
	if edgesOut.Len() > 0 {
		content.Group(` class="pele-edges" fill="none" stroke="var(--_l)" stroke-linecap="round"`, edgesOut)
	}
	if labelsOut.Len() > 0 {
		content.Group(` class="pele-edge-labels" font-size="`+svg.Num(small)+`"`, labelsOut)
	}
	content.Group(` class="pele-nodes"`, nodesOut)

	return content.Document("usecase", width, height, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil)
}
