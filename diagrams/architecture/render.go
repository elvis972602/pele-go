package architecture

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const (
	archStub     = 12.0
	archCorner   = 6.0
	archLabelGap = 4.0
	archDot      = 3.0
)

var (
	archDX = [4]float64{-1, 1, 0, 0}
	archDY = [4]float64{0, 0, -1, 1}
)

func archSetting(config core.Config, key string, fallback, minVal, maxVal float64) float64 {
	section := types.ConfigRecord(config, "architecture")
	if v, ok := types.ConfigNumber(section, key); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
		return math.Min(maxVal, math.Max(minVal, v))
	}
	return fallback
}

func archRank(values []int32) map[int32]int {
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	out := make(map[int32]int, len(values))
	for _, v := range values {
		if _, ok := out[v]; !ok {
			out[v] = len(out)
		}
	}
	return out
}

func iconSlot(name string, x, y, side float64, icons core.IconResolver) string {
	var inner string
	if icons != nil {
		inner = icons(name)
	} else {
		inner = builtinIcon(name)
	}
	return `<svg class="pele-icon" data-icon="` + svg.EscText(name) + `" x="` + svg.Num(x) + `" y="` + svg.Num(y) +
		`" width="` + svg.Num(side) + `" height="` + svg.Num(side) +
		`" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` +
		inner + `</svg>`
}

func fitLabel(label text.Label, maxWidth float64, maxLines int, measurer core.TextMeasurer) text.Label {
	cut := len(label.Lines) > maxLines
	if !cut && label.Width <= maxWidth {
		return label
	}
	dots := measurer.Width("…", label.Size, 0)
	limit := len(label.Lines)
	if maxLines < limit {
		limit = maxLines
	}
	lines := make([][]text.Span, 0, limit)
	widths := make([]float64, 0, limit)
	var widest float64
	for i := 0; i < limit; i++ {
		line := make([]text.Span, len(label.Lines[i]))
		copy(line, label.Lines[i])
		width := label.Widths[i]
		if width > maxWidth || (cut && i == maxLines-1) {
			for {
				if len(line) == 0 {
					line = append(line, text.Span{Text: "…", Style: 0, Width: dots})
					width = dots
					break
				}
				span := &line[len(line)-1]
				rest := width - span.Width
				if !span.HasIcon && rest+dots < maxWidth {
					u16 := utf16.Encode([]rune(span.Text))
					lo, hi := 0, len(u16)
					for lo < hi {
						mid := (lo + hi + 1) >> 1
						prefix := string(utf16.Decode(u16[:mid]))
						if rest+measurer.Width(prefix, label.Size, span.Style)+dots <= maxWidth {
							lo = mid
						} else {
							hi = mid - 1
						}
					}
					if lo > 0 && u16[lo-1] >= 0xd800 && u16[lo-1] <= 0xdbff {
						lo--
					}
					trimmed := jsstr.TrimEnd(string(utf16.Decode(u16[:lo]))) + "…"
					span.Text = trimmed
					span.Width = measurer.Width(trimmed, label.Size, span.Style)
					width = rest + span.Width
					break
				}
				line = line[:len(line)-1]
				width = rest
			}
		}
		lines = append(lines, line)
		widths = append(widths, width)
		if width > widest {
			widest = width
		}
	}
	label.Lines = lines
	label.Widths = widths
	label.Width = widest
	label.Height = float64(len(lines)) * label.LineHeight
	return label
}

type archPort struct {
	x, y           float64
	dx, dy         float64
	x0, y0, x1, y1 float64
	gap            float64
	wire           bool
}

