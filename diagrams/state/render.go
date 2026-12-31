package state

import (
	"math"
	"slices"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/layout"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
	"github.com/elvis972602/pele-go/internal/util"
)

const (
	stateNodeSep   = 40.0
	stateEdgeSep   = 16.0
	stateRankSep   = 44.0
	stateGroupPad  = 16.0
	stateRegionPad = 10.0
	statePadX      = 16.0
	statePadY      = 10.0
	stateLoop      = 26.0
	stateFold      = 8.0
	stateNoteWrap  = 320.0
	stateCorner    = 10.0
	stateBar       = 8.0
	stateSurface   = ` fill="var(--_s)" stroke="var(--_b)"`
	stateRule      = ` fill="none" stroke="var(--_b)"`
)

type kind uint8

const (
	kState kind = iota
	kDescribed
	kStart
	kEnd
	kChoice
	kFork
	kJoin
	kNote
	kComposite
	kRegion
	kHidden
)

var shapeKinds = map[string]kind{
	"rectWithTitle": kDescribed,
	"stateStart":    kStart,
	"stateEnd":      kEnd,
	"choice":        kChoice,
	"fork":          kFork,
	"join":          kJoin,
	"note":          kNote,
	"divider":       kHidden,
}

var kindClasses = [...]string{
	"pele-node pele-state",
	"pele-node pele-state",
	"pele-node pele-state-start",
	"pele-node pele-state-end",
	"pele-node pele-state-choice",
	"pele-node pele-state-fork",
	"pele-node pele-state-join",
	"pele-note",
	"pele-cluster pele-state-composite",
}

type view struct {
	node     *StateNode
	kind     kind
	style    svg.ResolvedStyle
	hasStyle bool
	label    text.Label
	lines    []text.Label
	w, h     float64
	titleH   float64
}

func isVertical(dir layout.Dir) bool {
	return dir == layout.DirTB || dir == layout.DirBT
}

func numberOption(config core.Config, key string, fallback float64) float64 {
	sec := types.ConfigRecord(config, "state")
	if v, ok := types.ConfigNumber(sec, key); ok && v > 0 {
		return math.Min(v, 2000)
	}
	return fallback
}

func unquote(s string) string {
	from := 0
	to := len(s)
	for from < to && s[from] == '"' {
		from++
	}
	for to > from && s[to-1] == '"' {
		to--
	}
	return s[from:to]
}

func rectEl(x, y, w, h float64, rest string) string {
	return `<rect x="` + svg.Num(x) + `" y="` + svg.Num(y) + `" width="` + svg.Num(w) + `" height="` + svg.Num(h) + `"` + rest + `/>`
}

func groupNode(dir layout.Dir, padX, padTop, padBottom float64) layout.CNode {
	c := layout.NewCNode(0, 0, -1)
	c.IsGroup = true
	c.Dir = dir
	c.PadX = padX
	c.PadTop = padTop
	c.PadBottom = padBottom
	return c
}

