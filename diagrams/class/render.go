package class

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
	clsNodeSep      = 40.0
	clsEdgeSep      = 16.0
	clsRankSep      = 56.0
	clsGroupPad     = 20.0
	clsLoop         = 26.0
	clsPadX         = 12.0
	clsTitlePad     = 8.0
	clsSectionPad   = 6.0
	clsEmptySection = 10.0
	clsMinWidth     = 64.0
	clsFold         = 8.0
	clsLineColor    = "var(--_l)"
)

var (
	reFontFamily    = jsstr.Regexp(`[";]font-family:`)
	reDefaultPrefix = jsstr.Regexp(`^default\s?`)
	validTargets    = map[string]bool{"_self": true, "_blank": true, "_parent": true, "_top": true}
)

func numberOption(config core.Config, key string, fallback float64) float64 {
	if v, ok := types.ConfigNumber(config, key); ok && v > 0 {
		return math.Min(v, 2000)
	}
	return fallback
}

type memberLine struct {
	text       string
	width      float64
	classifier string
}

type annItem struct {
	str  string
	math *text.Label
}

type view struct {
	node        graphNode
	style       svg.ResolvedStyle
	label       text.Label
	w           float64
	h           float64
	loops       int
	annotations []annItem
	attributes  []memberLine
	methods     []memberLine
	titleH      float64
	attributesH float64
	fontSize    float64
}

type endRef struct {
	route  []float64
	at     int
	toward float64
	order  int
	room   float64
	side   int
	after  bool
}

func makeMemberLine(m *ClassMember, measurer core.TextMeasurer, size float64, mono bool) memberLine {
	txt := jsstr.Trim(entity.DecodeEntities(m.displayText()))
	st := 0
	if m.Classifier == "*" {
		st |= text.StyleItalic
	}
	if mono {
		st |= text.StyleMono
	}
	return memberLine{text: txt, width: measurer.Width(txt, size, st), classifier: m.Classifier}
}

// renderClass renders a parsed class diagram to SVG.
func renderClass(db *Model, config core.Config, rc *types.RenderContext) core.Rendered {
	fitted := func(down bool) core.Rendered {
		return common.Tighten(rc, func(tight bool) core.Rendered {
			return drawClass(db, config, rc, down, tight)
		})
	}
	if common.RunsAcross(db.Direction) {
		return common.TurnToFit(rc, fitted)
	}
	return fitted(false)
}

