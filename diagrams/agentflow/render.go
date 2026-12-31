package agentflow

import (
	"math"
	"strconv"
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
	afPalette   = 8
	afNodeSep   = 40.0
	afEdgeSep   = 16.0
	afRankSep   = 48.0
	afGroupPad  = 20.0
	afLoop      = 26.0
	afDots      = 14.0
	afCollapsed = "collapsed"
)

var (
	flowEnd = map[layout.Dir]int{
		layout.DirTB: 2,
		layout.DirRL: 3,
		layout.DirBT: 0,
		layout.DirLR: 1,
	}
	reLeadingDefault = jsstr.Regexp(`^default\s?`)
	reInternalLink   = jsstr.Regexp(` internal-link(?: |$)`)
	reEdgeCleanup    = jsstr.Regexp(`edge-thickness-normal|edge-pattern-solid|flowchart-link`)
)

func agentGraph(db *Model, config core.Config) *resolved {
	if db.graph != nil {
		return db.graph
	}
	flow := types.ConfigRecord(config, "flowchart")
	curve, _ := types.ConfigString(flow, "curve")
	db.graph = buildAgentGraph(db, afPalette, curve)
	return db.graph
}

func numberOption(config core.Config, key string, fallback float64) float64 {
	sec := types.ConfigRecord(config, "agentflow")
	if v, ok := types.ConfigNumber(sec, key); ok && v > 0 {
		return math.Min(v, 2000)
	}
	return fallback
}

func tint(slot int, wash string, style svg.ResolvedStyle) string {
	color := svg.SeriesColor(slot)
	fo := ` fill-opacity="` + wash + `"`
	if svg.SetsFill(style.Shape) {
		fo = ""
	}
	return ` fill="` + color + `"` + fo + ` stroke="` + color + `"`
}

func afDot(x, y float64) string {
	return "M" + svg.Num(x-1.75) + "," + svg.Num(y) + "a1.75,1.75 0 1 0 3.5,0a1.75,1.75 0 1 0 -3.5,0Z"
}

type nodeView struct {
	node  *graphNode
	style svg.ResolvedStyle
	label text.Label
	shape string
	w, h  float64
	dy    float64
	loops int
}

// renderAgentflow renders a Model to SVG.
func renderAgentflow(db *Model, config core.Config, rc *types.RenderContext) core.Rendered {
	if !common.RunsAcross(db.Direction) {
		return drawAgentflow(db, config, rc, false)
	}
	return common.TurnToFit(rc, func(down bool) core.Rendered {
		return drawAgentflow(db, config, rc, down)
	})
}