func stripMermaidClasses(s string) string {
	parts := strings.Split(s, " ")
	out := parts[:0]
	for _, p := range parts {
		switch p {
		case "statediagram-state", "statediagram-cluster-alt", "statediagram-cluster", "statediagram-note":
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, " ")
}

// renderState renders a Model to SVG.
func renderState(db *Model, config core.Config, rc *types.RenderContext) core.Rendered {
	if !common.RunsAcross(db.direction()) {
		return drawState(db, config, rc, false)
	}
	return common.TurnToFit(rc, func(down bool) core.Rendered {
		return drawState(db, config, rc, down)
	})
}

func drawState(db *Model, config core.Config, rc *types.RenderContext, turned bool) core.Rendered {
	graph := db.Graph
	flowCfg := types.ConfigRecord(config, "flowchart")
	curve, _ := types.ConfigString(flowCfg, "curve")
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	wrapWidth := numberOption(config, "wrappingWidth", 200)
	pad := rc.Options.EffectivePadding()
	icons := rc.Icons
	rootDir := layout.Direction(db.direction())
	if turned {
		rootDir = layout.DirTB
	}
	noLabel := text.LayoutLabel("", false, false, measurer, size, 0, 0, rc)
	makeText := func(raw string, hasRaw bool, fontSize, wrap float64, style int) text.Label {
		return text.LayoutLabel(raw, hasRaw, true, measurer, fontSize, wrap, style, rc)
	}

	index := make(map[string]int, len(graph.Nodes))
	var views []view
	var cnodes []layout.CNode
	addView := func(node *StateNode, k kind, c *layout.CNode) int {
		views = append(views, view{node: node, kind: k, label: noLabel})
		if c != nil {
			cnodes = append(cnodes, *c)
		}
		return len(views) - 1
	}
	for _, node := range graph.Nodes {
		if node.Shape == "noteGroup" {
			continue
		}
		var k kind
		if node.IsGroup {
			if node.Shape == "divider" {
				k = kRegion
			} else {
				k = kComposite
			}
		} else if sk, ok := shapeKinds[node.Shape]; ok {
			k = sk
		} else {
			k = kState
		}
		index[node.ID] = addView(node, k, nil)
	}
	states := len(views)

	logical := make([]int, states)
	for i := 0; i < states; i++ {
		n := views[i].node
		if n.HasParent {
			if p, ok := index[n.ParentID]; ok && p != i && views[p].node.IsGroup {
				logical[i] = p
				continue
			}
		}
		logical[i] = -1
	}
	// Break any composite redeclaration rings into a tree.
	{
		kids := make([][]int, states)
		var queue []int
		placed := make([]uint8, states)
		for i := 0; i < states; i++ {
			if logical[i] == -1 {
				placed[i] = 1
				queue = append(queue, i)
			} else {
				kids[logical[i]] = append(kids[logical[i]], i)
			}
		}
		done := 0
		settle := func() {
			for ; done < len(queue); done++ {
				for _, kid := range kids[queue[done]] {
					if placed[kid] != 0 {
						continue
					}
					placed[kid] = 1
					queue = append(queue, kid)
				}
			}
		}
		settle()
		seen := make([]int32, states)
		for i := range seen {
			seen[i] = -1
		}
		for i := 0; i < states; i++ {
			if placed[i] != 0 {
				continue
			}
			ring := i
			for int(seen[ring]) != i {
				seen[ring] = int32(i)
				ring = logical[ring]
			}
			logical[ring] = -1
			placed[ring] = 1
			queue = append(queue, ring)
			settle()
		}
	}

	owners := make([]int32, states)
	for i := range owners {
		owners[i] = -1
	}
	for i := 0; i < states; i++ {
		if views[i].node.HasNoteFor {
			if owner, ok := index[views[i].node.NoteFor]; ok {
				owners[i] = int32(owner)
				logical[i] = logical[owner]
			}
		}
	}

	innerDir := func(composite int) layout.Dir {
		return layout.Direction(views[composite].node.Dir)
	}
	across := func(i int) bool {
		if logical[i] == -1 {
			return isVertical(rootDir)
		}
		return isVertical(innerDir(logical[i]))
	}

	degree := make([]int32, states)
	noted := make([]uint8, states)
	appear := make([]float64, states)
	for i := range appear {
		appear[i] = math.Inf(1)
	}
	appeared := 0
	counts := make([]int32, 2*states)
	for _, edge := range graph.Edges {
		src, ok1 := index[edge.Start]
		dst, ok2 := index[edge.End]
		if !ok1 || !ok2 {
			continue
		}
		if edge.Pattern == "dashed" {
			if views[src].kind == kNote {
				noted[dst] = 1
			} else {
				noted[src] = 1
			}
			continue
		}
		counts[2*src]++
		if counts[2*src] > degree[src] {
			degree[src] = counts[2*src]
		}
		counts[2*dst+1]++
		if counts[2*dst+1] > degree[dst] {
			degree[dst] = counts[2*dst+1]
		}
		if math.IsInf(appear[src], 1) {
			appear[src] = float64(appeared)
			appeared++
		}
		if math.IsInf(appear[dst], 1) {
			appear[dst] = float64(appeared)
			appeared++
		}
	}

	for i := 0; i < states; i++ {
		v := &views[i]
		node := v.node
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
		fontSize := size
		if style.HasFontSize {
			fontSize = style.FontSize
		}
		v.style = style
		v.hasStyle = true

		var c layout.CNode
		hasC := false
		switch v.kind {
		case kComposite:
			v.label = makeText(node.Label, node.HasLabel, fontSize, 4000, textStyle)
			if v.label.Height > 0 {
				v.titleH = v.label.Height + 12
			}
			c = groupNode(innerDir(i), stateGroupPad, v.titleH+stateGroupPad, stateGroupPad)
			c.MinW = v.label.Width + 2*stateGroupPad
			hasC = true
		case kRegion:
			c = groupNode(innerDir(i), stateRegionPad, stateRegionPad, stateRegionPad)
			hasC = true
		case kStart:
			v.w, v.h = 14, 14
		case kEnd:
			v.w, v.h = 18, 18
		case kChoice:
			v.w, v.h = 30, 30
		case kFork, kJoin:
			length := jsmath.Clamp(float64(40*degree[i]+16), 72, 320)
			if across(i) {
				v.w, v.h = length, stateBar
			} else {
				v.w, v.h = stateBar, length
			}
		case kHidden:
		case kNote:
			v.label = makeText(node.Label, node.HasLabel, small, math.Max(wrapWidth, stateNoteWrap), 0)
			v.w = v.label.Width + 24
			v.h = v.label.Height + 16
		default:
			v.label = makeText(node.Label, node.HasLabel, fontSize, wrapWidth, textStyle)
			w := v.label.Width
			h := v.label.Height + 2*statePadY
			if v.kind == kDescribed {
				h += 14
				for _, line := range node.Description {
					raw := line
					if raw == "" {
						raw = " "
					}
					lbl := makeText(raw, true, small, wrapWidth, textStyle)
					v.lines = append(v.lines, lbl)
					if lbl.Width > w {
						w = lbl.Width
					}
					h += lbl.Height
				}
			}
			v.w = math.Max(w+2*statePadX, 56)
			v.h = h
		}
		if !hasC {
			c = layout.NewCNode(v.w, v.h, -1)
		}
		if v.kind == kState || v.kind == kDescribed {
			if across(i) {
				c.Span = v.w - 24
			} else {
				c.Span = v.h - 24
			}
		}
		cnodes = append(cnodes, c)
	}

	var cedges []layout.CEdge
	var edgeLabels []text.Label
	var drawn []StateEdge
	loopCount := make([]int32, states)
	loopWidth := make([]float64, states)
	loopHeight := make([]float64, states)
	anchors := make(map[int]int)
	encloses := func(composite, item int) bool {
		if !cnodes[composite].IsGroup {
			return false
		}
		for p := logical[item]; p != -1; p = logical[p] {
			if p == composite {
				return true
			}
		}
		return false
	}
	anchor := func(composite int, first bool) int {
		anchors[len(cedges)] = composite
		if first {
			appear = append(appear, -1)
		} else {
			appear = append(appear, math.Inf(1))
		}
		c := layout.NewCNode(0, 0, composite)
		return addView(nil, kHidden, &c)
	}
	for _, edge := range graph.Edges {
		src, ok1 := index[edge.Start]
		dst, ok2 := index[edge.End]
		if !ok1 || !ok2 {
			continue
		}
		label := makeText(edge.Label, edge.Label != "", small, wrapWidth, 0)
		labelW := 0.0
		if label.Width > 0 {
			labelW = label.Width + 12
		}
		if src == dst {
			loopCount[src]++
			if labelW > loopWidth[src] {
				loopWidth[src] = labelW
			}
			loopHeight[src] += label.Height
		} else if encloses(src, dst) {
			src = anchor(src, true)
		} else if encloses(dst, src) {
			dst = anchor(dst, false)
		}
		labelH := 0.0
		if label.Height > 0 {
			labelH = label.Height + 4
		}
		drawn = append(drawn, edge)
		edgeLabels = append(edgeLabels, label)
		cedges = append(cedges, layout.CEdge{
			Src: src, Dst: dst, Minlen: 1, LabelW: labelW, LabelH: labelH,
		})
	}

	for i := 0; i < states; i++ {
		if owners[i] != -1 {
			continue
		}
		item := &cnodes[i]
		room := 0.0
		if loopCount[i] > 0 {
			reach := stateLoop + float64(loopCount[i]-1)*8
			if across(i) {
				room = reach + loopWidth[i]
			} else {
				room = reach*0.75 + 4 + loopHeight[i]
			}
			if !item.IsGroup {
				if across(i) {
					item.W += 2 * room
					if loopHeight[i] > item.H {
						item.H = loopHeight[i]
					}
				} else {
					item.H += 2 * room
					if loopWidth[i] > item.W {
						item.W = loopWidth[i]
					}
				}
				room = 0
			}
		}
		if noted[i] == 0 && room == 0 {
			item.Parent = logical[i]
			continue
		}
		var c layout.CNode
		if across(i) {
			c = groupNode(layout.DirLR, room, 0, 0)
		} else {
			c = groupNode(layout.DirTB, 0, room, room)
		}
		c.Parent = logical[i]
		appear = append(appear, appear[i])
		cnodes[i].Parent = addView(nil, kHidden, &c)
	}
	for i := 0; i < states; i++ {
		if owners[i] != -1 {
			cnodes[i].Parent = cnodes[owners[i]].Parent
		}
	}

	{
		members := make([][]int, len(cnodes))
		var top []int
		for i := range cnodes {
			p := cnodes[i].Parent
			if p >= 0 {
				members[p] = append(members[p], i)
			} else {
				top = append(top, i)
			}
		}
		initial := func(i int) int {
			if views[i].kind == kStart {
				return 0
			}
			return 1
		}
		byFlow := func(a, b int) int {
			if d := initial(a) - initial(b); d != 0 {
				return d
			}
			if appear[a] != appear[b] {
				if appear[a] < appear[b] {
					return -1
				}
				return 1
			}
			return a - b
		}
		seq := 0
		slices.SortStableFunc(top, byFlow)
		slices.Reverse(top)
		pending := top
		for len(pending) > 0 {
			idx := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			cnodes[idx].Seq = seq
			seq++
			inside := members[idx]
			slices.SortStableFunc(inside, byFlow)
			for k := len(inside) - 1; k >= 0; k-- {
				pending = append(pending, inside[k])
			}
		}
	}

	layoutRes := layout.CompoundLayout(cnodes, cedges, rootDir, layout.LayeredOptions{
		NodeSep:  numberOption(config, "nodeSpacing", stateNodeSep),
		EdgeSep:  stateEdgeSep,
		RankSep:  numberOption(config, "rankSpacing", stateRankSep),
		PortSep:  20,
		Tracks:   curve == "step" || curve == "stepBefore" || curve == "stepAfter",
		Straight: curve == "linear",
		HeadRoom: svg.MarkerTrim("arrow_point"),
	})

	width := int(math.Ceil(layoutRes.Width + 2*pad))
	height := int(math.Ceil(layoutRes.Height + 2*pad))
	var links []core.LinkInfo

	crossings := make(map[int][]float64)
	for i := range cedges {
		route := cedges[i].Route
		for k := 3; k < len(route)-3; k += 3 {
			key := int(jsmath.Round(route[k+1]))
			crossings[key] = append(crossings[key], route[k])
		}
	}

	children := make([][]int, len(cnodes))
	var order []int
	for i := range cnodes {
		p := cnodes[i].Parent
		if p >= 0 {
			children[p] = append(children[p], i)
		} else {
			order = append(order, i)
		}
	}
	roots := append([]int(nil), order...)
	for q := 0; q < len(order); q++ {
		order = append(order, children[order[q]]...)
	}

	clusters, dividers, nodesOut, notesOut := svg.NewLayer(rc), svg.NewLayer(rc), svg.NewLayer(rc), svg.NewLayer(rc)
	var fills []svg.Fill
	divide := func(items []int, left, top, right, bottom float64) {
		var regions []int
		for _, i := range items {
			if views[i].kind == kRegion {
				regions = append(regions, i)
			}
		}
		if len(regions) < 2 {
			return
		}
		lo := func(i int, xAxis bool) float64 {
			if xAxis {
				return cnodes[i].X - cnodes[i].W/2
			}
			return cnodes[i].Y - cnodes[i].H/2
		}
		hi := func(i int, xAxis bool) float64 {
			if xAxis {
				return cnodes[i].X + cnodes[i].W/2
			}
			return cnodes[i].Y + cnodes[i].H/2
		}
		for _, xAxis := range [2]bool{true, false} {
			sorted := append([]int(nil), regions...)
			slices.SortStableFunc(sorted, func(a, b int) int {
				la, lb := lo(a, xAxis), lo(b, xAxis)
				if la < lb {
					return -1
				}
				if la > lb {
					return 1
				}
				return a - b
			})
			apart := true
			for k := 1; k < len(sorted); k++ {
				if hi(sorted[k-1], xAxis) > lo(sorted[k], xAxis)+0.5 {
					apart = false
				}
			}
			if !apart {
				continue
			}
			for k := 1; k < len(sorted); k++ {
				at := svg.Num((hi(sorted[k-1], xAxis)+lo(sorted[k], xAxis))/2 + pad)
				if xAxis {
					dividers.Element("path", ` class="pele-divider" d="M`+at+`,`+svg.Num(top)+`V`+svg.Num(bottom)+`"`)
				} else {
					dividers.Element("path", ` class="pele-divider" d="M`+svg.Num(left)+`,`+at+`H`+svg.Num(right)+`"`)
				}
			}
			return
		}
		for _, i := range regions {
			c := &cnodes[i]
			dividers.Raw(rectEl(c.X-c.W/2+pad, c.Y-c.H/2+pad, c.W, c.H, ` class="pele-divider" rx="`+svg.Num(stateCorner)+`"`))
		}
	}
	divide(roots, pad/2, pad/2, float64(width)-pad/2, float64(height)-pad/2)

	for _, i := range order {
		v := &views[i]
		if v.node == nil || !v.hasStyle || v.kind >= kRegion {
			continue
		}
		node := v.node
		style := v.style
		c := &cnodes[i]
		x := c.X + pad
		y := c.Y + pad
		w, h := v.w, v.h
		ink := svg.InkFill(style, "")
		labelAttrs := ` class="pele-label"` + ink + style.Text
		var body string

		switch v.kind {
		case kComposite:
			left := x - c.W/2
			top := y - c.H/2
			if svg.Paints(style.Shape) {
				fills = append(fills, svg.Fill{Box: [4]float64{left, top, left + c.W, top + c.H}, Shape: style.Shape})
			}
			fillOp := ` fill-opacity="0.5"`
			if svg.SetsFill(style.Shape) {
				fillOp = ""
			}
			body = rectEl(left, top, c.W, c.H, ` rx="`+svg.Num(stateCorner)+`" fill="var(--_a)"`+fillOp+` stroke="var(--_b)"`+style.Shape)
			if v.titleH > 0 {
				body += `<path d="M` + svg.Num(left) + `,` + svg.Num(top+v.titleH) + `H` + svg.Num(left+c.W) + `"` + stateRule + style.Line + `/>` +
					svg.LabelSVG(v.label, stateTitleX(c, v.label.Width, crossings)+pad, top+v.titleH/2, ` class="pele-cluster-label"`+ink+style.Text, icons)
			}
			divide(children[i], left, top+v.titleH, left+c.W, top+c.H)
		case kStart:
			body = `<circle r="7" fill="var(--_l)"` + style.Shape + `/>`
		case kEnd:
			body = `<circle r="8.5" fill="var(--_bg)" stroke="var(--_l)"` + style.Line + `/><circle r="5" fill="var(--_l)"` + style.Shape + `/>`
		case kChoice:
			body = `<polygon points="0,` + svg.Num(-h/2) + ` ` + svg.Num(w/2) + `,0 0,` + svg.Num(h/2) + ` ` + svg.Num(-w/2) + `,0"` + stateSurface + style.Shape + `/>`
		case kFork, kJoin:
			body = rectEl(-w/2, -h/2, w, h, ` rx="2" fill="var(--_l)"`+style.Shape)
		case kNote:
			r := svg.Num(w / 2)
			b := svg.Num(h / 2)
			fold := svg.Num(w/2 - stateFold)
			corner := svg.Num(stateFold - h/2)
			body = `<path d="M-` + r + `,-` + b + `H` + fold + `L` + r + `,` + corner + `V` + b + `H-` + r + `Z" fill="var(--_bg)" stroke="var(--_b)"/>` +
				`<path d="M` + fold + `,-` + b + `V` + corner + `H` + r + `"` + stateRule + `/>` +
				svg.LabelSVG(v.label, 0, 0, ` class="pele-label" font-size="`+svg.Num(small)+`" fill="var(--_m)"`, icons)
		default:
			body = rectEl(-w/2, -h/2, w, h, ` rx="`+svg.Num(math.Min(stateCorner, h/2))+`"`+stateSurface+style.Shape)
			if v.kind == kState {
				body += svg.LabelSVG(v.label, 0, 0, labelAttrs, icons)
			} else {
				at := statePadY - h/2 + v.label.Height
				body += `<path d="M` + svg.Num(-w/2) + `,` + svg.Num(at+6) + `H` + svg.Num(w/2) + `"` + stateRule + style.Line + `/>` +
					svg.LabelSVG(v.label, 0, at-v.label.Height/2, labelAttrs, icons)
				at += 14
				for _, line := range v.lines {
					body += svg.LabelSVG(line, 0, at+line.Height/2, ` class="pele-state-description" font-size="`+svg.Num(small)+`"`+ink+style.Text, icons)
					at += line.Height
				}
			}
		}

		if link, ok := db.Links.Get(node.ID); ok {
			tooltip := entity.DecodeEntities(unquote(link.Tooltip))
			if tooltip != "" {
				body = `<title>` + svg.Esc(tooltip) + `</title>` + body
			}
			body = util.Linked(body, util.SafeURL(unquote(link.URL)), node.ID, &links, &rc.Options, ` target="_blank"`)
		}
		open := ` class="` + kindClasses[v.kind] + svg.ClassNames(stripMermaidClasses(node.CSSClasses)) + `" data-id="` + svg.EscText(node.ID) + `"`
		if v.kind == kComposite {
			clusters.Begin(open)
			clusters.Raw(body)
			clusters.End()
		} else if v.kind == kNote {
			notesOut.Begin(open + ` transform="translate(` + svg.Num(x) + `,` + svg.Num(y) + `)"`)
			notesOut.Raw(body)
			notesOut.End()
		} else {
			nodesOut.Begin(open + ` transform="translate(` + svg.Num(x) + `,` + svg.Num(y) + `)"`)
			nodesOut.Raw(body)
			nodesOut.End()
		}
	}

	attach := func(route []float64, at, i int) {
		c := &cnodes[i]
		if c.IsGroup {
			return
		}
		v := &views[i]
		bar := v.kind == kFork || v.kind == kJoin
		other := at - 3
		if at == 0 {
			other = 3
		}
		for _, axis := range [2]int{1, 0} {
			var extent, drawnExtent, breadth, center, cross float64
			if axis != 0 {
				extent, drawnExtent, breadth = c.H, v.h, v.w
				center, cross = c.Y+pad, c.X+pad
			} else {
				extent, drawnExtent, breadth = c.W, v.w, v.h
				center, cross = c.X+pad, c.Y+pad
			}
			delta := route[at+axis] - center
			if math.Abs(math.Abs(delta)-extent/2) >= 0.5 {
				continue
			}
			route[at+axis] -= (jsmath.Sign(delta) * (extent - drawnExtent)) / 2
			if bar && breadth > drawnExtent {
				route[at+1-axis] = jsmath.Clamp(route[other+1-axis], cross-breadth/2+6, cross+breadth/2-6)
			}
			return
		}
	}

	reach := svg.NewSideReach()
	for i := range cedges {
		ce := &cedges[i]
		if ce.Src == ce.Dst || len(ce.Route) < 6 || drawn[i].Pattern == "dashed" {
			continue
		}
		reach.Add(ce.Dst, svg.EndSide(ce.Route, len(ce.Route)-3, &cnodes[ce.Dst]), "arrow_point")
	}

	var casings strings.Builder
	edgesOut, labelsOut := svg.NewLayer(rc), svg.NewLayer(rc)
	loopSeen := make([]int32, states)
	loopText := make([]float64, states)
	for i := range cedges {
		ce := &cedges[i]
		edge := drawn[i]
		label := edgeLabels[i]
		isNote := edge.Pattern == "dashed"
		endType := "arrow_point"
		if isNote {
			endType = "none"
		}
		var path svg.EdgePath
		if ce.Src == ce.Dst {
			a := &cnodes[ce.Src]
			v := &views[ce.Src]
			k := loopSeen[ce.Src]
			loopSeen[ce.Src]++
			side := across(ce.Src)
			w, h := v.w, v.h
			if a.IsGroup {
				w, h = a.W, a.H
			}
			out := h / 2
			sideDim := w
			if side {
				out = w / 2
				sideDim = h
			}
			spread := math.Max(math.Min(sideDim/2-4, 8+float64(k)*6), 2)
			loopReach := stateLoop + float64(k)*8
			hyp := math.Hypot(loopReach, spread)
			if hyp == 0 {
				hyp = 1
			}
			trim := svg.MarkerTrim(endType) / hyp
			px := func(dx, dy float64) float64 {
				if side {
					return a.X + pad + out + dx
				}
				return a.X + pad - dy
			}
			py := func(dx, dy float64) float64 {
				if side {
					return a.Y + pad + dy
				}
				return a.Y + pad + out + dx
			}
			at := func(dx, dy float64) string {
				return svg.Num(px(dx, dy)) + "," + svg.Num(py(dx, dy))
			}
			edx := px(-loopReach, -spread) - px(0, 0)
			edy := py(-loopReach, -spread) - py(0, 0)
			elen := math.Hypot(edx, edy)
			if elen == 0 {
				elen = 1
			}
			path = svg.EdgePath{
				D:   "M" + at(0, -spread) + "C" + at(loopReach, -2*spread) + " " + at(loopReach, 2*spread) + " " + at(loopReach*trim, spread+spread*trim),
				Ex:  px(0, spread),
				Ey:  py(0, spread),
				Edx: edx / elen,
				Edy: edy / elen,
			}
			furthest := stateLoop + float64(loopCount[ce.Src]-1)*8
			below := loopText[ce.Src] + label.Height/2
			loopText[ce.Src] += label.Height
			if side {
				ce.LabelX = a.X + out + furthest + 4 + ce.LabelW/2
				ce.LabelY = a.Y - loopHeight[ce.Src]/2 + below
			} else {
				ce.LabelX = a.X
				ce.LabelY = a.Y + out + furthest*0.75 + 4 + below
			}
		} else {
			route := append([]float64(nil), ce.Route...)
			leaves := reach.Of(ce.Src, svg.EndSide(route, 0, &cnodes[ce.Src]))
			arrives := reach.Of(ce.Dst, svg.EndSide(route, len(route)-3, &cnodes[ce.Dst]))
			for k := 0; k < len(route); k += 3 {
				route[k] += pad
				route[k+1] += pad
			}
			attach(route, 0, ce.Src)
			attach(route, len(route)-3, ce.Dst)
			if composite, ok := anchors[i]; ok && len(route) >= 6 {
				g := &cnodes[composite]
				inward := views[ce.Src].kind == kHidden
				at := len(route) - 3
				if inward {
					at = 0
				}
				near := (g.Dir == layout.DirTB || g.Dir == layout.DirLR) == inward
				var point []float64
				if isVertical(g.Dir) {
					off := g.H / 2
					if near {
						off = views[composite].titleH - g.H/2
					}
					point = []float64{route[at], g.Y + pad + off, 0}
				} else {
					off := g.W / 2
					if near {
						off = -g.W / 2
					}
					point = []float64{g.X + pad + off, route[at+1], 1}
				}
				if inward {
					route = append(point, route...)
				} else {
					route = append(route, point...)
				}
			}
			path = svg.RoutePath(route, curve, 0, svg.MarkerTrim(endType), leaves, arrives)
		}
		over, onFill := svg.OverFills(path.D, []float64{path.Ex, path.Ey}, fills, "", path.Tokens)
		if onFill && over == "" {
			casings.WriteString(svg.EdgeCasing(path, "none", endType, "", false))
		}
		var edgeKind string
		if isNote {
			stroke := over
			if stroke == "" {
				stroke = "var(--_b)"
			}
			edgeKind = `pele-note-edge" stroke="` + stroke + `" stroke-dasharray="3 4`
		} else if over != "" {
			edgeKind = `pele-transition" stroke="` + over
		} else {
			edgeKind = "pele-transition"
		}
		markerColor := over
		if markerColor == "" {
			markerColor = "var(--_l)"
		}
		edgesOut.Begin(` class="pele-edge ` + edgeKind + `" data-id="` + svg.EscText(edge.ID) + `"`)
		edgesOut.RoutedPath(path, "")
		edgesOut.Marker(endType, path.Ex, path.Ey, path.Edx, path.Edy, markerColor, "")
		edgesOut.End()
		if label.Width > 0 {
			labelsOut.EdgeLabel(edge.ID, label, ce.LabelX+pad, ce.LabelY+pad, "", icons)
		}
	}

	body := svg.NewLayer(rc)
	if clusters.Len() > 0 {
		body.Group(` class="pele-clusters"`, clusters)
	}
	if dividers.Len() > 0 {
		body.Group(` class="pele-dividers" stroke-dasharray="4 4"`+stateRule, dividers)
	}
	body.Raw(svg.CasingsSVG(casings.String()))
	if edgesOut.Len() > 0 {
		body.Group(` class="pele-edges" fill="none" stroke="var(--_l)" stroke-linecap="round"`, edgesOut)
	}
	if labelsOut.Len() > 0 {
		body.Group(` class="pele-edge-labels" font-size="`+svg.Num(small)+`"`, labelsOut)
	}
	body.Begin(` class="pele-nodes"`)
	body.Append(nodesOut)
	body.Append(notesOut)
	body.End()

	tw, th, content := svg.WithTitle(db.Title, db.Title != "", measurer, size, pad, width, height, body, rc)
	return content.Document("state", tw, th, size, rc, svg.Accessible{AccTitle: db.AccTitle, AccDescr: db.AccDescr}, links)
}

func stateTitleX(c *layout.CNode, width float64, crossings map[int][]float64) float64 {
	xs, ok := crossings[int(jsmath.Round(c.Y-c.H/2))]
	if !ok || width == 0 {
		return c.X
	}
	left := c.X - c.W/2
	half := width / 2
	best := c.X
	bestGap := -1.0
	for _, x := range [3]float64{c.X, left + stateGroupPad + half, left + c.W - stateGroupPad - half} {
		gap := math.Inf(1)
		for _, cx := range xs {
			if cx > left && cx < left+c.W {
				gap = math.Min(gap, math.Abs(cx-x)-half)
			}
		}
		if gap >= 6 {
			return x
		}
		if gap > bestGap+0.5 {
			bestGap = gap
			best = x
		}
	}
	return best
}
