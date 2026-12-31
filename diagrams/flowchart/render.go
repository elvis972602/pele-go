package flowchart

import (
	"math"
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
	flowNodeSep    = 40.0
	flowEdgeSep    = 16.0
	flowRankSep    = 48.0
	flowGroupPad   = 20.0
	flowLoop       = 26.0
	flowShapeAttrs = ` fill="var(--_s)" stroke="var(--_b)"`
	flowLineAttrs  = ` stroke="var(--_b)"`
)

// flowVariant customizes flowchart layout and top-level group drawing (used by swimlane).
type flowVariant struct {
	Type      string
	Prepare   func(graph *flowGraph)
	Layout    func(nodes []layout.CNode, edges []layout.CEdge, dir layout.Dir, opt layout.LayeredOptions, tight bool) layout.CompoundResult
	DrawGroup func(c *layout.CNode, label text.Label, style svg.ResolvedStyle, classes, id string, dir layout.Dir, icons core.IconResolver) string
	FilledBox func(c *layout.CNode, dir layout.Dir) [4]float64
}

func numberOption(section core.Config, key string, fallback float64) float64 {
	if v, ok := types.ConfigNumber(section, key); ok && v > 0 {
		return math.Min(v, 2000)
	}
	return fallback
}

func assetSize(val, fallback float64) float64 {
	if val > 0 && val <= 4000 {
		return val
	}
	return fallback
}

type nodeView struct {
	node       *graphNode
	style      svg.ResolvedStyle
	label      text.Label
	shape      string
	w, h       float64
	dy         float64
	loops      int
	loopHeight float64
}

var (
	reInternalLink = jsstr.Regexp(` internal-link(?: |$)`)
	reEdgeStrip    = jsstr.Regexp(`edge-thickness-normal|edge-pattern-solid|flowchart-link`)
)

// renderFlowchart renders a Model (or variant like swimlane) to SVG.
func renderFlowchart(db *Model, config core.Config, rc *types.RenderContext, variant *flowVariant) core.Rendered {
	fitted := func(down bool) core.Rendered {
		return common.Tighten(rc, func(tight bool) core.Rendered {
			return drawFlowchart(db, config, rc, variant, down, tight)
		})
	}
	if common.RunsAcross(db.Direction) {
		return common.TurnToFit(rc, fitted)
	}
	return fitted(false)
}

