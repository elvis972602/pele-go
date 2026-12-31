package er

import (
	"math"
	"slices"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/layout"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
	"github.com/elvis972602/pele-go/internal/util"
)

const (
	erNodeSep     = 48.0
	erEdgeSep     = 20.0
	erRankSep     = 64.0
	erGroupPad    = 20.0
	erLoopDist    = 28.0
	erLoopBand    = 38.0
	erMinWidth    = 96.0
	erBoxPadX     = 18.0
	erBoxPadY     = 12.0
	erHeadPadY    = 9.0
	erCellPadX    = 12.0
	erCellGap     = 16.0
	erRowPad      = 9.0
	erCommentWrap = 260.0
	erNoWrap      = 1e6
	erPortGap     = 18.0
	erPortMargin  = 14.0
	erBoxAttrs    = ` fill="var(--_s)" stroke="var(--_b)"`
)

var (
	reFontFamily    = jsstr.Regexp(`[";]font-family:`)
	reDefaultPrefix = jsstr.Regexp(`^default\s?`)
	reInternalLink  = jsstr.Regexp(` internal-link(?: |$)`)
)

func numberOption(config core.Config, key string, fallback float64) float64 {
	sec := types.ConfigRecord(config, "er")
	if v, ok := types.ConfigNumber(sec, key); ok && v > 0 {
		return math.Min(v, 2000)
	}
	return fallback
}

type erRow struct {
	cells [4]text.Label
	h     float64
}

type erNodeView struct {
	node    erGraphNode
	style   svg.ResolvedStyle
	label   text.Label
	w       float64
	h       float64
	headH   float64
	rows    []erRow
	cols    []float64
	rowSize float64
	keySize float64
	mono    int
	below   bool
}

type erLoop struct {
	label text.Label
	band  float64
	at    float64
}

func fmtSize(v float64) string {
	return jsstr.FormatNumber(v)
}

func textLeft(label text.Label, x, y float64, attrs string, icons core.IconResolver, mono int) string {
	lines := label.Lines
	if len(lines) == 0 {
		return ""
	}
	if len(lines) == 1 && len(lines[0]) == 1 {
		only := lines[0][0]
		if !only.HasIcon && only.Math == nil && only.Style == mono && !(mono != 0 && strings.Contains(only.Text, "  ")) {
			return `<text` + svg.TextStyle(attrs, mono) + ` x="` + svg.Num(x) + `" y="` + svg.Num(y) + `">` + svg.Esc(only.Text) + `</text>`
		}
	}
	shared := svg.SharedStyle(label)
	shift := label.Size * 0.35
	top := y - shift - label.LineHeight/2
	var body, extra strings.Builder
	for i, line := range lines {
		middle := top + text.LineMiddle(label, i)
		if text.HasMath(line) {
			extra.WriteString(svg.LabelSVG(text.LabelLine(label, i), x+label.Widths[i]/2, middle, attrs, icons))
			continue
		}
		ly := middle + shift
		hasIcon := false
		for _, sp := range line {
			if sp.HasIcon {
				hasIcon = true
				break
			}
		}
		sx := x
		placed := false
		for _, sp := range line {
			if sp.HasIcon {
				side := label.Size * 1.1
				inner := ""
				if icons != nil {
					inner = icons(sp.Icon)
				}
				extra.WriteString(`<svg class="pele-icon" data-icon="` + svg.EscText(sp.Icon) +
					`" x="` + svg.Num(sx) + `" y="` + svg.Num(ly-label.Size*0.35-side/2) +
					`" width="` + svg.Num(side) + `" height="` + svg.Num(side) +
					`" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` +
					inner + `</svg>`)
			} else if sp.Text != "" {
				pos := ""
				if hasIcon || !placed {
					pos = ` x="` + svg.Num(sx) + `" y="` + svg.Num(ly) + `"`
				}
				body.WriteString(`<tspan` + pos + svg.SpanStyle(sp.Style&^shared) + `>` + svg.Esc(sp.Text) + `</tspan>`)
				placed = true
			}
			sx += sp.Width
		}
	}
	return `<text` + svg.TextStyle(attrs, shared) + ` xml:space="preserve">` + body.String() + `</text>` + extra.String()
}