func routeArch(s, e archPort) []float64 {
	sx, sy, sdx, sdy := s.x, s.y, s.dx, s.dy
	ex, ey, edx, edy := e.x, e.y, e.dx, e.dy
	s1x, s1y := sx+sdx*archStub, sy+sdy*archStub
	e1x, e1y := ex+edx*archStub, ey+edy*archStub
	if sdx*edx+sdy*edy == 0 {
		cx, cy := sx, ey
		if sdx != 0 {
			cx, cy = ex, sy
		}
		if (cx-sx)*sdx+(cy-sy)*sdy > 0 && (cx-ex)*edx+(cy-ey)*edy > 0 {
			return []float64{sx, sy, cx, cy, ex, ey}
		}
		if sdx != 0 {
			return []float64{sx, sy, s1x, s1y, s1x, e1y, e1x, e1y, ex, ey}
		}
		return []float64{sx, sy, s1x, s1y, e1x, s1y, e1x, e1y, ex, ey}
	}
	sideways := sdx != 0
	offset := ex - sx
	if sideways {
		offset = ey - sy
	}
	if sdx == -edx && sdy == -edy {
		ahead := (ex-sx)*sdx + (ey-sy)*sdy
		if ahead > 0 {
			if math.Abs(offset) < 0.5 {
				return []float64{sx, sy, ex, ey}
			}
			if sideways {
				lo, hi := e.x1, s.x0
				if sdx > 0 {
					lo, hi = s.x1, e.x0
				}
				mx := (sx + ex) / 2
				if lo < hi {
					mx = (lo + hi) / 2
				}
				return []float64{sx, sy, mx, sy, mx, ey, ex, ey}
			}
			lo, hi := e.y1, s.y0
			if sdy > 0 {
				lo, hi = s.y1, e.y0
			}
			my := (sy + ey) / 2
			if lo < hi {
				my = (lo + hi) / 2
			}
			return []float64{sx, sy, sx, my, ex, my, ex, ey}
		}
	} else if math.Abs(offset) >= 1 {
		if sideways {
			x := math.Min(sx, ex) - archStub
			if sdx > 0 {
				x = math.Max(sx, ex) + archStub
			}
			return []float64{sx, sy, x, sy, x, ey, ex, ey}
		}
		y := math.Min(sy, ey) - archStub
		if sdy > 0 {
			y = math.Max(sy, ey) + archStub
		}
		return []float64{sx, sy, sx, y, ex, y, ex, ey}
	}
	if sideways {
		var lane float64
		switch {
		case s.y1+archStub <= e.y0:
			lane = (s.y1 + e.y0) / 2
		case e.y1+archStub <= s.y0:
			lane = (e.y1 + s.y0) / 2
		default:
			lane = math.Max(s.y1, e.y1) + archStub
		}
		return []float64{sx, sy, s1x, sy, s1x, lane, e1x, lane, e1x, ey, ex, ey}
	}
	var lane float64
	switch {
	case s.x1+archStub <= e.x0:
		lane = (s.x1 + e.x0) / 2
	case e.x1+archStub <= s.x0:
		lane = (e.x1 + s.x0) / 2
	default:
		lane = math.Max(s.x1, e.x1) + archStub
	}
	return []float64{sx, sy, sx, s1y, lane, s1y, lane, e1y, ex, e1y, ex, ey}
}

func simplifyArch(p []float64) []float64 {
	out := []float64{p[0], p[1]}
	for i := 2; i < len(p); i += 2 {
		x, y := p[i], p[i+1]
		n := len(out)
		sameX := math.Abs(x-out[n-2]) < 0.01
		sameY := math.Abs(y-out[n-1]) < 0.01
		if sameX && sameY {
			continue
		}
		if n >= 4 && ((sameX && math.Abs(out[n-4]-out[n-2]) < 0.01) || (sameY && math.Abs(out[n-3]-out[n-1]) < 0.01)) {
			out[n-2] = x
			out[n-1] = y
		} else {
			out = append(out, x, y)
		}
	}
	return out
}

