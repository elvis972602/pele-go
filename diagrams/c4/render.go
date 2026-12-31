package c4

import (
	"math"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
	"github.com/elvis972602/pele-go/internal/util"
)

const (
	c4PairShift  = 7.0
	c4NarrowGap  = 36.0
	c4Widen      = 24.0
	c4MaxOffset  = 2000
	c4EdgeMargin = 8.0
	c4CareBudget = 2000000
)

var c4Slide = [7]float64{0.5, 0.4, 0.6, 0.3, 0.7, 0.2, 0.8}

func userStyle(fill, stroke, color string) svg.ResolvedStyle {
	var decls []string
	if fill != "" {
		decls = append(decls, "fill:"+fill)
	}
	if stroke != "" {
		decls = append(decls, "stroke:"+stroke)
	}
	if color != "" {
		decls = append(decls, "color:"+color)
	}
	return svg.ResolveStyle(decls)
}

func c4Link(body, url, id string, links *[]core.LinkInfo, opts *core.Options) string {
	if url == "" {
		return body
	}
	u := url
	if strings.Contains(u, "\u00b6\u00df") {
		u = strings.ReplaceAll(u, "\ufb02\u00b0\u00b0", "#")
		u = strings.ReplaceAll(u, "\ufb02\u00b0", "#")
		u = strings.ReplaceAll(u, "\u00b6\u00df", ";")
	}
	return util.Linked(body, util.SanitizeURL(u), id, links, opts, "")
}

// renderC4 renders a Model to SVG.
func renderC4(db *Model, config core.Config, rc *types.RenderContext) core.Rendered {
	return common.Tighten(rc, func(tight bool) core.Rendered {
		if !tight {
			res, _ := drawC4(db, config, rc, false, c4NarrowGap)
			return res
		}
		best, squeezed := drawC4(db, config, rc, true, c4NarrowGap)
		for gap := c4NarrowGap + c4Widen; squeezed > 0 && gap <= c4NarrowGap+3*c4Widen; gap += c4Widen {
			wider, left := drawC4(db, config, rc, true, gap)
			if left < squeezed {
				best = wider
				squeezed = left
			}
		}
		return best
	})
}