func drawFlowchart(db *Model, config core.Config, rc *types.RenderContext, variant *flowVariant, turned, tight bool) core.Rendered {
	groupPad := flowGroupPad
	if tight {
		groupPad = 12
	}
	var flow core.Config
	if variant != nil {
		flow = types.ConfigRecord(config, variant.Type)
	}
	if flow == nil {
		flow = types.ConfigRecord(config, "flowchart")
	}
	defaultCurve, _ := types.ConfigString(flow, "curve")
	if variant == nil && rc.Options.Orthogonal && defaultCurve == "" {
		defaultCurve = "step"
	}
	graph := buildFlowGraph(db, defaultCurve)
	if variant != nil && variant.Prepare != nil {
		variant.Prepare(&graph)
	}

	size := rc.Options.EffectiveFontSize()
	edgeSize := jsmath.Round(size * 0.875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	wrapWidth := numberOption(flow, "wrappingWidth", 200)
	if variant != nil && tight && 100 < wrapWidth {
		wrapWidth = 100
	}
	pad := rc.Options.EffectivePadding()
	icons := rc.Icons

	index := make(map[string]int, len(graph.Nodes))
	views := make([]nodeView, 0, len(graph.Nodes))
	cnodes := make([]layout.CNode, 0, len(graph.Nodes))
	for i, node := range graph.Nodes {
		index[node.ID] = i
	}

	for _, node := range graph.Nodes {
		decls := node.CSSCompiledStyles
		if len(node.CSSStyles) > 0 {
			combined := make([]string, 0, len(node.CSSCompiledStyles)+len(node.CSSStyles))
			combined = append(combined, node.CSSCompiledStyles...)
			combined = append(combined, node.CSSStyles...)
			decls = combined
		}
		style := svg.ResolveStyle(decls)
		textStyle := 0
		if style.Bold {
			textStyle |= text.StyleBold
		}
		if style.Italic {
			textStyle |= text.StyleItalic
		}
		markdown := node.LabelType == LabelMarkdown
		fontSize := size
		if style.HasFontSize {
			fontSize = style.FontSize
		}

		var view nodeView
		var c layout.CNode
		if node.IsGroup {
			maxTitleW := 4000.0
			if variant != nil && tight {
				maxTitleW = math.Max(80, common.TitleRoom(rc)/2)
			}
			label := text.LayoutLabel(node.Label, node.HasLabel, markdown, measurer, fontSize, maxTitleW, textStyle, rc)
			view = nodeView{node: node, style: style, label: label, shape: "group"}
			c = layout.NewCNode(0, 0, -1)
			c.IsGroup = true
			if node.Dir != "" {
				c.Dir = layout.Direction(node.Dir)
			}
			c.PadX = groupPad
			if label.Height > 0 {
				c.PadTop = label.Height + 16
			} else {
				c.PadTop = flowGroupPad
			}
			c.PadBottom = groupPad
			c.MinW = label.Width + 2*groupPad - 12
		} else {
			shape := common.CanonicalShape(node.Shape)
			hasText := node.HasLabel && (node.Img != "" || node.Icon != "" || svg.ShapeHasLabel(shape))
			label := text.LayoutLabel(node.Label, hasText, markdown, measurer, fontSize, wrapWidth, textStyle, rc)
			var w, h, dy float64
			if node.Img != "" || node.Icon != "" {
				box := 48.0
				if node.Img != "" {
					box = 80
				}
				aw := assetSize(node.AssetWidth, box)
				ah := assetSize(node.AssetHeight, box)
				w = math.Max(aw, label.Width+8)
				h = ah
				if label.Height > 0 {
					h += label.Height + 6
					if node.Pos == "t" {
						dy = -ah / 2
					} else {
						dy = ah / 2
					}
				}
			} else {
				s := svg.ComputeShapeSize(shape, label.Width, label.Height)
				w, h, dy = s.W, s.H, s.Dy
			}
			view = nodeView{node: node, style: style, label: label, shape: shape, w: w, h: h, dy: dy}
			c = layout.NewCNode(w, h, -1)
		}
		c.Seq = len(views)
		views = append(views, view)
		cnodes = append(cnodes, c)
	}
	for i, node := range graph.Nodes {
		if node.HasParent {
			if p, ok := index[node.ParentID]; ok {
				cnodes[i].Parent = p
			}
		}
	}
	ends := make([][2]int, len(graph.Edges))
	for i, e := range graph.Edges {
		s, ok1 := index[e.Start]
		if !ok1 {
			s = -1
		}
		d, ok2 := index[e.End]
		if !ok2 {
			d = -1
		}
		ends[i] = [2]int{s, d}
	}
	layout.InheritCrossedDirections(cnodes, ends)

	rootDir := layout.Direction(db.Direction)
	if turned {
		rootDir = layout.DirTB
	}
	flowsSideways := func(i int) bool {
		var dir layout.Dir
		for p, hops := cnodes[i].Parent, 0; p >= 0 && dir == "" && hops < 10000; p, hops = cnodes[p].Parent, hops+1 {
			dir = cnodes[p].Dir
		}
		if dir == "" {
			dir = rootDir
		}
		return dir == layout.DirLR || dir == layout.DirRL
	}
	for i := range views {
		if views[i].node.IsGroup {
			cnodes[i].Span = math.Inf(1)
		} else if views[i].node.Img == "" && views[i].node.Icon == "" {
			cnodes[i].Span = svg.ShapeSpan(views[i].shape, views[i].w, views[i].h, flowsSideways(i))
		}
	}

	cedges := make([]layout.CEdge, 0, len(graph.Edges))
	edgeLabels := make([]text.Label, 0, len(graph.Edges))
	drawn := make([]*graphEdge, 0, len(graph.Edges))
	for _, edge := range graph.Edges {
		src, ok1 := index[edge.Start]
		dst, ok2 := index[edge.End]
		if !ok1 || !ok2 {
			continue
		}
		label := text.LayoutLabel(edge.Label, edge.Label != "", edge.LabelType == LabelMarkdown, measurer, edgeSize, wrapWidth, 0, rc)
		if src == dst {
			views[src].loops++
			if variant == nil && rc.Options.EnhancedLayout && label.Height > 0 {
				views[src].loopHeight += label.Height + 4
				if !flowsSideways(src) {
					cnodes[src].H = math.Max(cnodes[src].H, views[src].loopHeight)
				}
			}
			if flowsSideways(src) {
				extra := 0.0
				if label.Height > 0 {
					extra = label.Height + 8
				}
				cnodes[src].H += 2 * (flowLoop + extra)
			} else {
				extra := 0.0
				if label.Width > 0 {
					extra = label.Width + 12
				}
				cnodes[src].W += 2 * (flowLoop + extra)
			}
		}
		drawn = append(drawn, edge)
		edgeLabels = append(edgeLabels, label)
		ml := 1
		if edge.HasMinlen {
			ml = edge.Minlen
		}
		lw, lh := 0.0, 0.0
		if label.Width > 0 {
			lw = label.Width + 12
		}
		if label.Height > 0 {
			lh = label.Height + 4
		}
		cedges = append(cedges, layout.CEdge{
			Src: src, Dst: dst, Minlen: ml, LabelW: lw, LabelH: lh,
		})
	}

	nodeSepFactor := 1.0
	rankSepFactor := 1.0
	if tight {
		nodeSepFactor = 0.5
		rankSepFactor = 0.75
	}
	layoutOpts := layout.LayeredOptions{
		NodeSep:  numberOption(flow, "nodeSpacing", flowNodeSep) * nodeSepFactor,
		EdgeSep:  flowEdgeSep,
		RankSep:  numberOption(flow, "rankSpacing", flowRankSep) * rankSepFactor,
		PortSep:  20,
		Tracks:   strings.HasPrefix(defaultCurve, "step"),
		Straight: defaultCurve == "linear",
		HeadRoom: svg.MarkerTrim("arrow_point"),
	}
	var layoutRes layout.CompoundResult
	if variant != nil {
		layoutRes = variant.Layout(cnodes, cedges, rootDir, layoutOpts, tight)
	} else if rc.Options.EnhancedLayout {
		layoutRes = enhancedLayout(cnodes, cedges, rootDir, layoutOpts)
	} else {
		layoutRes = layout.CompoundLayout(cnodes, cedges, rootDir, layoutOpts)
	}

	titleMaxW := 4000.0
	if tight {
		titleMaxW = common.TitleRoom(rc)
	}
	title := svg.TitleLabel(db.Title, db.Title != "", measurer, size, titleMaxW, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 12
	}
	inner := math.Max(layoutRes.Width, title.Width)
	ox := pad + (inner-layoutRes.Width)/2
	oy := pad + titleHeight
	layout.ShiftLayout(cnodes, cedges, ox, oy)
	width := int(math.Ceil(inner + 2*pad))
	height := int(math.Ceil(layoutRes.Height + titleHeight + 2*pad))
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

	clusters, struckTitles, nodesOut := svg.NewLayer(rc), svg.NewLayer(rc), svg.NewLayer(rc)
	nodesOut.Grow(len(views) * 224)
	var fills []svg.Fill
	for i := range views {
		view := &views[i]
		c := &cnodes[i]
		node := view.node
		x, y := c.X, c.Y
		classes := svg.ClassNames(strings.TrimPrefix(node.CSSClasses, "default"))
		id := svg.EscText(node.ID)
		if c.IsGroup && variant != nil && variant.DrawGroup != nil && c.Parent < 0 {
			if svg.Paints(view.style.Shape) && variant.FilledBox != nil {
				fills = append(fills, svg.Fill{Box: variant.FilledBox(c, rootDir), Shape: view.style.Shape})
			}
			clusters.Raw(variant.DrawGroup(c, view.label, view.style, classes, id, rootDir, icons))
			continue
		}
		if c.IsGroup {
			if svg.Paints(view.style.Shape) {
				fills = append(fills, svg.Fill{Box: [4]float64{x - c.W/2, y - c.H/2, x + c.W/2, y + c.H/2}, Shape: view.style.Shape})
			}
			titleX := svg.ClusterTitleX(c, view.label.Width, crossings, groupPad)
			titleY := y - c.H/2 + 8 + view.label.Height/2
			struck := svg.TitleCrossed(c, view.label.Width, titleX, crossings)
			var titleAttrs string
			if struck {
				titleAttrs = ` class="pele-cluster-label" fill="var(--_m)"` + view.style.Text
				struckTitles.Raw(svg.StruckTitle(view.label, titleX, titleY, titleAttrs, id, cnodes, i, icons))
			} else {
				titleAttrs = ` class="pele-cluster-label"` + svg.InkFill(view.style, "var(--_m)") + view.style.Text
			}
			fillOp := ` fill-opacity="0.5"`
			if svg.SetsFill(view.style.Shape) {
				fillOp = ""
			}
			clusters.Begin(` class="pele-cluster` + classes + `" data-id="` + id + `"`)
			clusters.Rect(x-c.W/2, y-c.H/2, c.W, c.H, 0, ` fill="var(--_a)"`+fillOp+` stroke="var(--_b)"`+svg.ApplyRounded(view.style.Shape))
			if !struck {
				clusters.Label(view.label, titleX, titleY, titleAttrs, icons)
			}
			clusters.End()
			continue
		}

		w, h := view.w, view.h
		nodesOut.Begin(` class="pele-node pele-shape-` + view.shape + classes + `" data-id="` + id + `" transform="translate(` + svg.Num(x) + `,` + svg.Num(y) + `)"`)
		var external *core.LinkInfo
		if node.Link != "" {
			if href, ok := util.LinkURL(node.Link, &rc.Options); ok {
				external = &core.LinkInfo{ID: node.ID, Href: href}
				target := ""
				if node.LinkTarget != "" {
					target = ` target="` + svg.Esc(node.LinkTarget) + `"`
				}
				nodesOut.BeginLink(` href="` + svg.Esc(href) + `"` + target + util.RelAttr(&rc.Options))
			}
		}
		if node.Tooltip != "" {
			nodesOut.Title(node.Tooltip)
		}
		var innerSVG string
		ink := ""
		if node.Img != "" {
			aw := assetSize(node.AssetWidth, 80)
			ah := assetSize(node.AssetHeight, 80)
			top := -ah / 2
			if view.label.Height > 0 {
				if node.Pos == "t" {
					top = h/2 - ah
				} else {
					top = -h / 2
				}
			}
			if src, ok := util.ImageURL(util.SafeURL(node.Img), &rc.Options); ok {
				par := "none"
				if node.Constraint == "on" {
					par = "xMidYMid meet"
				}
				innerSVG = `<image href="` + svg.Esc(src) + `" x="` + svg.Num(-aw/2) + `" y="` + svg.Num(top) + `" width="` + svg.Num(aw) + `" height="` + svg.Num(ah) + `" preserveAspectRatio="` + par + `"/>`
			}
		} else if node.Icon != "" {
			box := assetSize(node.AssetHeight, 48)
			top := -box / 2
			if view.label.Height > 0 {
				if node.Pos == "t" {
					top = h/2 - box
				} else {
					top = -h / 2
				}
			}
			frame := ""
			if node.Shape == "iconCircle" {
				frame = `<circle cy="` + svg.Num(top+box/2) + `" r="` + svg.Num(box/2) + `"` + flowShapeAttrs + view.style.Shape + `/>`
			} else if node.Shape != "icon" {
				rx := "0"
				if node.Shape == "iconRounded" {
					rx = "8"
				}
				frame = `<rect x="` + svg.Num(-box/2) + `" y="` + svg.Num(top) + `" width="` + svg.Num(box) + `" height="` + svg.Num(box) + `" rx="` + rx + `"` + flowShapeAttrs + view.style.Shape + `/>`
			}
			glyph := box * 0.6
			iconInner := ""
			if icons != nil {
				iconInner = icons(node.Icon)
			}
			innerSVG = frame +
				`<svg class="pele-icon" data-icon="` + svg.EscText(node.Icon) + `" x="` + svg.Num(-glyph/2) + `" y="` + svg.Num(top+(box-glyph)/2) +
				`" width="` + svg.Num(glyph) + `" height="` + svg.Num(glyph) +
				`" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + iconInner + `</svg>`
		} else {
			nodesOut.Shape(view.shape, w, h, flowShapeAttrs+view.style.Shape, flowLineAttrs+view.style.Line)
			if svg.ShapeFilled(view.shape) {
				ink = svg.InkFill(view.style, "")
			}
		}

		if innerSVG != "" {
			nodesOut.Raw(innerSVG)
		}
		internal := reInternalLink.MatchString(classes+" ") && node.Label != "" && (rc.Options.Links == nil || *rc.Options.Links)
		if internal {
			name := entity.DecodeEntities(node.Label)
			target := svg.Esc(name)
			hrefPart := ""
			if util.InternalLink(name, &rc.Options) {
				hrefPart = ` href="` + target + `"` + util.RelAttr(&rc.Options)
			}
			nodesOut.BeginLink(` class="internal-link"` + hrefPart + ` data-href="` + target + `"`)
			links = append(links, core.LinkInfo{ID: node.ID, Href: name, Internal: true})
		}
		nodesOut.Label(view.label, 0, view.dy, ` class="pele-label"`+ink+view.style.Text, icons)
		if internal {
			nodesOut.EndLink()
		}
		if external != nil {
			nodesOut.EndLink()
			links = append(links, *external)
		}
		nodesOut.End()
	}

	reach := svg.NewSideReach()
	for i := range cedges {
		ce := &cedges[i]
		if ce.Src == ce.Dst || drawn[i].Thickness == "invisible" || len(ce.Route) < 6 {
			continue
		}
		reach.Add(ce.Src, svg.EndSide(ce.Route, 0, &cnodes[ce.Src]), drawn[i].ArrowTypeStart)
		reach.Add(ce.Dst, svg.EndSide(ce.Route, len(ce.Route)-3, &cnodes[ce.Dst]), drawn[i].ArrowTypeEnd)
	}

	var casings strings.Builder
	edgesOut, labelsOut := svg.NewLayer(rc), svg.NewLayer(rc)
	edgesOut.Grow(len(cedges) * 180)
	loopSeen := make(map[int]int)
	var loopOffset []float64
	var labelStyles []string
	if variant == nil && rc.Options.EnhancedLayout {
		labelStyles = make([]string, len(cedges))
		loopOffset = make([]float64, len(cnodes))
	}
	for i := range cedges {
		ce := &cedges[i]
		edge := drawn[i]
		var style svg.ResolvedStyle
		hasStyle := len(edge.Style) > 0 || len(edge.CSSCompiledStyles) > 0
		if hasStyle {
			decls := make([]string, 0, len(edge.CSSCompiledStyles)+len(edge.Style))
			decls = append(decls, edge.CSSCompiledStyles...)
			decls = append(decls, edge.Style...)
			style = svg.ResolveStyle(decls)
		}
		if edge.Thickness != "invisible" {
			startType := edge.ArrowTypeStart
			endType := edge.ArrowTypeEnd
			var path svg.EdgePath
			if ce.Src == ce.Dst {
				view := &views[ce.Src]
				k := loopSeen[ce.Src]
				loopSeen[ce.Src] = k + 1
				if variant == nil && rc.Options.Orthogonal && edge.Curve == "step" {
					path = svg.StepLoopPath(cnodes[ce.Src].X, cnodes[ce.Src].Y, view.w, view.h, k, flowsSideways(ce.Src), flowLoop, svg.MarkerTrim(startType), svg.MarkerTrim(endType), ce)
				} else {
					path = svg.LoopPath(cnodes[ce.Src].X, cnodes[ce.Src].Y, view.w, view.h, k, flowsSideways(ce.Src), flowLoop, svg.MarkerTrim(endType), ce)
				}
				if loopOffset != nil && ce.LabelH > 0 && view.loops > 1 {
					y := cnodes[ce.Src].Y - view.loopHeight/2
					if flowsSideways(ce.Src) {
						y = cnodes[ce.Src].Y + view.h/2 + flowLoop + 4 + 8*float64(view.loops-1)
					}
					ce.LabelY = y + loopOffset[ce.Src] + ce.LabelH/2
					loopOffset[ce.Src] += ce.LabelH
				}
			} else {
				route := append([]float64(nil), ce.Route...)
				leaves := reach.Of(ce.Src, svg.EndSide(route, 0, &cnodes[ce.Src]))
				arrives := reach.Of(ce.Dst, svg.EndSide(route, len(route)-3, &cnodes[ce.Dst]))
				svg.InsetRoute(route, 0, views[ce.Src].shape, views[ce.Src].w, views[ce.Src].h, &cnodes[ce.Src])
				svg.InsetRoute(route, len(route)-3, views[ce.Dst].shape, views[ce.Dst].w, views[ce.Dst].h, &cnodes[ce.Dst])
				path = svg.RoutePath(route, edge.Curve, svg.MarkerTrim(startType), svg.MarkerTrim(endType), leaves, arrives)
			}
			over, onFill := svg.OverFills(path.D, []float64{path.Sx, path.Sy, path.Ex, path.Ey}, fills, style.Line, path.Tokens)
			color := over
			if color == "" {
				if style.HasStroke && edge.Thickness != "invisible" {
					color = svg.Esc(style.Stroke)
				} else {
					color = "var(--_l)"
				}
			}
			attrs := ""
			if edge.Thickness == "thick" {
				attrs += ` stroke-width="2.5"`
			} else if edge.Thickness == "dotted" {
				attrs += ` stroke-dasharray="3 4"`
			}
			classes := ""
			if edge.Classes != defaultEdgeClasses && edge.Classes != "" {
				classes = svg.ClassNames(reEdgeStrip.ReplaceAllString(edge.Classes, ""))
			}
			if onFill && over == "" {
				casings.WriteString(svg.EdgeCasing(path, startType, endType, style.Line, edge.Thickness == "thick"))
			}
			strokeAttr := ""
			if over != "" {
				strokeAttr = ` stroke="` + over + `"`
			}
			edgesOut.Begin(` class="pele-edge` + classes + `" data-id="` + svg.EscText(edge.ID) + `"` + strokeAttr + style.Line)
			edgesOut.RoutedPath(path, attrs)
			edgesOut.Marker(startType, path.Sx, path.Sy, path.Sdx, path.Sdy, color, "")
			edgesOut.Marker(endType, path.Ex, path.Ey, path.Edx, path.Edy, color, "")
			edgesOut.End()
		}
		if label := edgeLabels[i]; label.Width > 0 {
			if labelStyles != nil {
				labelStyles[i] = style.Text
			} else {
				labelsOut.EdgeLabel(edge.ID, label, ce.LabelX, ce.LabelY, style.Text, icons)
			}
		}
	}
	if labelStyles != nil {
		separateLabels(cnodes, cedges, views, float64(width), float64(height), oy)
		for i, label := range edgeLabels {
			if label.Width > 0 {
				labelsOut.EdgeLabel(drawn[i].ID, label, cedges[i].LabelX, cedges[i].LabelY, labelStyles[i], icons)
			}
		}
	}
	content := svg.NewLayer(rc)
	content.Grow(nodesOut.Len() + clusters.Len() + struckTitles.Len() + casings.Len() + edgesOut.Len() + labelsOut.Len() + 256)
	content.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	if clusters.Len() > 0 {
		content.Group(` class="pele-clusters"`, clusters)
	}
	content.Raw(svg.CasingsSVG(casings.String()))
	if edgesOut.Len() > 0 {
		content.Group(` class="pele-edges" fill="none" stroke="var(--_l)" stroke-linecap="round"`, edgesOut)
	}
	if struckTitles.Len() > 0 {
		content.Group(` class="pele-cluster-titles"`, struckTitles)
	}
	if labelsOut.Len() > 0 {
		content.Group(` class="pele-edge-labels" font-size="`+svg.Num(edgeSize)+`"`, labelsOut)
	}
	content.Group(` class="pele-nodes"`, nodesOut)

	docType := "flowchart"
	if variant != nil && variant.Type != "" {
		docType = variant.Type
	}
	return content.Document(docType, width, height, size, rc, svg.Accessible{AccTitle: db.AccTitle, AccDescr: db.AccDescr}, links)
}