func drawAgentflow(db *Model, config core.Config, rc *types.RenderContext, turned bool) core.Rendered {
	graph := agentGraph(db, config)
	size := rc.Options.EffectiveFontSize()
	edgeSize := jsmath.Round(size * 0.875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	wrapWidth := numberOption(config, "wrappingWidth", 120)
	minWidth := numberOption(config, "minNodeWidth", 120)
	pad := rc.Options.EffectivePadding()
	icons := rc.Options.Icons

	index := make(map[string]int, len(graph.Nodes))
	views := make([]nodeView, len(graph.Nodes))
	cnodes := make([]layout.CNode, len(graph.Nodes))
	for i, node := range graph.Nodes {
		index[node.ID] = i
		styles := node.CSSCompiledStyles
		if len(node.CSSStyles) > 0 {
			styles = make([]string, 0, len(node.CSSCompiledStyles)+len(node.CSSStyles))
			styles = append(styles, node.CSSCompiledStyles...)
			styles = append(styles, node.CSSStyles...)
		}
		style := svg.ResolveStyle(styles)
		textStyle := 0
		if style.Bold {
			textStyle |= text.StyleBold
		}
		if style.Italic {
			textStyle |= text.StyleItalic
		}
		markdown := node.LabelType == "markdown"
		fontSize := size
		if style.HasFontSize {
			fontSize = style.FontSize
		}
		var v nodeView
		var c layout.CNode
		switch {
		case node.IsGroup:
			label := text.LayoutLabel(node.Label, node.HasLabel, markdown, measurer, fontSize, 4000, textStyle, rc)
			v = nodeView{node: node, style: style, label: label, shape: "group"}
			c = layout.NewCNode(0, 0, -1)
			c.IsGroup = true
			if node.Dir != "" {
				c.Dir = layout.Direction(node.Dir)
			}
			c.PadX = afGroupPad
			if label.Height > 0 {
				c.PadTop = label.Height + 16
			} else {
				c.PadTop = afGroupPad
			}
			c.PadBottom = afGroupPad
			c.MinW = label.Width + 2*afGroupPad - 12
		case node.Shape == "collapsedGroup":
			label := text.LayoutLabel(node.Label, node.HasLabel, markdown, measurer, fontSize, wrapWidth, textStyle, rc)
			w := math.Max(label.Width, minWidth) + 2*svg.PadX
			h := label.Height + 2*svg.PadY + afDots
			v = nodeView{node: node, style: style, label: label, shape: afCollapsed, w: w, h: h, dy: -afDots / 2}
			c = layout.NewCNode(w, h, -1)
		default:
			shape := common.CanonicalShape(node.Shape)
			label := text.LayoutLabel(node.Label, node.HasLabel, markdown, measurer, fontSize, wrapWidth, textStyle, rc)
			tw := math.Max(label.Width, minWidth)
			if shape == "diam" {
				tw = label.Width
			}
			s := svg.ComputeShapeSize(shape, tw, label.Height)
			v = nodeView{node: node, style: style, label: label, shape: shape, w: s.W, h: s.H, dy: s.Dy}
			c = layout.NewCNode(s.W, s.H, -1)
		}
		c.Seq = i
		views[i] = v
		cnodes[i] = c
	}
	for i, node := range graph.Nodes {
		if node.HasParent {
			if p, ok := index[node.ParentID]; ok {
				cnodes[i].Parent = p
			}
		}
	}
	ends := make([][2]int, len(graph.Edges))
	for i, edge := range graph.Edges {
		s, oks := index[edge.Start]
		if !oks {
			s = -1
		}
		e, oke := index[edge.End]
		if !oke {
			e = -1
		}
		ends[i] = [2]int{s, e}
	}
	layout.InheritCrossedDirections(cnodes, ends)

	rootDir := layout.Direction(db.Direction)
	if turned {
		rootDir = layout.DirTB
	}
	flowOf := func(i int) layout.Dir {
		var dir layout.Dir
		for p, hops := cnodes[i].Parent, 0; p >= 0 && dir == "" && hops < 10000; p, hops = cnodes[p].Parent, hops+1 {
			dir = cnodes[p].Dir
		}
		if dir != "" {
			return dir
		}
		return rootDir
	}
	flowsSideways := func(i int) bool {
		dir := flowOf(i)
		return dir == layout.DirLR || dir == layout.DirRL
	}

	depth := make([]int, len(cnodes))
	for i := range depth {
		depth[i] = -1
	}
	for i := range cnodes {
		var chain []int
		j := i
		for j >= 0 && depth[j] < 0 && len(chain) <= len(cnodes) {
			chain = append(chain, j)
			j = cnodes[j].Parent
		}
		d := 0
		if j >= 0 {
			d = depth[j] + 1
		}
		for k := len(chain) - 1; k >= 0; k-- {
			depth[chain[k]] = d
			d++
		}
	}
	contains := func(group, i int) bool {
		j := i
		for d := depth[i]; d > depth[group]; d-- {
			j = cnodes[j].Parent
		}
		return j == group && i != group
	}

	type heldEdge struct {
		edge  *graphEdge
		label text.Label
		src   int
		dst   int
	}
	var cedges []layout.CEdge
	var edgeLabels []text.Label
	var drawn []*graphEdge
	var held []heldEdge
	for _, edge := range graph.Edges {
		src, oks := index[edge.Start]
		dst, okt := index[edge.End]
		if !oks || !okt {
			continue
		}
		label := text.LayoutLabel(edge.Label, edge.Label != "", edge.LabelType == "markdown", measurer, edgeSize, wrapWidth, 0, rc)
		if contains(src, dst) || contains(dst, src) {
			held = append(held, heldEdge{edge: edge, label: label, src: src, dst: dst})
			continue
		}
		if src == dst {
			views[src].loops++
			if flowsSideways(src) {
				extra := 0.0
				if label.Height > 0 {
					extra = label.Height + 8
				}
				cnodes[src].H += 2 * (afLoop + extra)
			} else {
				extra := 0.0
				if label.Width > 0 {
					extra = label.Width + 12
				}
				cnodes[src].W += 2 * (afLoop + extra)
			}
		}
		minlen := 1
		if edge.HasMinlen {
			minlen = edge.Minlen
		}
		lw, lh := 0.0, 0.0
		if label.Width > 0 {
			lw = label.Width + 12
			lh = label.Height + 4
		}
		drawn = append(drawn, edge)
		edgeLabels = append(edgeLabels, label)
		cedges = append(cedges, layout.CEdge{
			Src:    src,
			Dst:    dst,
			Minlen: minlen,
			LabelW: lw,
			LabelH: lh,
		})
	}

	res := layout.CompoundLayout(cnodes, cedges, rootDir, layout.LayeredOptions{
		NodeSep: numberOption(config, "nodeSpacing", afNodeSep),
		EdgeSep: afEdgeSep,
		RankSep: numberOption(config, "rankSpacing", afRankSep),
		PortSep: 20,
	})

	title := text.LayoutLabel(db.Title, db.HasTitle && db.Title != "", false, measurer, size, 4000, text.StyleBold, rc)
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
	var links []core.LinkInfo

	heldPaths := make([]svg.EdgePath, 0, len(held))
	heldLabels := make([]float64, 0, len(held)*2)
	heldRoutes := make([][]float64, 0, len(held))
	careful := len(held)*len(cnodes) < 2e6
	for _, h := range held {
		out := contains(h.dst, h.src)
		outer, i := h.src, h.dst
		if out {
			outer, i = h.dst, h.src
		}
		g, n := cnodes[outer], cnodes[i]
		dir := g.Dir
		if dir == "" {
			dir = flowOf(outer)
		}
		end := flowEnd[dir]
		first := (end + 2) & 3
		if out {
			first = end
		}
		toward := func(side int) []float64 {
			upright := side&1 == 0
			sign := 1.0
			if side == 0 || side == 3 {
				sign = -1
			}
			nx, ny := n.X, n.Y
			bx, by := n.X, n.Y
			axis := 1.0
			if upright {
				ny = n.Y + sign*n.H/2
				by = g.Y + sign*g.H/2
				axis = 0
			} else {
				nx = n.X + sign*n.W/2
				bx = g.X + sign*g.W/2
			}
			if out {
				return []float64{nx, ny, axis, bx, by, axis}
			}
			return []float64{bx, by, axis, nx, ny, axis}
		}
		blocked := func(r []float64) bool {
			for k := range cnodes {
				c := cnodes[k]
				if k != i && !c.IsGroup &&
					c.X+c.W/2 > math.Min(r[0], r[3])-1 &&
					c.X-c.W/2 < math.Max(r[0], r[3])+1 &&
					c.Y+c.H/2 > math.Min(r[1], r[4])-1 &&
					c.Y-c.H/2 < math.Max(r[1], r[4])+1 {
					return true
				}
			}
			return false
		}
		rt := toward(first)
		if careful && blocked(rt) {
			for _, side := range [3]int{(first + 1) & 3, (first + 3) & 3, (first + 2) & 3} {
				other := toward(side)
				if !blocked(other) {
					rt = other
					break
				}
			}
		}
		heldRoutes = append(heldRoutes, rt)
		heldLabels = append(heldLabels, (rt[0]+rt[3])/2, (rt[1]+rt[4])/2)
		drawnRoute := append([]float64(nil), rt...)
		at := 3
		if out {
			at = 0
		}
		svg.InsetRoute(drawnRoute, at, views[i].shape, views[i].w, views[i].h, &cnodes[i])
		heldPaths = append(heldPaths, svg.RoutePath(drawnRoute, "linear", 0, svg.MarkerTrim(h.edge.ArrowTypeEnd), -1, -1))
	}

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
		for _, rt := range heldRoutes {
			svg.MarkCrossings(crossings, rt)
		}
	}

	clusters, nodesOut := svg.NewLayer(rc), svg.NewLayer(rc)
	var fills []svg.Fill
	for i := range views {
		v := &views[i]
		c := &cnodes[i]
		node := v.node
		x, y := c.X, c.Y
		classes := svg.ClassNames(reLeadingDefault.ReplaceAllString(node.CSSClasses, ""))
		id := svg.EscText(node.ID)
		if c.IsGroup {
			if svg.Paints(v.style.Shape) {
				fills = append(fills, svg.Fill{Box: [4]float64{x - c.W/2, y - c.H/2, x + c.W/2, y + c.H/2}, Shape: v.style.Shape})
			}
			titleX := svg.ClusterTitleX(c, v.label.Width, crossings, afGroupPad)
			slot := kindCount
			if node.HasColorIdx {
				slot = node.ColorIndex
			}
			clusters.Begin(` class="pele-cluster pele-flow` + classes + `" data-id="` + id + `"`)
			clusters.Rect(x-c.W/2, y-c.H/2, c.W, c.H, 0, svg.ApplyRounded(tint(slot, "0.06", v.style)+v.style.Shape))
			clusters.Label(v.label, titleX, y-c.H/2+8+v.label.Height/2, ` class="pele-cluster-label"`+svg.InkFill(v.style, "var(--_m)")+v.style.Text, icons)
			clusters.End()
			continue
		}

		w, h := v.w, v.h
		kindAttr := ""
		var shape string
		if v.shape == afCollapsed {
			slot := kindCount
			if node.HasColorIdx {
				slot = node.ColorIndex
			}
			color := svg.SeriesColor(slot)
			lineY := h/2 - afDots - 2
			dotsY := lineY + (afDots+2)/2
			shape = `<rect x="` + svg.Num(-w/2) + `" y="` + svg.Num(-h/2) + `" width="` + svg.Num(w) + `" height="` + svg.Num(h) + `"` +
				svg.ApplyRounded(tint(slot, "0.06", v.style)+v.style.Shape) + `/>` +
				`<path d="M` + svg.Num(-w/2+10) + `,` + svg.Num(lineY) + `H` + svg.Num(w/2-10) + `" fill="none" stroke="` + color + `" stroke-dasharray="3 3"` + v.style.Line + `/>` +
				`<path class="pele-collapsed-mark" d="` + afDot(-9, dotsY) + afDot(0, dotsY) + afDot(9, dotsY) + `" fill="` + color + `" stroke="none"/>`
		} else {
			k := node.Kind
			if k == "" {
				k = "task"
			}
			slot, ok := kindSlot[k]
			if !ok {
				slot = 1
			}
			kindAttr = " pele-kind-" + k
			shape = svg.DrawShape(v.shape, w, h, tint(slot, "0.14", v.style)+v.style.Shape, ` stroke="`+svg.SeriesColor(slot)+`"`+v.style.Line)
		}

		ink := ""
		if v.shape == afCollapsed || svg.ShapeFilled(v.shape) {
			ink = svg.InkFill(v.style, "")
		}
		txt := svg.LabelSVG(v.label, 0, v.dy, ` class="pele-label"`+ink+v.style.Text, icons)
		internal := reInternalLink.MatchString(classes + " ")
		if internal && node.Label != "" && (rc.Options.Links == nil || *rc.Options.Links) {
			name := entity.DecodeEntities(node.Label)
			safe := util.InternalLink(name, &rc.Options)
			target := svg.Esc(name)
			href := ""
			if safe {
				href = ` href="` + target + `"` + util.RelAttr(&rc.Options)
			}
			txt = `<a class="internal-link"` + href + ` data-href="` + target + `">` + txt + `</a>`
			links = append(links, core.LinkInfo{ID: node.ID, Href: name, Internal: true})
		}
		body := shape + txt
		if node.Tooltip != "" {
			body = `<title>` + svg.EscText(node.Tooltip) + `</title>` + body
		}
		if node.Link != "" {
			extra := ""
			if node.LinkTarget != "" {
				extra = ` target="` + svg.Esc(node.LinkTarget) + `"`
			}
			body = util.Linked(body, node.Link, node.ID, &links, &rc.Options, extra)
		}
		nodesOut.Begin(` class="pele-node pele-shape-` + v.shape + kindAttr + classes + `" data-id="` + id + `" transform="translate(` + svg.Num(x) + `,` + svg.Num(y) + `)"`)
		nodesOut.Raw(body)
		nodesOut.End()
	}

	var casings strings.Builder
	edgesOut, labelsOut := svg.NewLayer(rc), svg.NewLayer(rc)
	putEdge := func(edge *graphEdge, label text.Label, path svg.EdgePath, x, y float64) {
		var style *svg.ResolvedStyle
		if len(edge.Style) > 0 || len(edge.CSSCompiledStyles) > 0 {
			combined := make([]string, 0, len(edge.CSSCompiledStyles)+len(edge.Style))
			combined = append(combined, edge.CSSCompiledStyles...)
			combined = append(combined, edge.Style...)
			st := svg.ResolveStyle(combined)
			style = &st
		}
		lineAttr := ""
		stroke := ""
		hasStroke := false
		textAttr := ""
		if style != nil {
			lineAttr = style.Line
			stroke = style.Stroke
			hasStroke = style.HasStroke
			textAttr = style.Text
		}
		endType := edge.ArrowTypeEnd
		over, onFill := svg.OverFills(path.D, []float64{path.Ex, path.Ey}, fills, lineAttr, path.Tokens)
		color := "var(--_l)"
		if over != "" {
			color = over
		} else if hasStroke {
			color = svg.Esc(stroke)
		}
		kind := "sequence"
		if edge.Thickness == "dotted" {
			kind = "reference"
		} else if endType == "arrow_cross" {
			kind = "failure"
		}
		classes := svg.ClassNames(reEdgeCleanup.ReplaceAllString(edge.Classes, ""))
		if onFill && over == "" {
			casings.WriteString(svg.EdgeCasing(path, "none", endType, lineAttr, false))
		}
		strokeAttr := ""
		if over != "" {
			strokeAttr = ` stroke="` + over + `"`
		}
		dashAttr := ""
		if edge.Thickness == "dotted" {
			dashAttr = ` stroke-dasharray="3 4"`
		}
		edgesOut.Begin(` class="pele-edge pele-edge-` + kind + classes + `" data-id="` + svg.EscText(edge.ID) + `"` + strokeAttr + lineAttr)
		edgesOut.RoutedPath(path, dashAttr)
		edgesOut.Marker(endType, path.Ex, path.Ey, path.Edx, path.Edy, color, "")
		edgesOut.End()
		if label.Width > 0 {
			labelsOut.EdgeLabel(edge.ID, label, x, y, textAttr, icons)
		}
	}

	loopSeen := make(map[int]int)
	for i := range cedges {
		ce := &cedges[i]
		edge := drawn[i]
		label := edgeLabels[i]
		endType := edge.ArrowTypeEnd
		var path svg.EdgePath
		if ce.Src == ce.Dst {
			v := &views[ce.Src]
			k := loopSeen[ce.Src]
			loopSeen[ce.Src] = k + 1
			path = svg.LoopPath(cnodes[ce.Src].X, cnodes[ce.Src].Y, v.w, v.h, k, flowsSideways(ce.Src), afLoop, svg.MarkerTrim(endType), ce)
		} else {
			rt := append([]float64(nil), ce.Route...)
			svg.InsetRoute(rt, 0, views[ce.Src].shape, views[ce.Src].w, views[ce.Src].h, &cnodes[ce.Src])
			svg.InsetRoute(rt, len(rt)-3, views[ce.Dst].shape, views[ce.Dst].w, views[ce.Dst].h, &cnodes[ce.Dst])
			path = svg.RoutePath(rt, edge.Curve, 0, svg.MarkerTrim(endType), -1, -1)
		}
		putEdge(edge, label, path, ce.LabelX, ce.LabelY)
	}
	for i, h := range held {
		putEdge(h.edge, h.label, heldPaths[i], heldLabels[2*i], heldLabels[2*i+1])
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
		content.Group(` class="pele-edge-labels" font-size="`+strconv.Itoa(int(edgeSize))+`"`, labelsOut)
	}
	content.Group(` class="pele-nodes"`, nodesOut)
	return content.Document("agentflow", width, height, size, rc, svg.Accessible{AccTitle: db.AccTitle, AccDescr: db.AccDescr}, links)
}