func pathDataArch(p []float64, startTrim, endTrim float64) string {
	n := len(p) / 2
	xs := make([]float64, n)
	ys := make([]float64, n)
	for i := 0; i < n; i++ {
		xs[i] = p[i*2]
		ys[i] = p[i*2+1]
	}
	trim := func(at, toward int, amount float64) {
		l := math.Hypot(xs[toward]-xs[at], ys[toward]-ys[at])
		t := math.Min(amount, math.Max(0, l-1))
		if l > 0 && t > 0 {
			xs[at] += ((xs[toward] - xs[at]) / l) * t
			ys[at] += ((ys[toward] - ys[at]) / l) * t
		}
	}
	trim(0, 1, startTrim)
	trim(n-1, n-2, endTrim)
	var d strings.Builder
	d.WriteString("M" + svg.Num(xs[0]) + "," + svg.Num(ys[0]))
	for i := 1; i < n-1; i++ {
		before := math.Hypot(xs[i]-xs[i-1], ys[i]-ys[i-1])
		after := math.Hypot(xs[i+1]-xs[i], ys[i+1]-ys[i])
		r := math.Min(archCorner, math.Min(before/2, after/2))
		if r < 0.5 {
			d.WriteString("L" + svg.Num(xs[i]) + "," + svg.Num(ys[i]))
			continue
		}
		inX := xs[i] - ((xs[i]-xs[i-1])/before)*r
		inY := ys[i] - ((ys[i]-ys[i-1])/before)*r
		outX := xs[i] + ((xs[i+1]-xs[i])/after)*r
		outY := ys[i] + ((ys[i+1]-ys[i])/after)*r
		d.WriteString("L" + svg.Num(inX) + "," + svg.Num(inY) + "Q" + svg.Num(xs[i]) + "," + svg.Num(ys[i]) + " " + svg.Num(outX) + "," + svg.Num(outY))
	}
	d.WriteString("L" + svg.Num(xs[n-1]) + "," + svg.Num(ys[n-1]))
	return d.String()
}

// renderArchitecture renders a Model to SVG.
func renderArchitecture(db *Model, config core.Config, rc *types.RenderContext) core.Rendered {
	return common.Tighten(rc, func(tight bool) core.Rendered {
		return drawArchitecture(db, config, rc, tight)
	})
}