func drawClass(db *Model, config core.Config, rc *types.RenderContext, turned, tight bool) core.Rendered {
	conf := types.ConfigRecord(config, "class")
	hierarchical := true
	if hn, ok := types.ConfigBool(conf, "hierarchicalNamespaces"); ok && !hn {
		hierarchical = false
	}
	graph := buildClassGraph(db, hierarchical)
	hideEmpty, _ := types.ConfigBool(conf, "hideEmptyMembersBox")
	monospaced := rc.Options.HasMonospace(core.MonospaceMembers)
	mono := func(st svg.ResolvedStyle) bool {
		return monospaced && !reFontFamily.MatchString(st.Text)
	}

	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	tiny := jsmath.Round(size * 0.8)
	tinyHeight := jsmath.Round(tiny * 1.4)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()

	mathText := func(raw string, fs float64) *text.Label {
		if !strings.Contains(raw, "$$") {
			return nil
		}
		lbl := text.LayoutLabel(raw, true, false, measurer, fs, 4000, 0, rc)
		for _, line := range lbl.Lines {
			if text.HasMath(line) {
				return &lbl
			}
		}
		return nil
	}
	cardWidth := func(raw string) float64 {
		if raw == "" {
			return 0
		}
		if m := mathText(raw, tiny); m != nil {
			return m.Width
		}
		return measurer.Width(entity.DecodeEntities(raw), tiny, 0)
	}
	rootDir := layout.Direction(db.Direction)
	if turned {
		rootDir = layout.DirTB
	}

	effect := make(map[string]string)
	fromDefs := make(map[string][][2]string)
	kept := core.NewMap[string, string]()
	keep := func(decl string) {
		prop, ok := effect[decl]
		if !ok {
			one := svg.ResolveStyle([]string{decl})
			if one.Shape == "" && one.Text == "" {
				prop = ""
			} else if colon := strings.IndexByte(decl, ':'); colon >= 0 {
				prop = strings.ToLower(jsstr.Trim(decl[:colon]))
			}
			effect[decl] = prop
		}
		if prop != "" {
			kept.Set(prop, decl)
		}
	}
	classStyle := func(cls *ClassNode) svg.ResolvedStyle {
		kept.Clear()
		base, ok := fromDefs[cls.CSSClasses]
		if !ok {
			for _, name := range strings.Split(cls.CSSClasses, " ") {
				if def, ok := db.StyleClasses.Get(name); ok {
					for _, s := range def.Styles {
						for _, part := range strings.Split(s, ",") {
							keep(part)
						}
					}
				}
			}
			base = make([][2]string, 0, kept.Len())
			for _, e := range kept.Entries() {
				base = append(base, [2]string{e.Key, e.Value})
			}
			fromDefs[cls.CSSClasses] = base
		} else {
			for _, pair := range base {
				kept.Set(pair[0], pair[1])
			}
		}
		for _, s := range cls.Styles {
			keep(s)
		}
		if kept.Len() == 0 {
			return svg.ResolvedStyle{}
		}
		vals := make([]string, 0, kept.Len())
		for _, e := range kept.Entries() {
			vals = append(vals, e.Value)
		}
		return svg.ResolveStyle(vals)
	}

	children := make([]int, len(graph.nodes))
	for _, n := range graph.nodes {
		if n.parent >= 0 {
			children[n.parent]++
		}
	}
	crossed := make([]bool, len(graph.nodes))
	for _, edge := range graph.edges {
		if edge.source < 0 || edge.target < 0 {
			continue
		}
		a := graph.nodes[edge.source].parent
		b := graph.nodes[edge.target].parent
		if a == b {
			continue
		}
		for g := a; g >= 0 && !crossed[g]; g = graph.nodes[g].parent {
			crossed[g] = true
		}
		for g := b; g >= 0 && !crossed[g]; g = graph.nodes[g].parent {
			crossed[g] = true
		}
	}

	views := make([]view, len(graph.nodes))
	cnodes := make([]layout.CNode, len(graph.nodes))
	for i, node := range graph.nodes {
		var v view
		var c layout.CNode
		switch {
		case node.isGroup:
			lbl := text.LayoutLabel(node.label, true, false, measurer, size, 4000, 0, rc)
			v = view{node: node, label: lbl, fontSize: size}
			if children[i] > 0 {
				c = layout.NewCNode(0, 0, node.parent)
				c.IsGroup = true
				c.PadX = clsGroupPad
				if lbl.Height > 0 {
					c.PadTop = lbl.Height + 16
				} else {
					c.PadTop = clsGroupPad
				}
				c.PadBottom = clsGroupPad
				extra := 0.0
				if crossed[i] && !tight {
					extra = math.Min(lbl.Width+24, 240)
				}
				c.MinW = lbl.Width + 2*clsGroupPad - 12 + extra
			} else {
				v.w = math.Max(lbl.Width+2*clsGroupPad, 80)
				v.h = lbl.Height + 2*clsGroupPad
				c = layout.NewCNode(v.w, v.h, node.parent)
			}
		case node.classNode != nil:
			cls := node.classNode
			st := classStyle(cls)
			fs := size
			if st.HasFontSize {
				fs = st.FontSize
			}
			memberSize := jsmath.Round(fs * 0.875)
			lineHeight := jsmath.Round(memberSize * 1.5)
			generic := ""
			if cls.Type != "" {
				g := common.ParseGenericTypes(cls.Type)
				g = strings.ReplaceAll(g, "<", "&lt;")
				g = strings.ReplaceAll(g, ">", "&gt;")
				generic = "&lt;" + g + "&gt;"
			}
			baseStyle := text.StyleBold
			if st.Italic {
				baseStyle |= text.StyleItalic
			}
			lbl := text.LayoutLabel(cls.Label+generic, true, false, measurer, fs, 4000, baseStyle, rc)
			var anns []annItem
			for _, a := range cls.Annotations {
				if m := mathText("«"+jsstr.Trim(a)+"»", tiny); m != nil {
					anns = append(anns, annItem{math: m})
				} else {
					anns = append(anns, annItem{str: "«" + jsstr.Trim(entity.DecodeEntities(a)) + "»"})
				}
			}
			useMono := mono(st)
			attrs := make([]memberLine, len(cls.Members))
			for idx, m := range cls.Members {
				attrs[idx] = makeMemberLine(m, measurer, memberSize, useMono)
			}
			meths := make([]memberLine, len(cls.Methods))
			for idx, m := range cls.Methods {
				meths[idx] = makeMemberLine(m, measurer, memberSize, useMono)
			}
			inner := lbl.Width
			annsH := 0.0
			for _, a := range anns {
				if a.math != nil {
					inner = math.Max(inner, a.math.Width)
					annsH += math.Max(tinyHeight, a.math.Height)
				} else {
					inner = math.Max(inner, measurer.Width(a.str, tiny, 0))
					annsH += tinyHeight
				}
			}
			for _, l := range attrs {
				inner = math.Max(inner, l.width)
			}
			for _, l := range meths {
				inner = math.Max(inner, l.width)
			}
			sections := !(hideEmpty && len(attrs) == 0 && len(meths) == 0)
			sectionH := func(count int) float64 {
				if !sections {
					return 0
				}
				if count > 0 {
					return 2*clsSectionPad + float64(count)*lineHeight
				}
				return clsEmptySection
			}
			titleH := 2*clsTitlePad + annsH + math.Max(lbl.Height, jsmath.Round(fs*1.5))
			attributesH := sectionH(len(attrs))
			w := math.Max(inner+2*clsPadX, clsMinWidth)
			h := titleH + attributesH + sectionH(len(meths))
			v = view{
				node:        node,
				style:       st,
				label:       lbl,
				w:           w,
				h:           h,
				annotations: anns,
				attributes:  attrs,
				methods:     meths,
				titleH:      titleH,
				attributesH: attributesH,
				fontSize:    fs,
			}
			c = layout.NewCNode(w, h, node.parent)
		case node.shape == "note":
			lbl := text.LayoutLabel(node.label, true, true, measurer, small, 260, 0, rc)
			w := math.Max(lbl.Width+2*clsPadX, 40)
			h := lbl.Height + 2*clsTitlePad
			v = view{node: node, label: lbl, w: w, h: h, fontSize: small}
			c = layout.NewCNode(w, h, node.parent)
		default:
			lbl := text.LayoutLabel(node.label, true, false, measurer, small, 200, 0, rc)
			w := math.Max(lbl.Width, 12) + 4
			h := math.Max(lbl.Height, 12)
			v = view{node: node, label: lbl, w: w, h: h, fontSize: small}
			c = layout.NewCNode(w, h, node.parent)
		}
		c.Seq = i
		views[i] = v
		cnodes[i] = c
	}

	var cedges []layout.CEdge
	var drawn []graphEdge
	var edgeLabels []text.Label
	var startRoom []float64
	var endRoom []float64
	crowd := make([]float64, len(views)*4)
	meet := func(item, slot int, room float64) {
		crowd[item*4+slot]++
		if room > crowd[item*4+slot+1] {
			crowd[item*4+slot+1] = room
		}
	}
	for _, edge := range graph.edges {
		if edge.source < 0 || edge.target < 0 {
			continue
		}
		lbl := text.LayoutLabel(edge.label, edge.label != "", true, measurer, small, 200, 0, rc)
		sw := cardWidth(edge.startLabelRight)
		ew := cardWidth(edge.endLabelLeft)
		if edge.source == edge.target {
			views[edge.source].loops++
			extra := 0.0
			if lbl.Width > 0 {
				extra = lbl.Width + 12
			}
			cnodes[edge.source].W += 2 * (clsLoop + extra)
		} else {
			meet(edge.source, 0, sw)
			meet(edge.target, 2, ew)
		}
		startRoom = append(startRoom, sw)
		endRoom = append(endRoom, ew)
		drawn = append(drawn, edge)
		edgeLabels = append(edgeLabels, lbl)
		lw, lh := 0.0, 0.0
		if lbl.Width > 0 {
			lw = lbl.Width + 12
		}
		if lbl.Height > 0 {
			lh = lbl.Height + 4
		}
		cedges = append(cedges, layout.CEdge{Src: edge.source, Dst: edge.target, Minlen: 1, LabelW: lw, LabelH: lh})
	}

	if rootDir == layout.DirTB || rootDir == layout.DirBT {
		for i := range views {
			if views[i].node.classNode == nil {
				continue
			}
			need := 0.0
			for slot := 0; slot < 4; slot += 2 {
				count := crowd[i*4+slot]
				room := crowd[i*4+slot+1]
				if count > 1 {
					step := 14.0
					if room > 0 {
						step = room + 24
					}
					need = math.Max(need, (count-1)*step+24)
				}
			}
			need = math.Min(need, 480)
			if need > views[i].w {
				cnodes[i].W += need - views[i].w
				views[i].w = need
			}
		}
	}

	lettered := false
	for i := range drawn {
		if startRoom[i] > 0 || endRoom[i] > 0 {
			lettered = true
			break
		}
	}
	tallCards := 0.0
	if rootDir == layout.DirTB || rootDir == layout.DirBT {
		cardHeight := func(raw string) float64 {
			if raw == "" {
				return 0
			}
			if m := mathText(raw, tiny); m != nil {
				return math.Max(tinyHeight, m.Height)
			}
			return tinyHeight
		}
		for _, edge := range drawn {
			tallCards = math.Max(tallCards, cardHeight(edge.startLabelRight)+cardHeight(edge.endLabelLeft)-2*tinyHeight)
		}
	}
	rankFallback := clsRankSep
	if lettered {
		rankFallback = clsRankSep + 16
	}
	res := layout.CompoundLayout(cnodes, cedges, rootDir, layout.LayeredOptions{
		NodeSep: numberOption(conf, "nodeSpacing", clsNodeSep),
		EdgeSep: clsEdgeSep,
		RankSep: numberOption(conf, "rankSpacing", rankFallback) + tallCards,
		PortSep: 20,
		Apart:   true,
	})

	sides := make(map[int][]*endRef)
	attach := func(ce *layout.CEdge, at, item int, room float64, order int) *endRef {
		route := ce.Route
		c := &cnodes[item]
		side := svg.EndSide(route, at, c)
		if side < 0 {
			return nil
		}
		slack := (c.W - views[item].w) / 2
		if side == 1 {
			route[at] -= slack
		} else if side == 3 {
			route[at] += slack
		}
		across := side & 1
		next := at - 3
		if at == 0 {
			next = 3
		}
		toward := route[next+across]
		bend := toward - route[at+across]
		after := bend >= 0
		if across != 0 {
			after = bend > 0
		}
		e := &endRef{route: route, at: at, toward: toward, order: order, room: room, side: side, after: after}
		key := item*4 + side
		sides[key] = append(sides[key], e)
		return e
	}
	starts := make([]*endRef, len(cedges))
	ends := make([]*endRef, len(cedges))
	for i := range cedges {
		ce := &cedges[i]
		routed := ce.Src != ce.Dst && len(ce.Route) >= 6
		if routed {
			starts[i] = attach(ce, 0, ce.Src, startRoom[i], i)
			ends[i] = attach(ce, len(ce.Route)-3, ce.Dst, endRoom[i], i)
		}
	}
	onBorder := func(item int, x, y float64) bool {
		for g, hops := cnodes[item].Parent, 0; g >= 0 && hops < 10000; g, hops = cnodes[g].Parent, hops+1 {
			c := &cnodes[g]
			dx := math.Abs(x - c.X)
			dy := math.Abs(y - c.Y)
			if (math.Abs(dy-c.H/2) < 0.5 && dx <= c.W/2+0.5) || (math.Abs(dx-c.W/2) < 0.5 && dy <= c.H/2+0.5) {
				return true
			}
		}
		return false
	}
	var gaps []float64
	for key, list := range sides {
		if len(list) < 2 {
			continue
		}
		item := key >> 2
		across := key & 1
		length := views[item].w
		if across != 0 {
			length = views[item].h
		}
		slices.SortStableFunc(list, func(a, b *endRef) int {
			if a.toward < b.toward {
				return -1
			}
			if a.toward > b.toward {
				return 1
			}
			if a.order < b.order {
				return -1
			}
			if a.order > b.order {
				return 1
			}
			return 0
		})
		if cap(gaps) < len(list) {
			gaps = make([]float64, len(list))
		} else {
			gaps = gaps[:len(list)]
		}
		total := 0.0
		for j := 0; j+1 < len(list); j++ {
			a, b := list[j], list[j+1]
			gap := 24.0
			if across != 0 {
				gap = 20.0
			}
			if a.room > 0 && a.after {
				if across != 0 {
					gap += tinyHeight + 6
				} else {
					gap += a.room
				}
			}
			if b.room > 0 && !b.after {
				if across != 0 {
					gap += tinyHeight + 6
				} else {
					gap += b.room
				}
			}
			gaps[j] = gap
			total += gap
		}
		scale := math.Min(1, (length-24)/total)
		if scale <= 0 {
			continue
		}
		at := cnodes[item].X - (total*scale)/2
		if across != 0 {
			at = cnodes[item].Y - (total*scale)/2
		}
		for j, er := range list {
			route := er.route
			end := er.at
			step := -3
			if end == 0 {
				step = 3
			}
			first := end + step
			border := -1
			for k := first; k >= 0 && k < len(route) && math.Abs(route[k+across]-route[first+across]) < 0.5; k += step {
				if onBorder(item, route[k], route[k+1]) {
					border = k
					break
				}
			}
			if border >= 0 && math.Abs(route[first+across]-at) <= 24 {
				for k := first; k != border+step; k += step {
					route[k+across] = at
				}
			}
			route[end+across] = at
			at += gaps[j] * scale
		}
	}

	straighten := func(ce *layout.CEdge, end *endRef, room float64, first bool) {
		if end == nil || room <= 0 {
			return
		}
		route := ce.Route
		across := end.side & 1
		at := len(route) - 3
		next := at - 3
		if first {
			at = 0
			next = 3
		}
		along := at + 1 - across
		reach := math.Abs(route[next+1-across] - route[along])
		want := tinyHeight + 6
		if across != 0 {
			want = room + 10
		}
		length := math.Min(want, reach*0.35)
		if length < 4 {
			return
		}
		pt := [3]float64{route[at], route[at+1], route[at+2]}
		sign := 1.0
		if end.side == 0 || end.side == 3 {
			sign = -1.0
		}
		pt[1-across] += sign * length
		insertAt := at
		if first {
			insertAt = 3
		}
		route = append(route, 0, 0, 0)
		copy(route[insertAt+3:], route[insertAt:])
		route[insertAt] = pt[0]
		route[insertAt+1] = pt[1]
		route[insertAt+2] = pt[2]
		ce.Route = route
	}
	for i := range cedges {
		straighten(&cedges[i], starts[i], startRoom[i], true)
		straighten(&cedges[i], ends[i], endRoom[i], false)
	}

	type cardItem struct {
		text   string
		math   *text.Label
		x, y   float64
		w, h   float64
		parent int
	}
	var cards []cardItem
	minX, minY, maxX, maxY := 0.0, 0.0, res.Width, res.Height
	addCard := func(parent int, raw string, width, x, y float64, side int, after bool) {
		if raw == "" {
			return
		}
		m := mathText(raw, tiny)
		h := tinyHeight
		if m != nil {
			h = math.Max(tinyHeight, m.Height)
		}
		cx, cy := x, y
		if side&1 != 0 {
			sx := 1.0
			if side == 3 {
				sx = -1.0
			}
			sy := -1.0
			if after {
				sy = 1.0
			}
			cx += sx * (5 + width/2)
			cy += sy * (7 + h/2)
		} else {
			sx := -1.0
			if after {
				sx = 1.0
			}
			sy := 1.0
			if side == 0 {
				sy = -1.0
			}
			cx += sx * (9 + width/2)
			cy += sy * (3 + h/2)
		}
		cards = append(cards, cardItem{text: entity.DecodeEntities(raw), math: m, x: cx, y: cy, w: width, h: h, parent: parent})
		minX = math.Min(minX, cx-width/2)
		maxX = math.Max(maxX, cx+width/2)
		minY = math.Min(minY, cy-h/2)
		maxY = math.Max(maxY, cy+h/2)
	}
	loopSeen := make(map[int]int)
	loopAt := make([]int, len(cedges))
	for i := range cedges {
		ce := &cedges[i]
		edge := drawn[i]
		route := ce.Route
		if ce.Src == ce.Dst {
			k := loopSeen[ce.Src]
			loopSeen[ce.Src] = k + 1
			loopAt[i] = k
			c := &cnodes[ce.Src]
			v := &views[ce.Src]
			x := c.X + v.w/2
			spread := math.Min(v.h/2-4, 8+float64(k)*6)
			addCard(ce.Src, edge.startLabelRight, startRoom[i], x, c.Y-spread, 1, false)
			addCard(ce.Dst, edge.endLabelLeft, endRoom[i], x, c.Y+spread, 1, true)
			ce.LabelX = c.X + v.w/2 + clsLoop + float64(k)*8 + 4 + ce.LabelW/2
			ce.LabelY = c.Y
		} else if len(route) >= 6 {
			last := len(route) - 3
			fs, fa := 2, true
			if starts[i] != nil {
				fs, fa = starts[i].side, starts[i].after
			}
			ts, ta := 0, true
			if ends[i] != nil {
				ts, ta = ends[i].side, ends[i].after
			}
			addCard(ce.Src, edge.startLabelRight, startRoom[i], route[0], route[1], fs, fa)
			addCard(ce.Dst, edge.endLabelLeft, endRoom[i], route[last], route[last+1], ts, ta)
		}
	}

	available := rc.Options.MaxWidth
	if available > 0 && maxX-minX+2*pad > available {
		combined := make([]layout.CNode, len(cnodes)+len(cards))
		copy(combined, cnodes)
		for i, item := range cards {
			cn := layout.NewCNode(item.w, item.h, item.parent)
			cn.X = item.x
			cn.Y = item.y
			combined[len(cnodes)+i] = cn
		}
		if wrapped, ok := layout.WrapComponents(combined, cedges, math.Max(1, available-2*pad), numberOption(conf, "nodeSpacing", clsNodeSep)); ok {
			copy(cnodes, combined[:len(cnodes)])
			for i := range cards {
				cards[i].x = combined[len(cnodes)+i].X
				cards[i].y = combined[len(cnodes)+i].Y
			}
			minX, minY = 0, 0
			maxX, maxY = wrapped.Width, wrapped.Height
		}
	}

	ox := pad - minX
	oy := pad - minY
	width := int(math.Ceil(maxX - minX + 2*pad))
	height := int(math.Ceil(maxY - minY + 2*pad))
	var links []core.LinkInfo

	crossings := make(svg.Crossings)
	if len(graph.nodes) > 0 && graph.nodes[0].isGroup {
		for i := range cedges {
			svg.MarkCrossings(crossings, cedges[i].Route)
		}
	}

	classSVG := func(v *view, cls *ClassNode, id, at string) string {
		w, h, style := v.w, v.h, v.style
		left, top := -w/2, -h/2
		memberSize := jsmath.Round(v.fontSize * 0.875)
		lineHeight := jsmath.Round(memberSize * 1.5)
		var body strings.Builder
		body.WriteString(`<rect x="` + svg.Num(left) + `" y="` + svg.Num(top) + `" width="` + svg.Num(w) + `" height="` + svg.Num(h) + `" fill="var(--_s)" stroke="var(--_b)"` + svg.ApplyRounded(style.Shape) + `/>`)
		ink := svg.InkFill(style, "")
		first := top + v.titleH
		second := first + v.attributesH
		if h > v.titleH {
			strokeAttr := ""
			if style.HasStroke {
				strokeAttr = ` style="stroke:` + svg.Esc(style.Stroke) + `"`
			}
			body.WriteString(`<path class="pele-divider" d="M` + svg.Num(left) + `,` + svg.Num(first) + `H` + svg.Num(-left) + `M` + svg.Num(left) + `,` + svg.Num(second) + `H` + svg.Num(-left) + `" fill="none" stroke="var(--_b)"` + strokeAttr + `/>`)
		}
		y := top + clsTitlePad
		muted := ink
		if muted == "" {
			muted = ` fill="var(--_m)"`
		}
		for _, a := range v.annotations {
			if a.math == nil {
				body.WriteString(`<text class="pele-annotation" x="0" y="` + svg.Num(y+tinyHeight/2+tiny*0.35) + `" text-anchor="middle" font-size="` + svg.Num(tiny) + `"` + muted + `>` + svg.Esc(a.str) + `</text>`)
				y += tinyHeight
			} else {
				ah := math.Max(tinyHeight, a.math.Height)
				body.WriteString(svg.LabelSVG(*a.math, 0, y+ah/2, ` class="pele-annotation" font-size="`+svg.Num(tiny)+`"`+muted, rc.Icons))
				y += ah
			}
		}
		titleSize := ""
		if v.fontSize != size {
			titleSize = ` font-size="` + svg.Num(v.fontSize) + `"`
		}
		body.WriteString(svg.LabelSVG(v.label, 0, (y+first-clsTitlePad)/2, ` class="pele-label"`+titleSize+` font-weight="var(--_hw)"`+ink+style.Text, rc.Icons))
		writeLines := func(list []memberLine, kind string, from float64) string {
			var out strings.Builder
			baseline := from + clsSectionPad + lineHeight/2 + memberSize*0.35
			for _, line := range list {
				var mark string
				switch line.classifier {
				case "$":
					if style.Text != "" {
						mark = ` pele-static"` + style.Text[:len(style.Text)-1] + `text-decoration:underline"`
					} else {
						mark = ` pele-static" style="text-decoration:underline"`
					}
				case "*":
					mark = ` pele-abstract" font-style="italic"` + style.Text
				default:
					mark = `"` + style.Text
				}
				out.WriteString(`<text class="pele-member pele-` + kind + mark + ` x="` + svg.Num(left+clsPadX) + `" y="` + svg.Num(baseline) + `">` + svg.Esc(line.text) + `</text>`)
				baseline += lineHeight
			}
			return out.String()
		}
		if len(v.attributes) > 0 || len(v.methods) > 0 {
			monoAttr := ""
			if mono(style) {
				monoAttr = ` font-family="` + svg.FontMono + `"`
			}
			body.WriteString(`<g class="pele-members" font-size="` + svg.Num(memberSize) + `"` + ink + monoAttr + `>` +
				writeLines(v.attributes, "attribute", first) + writeLines(v.methods, "method", second) + `</g>`)
		}
		inner := body.String()
		if cls.Tooltip != "" {
			inner = `<title>` + svg.EscText(cls.Tooltip) + `</title>` + inner
		}
		if cls.Link != "" {
			targetAttr := ""
			if validTargets[cls.LinkTarget] {
				targetAttr = ` target="` + cls.LinkTarget + `"`
			}
			inner = util.Linked(inner, cls.Link, cls.ID, &links, &rc.Options, targetAttr)
		}
		clsNames := svg.ClassNames(reDefaultPrefix.ReplaceAllString(cls.CSSClasses, ""))
		return `<g class="pele-node pele-class` + clsNames + `" data-id="` + id + `"` + at + `>` + inner + `</g>`
	}

	clusters, struckTitles, nodesOut := svg.NewLayer(rc), svg.NewLayer(rc), svg.NewLayer(rc)
	for i := range views {
		v := &views[i]
		c := &cnodes[i]
		node := &v.node
		x := c.X + ox
		y := c.Y + oy
		id := svg.EscText(node.id)
		w, h := v.w, v.h
		if c.IsGroup {
			w, h = c.W, c.H
		}
		if node.isGroup {
			titleX := c.X
			if c.IsGroup {
				titleX = svg.ClusterTitleX(c, v.label.Width, crossings, clsGroupPad)
			}
			titleY := y - h/2 + 8 + v.label.Height/2
			titleAttrs := ` class="pele-cluster-label" fill="var(--_m)"`
			struck := c.IsGroup && svg.TitleCrossed(c, v.label.Width, titleX, crossings)
			if struck {
				struckTitles.Raw(svg.StruckTitle(v.label, titleX+ox, titleY, titleAttrs, id, cnodes, i, rc.Icons))
			}
			lbl := ""
			if !struck {
				lbl = svg.LabelSVG(v.label, titleX+ox, titleY, titleAttrs, rc.Icons)
			}
			clusters.Begin(` class="pele-cluster pele-namespace" data-id="` + id + `"`)
			clusters.Rect(x-w/2, y-h/2, w, h, 0, ` fill="var(--_a)" fill-opacity="0.5" stroke="var(--_b)"`+svg.Rounded)
			clusters.Raw(lbl)
			clusters.End()
			continue
		}
		at := ` transform="translate(` + svg.Num(x) + `,` + svg.Num(y) + `)"`
		if node.classNode != nil {
			nodesOut.Raw(classSVG(v, node.classNode, id, at))
		} else if node.shape == "note" {
			r, t := w/2, -h/2
			nodesOut.Begin(` class="pele-node pele-note" data-id="` + id + `"` + at)
			nodesOut.Path(`M`+svg.Num(-r)+`,`+svg.Num(t)+`H`+svg.Num(r-clsFold)+`L`+svg.Num(r)+`,`+svg.Num(t+clsFold)+`V`+svg.Num(-t)+`H`+svg.Num(-r)+`Z`, ` fill="var(--_a)" stroke="var(--_b)" stroke-linejoin="round"`)
			nodesOut.Path(`M`+svg.Num(r-clsFold)+`,`+svg.Num(t)+`V`+svg.Num(t+clsFold)+`H`+svg.Num(r), ` fill="none" stroke="var(--_b)" stroke-linejoin="round"`)
			nodesOut.Label(v.label, 0, 0, ` class="pele-label" font-size="`+svg.Num(small)+`"`, rc.Icons)
			nodesOut.End()
		} else {
			nodesOut.Begin(` class="pele-node pele-interface" data-id="` + id + `"` + at)
			nodesOut.Label(v.label, 0, 0, ` class="pele-label" font-size="`+svg.Num(small)+`"`, rc.Icons)
			nodesOut.End()
		}
	}

	edgesOut, labelsOut := svg.NewLayer(rc), svg.NewLayer(rc)
	for i := range cedges {
		ce := &cedges[i]
		edge := drawn[i]
		lbl := edgeLabels[i]
		startType := edge.arrowTypeStart
		endType := edge.arrowTypeEnd
		startTrim := classMarkerTrim(startType)
		endTrim := classMarkerTrim(endType)
		var path svg.EdgePath
		if ce.Src == ce.Dst {
			c := &cnodes[ce.Src]
			v := &views[ce.Src]
			k := loopAt[i]
			x := c.X + ox + v.w/2
			y := c.Y + oy
			spread := math.Min(v.h/2-4, 8+float64(k)*6)
			reach := clsLoop + float64(k)*8
			path = svg.EdgePath{
				D: "M" + svg.Num(x+startTrim) + "," + svg.Num(y-spread) +
					"C" + svg.Num(x+reach+startTrim) + "," + svg.Num(y-spread) + " " +
					svg.Num(x+reach+endTrim) + "," + svg.Num(y+spread) + " " +
					svg.Num(x+endTrim) + "," + svg.Num(y+spread),
				Sx: x, Sy: y - spread, Sdx: -1, Sdy: 0,
				Ex: x, Ey: y + spread, Edx: -1, Edy: 0,
			}
		} else {
			route := ce.Route
			for k := 0; k < len(route); k += 3 {
				route[k] += ox
				route[k+1] += oy
			}
			path = svg.RoutePath(route, "", startTrim, endTrim, -1, -1)
		}
		attrs := ""
		switch edge.pattern {
		case "dashed":
			attrs = ` stroke-dasharray="6 4"`
		case "dotted":
			attrs = ` stroke-dasharray="2 4"`
		}
		edgeCls := " pele-relation"
		if edge.pattern == "dotted" {
			edgeCls = " pele-note-edge"
		}
		edgesOut.Begin(` class="pele-edge` + edgeCls + `" data-id="` + svg.EscText(edge.id) + `"`)
		edgesOut.RoutedPath(path, attrs)
		edgesOut.Raw(classMarker(startType, path.Sx, path.Sy, path.Sdx, path.Sdy, clsLineColor))
		edgesOut.Raw(classMarker(endType, path.Ex, path.Ey, path.Edx, path.Edy, clsLineColor))
		edgesOut.End()
		if lbl.Width > 0 {
			labelsOut.EdgeLabel(edge.id, lbl, ce.LabelX+ox, ce.LabelY+oy, "", rc.Icons)
		}
	}

	cardsOut := svg.NewLayer(rc)
	for _, item := range cards {
		if item.math != nil {
			cardsOut.Label(*item.math, item.x+ox, item.y+oy, ` class="pele-cardinality"`, rc.Icons)
		} else {
			cardsOut.Text(` class="pele-cardinality" x="`+svg.Num(item.x+ox)+`" y="`+svg.Num(item.y+oy+tiny*0.35)+`" text-anchor="middle"`, svg.Esc(item.text))
		}
	}

	body := svg.NewLayer(rc)
	if clusters.Len() > 0 {
		body.Group(` class="pele-clusters"`, clusters)
	}
	if edgesOut.Len() > 0 {
		body.Group(` class="pele-edges" fill="none" stroke="`+clsLineColor+`" stroke-linecap="round"`, edgesOut)
	}
	if struckTitles.Len() > 0 {
		body.Group(` class="pele-cluster-titles"`, struckTitles)
	}
	if labelsOut.Len() > 0 {
		body.Group(` class="pele-edge-labels" font-size="`+svg.Num(small)+`"`, labelsOut)
	}
	if cardsOut.Len() > 0 {
		body.Group(` class="pele-cardinalities" font-size="`+svg.Num(tiny)+`" fill="var(--_m)"`, cardsOut)
	}
	body.Group(` class="pele-nodes"`, nodesOut)

	tw, th, content := svg.WithTitle(db.Title, db.HasTitle, measurer, size, pad, width, height, body, rc)
	return content.Document("class", tw, th, size, rc, svg.Accessible{AccTitle: db.AccTitle, AccDescr: db.AccDescr}, links)
}