func drawC4(db *Model, _ core.Config, rc *types.RenderContext, tight bool, gap float64) (core.Rendered, int) {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.8125)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	var links []core.LinkInfo
	maxW := 320.0
	if rc.Options.MaxWidth > 0 {
		maxW = rc.Options.MaxWidth
	}
	lay := layoutC4(db, measurer, size, small, math.Max(80, maxW-2*pad), tight, gap, rc)
	root := lay.order[0]

	minX, minY := 0.0, 0.0
	maxX, maxY := root.w, root.h
	grow := func(x0, y0, x1, y1 float64) {
		minX = math.Min(minX, x0)
		minY = math.Min(minY, y0)
		maxX = math.Max(maxX, x1)
		maxY = math.Max(maxY, y1)
	}

	resolveBox := func(alias string) *box {
		if sh, ok := db.shapeIndex.Get(alias); ok {
			return lay.shapes[sh]
		}
		if b, ok := db.boundaryIndex.Get(alias); ok {
			return lay.bounds[b]
		}
		return nil
	}

	ends := make([]*box, 0, len(db.Rels)*2)
	pairs := make(map[*box]map[*box]bool)
	for _, rel := range db.Rels {
		var a, b *box
		if rel.FromAttr == nil {
			a = resolveBox(rel.From)
		}
		if rel.ToAttr == nil {
			b = resolveBox(rel.To)
		}
		if a == nil || b == nil {
			perr.Throw(perr.Of("c4", perr.New(`C4 rel "`+rel.From+`" -> "`+rel.To+`" references an unknown shape or boundary`, core.ErrSemantic)))
		}
		ends = append(ends, a, b)
		if pairs[a] == nil {
			pairs[a] = make(map[*box]bool)
		}
		pairs[a][b] = true
	}

	var nodes []*box
	var taken []float64
	for _, g := range lay.order {
		for _, n := range g.nodes {
			nodes = append(nodes, &n.box)
			taken = append(taken, n.x+c4EdgeMargin, n.y+c4EdgeMargin, n.x+n.w-c4EdgeMargin, n.y+n.h-c4EdgeMargin)
		}
	}
	careful := len(db.Rels)*(len(nodes)+len(lay.order)+3*len(db.Rels)) <= c4CareBudget
	covered := func(x0, y0, x1, y1 float64) float64 {
		var area float64
		for i := 0; i < len(taken); i += 4 {
			w := math.Min(x1, taken[i+2]) - math.Max(x0, taken[i])
			if w <= 0 {
				continue
			}
			h := math.Min(y1, taken[i+3]) - math.Max(y0, taken[i+1])
			if h > 0 {
				area += w * h
			}
		}
		return area
	}
	clampOff := func(v int, ok bool) float64 {
		if !ok || v == 0 {
			return 0
		}
		if v < -c4MaxOffset {
			return -c4MaxOffset
		}
		if v > c4MaxOffset {
			return c4MaxOffset
		}
		return float64(v)
	}

	var casings strings.Builder
	edgesOut := svg.NewLayer(rc)
	trim := svg.MarkerTrim("arrow_point")
	var fills []svg.Fill
	for _, g := range lay.order {
		if g == root {
			continue
		}
		st := userStyle(g.boundary.BgColor, "", "")
		if svg.Paints(st.Shape) {
			fills = append(fills, svg.Fill{Box: [4]float64{g.x, g.y, g.x + g.w, g.y + g.h}, Shape: st.Shape})
		}
	}
	lanes := newLaneSet()
	for _, g := range lay.order {
		if g != root {
			lanes.frame(&g.box)
		}
	}
	var obstacleNodes []*box
	if careful {
		obstacleNodes = nodes
	}
	routes := make([]routeResult, len(db.Rels))
	for i, rel := range db.Rels {
		a, b := ends[i*2], ends[i*2+1]
		style := userStyle("", rel.LineColor, "")
		startArrow := rel.Type == "birel" || rel.Type == "rel_b"
		endArrow := rel.Type != "rel_b"
		reverse := a != b && pairs[b][a]
		shift := 0.0
		if reverse {
			shift = c4PairShift
		}
		sTrim, eTrim := 0.0, 0.0
		if startArrow {
			sTrim = trim
		}
		if endArrow {
			eTrim = trim
		}
		r := routeRel(a, b, shift, obstacleNodes, lanes, sTrim, eTrim)
		routes[i] = r
		grow(math.Min(r.x0, r.x1), math.Min(r.y0, r.y1), math.Max(r.x0, r.x1), math.Max(r.y0, r.y1))
		if startArrow && careful {
			taken = append(taken, r.sx-svg.Arrow, r.sy-svg.Arrow, r.sx+svg.Arrow, r.sy+svg.Arrow)
		}
		if endArrow && careful {
			taken = append(taken, r.ex-svg.Arrow, r.ey-svg.Arrow, r.ex+svg.Arrow, r.ey+svg.Arrow)
		}
		over, onFill := svg.OverFills(r.d, []float64{r.sx, r.sy, r.ex, r.ey}, fills, style.Line, nil)
		color := "var(--_l)"
		if over != "" {
			color = over
		} else if style.HasStroke {
			color = svg.Esc(style.Stroke)
		}
		if onFill && over == "" {
			sType, eType := "none", "none"
			if startArrow {
				sType = "arrow_point"
			}
			if endArrow {
				eType = "arrow_point"
			}
			casings.WriteString(svg.EdgeCasing(svg.EdgePath{
				D: r.d, Sx: r.sx, Sy: r.sy, Sdx: r.sdx, Sdy: r.sdy, Ex: r.ex, Ey: r.ey, Edx: r.edx, Edy: r.edy,
			}, sType, eType, style.Line, false))
		}
		strokeAttr := ""
		if over != "" {
			strokeAttr = ` stroke="` + over + `"`
		}
		edgesOut.Begin(` class="pele-edge" data-id="` + svg.EscText(rel.From+"-"+rel.To) + `"` + strokeAttr + style.Line)
		edgesOut.Path(r.d, "")
		if startArrow {
			edgesOut.Marker("arrow_point", r.sx, r.sy, r.sdx, r.sdy, color, "")
		}
		if endArrow {
			edgesOut.Marker("arrow_point", r.ex, r.ey, r.edx, r.edy, color, "")
		}
		edgesOut.End()
	}

	for _, g := range lay.order {
		if !careful || g.headW == 0 {
			continue
		}
		top := g.y + c4HeadTop
		bottom := g.y + g.head - c4Lane
		fewest := math.Inf(1)
		for _, x := range [3]float64{c4HeadLeft, (g.w - g.headW) / 2, g.w - c4HeadLeft - g.headW} {
			count := 0.0
			for _, r := range routes {
				if crosses(r.points, g.x+x-4, top, g.x+x+g.headW+4, bottom) {
					count++
				}
			}
			if count < fewest {
				fewest = count
				g.headX = x
			}
			if count == 0 {
				break
			}
		}
		taken = append(taken, g.x+g.headX-4, top, g.x+g.headX+g.headW+4, bottom)
	}

	labelsOut := svg.NewLayer(rc)
	for i, rel := range db.Rels {
		r := routes[i]
		id := rel.From + "-" + rel.To
		style := userStyle("", "", rel.TextColor)
		lblText := rel.Label
		if db.C4Type == "C4Dynamic" {
			lblText = strconv.Itoa(i+1) + ": " + lblText
		}
		label := text.LayoutLabel(lblText, lblText != "", false, measurer, small, r.room, 0, rc)
		technStr := ""
		if rel.Techn != "" {
			technStr = "[" + rel.Techn + "]"
		}
		techn := text.LayoutLabel(technStr, technStr != "", false, measurer, small, r.room, text.StyleItalic, rc)
		lw := math.Max(label.Width, techn.Width) + c4LabelPad
		lh := label.Height + techn.Height
		if lh == 0 {
			continue
		}

		beside := math.Abs(r.nx)*(lw/2) + math.Abs(r.ny)*(lh/2) + 2
		aside := beside
		if r.lean != 0 {
			aside = math.Max(0, math.Min(r.lean, beside-14))
		}
		offX, offY := clampOff(rel.OffsetX, rel.HasOffX), clampOff(rel.OffsetY, rel.HasOffY)
		if tight {
			offX, offY = 0, 0
		}
		dx := r.nx*aside + offX
		dy := r.ny*aside + offY
		at := 0.5
		if careful {
			least := math.Inf(1)
			moved := dx != r.nx*aside || dy != r.ny*aside
			passes := 1
			if moved {
				passes = 2
			}
			for pass := 0; pass < passes && least > 0; pass++ {
				px, py := dx, dy
				if pass != 0 {
					px, py = r.nx*aside, r.ny*aside
				}
				for _, t := range c4Slide {
					cx := r.x0 + (r.x1-r.x0)*t + px
					cy := r.y0 + (r.y1-r.y0)*t + py
					area := covered(cx-lw/2, cy-lh/2, cx+lw/2, cy+lh/2)
					if area < least {
						least = area
						at = t
						dx = px
						dy = py
					}
					if area == 0 {
						break
					}
				}
			}
		}
		cx := r.x0 + (r.x1-r.x0)*at + dx
		top := r.y0 + (r.y1-r.y0)*at + dy - lh/2
		if careful {
			taken = append(taken, cx-lw/2, top, cx+lw/2, top+lh)
		}
		grow(cx-lw/2, top, cx+lw/2, top+lh)
		descrTag := ""
		if rel.Descr != "" {
			descrTag = `<title>` + svg.EscText(rel.Descr) + `</title>`
		}
		labelsOut.Raw(`<g class="pele-edge-label" data-id="` + svg.EscText(id) + `">` +
			descrTag +
			`<rect x="` + svg.Num(cx-lw/2) + `" y="` + svg.Num(top) + `" width="` + svg.Num(lw) + `" height="` + svg.Num(lh) + `" rx="3" fill="var(--_bg)"/>` +
			c4Link(
				svg.LabelSVG(label, cx, top+label.Height/2, style.Text, nil)+
					svg.LabelSVG(techn, cx, top+label.Height+techn.Height/2, ` class="pele-c4-techn" fill="var(--_m)"`+style.Text, nil),
				rel.Link, id, &links, &rc.Options,
			) +
			`</g>`)
	}

	clusters, nodesOut := svg.NewLayer(rc), svg.NewLayer(rc)
	smallStr := strconv.Itoa(int(small))
	smallMinusStr := strconv.Itoa(int(small - 1))
	for _, g := range lay.order {
		if g != root {
			b := g.boundary
			style := userStyle(b.BgColor, b.BorderColor, b.FontColor)
			x := g.x + g.headX
			y := g.y + c4HeadTop
			color := svg.InkFill(style, "") + style.Text
			muted := svg.InkFill(style, "var(--_m)") + style.Text
			txt := common.LeftLabelSVG(g.labels[0], x, y, ` class="pele-cluster-label" font-weight="var(--_hw)"`+color, nil)
			y += g.labels[0].Height
			txt += common.LeftLabelSVG(g.labels[1], x, y, ` class="pele-c4-type" font-size="`+smallStr+`"`+muted, nil)
			y += g.labels[1].Height
			txt += common.LeftLabelSVG(g.labels[2], x, y, ` class="pele-c4-descr" font-size="`+smallStr+`"`+muted, nil)
			kind := "boundary"
			dash := ` stroke-dasharray="6 4"`
			if b.NodeType != "" {
				kind = "node"
				dash = ""
			}
			clusters.Begin(` class="pele-cluster pele-c4-` + kind + `" data-id="` + svg.EscText(b.Alias) + `"`)
			clusters.Rect(g.x, g.y, g.w, g.h, 0, ` fill="none" stroke="var(--_b)"`+dash+svg.ApplyRounded(style.Shape))
			clusters.Raw(c4Link(txt, b.Link, b.Alias, &links, &rc.Options))
			clusters.End()
		}
		for _, n := range g.nodes {
			sh := n.shape
			external := strings.HasPrefix(sh.Kind, "external")
			style := userStyle(sh.BgColor, sh.BorderColor, sh.FontColor)
			stroke := ` stroke="var(--_b)"`
			if external {
				stroke += ` stroke-dasharray="4 3"`
			}
			dx := 0.0
			if n.form == "h-cyl" {
				dx = -queueRx(n.h) / 2
			}
			dy := 0.0
			if n.form == "person" {
				dy = c4Head / 2
			} else if n.form == "cyl" {
				dy = cylRy(n.w) / 2
			}
			color := svg.InkFill(style, "") + style.Text
			muted := svg.InkFill(style, "var(--_m)") + style.Text
			y := dy - n.textH/2
			txt := svg.LabelSVG(n.labels[0], dx, y+n.labels[0].Height/2, ` class="pele-c4-type" font-size="`+smallMinusStr+`"`+muted, nil)
			y += n.labels[0].Height
			txt += svg.LabelSVG(n.labels[1], dx, y+n.labels[1].Height/2, ` class="pele-label" font-weight="var(--_hw)"`+color, nil)
			y += n.labels[1].Height
			txt += svg.LabelSVG(n.labels[2], dx, y+n.labels[2].Height/2, ` class="pele-c4-techn" font-size="`+smallStr+`"`+muted, nil)
			y += n.labels[2].Height + 4
			txt += svg.LabelSVG(n.labels[3], dx, y+n.labels[3].Height/2, ` class="pele-c4-descr" font-size="`+smallStr+`"`+color, nil)
			extClass := ""
			fillVar := "--_s"
			if external {
				extClass = " pele-c4-external"
				fillVar = "--_bg"
			}
			nodesOut.Raw(`<g class="pele-node pele-shape-` + n.form + ` pele-c4-` + sh.Kind + extClass +
				`" data-id="` + svg.EscText(sh.Alias) + `" transform="translate(` + svg.Num(n.x+n.w/2) + `,` + svg.Num(n.y+n.h/2) + `)">` +
				c4Link(
					svg.DrawShape(n.form, n.w, n.h, ` fill="var(`+fillVar+`)"`+stroke+style.Shape, stroke+style.Line)+txt,
					sh.Link, sh.Alias, &links, &rc.Options,
				) +
				`</g>`)
		}
	}

	titleWrap := 4000.0
	if tight {
		titleWrap = common.TitleRoom(rc)
	}
	title := text.LayoutLabel(db.Title, db.HasTitle && db.Title != "", false, measurer, size, titleWrap, text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 12
	}
	inner := math.Max(maxX-minX, title.Width)
	width := int(math.Ceil(inner + 2*pad))
	height := int(math.Ceil(maxY - minY + titleHeight + 2*pad))
	ox := pad - minX + (inner-(maxX-minX))/2
	oy := pad + titleHeight - minY

	body := svg.NewLayer(rc)
	if clusters.Len() > 0 {
		body.Group(` class="pele-clusters"`, clusters)
	}
	body.Raw(svg.CasingsSVG(casings.String()))
	if edgesOut.Len() > 0 {
		body.Group(` class="pele-edges" fill="none" stroke="var(--_l)" stroke-linecap="round"`, edgesOut)
	}
	if nodesOut.Len() > 0 {
		body.Group(` class="pele-nodes"`, nodesOut)
	}
	if labelsOut.Len() > 0 {
		body.Group(` class="pele-edge-labels" font-size="`+smallStr+`"`, labelsOut)
	}

	content := svg.NewLayer(rc)
	content.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	content.Group(` transform="translate(`+svg.Num(ox)+`,`+svg.Num(oy)+`)"`, body)
	return content.Document("c4", width, height, size, rc, svg.Accessible{AccTitle: db.AccTitle, AccDescr: db.AccDescr}, links), lanes.squeezed
}