func drawArchitecture(db *Model, config core.Config, rc *types.RenderContext, tight bool) core.Rendered {
	iconSize := archSetting(config, "iconSize", 48, 8, 512)
	defaultFont := rc.Options.EffectiveFontSize()
	size := archSetting(config, "fontSize", defaultFont, 4, 128)
	groupPad := archSetting(config, "padding", 20, 0, 256)
	if tight && groupPad > 12 {
		groupPad = 12
	}
	small := jsmath.Round(size * 0.875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	icons := rc.Options.Icons
	half := iconSize / 2

	nodeEntries := db.Nodes.Entries()
	nodes := make([]*ArchNode, len(nodeEntries))
	for i, e := range nodeEntries {
		nodes[i] = e.Value
	}
	groupEntries := db.Groups.Entries()
	groups := make([]*ArchGroup, len(groupEntries))
	for i, e := range groupEntries {
		groups[i] = e.Value
	}
	N := len(nodes)
	G := len(groups)
	grid := placeOnGrid(nodes, groups, db.Edges, db.LayoutHints)
	index := make(map[string]int, N)
	for i, node := range nodes {
		index[node.ID] = i
	}

	labels := make([]text.Label, N)
	boxW := make([]float64, N)
	boxH := make([]float64, N)
	wrap := math.Max(iconSize*2.25, 96)
	if tight {
		wrap = math.Max(iconSize, 64)
	}
	for i, node := range nodes {
		raw := ""
		hasRaw := false
		if node.Type == "service" && node.Title != "" {
			raw = node.Title
			hasRaw = true
		}
		label := text.LayoutLabel(raw, hasRaw, true, measurer, size, wrap, 0, rc)
		labels[i] = label
		boxW[i] = math.Max(iconSize, 2*math.Ceil(label.Width/2))
		h := iconSize
		if label.Height > 0 {
			h += archLabelGap + label.Height
		}
		boxH[i] = h
	}

	colValues := make([]int32, 0, N+G)
	rowValues := make([]int32, 0, N+G)
	for i := 0; i < N; i++ {
		colValues = append(colValues, grid.Col[i])
		rowValues = append(rowValues, grid.Row[i])
	}
	for g := 0; g < G; g++ {
		if !grid.GroupEmpty[g] {
			continue
		}
		colValues = append(colValues, grid.GroupCol[g])
		rowValues = append(rowValues, grid.GroupRow[g])
	}
	colOf := archRank(colValues)
	rowOf := archRank(rowValues)
	C := len(colOf)
	R := len(rowOf)
	colW := make([]float64, C)
	rowH := make([]float64, R)
	gap := math.Max(40, jsmath.Round(iconSize*0.75))
	if tight {
		gap = math.Max(24, 2*archStub)
	}
	gapX := make([]float64, C)
	gapY := make([]float64, R)
	for i := range gapX {
		gapX[i] = gap
	}
	for i := range gapY {
		gapY[i] = gap
	}
	nodeCol := make([]int, N)
	nodeRow := make([]int, N)
	for i := 0; i < N; i++ {
		c := colOf[grid.Col[i]]
		r := rowOf[grid.Row[i]]
		nodeCol[i] = c
		nodeRow[i] = r
		if boxW[i] > colW[c] {
			colW[c] = boxW[i]
		}
		if boxH[i] > rowH[r] {
			rowH[r] = boxH[i]
		}
	}
	for g := 0; g < G; g++ {
		if !grid.GroupEmpty[g] {
			continue
		}
		c := colOf[grid.GroupCol[g]]
		r := rowOf[grid.GroupRow[g]]
		if iconSize > colW[c] {
			colW[c] = iconSize
		}
		if half > rowH[r] {
			rowH[r] = half
		}
	}

	E := len(db.Edges)
	edgeLabels := make([]text.Label, E)
	ends := make([]int, E*2)
	for k, edge := range db.Edges {
		a, oka := index[edge.LhsID]
		if !oka {
			a = -1
		}
		b, okb := index[edge.RhsID]
		if !okb {
			b = -1
		}
		ends[k*2] = a
		ends[k*2+1] = b
		label := text.LayoutLabel(edge.Title, edge.Title != "", true, measurer, small, 160, 0, rc)
		edgeLabels[k] = label
		if label.Width == 0 || a < 0 || b < 0 {
			continue
		}
		if nodeCol[a] != nodeCol[b] {
			c := min(nodeCol[a], nodeCol[b])
			need := math.Ceil(label.Width) + 28
			if need > gapX[c] {
				gapX[c] = need
			}
		} else {
			needW := 2*math.Ceil(label.Width/2) + 8
			if needW > colW[nodeCol[a]] {
				colW[nodeCol[a]] = needW
			}
			if nodeRow[a] != nodeRow[b] {
				r := min(nodeRow[a], nodeRow[b])
				needH := math.Ceil(label.Height) + 24
				if needH > gapY[r] {
					gapY[r] = needH
				}
			}
		}
	}

	groupLabels := make([]text.Label, G)
	c0 := make([]int, G)
	c1 := make([]int, G)
	r0 := make([]int, G)
	r1 := make([]int, G)
	insL := make([]float64, G)
	insR := make([]float64, G)
	insT := make([]float64, G)
	insB := make([]float64, G)
	headW := make([]float64, G)
	headH := make([]float64, G)
	colL := make([]float64, C)
	colR := make([]float64, C)
	rowT := make([]float64, R)
	rowB := make([]float64, R)
	badge := jsmath.Round(size * 1.25)
	for g, group := range groups {
		c0[g] = colOf[grid.GroupCol[g]]
		c1[g] = colOf[grid.GroupCol[g]+grid.GroupCols[g]-1]
		r0[g] = rowOf[grid.GroupRow[g]]
		r1[g] = rowOf[grid.GroupRow[g]+grid.GroupRows[g]-1]
		gWrap := 320.0
		if tight {
			gWrap = math.Max(80, common.TitleRoom(rc)/2)
		}
		label := text.LayoutLabel(group.Title, group.Title != "", true, measurer, size, gWrap, 0, rc)
		groupLabels[g] = label
		iconW := 0.0
		if group.Icon != "" {
			iconW = badge
		}
		extra := 0.0
		if label.Width > 0 && iconW > 0 {
			extra = 6
		}
		headW[g] = label.Width + iconW + extra
		headH[g] = math.Max(label.Height, iconW)
	}
	for g := G - 1; g >= 0; g-- {
		left := groupPad + insL[g]
		right := groupPad + insR[g]
		topBase := groupPad
		if headH[g] > 0 {
			topBase = math.Max(groupPad, headH[g]+12)
		}
		top := topBase + insT[g]
		bottom := groupPad + insB[g]
		if headW[g] > 0 {
			inner := left + right
			for c := c0[g]; c <= c1[g]; c++ {
				inner += colW[c]
				if c < c1[g] {
					inner += colR[c] + gapX[c] + colL[c+1]
				}
			}
			if headW[g]+20 > inner {
				right += math.Ceil(headW[g] + 20 - inner)
			}
		}
		insL[g] = left
		insR[g] = right
		insT[g] = top
		insB[g] = bottom
		colL[c0[g]] = math.Max(colL[c0[g]], left)
		colR[c1[g]] = math.Max(colR[c1[g]], right)
		rowT[r0[g]] = math.Max(rowT[r0[g]], top)
		rowB[r1[g]] = math.Max(rowB[r1[g]], bottom)
		p := grid.GroupParent[g]
		if p < 0 {
			continue
		}
		if c0[p] == c0[g] {
			insL[p] = math.Max(insL[p], left)
		}
		if c1[p] == c1[g] {
			insR[p] = math.Max(insR[p], right)
		}
		if r0[p] == r0[g] {
			insT[p] = math.Max(insT[p], top)
		}
		if r1[p] == r1[g] {
			insB[p] = math.Max(insB[p], bottom)
		}
	}

	X := make([]float64, C)
	Y := make([]float64, R)
	var innerW float64
	for c := 0; c < C; c++ {
		X[c] = innerW + colL[c]
		innerW = X[c] + colW[c] + colR[c]
		if c < C-1 {
			innerW += gapX[c]
		}
	}
	var innerH float64
	for r := 0; r < R; r++ {
		Y[r] = innerH + rowT[r]
		innerH = Y[r] + rowH[r] + rowB[r]
		if r < R-1 {
			innerH += gapY[r]
		}
	}
	minX, minY := 0.0, 0.0
	maxX, maxY := innerW, innerH

	gLeft := func(g int) float64 { return X[c0[g]] - insL[g] }
	gRight := func(g int) float64 { return X[c1[g]] + colW[c1[g]] + insR[g] }
	gTop := func(g int) float64 { return Y[r0[g]] - insT[g] }
	gBottom := func(g int) float64 { return Y[r1[g]] + rowH[r1[g]] + insB[g] }
	centerX := func(i int) float64 { return X[nodeCol[i]] + colW[nodeCol[i]]/2 }

	makePort := func(i, side int, viaGroup bool) archPort {
		dx, dy := archDX[side], archDY[side]
		cx := centerX(i)
		y := Y[nodeRow[i]]
		p := archPort{
			x: cx, y: y + half, dx: dx, dy: dy,
			x0: cx - boxW[i]/2, y0: y, x1: cx + boxW[i]/2, y1: y + boxH[i],
		}
		if nodes[i].Type == "junction" {
			p.x0, p.x1 = cx, cx
			p.y0, p.y1 = y, y
			p.gap = archDot
		} else if dx != 0 {
			p.x = cx + dx*half
		} else if dy < 0 {
			p.y = y
		} else {
			p.y = y + boxH[i]
			if labels[i].Height > 0 {
				p.y += 2
			}
		}
		g := int32(-1)
		if viaGroup {
			g = grid.NodeParent[i]
		}
		if g >= 0 {
			p.x0 = gLeft(int(g))
			p.x1 = gRight(int(g))
			p.y0 = gTop(int(g))
			p.y1 = gBottom(int(g))
			p.gap = 0
			p.wire = nodes[i].Type == "junction"
			if dx != 0 {
				if dx < 0 {
					p.x = p.x0
				} else {
					p.x = p.x1
				}
			} else if dy < 0 {
				p.y = p.y0
			} else {
				p.y = p.y1
			}
		}
		return p
	}

	edgesOut, labelsOut := svg.NewLayer(rc), svg.NewLayer(rc)
	var runs []float64
	trimLength := svg.MarkerTrim("arrow_point")
	for k, edge := range db.Edges {
		a, b := ends[k*2], ends[k*2+1]
		if a < 0 || b < 0 {
			continue
		}
		s := makePort(a, sideIndex(edge.LhsDir), edge.LhsGroup)
		e := makePort(b, sideIndex(edge.RhsDir), edge.RhsGroup)
		if s.x == e.x && s.y == e.y && s.dx == e.dx {
			s.x -= 8 * math.Abs(s.dy)
			s.y -= 8 * math.Abs(s.dx)
			e.x += 8 * math.Abs(s.dy)
			e.y += 8 * math.Abs(s.dx)
		}
		routed := routeArch(s, e)
		if s.wire {
			routed = append([]float64{centerX(a), Y[nodeRow[a]] + half}, routed...)
		}
		if e.wire {
			routed = append(routed, centerX(b), Y[nodeRow[b]]+half)
		}
		points := simplifyArch(routed)
		if len(points) < 4 {
			continue
		}
		id := svg.EscText(edge.LhsID + "-" + edge.RhsID)
		sTrim, eTrim := 0.0, 0.0
		if edge.LhsInto && !s.wire {
			sTrim = trimLength + s.gap
		}
		if edge.RhsInto && !e.wire {
			eTrim = trimLength + e.gap
		}
		edgesOut.Begin(` class="pele-edge" data-id="` + id + `"`)
		edgesOut.Path(pathDataArch(points, sTrim, eTrim), "")
		if edge.LhsInto {
			edgesOut.Marker("arrow_point", s.x+s.dx*s.gap, s.y+s.dy*s.gap, -s.dx, -s.dy, "var(--_l)", "")
		}
		if edge.RhsInto {
			edgesOut.Marker("arrow_point", e.x+e.dx*e.gap, e.y+e.dy*e.gap, -e.dx, -e.dy, "var(--_l)", "")
		}
		edgesOut.End()

		best, bestLength := -1, -1.0
		flat, flatLength := -1, -1.0
		label := edgeLabels[k]
		for i := 0; i < len(points); i += 2 {
			minX = math.Min(minX, points[i]-4)
			maxX = math.Max(maxX, points[i]+4)
			minY = math.Min(minY, points[i+1]-4)
			maxY = math.Max(maxY, points[i+1]+4)
		}
		for i := 0; i+3 < len(points); i += 2 {
			horizontal := math.Abs(points[i+1]-points[i+3]) < 0.01
			length := math.Abs(points[i]-points[i+2]) + math.Abs(points[i+1]-points[i+3])
			if !horizontal {
				runs = append(runs, points[i], math.Min(points[i+1], points[i+3]), math.Max(points[i+1], points[i+3]))
			}
			if length > bestLength {
				best = i
				bestLength = length
			}
			if horizontal && length > flatLength {
				flat = i
				flatLength = length
			}
		}
		if label.Width > 0 {
			at := best
			if flatLength >= label.Width+8 {
				at = flat
			}
			lx := (points[at] + points[at+2]) / 2
			ly := (points[at+1] + points[at+3]) / 2
			w := label.Width + 8
			upright := math.Abs(points[at]-points[at+2]) < 0.01
			for _, p := range [2]archPort{s, e} {
				if lx+w/2 <= p.x0 || lx-w/2 >= p.x1 || ly+label.Height/2 <= p.y0 || ly-label.Height/2 >= p.y1 {
					continue
				}
				if upright {
					if lx >= (p.x0+p.x1)/2 {
						lx = p.x1 + w/2 + 4
					} else {
						lx = p.x0 - w/2 - 4
					}
				} else {
					if ly >= (p.y0+p.y1)/2 {
						ly = p.y1 + label.Height/2 + 4
					} else {
						ly = p.y0 - label.Height/2 - 4
					}
				}
			}
			minX = math.Min(minX, lx-w/2)
			maxX = math.Max(maxX, lx+w/2)
			minY = math.Min(minY, ly-label.Height/2)
			maxY = math.Max(maxY, ly+label.Height/2)
			labelsOut.EdgeLabel(edge.LhsID+"-"+edge.RhsID, label, lx, ly, "", icons)
		}
	}

	clusters := svg.NewLayer(rc)
	for g, group := range groups {
		x := gLeft(g)
		y := gTop(g)
		w := gRight(g) - x
		label := groupLabels[g]
		var head strings.Builder
		if headW[g] > 0 {
			band := y + headH[g] + 12
			var crossings []float64
			for i := 0; i < len(runs); i += 3 {
				if runs[i+1] < band && runs[i+2] > y && runs[i] > x && runs[i] < x+w {
					crossings = append(crossings, runs[i])
				}
			}
			sort.Float64s(crossings)
			crossings = append(crossings, x+w-4)
			start := x + 10
			for _, crossing := range crossings {
				if crossing-6-start >= headW[g] {
					break
				}
				if crossing+6 > start {
					start = crossing + 6
				}
			}
			if start+headW[g] > x+w-4 {
				start = x + 10
			}
			cy := y + 6 + headH[g]/2
			textX := start
			if group.Icon != "" {
				head.WriteString(iconSlot(group.Icon, start, cy-badge/2, badge, icons))
				textX += badge + 6
			}
			head.WriteString(svg.LabelSVG(label, textX+label.Width/2, cy, ` class="pele-cluster-label" fill="var(--_m)"`, icons))
		}
		clusters.Begin(` class="pele-cluster" data-id="` + svg.EscText(group.ID) + `"`)
		clusters.Rect(x, y, w, gBottom(g)-y, 0, ` fill="var(--_a)" fill-opacity="0.5" stroke="var(--_b)"`+svg.Rounded)
		clusters.Raw(head.String())
		clusters.End()
	}

	nodesOut := svg.NewLayer(rc)
	glyph := iconSize * 0.5
	textSize := math.Max(6, jsmath.Round(size*0.75))
	for i, node := range nodes {
		at := `data-id="` + svg.EscText(node.ID) + `" transform="translate(` + svg.Num(centerX(i)) + `,` + svg.Num(Y[nodeRow[i]]) + `)"`
		if node.Type == "junction" {
			nodesOut.Begin(` class="pele-node pele-junction" ` + at)
			nodesOut.Element("circle", ` cy="`+svg.Num(half)+`" r="`+svg.Num(archDot)+`" fill="var(--_l)"`)
			nodesOut.End()
			continue
		}
		inner := ""
		if node.Icon != "" {
			inner = iconSlot(node.Icon, -glyph/2, (iconSize-glyph)/2, glyph, icons)
		} else if node.IconText != "" {
			txt := text.LayoutLabel(node.IconText, true, false, measurer, textSize, iconSize-8, 0, rc)
			lh := txt.LineHeight
			if lh == 0 {
				lh = 1
			}
			lines := int(math.Max(1, math.Floor((iconSize-4)/lh)))
			inner = svg.LabelSVG(fitLabel(txt, iconSize-8, lines, measurer), 0, half, ` class="pele-icon-text" font-size="`+svg.Num(textSize)+`"`, icons)
		}
		nodesOut.Begin(` class="pele-node pele-service" ` + at)
		nodesOut.Element("rect", ` x="`+svg.Num(-half)+`" width="`+svg.Num(iconSize)+`" height="`+svg.Num(iconSize)+`" fill="var(--_s)" stroke="var(--_b)"`+svg.Rounded)
		nodesOut.Raw(inner)
		nodesOut.Label(labels[i], 0, iconSize+archLabelGap+labels[i].Height/2, ` class="pele-label"`, icons)
		nodesOut.End()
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
	width := int(math.Ceil(math.Max(maxX-minX, title.Width) + 2*pad))
	height := int(math.Ceil(maxY - minY + titleHeight + 2*pad))
	ox := jsmath.Round((float64(width)-(maxX-minX))/2 - minX)
	oy := jsmath.Round(pad + titleHeight - minY)

	body := svg.NewLayer(rc)
	if clusters.Len() > 0 {
		body.Group(` class="pele-clusters"`, clusters)
	}
	if edgesOut.Len() > 0 {
		body.Group(` class="pele-edges" fill="none" stroke="var(--_l)" stroke-linecap="round" stroke-linejoin="round"`, edgesOut)
	}
	if labelsOut.Len() > 0 {
		body.Group(` class="pele-edge-labels" font-size="`+strconv.Itoa(int(small))+`"`, labelsOut)
	}
	if nodesOut.Len() > 0 {
		body.Group(` class="pele-nodes"`, nodesOut)
	}

	content := svg.NewLayer(rc)
	content.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, icons)
	if body.Len() > 0 {
		content.Group(` transform="translate(`+svg.Num(ox)+`,`+svg.Num(oy)+`)"`, body)
	}
	return content.Document("architecture", width, height, size, rc, svg.Accessible{AccTitle: db.AccTitle, AccDescr: db.AccDescr}, nil)
}