func cellText(raw string) string {
	converted := common.ParseGenericTypes(raw)
	if converted == raw {
		return raw
	}
	converted = strings.ReplaceAll(converted, "<", "&lt;")
	return strings.ReplaceAll(converted, ">", "&gt;")
}

// renderEr renders a Model to SVG.
func renderEr(db *Model, config core.Config, rc *types.RenderContext) core.Rendered {
	if !common.RunsAcross(db.Direction) {
		return drawEr(db, config, rc, false)
	}
	return common.TurnToFit(rc, func(down bool) core.Rendered {
		return drawEr(db, config, rc, down)
	})
}

func drawEr(db *Model, config core.Config, rc *types.RenderContext, turned bool) core.Rendered {
	graph := buildErGraph(db)
	monospaced := rc.Options.HasMonospace(core.MonospaceAttributes)
	size := rc.Options.EffectiveFontSize()
	smallSize := jsmath.Round(size * 0.875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	icons := rc.Icons

	index := make(map[string]int, len(graph.Nodes))
	for i, node := range graph.Nodes {
		index[node.ID] = i
	}

	var cedges []layout.CEdge
	var edgeLabels []text.Label
	var drawn []erGraphEdge
	loops := core.NewMap[int, []*erLoop]()
	var loopOf []*erLoop

	for _, edge := range graph.Edges {
		src, okS := index[edge.Start]
		dst, okD := index[edge.End]
		if !okS || !okD {
			continue
		}
		label := text.LayoutLabel(edge.Label, true, true, measurer, smallSize, 200, 0, rc)
		var lp *erLoop
		if src == dst {
			lp = &erLoop{label: label}
			list, _ := loops.Get(src)
			list = append(list, lp)
			loops.Set(src, list)
		}
		loopOf = append(loopOf, lp)
		drawn = append(drawn, edge)
		edgeLabels = append(edgeLabels, label)
		lw, lh := 0.0, 0.0
		if label.Width > 0 {
			lw = label.Width + 12
		}
		if label.Height > 0 {
			lh = label.Height + 4
		}
		cedges = append(cedges, layout.CEdge{
			Src:    src,
			Dst:    dst,
			Minlen: 1,
			LabelW: lw,
			LabelH: lh,
		})
	}

	horizontal := func(i int) bool {
		at := i
		for steps := 0; steps < len(graph.Nodes); steps++ {
			if !graph.Nodes[at].HasParent {
				break
			}
			up, ok := index[graph.Nodes[at].ParentID]
			if !ok {
				break
			}
			if dir := graph.Nodes[up].Dir; dir != "" {
				return dir == "LR" || dir == "RL"
			}
			at = up
		}
		return db.Direction == "LR" || db.Direction == "RL"
	}

	views := make([]*erNodeView, 0, len(graph.Nodes))
	cnodes := make([]layout.CNode, 0, len(graph.Nodes))

	for i, node := range graph.Nodes {
		decls := node.CSSCompiledStyles
		if len(node.CSSStyles) > 0 {
			decls = make([]string, 0, len(node.CSSCompiledStyles)+len(node.CSSStyles))
			decls = append(decls, node.CSSCompiledStyles...)
			decls = append(decls, node.CSSStyles...)
		}
		style := svg.ResolveStyle(decls)
		base := 0
		if style.Bold {
			base |= text.StyleBold
		}
		if style.Italic {
			base |= text.StyleItalic
		}
		mono := 0
		if monospaced && !reFontFamily.MatchString(style.Text) {
			mono = text.StyleMono
		}
		nameSize := size
		rowSize := smallSize
		keySize := jsmath.Round(size * 0.75)
		if style.HasFontSize {
			nameSize = style.FontSize
			rowSize = style.FontSize
			keySize = style.FontSize
		}
		var label text.Label
		if node.IsGroup {
			label = text.LayoutLabel(node.Label, true, true, measurer, nameSize, 4000, base, rc)
		} else {
			raw := node.Alias
			if raw == "" {
				raw = node.Label
			}
			label = text.LayoutLabel(raw, true, true, measurer, nameSize, 240, base, rc)
		}
		own, _ := loops.Get(i)
		below := len(own) > 0 && !node.IsGroup && horizontal(i)
		view := &erNodeView{
			node:    node,
			style:   style,
			label:   label,
			rowSize: rowSize,
			keySize: keySize,
			mono:    mono,
			below:   below,
		}
		reach := 0.0
		bands := 0.0
		for _, lp := range own {
			if below {
				lp.band = math.Max(erLoopBand, lp.label.Width+12)
				reach = math.Max(reach, lp.label.Height)
			} else {
				lp.band = math.Max(erLoopBand, lp.label.Height+6)
				reach = math.Max(reach, lp.label.Width)
			}
			bands += lp.band
		}
		minW := erMinWidth
		if below && bands+8 > minW {
			minW = bands + 8
		}
		var c layout.CNode
		if node.IsGroup {
			c = layout.NewCNode(0, 0, -1)
			c.IsGroup = true
			if node.Dir != "" {
				c.Dir = layout.Direction(node.Dir)
			}
			c.PadX = erGroupPad
			if view.label.Height > 0 {
				c.PadTop = view.label.Height + 16
			} else {
				c.PadTop = erGroupPad
			}
			c.PadBottom = erGroupPad
			c.MinW = math.Max(view.label.Width+2*erGroupPad-12, erMinWidth)
		} else {
			nameH := math.Max(label.Height, jsmath.Round(nameSize*1.5))
			if len(node.Attributes) == 0 {
				view.w = math.Max(label.Width+2*erBoxPadX, minW)
				minH := 0.0
				if !below {
					minH = bands + 8
				}
				view.h = math.Max(nameH+2*erBoxPadY, minH)
			} else {
				rowLine := jsmath.Round(rowSize * 1.5)
				var widths [4]float64
				for _, attr := range node.Attributes {
					cells := [4]text.Label{
						text.LayoutLabel(cellText(attr.Type), true, true, measurer, rowSize, erNoWrap, base|mono, rc),
						text.LayoutLabel(cellText(attr.Name), true, true, measurer, rowSize, erNoWrap, base|mono, rc),
						text.LayoutLabel(strings.Join(attr.Keys, ", "), true, false, measurer, keySize, erNoWrap, base|mono, rc),
						text.LayoutLabel(cellText(attr.Comment), true, true, measurer, rowSize, erCommentWrap, base, rc),
					}
					h := rowLine
					for k := 0; k < 4; k++ {
						if cells[k].Width > widths[k] {
							widths[k] = cells[k].Width
						}
						if cells[k].Height > h {
							h = cells[k].Height
						}
					}
					view.rows = append(view.rows, erRow{cells: cells, h: h + erRowPad})
					view.h += h + erRowPad
				}
				columns := 0
				inner := 0.0
				for _, w := range widths {
					if w == 0 {
						continue
					}
					// One addition per column, as the order decides the last bit.
					if columns > 0 {
						w += erCellGap
					}
					inner += w
					columns++
				}
				view.w = math.Max(inner+2*erCellPadX, math.Max(label.Width+2*erBoxPadX, minW))
				spare := 0.0
				if columns > 0 {
					spare = (view.w - inner - 2*erCellPadX) / float64(columns)
				}
				x := erCellPadX
				for _, w := range widths {
					view.cols = append(view.cols, x)
					if w > 0 {
						x += w + spare + erCellGap
					}
				}
				view.headH = nameH + 2*erHeadPadY
				view.h += view.headH
			}
			room := 0.0
			if len(own) > 0 {
				room = 2 * (markerLength + erLoopDist*0.75 + 10 + reach)
			}
			if below {
				c = layout.NewCNode(view.w, view.h+room, -1)
			} else {
				c = layout.NewCNode(view.w+room, view.h, -1)
			}
		}
		c.Seq = len(views)
		views = append(views, view)
		cnodes = append(cnodes, c)
	}

	for i, node := range graph.Nodes {
		if node.HasParent {
			if pIdx, ok := index[node.ParentID]; ok {
				cnodes[i].Parent = pIdx
			} else {
				cnodes[i].Parent = -1
			}
		} else {
			cnodes[i].Parent = -1
		}
	}

	rootDir := layout.Direction(db.Direction)
	if turned {
		rootDir = layout.DirTB
	}
	res := layout.CompoundLayout(cnodes, cedges, rootDir, layout.LayeredOptions{
		NodeSep: numberOption(config, "nodeSpacing", erNodeSep),
		EdgeSep: erEdgeSep,
		RankSep: numberOption(config, "rankSpacing", erRankSep),
		PortSep: 24,
	})

	spreadEnds(cedges, cnodes, views)

	layoutWidth := res.Width
	for _, entry := range loops.Entries() {
		c := &cnodes[entry.Key]
		if !c.IsGroup {
			continue
		}
		reach := 0.0
		for _, lp := range entry.Value {
			if lp.label.Width > reach {
				reach = lp.label.Width
			}
		}
		cand := c.X + c.W/2 + markerLength + erLoopDist*0.75 + 10 + reach
		if cand > layoutWidth {
			layoutWidth = cand
		}
	}

	title := svg.TitleLabel(db.Title, db.HasTitle, measurer, size, 4000, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 12
	}
	inner := math.Max(layoutWidth, title.Width)
	ox := pad + (inner-layoutWidth)/2
	oy := pad + titleHeight
	layout.ShiftLayout(cnodes, cedges, ox, oy)
	width := int(math.Ceil(inner + 2*pad))
	height := int(math.Ceil(res.Height + titleHeight + 2*pad))
	var links []core.LinkInfo

	crossings := make(svg.Crossings)
	anyGroup := false
	for i := range cnodes {
		if cnodes[i].IsGroup {
			anyGroup = true
			break
		}
	}
	if anyGroup {
		for i := range cedges {
			svg.MarkCrossings(crossings, cedges[i].Route)
		}
	}

	clusters, nodesOut := svg.NewLayer(rc), svg.NewLayer(rc)
	var fills []svg.Fill

	for i, view := range views {
		c := &cnodes[i]
		node := view.node
		classes := svg.ClassNames(reDefaultPrefix.ReplaceAllString(node.CSSClasses, ""))
		if c.IsGroup {
			view.w = c.W
			view.h = c.H
			x := c.X - c.W/2
			y := c.Y - c.H/2
			titleX := svg.ClusterTitleX(c, view.label.Width, crossings, erGroupPad)
			if svg.Paints(view.style.Shape) {
				fills = append(fills, svg.Fill{Box: [4]float64{x, y, x + c.W, y + c.H}, Shape: view.style.Shape})
			}
			fillOp := ` fill-opacity="0.5"`
			if svg.SetsFill(view.style.Shape) {
				fillOp = ""
			}
			clusters.Begin(` class="pele-cluster` + classes + `" data-id="` + svg.EscText(node.ID) + `"`)
			clusters.Rect(x, y, c.W, c.H, 0, ` fill="var(--_a)"`+fillOp+` stroke="var(--_b)"`+svg.ApplyRounded(view.style.Shape))
			clusters.Label(view.label, titleX, y+8+view.label.Height/2, ` class="pele-cluster-label"`+svg.InkFill(view.style, "var(--_m)")+view.style.Text, icons)
			clusters.End()
			continue
		}

		w := view.w
		h := view.h
		x0 := -w / 2
		y0 := -h / 2
		textAttr := view.style.Text
		color := svg.InkFill(view.style, "")
		muted := color
		if muted == "" {
			muted = ` fill="var(--_m)"`
		}
		shapeAttr := `x="` + svg.Num(x0) + `" y="` + svg.Num(y0) + `" width="` + svg.Num(w) + `" height="` + svg.Num(h) + `"`
		nameY := 0.0
		if len(view.rows) > 0 {
			nameY = y0 + view.headH/2
		}
		name := svg.LabelSVG(view.label, 0, nameY, ` class="pele-label"`+color+textAttr, icons)
		rawDisplay := node.Alias
		if rawDisplay == "" {
			rawDisplay = node.Label
		}
		display := entity.DecodeEntities(rawDisplay)
		linksEnabled := rc.Options.Links == nil || *rc.Options.Links
		if reInternalLink.MatchString(classes+" ") && name != "" && linksEnabled {
			safe := util.InternalLink(display, &rc.Options)
			target := svg.Esc(display)
			hrefAttr := ""
			if safe {
				hrefAttr = ` href="` + target + `"` + util.RelAttr(&rc.Options)
			}
			name = `<a class="internal-link"` + hrefAttr + ` data-href="` + target + `">` + name + `</a>`
			links = append(links, core.LinkInfo{ID: node.Label, Href: display, Internal: true})
		}

		var body string
		if len(view.rows) == 0 {
			body = `<rect ` + shapeAttr + svg.ApplyRounded(erBoxAttrs+view.style.Shape) + `/>` + name
		} else {
			rowLine := jsmath.Round(view.rowSize * 1.5)
			lineColor := "var(--_b)"
			if view.style.HasStroke && view.style.Stroke != "" {
				lineColor = svg.Esc(view.style.Stroke)
			}
			var stripes, cells strings.Builder
			y := y0 + view.headH
			for r, row := range view.rows {
				if r%2 == 0 {
					spanAttr := `x="` + svg.Num(x0) + `" width="` + svg.Num(w) + `"`
					if r == len(view.rows)-1 {
						stripes.WriteString(`<rect ` + spanAttr + ` y="` + svg.Num(y) + `" height="` + svg.Num(row.h) + `"` + svg.Rounded + `/>` +
							`<rect ` + spanAttr + ` y="` + svg.Num(y) + `" height="` + svg.Num(row.h/2) + `"/>`)
					} else {
						stripes.WriteString(`<rect ` + spanAttr + ` y="` + svg.Num(y) + `" height="` + svg.Num(row.h) + `"/>`)
					}
				}
				baseline := y + erRowPad/2 + rowLine/2 + view.rowSize*0.35
				cells.WriteString(textLeft(row.cells[0], x0+view.cols[0], baseline, ` class="pele-er-type"`+muted+textAttr, icons, view.mono))
				cells.WriteString(textLeft(row.cells[1], x0+view.cols[1], baseline, ` class="pele-er-name"`+color+textAttr, icons, view.mono))
				cells.WriteString(textLeft(row.cells[2], x0+view.cols[2], baseline, ` class="pele-er-keys" font-size="`+fmtSize(view.keySize)+`"`+muted+textAttr, icons, view.mono))
				cells.WriteString(textLeft(row.cells[3], x0+view.cols[3], baseline, ` class="pele-er-comment"`+muted+textAttr, icons, 0))
				y += row.h
			}
			dividerY := svg.Num(y0 + view.headH)
			tone := svg.Ink(view.style.Shape, "")
			shade := "var(--_bg)"
			if tone == svg.OnLight {
				shade = svg.OnDark
			} else if tone == svg.OnDark {
				shade = svg.OnLight
			}
			stripeOp := ""
			if strings.Contains(view.style.Shape, "fill:") {
				stripeOp = ` opacity="0.6"`
			}
			body = `<rect ` + shapeAttr + svg.ApplyRounded(erBoxAttrs+view.style.Shape) + `/>` +
				`<g class="pele-er-stripes" fill="` + shade + `"` + stripeOp + `>` + stripes.String() + `</g>` +
				`<path class="pele-er-divider" d="M` + svg.Num(x0) + `,` + dividerY + `H` + svg.Num(x0+w) + `" stroke="` + lineColor + `"/>` +
				`<rect ` + shapeAttr + ` fill="none" stroke="var(--_b)"` + svg.ApplyRounded(view.style.Line) + `/>` +
				name +
				`<g class="pele-er-attributes" font-size="` + fmtSize(view.rowSize) + `">` + cells.String() + `</g>`
		}
		nodesOut.Begin(` class="pele-node pele-entity` + classes + `" data-id="` + svg.EscText(node.Label) + `" transform="translate(` + svg.Num(c.X) + `,` + svg.Num(c.Y) + `)"`)
		nodesOut.Raw(body)
		nodesOut.End()
	}

	for _, entry := range loops.Entries() {
		view := views[entry.Key]
		own := entry.Value
		total := 0.0
		for _, lp := range own {
			total += lp.band
		}
		sideLen := view.h
		if view.below {
			sideLen = view.w
		}
		scale := math.Min(1, math.Max(sideLen-8, 0)/total)
		at := (-total * scale) / 2
		for _, lp := range own {
			lp.band *= scale
			lp.at = at + lp.band/2
			at += lp.band
		}
	}

	var casings strings.Builder
	edgesOut, labelsOut := svg.NewLayer(rc), svg.NewLayer(rc)
	for i := range cedges {
		ce := &cedges[i]
		edge := drawn[i]
		label := edgeLabels[i]
		var d, start, end string
		lp := loopOf[i]
		if lp != nil {
			c := &cnodes[ce.Src]
			view := views[ce.Src]
			spread := math.Max(math.Min(lp.band/2-6, 13), 1)
			far := markerLength + erLoopDist*0.75 + 6
			if view.below {
				x := c.X + lp.at
				y := c.Y + view.h/2
				turn := svg.Num(y + markerLength)
				out := svg.Num(y + markerLength + erLoopDist)
				d = `M` + svg.Num(x-spread) + `,` + svg.Num(y) + `V` + turn + `C` + svg.Num(x-spread) + `,` + out + ` ` + svg.Num(x+spread) + `,` + out + ` ` + svg.Num(x+spread) + `,` + turn + `V` + svg.Num(y)
				start = erMarker(edge.ArrowTypeStart, x-spread, y, 0, -1)
				end = erMarker(edge.ArrowTypeEnd, x+spread, y, 0, -1)
				ce.LabelX = x
				ce.LabelY = y + far + label.Height/2
			} else {
				x := c.X + view.w/2
				y := c.Y + lp.at
				turn := svg.Num(x + markerLength)
				out := svg.Num(x + markerLength + erLoopDist)
				d = `M` + svg.Num(x) + `,` + svg.Num(y-spread) + `H` + turn + `C` + out + `,` + svg.Num(y-spread) + ` ` + out + `,` + svg.Num(y+spread) + ` ` + turn + `,` + svg.Num(y+spread) + `H` + svg.Num(x)
				start = erMarker(edge.ArrowTypeStart, x, y-spread, -1, 0)
				end = erMarker(edge.ArrowTypeEnd, x, y+spread, -1, 0)
				ce.LabelX = x + far + label.Width/2
				ce.LabelY = y
			}
		} else {
			route := straighten(ce.Route)
			if len(route) < 6 {
				continue
			}
			inset(route, 0, views[ce.Src], &cnodes[ce.Src])
			inset(route, len(route)-3, views[ce.Dst], &cnodes[ce.Dst])
			dx := math.Abs(route[len(route)-3] - route[0])
			dy := math.Abs(route[len(route)-2] - route[1])
			direct := len(route) == 6 && (dx < 0.01 || dy < 0.01 || math.Hypot(dx, dy) <= 3*markerLength)
			stub := markerLength
			if direct {
				stub = 0
			}
			path := svg.RoutePath(route, "", stub, stub, -1, -1)
			if stub > 0 {
				d = `M` + svg.Num(path.Sx) + `,` + svg.Num(path.Sy) + `L` + path.D[1:] + `L` + svg.Num(path.Ex) + `,` + svg.Num(path.Ey)
			} else {
				d = path.D
			}
			start = erMarker(edge.ArrowTypeStart, path.Sx, path.Sy, path.Sdx, path.Sdy)
			end = erMarker(edge.ArrowTypeEnd, path.Ex, path.Ey, path.Edx, path.Edy)
		}
		under := svg.FillUnder(d, nil, fills, nil)
		over := ""
		needsCasing := false
		if under.Crosses {
			needsCasing = true
		} else if under.Fill != nil {
			over = svg.EdgeInk(under.Fill, "")
			if over == "" {
				needsCasing = true
			}
		}
		if needsCasing {
			casings.WriteString(svg.Casing(d, start+end, "", false))
		}
		if under.Fill != nil && over != "" {
			start = svg.HollowOn(start, under.Fill)
			end = svg.HollowOn(end, under.Fill)
		}
		dashed := edge.Pattern == "dashed"
		relCls := "identifying"
		dashAttr := ""
		if dashed {
			relCls = "non-identifying"
			dashAttr = ` stroke-dasharray="4 3"`
		}
		strokeAttr := ""
		if over != "" {
			strokeAttr = ` stroke="` + over + `"`
		}
		edgesOut.Begin(` class="pele-edge pele-er-` + relCls + `" data-id="` + svg.EscText(edge.ID) + `"` + strokeAttr)
		edgesOut.Path(d, dashAttr)
		edgesOut.Raw(start)
		edgesOut.Raw(end)
		edgesOut.End()
		if label.Width > 0 {
			labelsOut.EdgeLabel(edge.ID, label, ce.LabelX, ce.LabelY, "", icons)
		}
	}

	content := svg.NewLayer(rc)
	content.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	if clusters.Len() > 0 {
		content.Group(` class="pele-clusters"`, clusters)
	}
	content.Raw(svg.CasingsSVG(casings.String()))
	if edgesOut.Len() > 0 {
		content.Group(` class="pele-edges" fill="none" stroke="var(--_l)" stroke-linecap="round"`, edgesOut)
	}
	if labelsOut.Len() > 0 {
		content.Group(` class="pele-edge-labels" font-size="`+fmtSize(smallSize)+`"`, labelsOut)
	}
	content.Group(` class="pele-nodes"`, nodesOut)

	return content.Document("er", width, height, size, rc, svg.Accessible{AccTitle: db.AccTitle, AccDescr: db.AccDescr}, links)
}

func straighten(route []float64) []float64 {
	if len(route) < 3 {
		return nil
	}
	out := make([]float64, 0, len(route))
	out = append(out, route[0], route[1], route[2])
	for k := 3; k < len(route); k += 3 {
		prev := len(out) - 3
		flat := func(axis int) bool {
			return math.Abs(out[prev+axis]-route[k+axis]) < 0.01 && math.Abs(route[k+axis]-route[k+3+axis]) < 0.01
		}
		if k+3 < len(route) && (flat(0) || flat(1)) {
			continue
		}
		out = append(out, route[k], route[k+1], route[k+2])
	}
	return out
}

type erEnd struct {
	route  []float64
	at     int
	toward float64
}

func spreadEnds(cedges []layout.CEdge, cnodes []layout.CNode, views []*erNodeView) {
	sides := core.NewMap[int, []*erEnd]()
	add := func(node int, route []float64, at, next int) {
		c := &cnodes[node]
		dx := route[at] - c.X
		dy := route[at+1] - c.Y
		var side int
		if math.Abs(math.Abs(dy)-c.H/2) < 0.5 {
			if dy < 0 {
				side = 0
			} else {
				side = 2
			}
		} else if math.Abs(math.Abs(dx)-c.W/2) < 0.5 {
			if dx < 0 {
				side = 3
			} else {
				side = 1
			}
		} else {
			return
		}
		key := node*4 + side
		axisOff := 0
		if (side & 1) != 0 {
			axisOff = 1
		}
		end := &erEnd{route: route, at: at, toward: route[next+axisOff]}
		list, _ := sides.Get(key)
		list = append(list, end)
		sides.Set(key, list)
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
	for _, entry := range sides.Entries() {
		ends := entry.Value
		if len(ends) < 2 {
			continue
		}
		key := entry.Key
		node := key >> 2
		vertical := (key & 1) == 1
		var length float64
		if cnodes[node].IsGroup {
			if vertical {
				length = cnodes[node].H
			} else {
				length = cnodes[node].W
			}
		} else {
			if vertical {
				length = views[node].h
			} else {
				length = views[node].w
			}
		}
		step := math.Max(math.Min(erPortGap, (length-2*erPortMargin)/float64(len(ends)-1)), 0)
		center := cnodes[node].X
		axisOff := 0
		if vertical {
			center = cnodes[node].Y
			axisOff = 1
		}
		slices.SortStableFunc(ends, func(a, b *erEnd) int {
			if a.toward < b.toward {
				return -1
			}
			if a.toward > b.toward {
				return 1
			}
			return 0
		})
		for i, e := range ends {
			e.route[e.at+axisOff] = center + (float64(i)-float64(len(ends)-1)/2)*step
		}
	}
}

func inset(route []float64, at int, view *erNodeView, c *layout.CNode) {
	if c.IsGroup {
		return
	}
	dx := route[at] - c.X
	dy := route[at+1] - c.Y
	if c.W != view.w && math.Abs(math.Abs(dx)-c.W/2) < 0.5 {
		route[at] -= (jsmath.Sign(dx) * (c.W - view.w)) / 2
	}
	if c.H != view.h && math.Abs(math.Abs(dy)-c.H/2) < 0.5 {
		route[at+1] -= (jsmath.Sign(dy) * (c.H - view.h)) / 2
	}
}
