package block

import (
	"math"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const (
	blkGap            = 12.0
	blkWrap           = 200.0
	blkCorner         = 8.0
	blkShapeAttrs     = ` fill="var(--_s)" stroke="var(--_b)"`
	blkLineAttrs      = ` stroke="var(--_b)"`
	blkObstacleBudget = 2_000_000
	blkLabelGap       = 4.0
)

var (
	blkDefaultClass = []string{"default"}
	blkShapes       = map[string]string{
		"square":              "rect",
		"round":               "rounded",
		"circle":              "circle",
		"doublecircle":        "dbl-circ",
		"diamond":             "diam",
		"hexagon":             "hex",
		"stadium":             "stadium",
		"subroutine":          "fr-rect",
		"cylinder":            "cyl",
		"rect_left_inv_arrow": "odd",
		"lean_right":          "lean-r",
		"lean_left":           "lean-l",
		"trapezoid":           "trap-b",
		"inv_trapezoid":       "trap-t",
	}
	blkFixed = map[string]bool{
		"circle":   true,
		"dbl-circ": true,
		"diam":     true,
	}
	blkWide = map[string]bool{
		"stadium": true,
		"hex":     true,
		"odd":     true,
		"lean-r":  true,
		"lean-l":  true,
		"trap-b":  true,
		"trap-t":  true,
	}
	blkSpots = [5]float64{0.5, 0.3, 0.7, 0.15, 0.85}
)

const (
	kindLeaf = iota
	kindArrow
	kindComposite
	kindSpace
)

type view struct {
	cell
	block  *Block
	kind   int
	index  int
	shape  string
	label  text.Label
	style  svg.ResolvedStyle
	mask   int
	dx, dy float64
	bw, bh float64
}

type boxRect struct {
	x, y   float64
	bw, bh float64
}

type routeInfo struct {
	edge   *Block
	points []float64
	loop   int
	label  text.Label
	lx, ly float64
}

func isRound(v *view) bool {
	return v.kind == kindLeaf && (v.shape == "circle" || v.shape == "dbl-circ")
}

func edgeY(v *view, x, sign float64) float64 {
	hw, hh := v.bw/2, v.bh/2
	dx := math.Abs(x - v.x)
	reach := hh
	if isRound(v) {
		reach = math.Sqrt(math.Max(hw*hw-dx*dx, 0))
	} else if v.kind == kindLeaf && v.shape == "diam" {
		reach = hh * math.Max(1-dx/hw, 0)
	} else if v.kind == kindLeaf {
		side := 0
		if sign > 0 {
			side = 2
		}
		reach = hh - svg.ShapeInset(v.shape, v.bw, v.bh, side, 0)
	} else if v.kind == kindArrow && arrowAxis(v.mask) == "x" {
		reach = hh - arrowOverhang
	}
	return v.y + sign*reach
}

func edgeX(v *view, y, sign float64) float64 {
	hw, hh := v.bw/2, v.bh/2
	dy := math.Abs(y - v.y)
	reach := hw
	if isRound(v) {
		reach = math.Sqrt(math.Max(hh*hh-dy*dy, 0))
	} else if v.kind == kindLeaf && v.shape == "diam" {
		reach = hw * math.Max(1-dy/hh, 0)
	} else if v.kind == kindLeaf {
		side := 3
		if sign > 0 {
			side = 1
		}
		reach = hw - svg.ShapeInset(v.shape, v.bw, v.bh, side, 0)
	} else if v.kind == kindArrow && arrowAxis(v.mask) == "y" {
		reach = hw - arrowOverhang
	}
	return v.x + sign*reach
}

func borderPt(v *view, tx, ty float64) (float64, float64) {
	dx, dy := tx-v.x, ty-v.y
	hw, hh := v.bw/2, v.bh/2
	var k float64
	if isRound(v) {
		d := math.Hypot(dx, dy)
		if d == 0 {
			d = 1
		}
		k = hw / d
	} else if v.kind == kindLeaf && v.shape == "diam" {
		d := math.Abs(dx)/hw + math.Abs(dy)/hh
		if d == 0 {
			d = 1
		}
		k = 1 / d
	} else {
		kx := math.Inf(1)
		if dx != 0 {
			kx = hw / math.Abs(dx)
		}
		ky := math.Inf(1)
		if dy != 0 {
			ky = hh / math.Abs(dy)
		}
		k = math.Min(kx, ky)
	}
	if math.IsInf(k, 1) {
		k = 0
	}
	return v.x + dx*k, v.y + dy*k
}

func crossesBox(x1, y1, x2, y2 float64, v *view) bool {
	l := v.x - v.bw/2 + 1
	r := v.x + v.bw/2 - 1
	t := v.y - v.bh/2 + 1
	b := v.y + v.bh/2 - 1
	if (x1 < l && x2 < l) || (x1 > r && x2 > r) || (y1 < t && y2 < t) || (y1 > b && y2 > b) {
		return false
	}
	if x1 == x2 || y1 == y2 {
		return true
	}
	dx, dy := x2-x1, y2-y1
	side := func(x, y float64) float64 {
		return jsmath.Sign(dx*(y-y1) - dy*(x-x1))
	}
	first := side(l, t)
	return first == 0 || side(r, t) != first || side(r, b) != first || side(l, b) != first
}

func hitCount(points []float64, s, t *view, obstacles []*view) int {
	count := 0
	for _, v := range obstacles {
		if v == s || v == t {
			continue
		}
		for i := 0; i+3 < len(points); i += 2 {
			if crossesBox(points[i], points[i+1], points[i+2], points[i+3], v) {
				count++
				break
			}
		}
	}
	return count
}

func routeEdge(s, t *view, shift float64, obstacles []*view) []float64 {
	sl, sr := s.x-s.bw/2, s.x+s.bw/2
	st, sb := s.y-s.bh/2, s.y+s.bh/2
	tl, tr := t.x-t.bw/2, t.x+t.bw/2
	tt, tb := t.y-t.bh/2, t.y+t.bh/2
	x1, x2 := math.Max(sl, tl), math.Min(sr, tr)
	y1, y2 := math.Max(st, tt), math.Min(sb, tb)
	overX := x2-x1 > 6
	overY := y2-y1 > 6

	if overX && overY {
		inner, outer := t, s
		if s.bw*s.bh <= t.bw*t.bh {
			inner, outer = s, t
		}
		up := inner.y - inner.bh/2 - (outer.y - outer.bh/2)
		down := outer.y + outer.bh/2 - (inner.y + inner.bh/2)
		left := inner.x - inner.bw/2 - (outer.x - outer.bw/2)
		right := outer.x + outer.bw/2 - (inner.x + inner.bw/2)
		least := math.Min(math.Min(up, down), math.Min(left, right))
		var pts []float64
		switch least {
		case down:
			pts = []float64{inner.x, edgeY(inner, inner.x, 1), inner.x, outer.y + outer.bh/2}
		case up:
			pts = []float64{inner.x, edgeY(inner, inner.x, -1), inner.x, outer.y - outer.bh/2}
		case right:
			pts = []float64{edgeX(inner, inner.y, 1), inner.y, outer.x + outer.bw/2, inner.y}
		default:
			pts = []float64{edgeX(inner, inner.y, -1), inner.y, outer.x - outer.bw/2, inner.y}
		}
		if inner == s {
			return pts
		}
		return []float64{pts[2], pts[3], pts[0], pts[1]}
	}
	if overX {
		margin := math.Min(6, (x2-x1)/2)
		x := math.Min(math.Max((x1+x2)/2+shift, x1+margin), x2-margin)
		down := -1.0
		if t.y > s.y {
			down = 1
		}
		return []float64{x, edgeY(s, x, down), x, edgeY(t, x, -down)}
	}
	if overY {
		margin := math.Min(6, (y2-y1)/2)
		y := math.Min(math.Max((y1+y2)/2+shift, y1+margin), y2-margin)
		right := -1.0
		if t.x > s.x {
			right = 1
		}
		return []float64{edgeX(s, y, right), y, edgeX(t, y, -right), y}
	}

	right := -1.0
	if t.x > s.x {
		right = 1
	}
	down := -1.0
	if t.y > s.y {
		down = 1
	}
	across := []float64{edgeX(s, s.y, right), s.y, t.x, s.y, t.x, edgeY(t, t.x, -down)}
	along := []float64{s.x, edgeY(s, s.x, down), s.x, t.y, edgeX(t, t.y, -right), t.y}
	wide := math.Abs(t.x-s.x) >= math.Abs(t.y-s.y)
	best, other := along, across
	if wide {
		best, other = across, along
	}
	if obstacles == nil {
		return best
	}
	least := hitCount(best, s, t, obstacles)
	if least == 0 {
		return best
	}
	if c := hitCount(other, s, t, obstacles); c < least {
		best = other
		least = c
	}
	if least == 0 {
		return best
	}
	sx, sy := borderPt(s, t.x, t.y)
	tx, ty := borderPt(t, s.x, s.y)
	direct := []float64{sx, sy, tx, ty}
	if hitCount(direct, s, t, obstacles) < least {
		return direct
	}
	return best
}

func tracePath(p []float64, startTrim, endTrim float64) svg.EdgePath {
	n := len(p)
	sx, sy := p[0], p[1]
	ex, ey := p[n-2], p[n-1]
	ax, ay := p[2]-sx, p[3]-sy
	first := math.Hypot(ax, ay)
	denom := first
	if denom == 0 {
		denom = 1
	}
	ax /= denom
	ay /= denom
	bx, by := ex-p[n-4], ey-p[n-3]
	last := math.Hypot(bx, by)
	denom = last
	if denom == 0 {
		denom = 1
	}
	bx /= denom
	by /= denom
	if n == 4 && startTrim+endTrim > first {
		scale := first / (startTrim + endTrim)
		startTrim *= scale
		endTrim *= scale
	}
	startTrim = math.Min(startTrim, first)
	endTrim = math.Min(endTrim, last)
	d := "M" + svg.Num(sx+ax*startTrim) + "," + svg.Num(sy+ay*startTrim)
	if n == 6 {
		r := math.Max(0, math.Min(blkCorner, math.Min(first-startTrim, last-endTrim)))
		d += "L" + svg.Num(p[2]-ax*r) + "," + svg.Num(p[3]-ay*r) +
			"Q" + svg.Num(p[2]) + "," + svg.Num(p[3]) + " " +
			svg.Num(p[2]+bx*r) + "," + svg.Num(p[3]+by*r)
	}
	d += "L" + svg.Num(ex-bx*endTrim) + "," + svg.Num(ey-by*endTrim)
	return svg.EdgePath{D: d, Sx: sx, Sy: sy, Sdx: -ax, Sdy: -ay, Ex: ex, Ey: ey, Edx: bx, Edy: by}
}

func loopArc(v *view, k int) (px, py, r, a1, a2 float64) {
	hw, hh := v.bw/2, v.bh/2
	r = math.Max(1, math.Min(float64(10+5*(k-1)), math.Min(hw, hh)))
	if isRound(v) {
		px = v.x + hw*math.Sqrt2/2
		py = v.y - hw*math.Sqrt2/2
		half := 2 * math.Asin(math.Min(1, r/(2*hw)))
		angle := func(at float64) float64 {
			return math.Atan2(v.y-hw*math.Sin(at)-py, v.x+hw*math.Cos(at)-px)
		}
		return px, py, r, angle(math.Pi/4 + half), angle(math.Pi/4 - half)
	}
	if v.kind == kindLeaf && v.shape == "diam" {
		slope := math.Atan2(hh, hw)
		return v.x + hw/2, v.y - hh/2, r, slope + math.Pi, slope
	}
	return v.x + hw, v.y - hh, r, math.Pi, math.Pi / 2
}

func loopPath(v *view, k int, startTrim, endTrim float64) svg.EdgePath {
	px, py, r, a1, a2 := loopArc(v, k)
	from := a1 + startTrim/r
	to := a2 - endTrim/r
	sweep := math.Mod(to-from, 2*math.Pi)
	if sweep <= 0 {
		sweep += 2 * math.Pi
	}
	x1, y1 := px+r*math.Cos(from), py+r*math.Sin(from)
	x2, y2 := px+r*math.Cos(to), py+r*math.Sin(to)
	sx, sy := px+r*math.Cos(a1), py+r*math.Sin(a1)
	ex, ey := px+r*math.Cos(a2), py+r*math.Sin(a2)
	sl := math.Hypot(sx-x1, sy-y1)
	el := math.Hypot(ex-x2, ey-y2)
	large := "0"
	if sweep > math.Pi {
		large = "1"
	}
	sdx, sdy := math.Sin(a1), -math.Cos(a1)
	if sl > 0 {
		sdx, sdy = (sx-x1)/sl, (sy-y1)/sl
	}
	edx, edy := -math.Sin(a2), math.Cos(a2)
	if el > 0 {
		edx, edy = (ex-x2)/el, (ey-y2)/el
	}
	return svg.EdgePath{
		D:   "M" + svg.Num(x1) + "," + svg.Num(y1) + "A" + svg.Num(r) + "," + svg.Num(r) + " 0 " + large + " 1 " + svg.Num(x2) + "," + svg.Num(y2),
		Sx:  sx,
		Sy:  sy,
		Sdx: sdx,
		Sdy: sdy,
		Ex:  ex,
		Ey:  ey,
		Edx: edx,
		Edy: edy,
	}
}

func covers(x, y, w, h float64, s, t *view, obstacles []boxRect) bool {
	if obstacles == nil {
		return false
	}
	for _, v := range obstacles {
		if v.x == s.x && v.y == s.y && v.bw == s.bw && v.bh == s.bh {
			continue
		}
		if v.x == t.x && v.y == t.y && v.bw == t.bw && v.bh == t.bh {
			continue
		}
		if math.Abs(x-v.x) < (w+v.bw)/2 && math.Abs(y-v.y) < (h+v.bh)/2 {
			return true
		}
	}
	return false
}

func coversViews(x, y, w, h float64, s, t *view, obstacles []*view) bool {
	if obstacles == nil {
		return false
	}
	for _, v := range obstacles {
		if v != s && v != t && math.Abs(x-v.x) < (w+v.bw)/2 && math.Abs(y-v.y) < (h+v.bh)/2 {
			return true
		}
	}
	return false
}

func labelSpot(p []float64, at int, w, h float64, s, t *view, obstacles []*view) float64 {
	if obstacles == nil {
		return 0.5
	}
	for _, spot := range blkSpots {
		x := p[at] + (p[at+2]-p[at])*spot
		y := p[at+1] + (p[at+3]-p[at+1])*spot
		if !coversViews(x, y, w, h, s, t, obstacles) {
			return spot
		}
	}
	return 0.5
}

func stackLabels(stack []int, routes []routeInfo, legs [][]float64, s, t *view, obstacles []boxRect) float64 {
	vertical := legs[stack[0]][0] == legs[stack[0]][2]
	lo := math.Inf(-1)
	hi := math.Inf(1)
	need := -blkLabelGap
	crowded := false
	for a := 0; a < len(stack); a++ {
		leg := legs[stack[a]]
		if vertical {
			if leg[0] != leg[2] {
				return 0
			}
			lo = math.Max(lo, math.Min(leg[1], leg[3]))
			hi = math.Min(hi, math.Max(leg[1], leg[3]))
		} else {
			if leg[1] != leg[3] {
				return 0
			}
			lo = math.Max(lo, math.Min(leg[0], leg[2]))
			hi = math.Min(hi, math.Max(leg[0], leg[2]))
		}
		p := routes[stack[a]]
		if vertical {
			need += p.label.Height + blkLabelGap
		} else {
			need += p.label.Width + 8 + blkLabelGap
		}
		for b := 0; b < a; b++ {
			q := routes[stack[b]]
			if math.Abs(p.lx-q.lx) < (p.label.Width+q.label.Width)/2+8 && math.Abs(p.ly-q.ly) < (p.label.Height+q.label.Height)/2 {
				crowded = true
			}
		}
	}
	if !crowded {
		return 0
	}
	if need > hi-lo-2*svg.Arrow {
		return need - (hi - lo - 2*svg.Arrow)
	}
	along := make([]float64, len(stack))
	next := (lo + hi - need) / 2
	for k, i := range stack {
		r := routes[i]
		sz := r.label.Width + 8
		if vertical {
			sz = r.label.Height
		}
		at := next + sz/2
		cx, cy := at, r.ly
		if vertical {
			cx, cy = r.lx, at
		}
		if covers(cx, cy, r.label.Width+8, r.label.Height, s, t, obstacles) {
			return 0
		}
		along[k] = at
		next += sz + blkLabelGap
	}
	for k, i := range stack {
		if vertical {
			routes[i].ly = along[k]
		} else {
			routes[i].lx = along[k]
		}
	}
	return 0
}

func widen(parents []*view, s, t *view, vertical bool, short float64, base map[*[]float64][]float64) bool {
	chain := make(map[*view]bool)
	for v := s; v != nil; v = parents[v.index] {
		chain[v] = true
	}
	var tb *view
	box := t
	for box != nil && !chain[box] {
		tb = box
		box = parents[box.index]
	}
	if box == nil || tb == nil || box == s {
		return false
	}
	sb := s
	for parents[sb.index] != box {
		sb = parents[sb.index]
	}
	var at int
	var gaps *[]float64
	if vertical {
		if sb.row == tb.row {
			return false
		}
		at = max(sb.row, tb.row) - 1
		gaps = &box.rowGaps
	} else {
		l, r := sb, tb
		if tb.col < sb.col {
			l, r = tb, sb
		}
		if r.col < l.col+l.span {
			return false
		}
		at = r.col - 1
		gaps = &box.colGaps
	}
	b, ok := base[gaps]
	if !ok {
		b = append([]float64(nil), (*gaps)...)
		base[gaps] = b
	}
	for len(*gaps) <= at {
		*gaps = append(*gaps, 0)
	}
	baseVal := 0.0
	if at < len(b) {
		baseVal = b[at]
	}
	if baseVal+short > (*gaps)[at] {
		(*gaps)[at] = baseVal + short
	}
	return true
}

// renderBlock renders a Model to SVG.
func renderBlock(db *Model, config core.Config, rc *types.RenderContext) core.Rendered {
	return common.Tighten(rc, func(tight bool) core.Rendered {
		return drawBlock(db, config, rc, tight)
	})
}

func drawBlock(db *Model, config core.Config, rc *types.RenderContext, tight bool) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	edgeSize := jsmath.Round(size * 0.875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	icons := rc.Options.Icons
	sec := types.ConfigRecord(config, "block")
	gap := blkGap
	if v, ok := types.ConfigNumber(sec, "padding"); ok && v >= 0 {
		gap = math.Min(v, 200)
	}
	if tight && gap > 6 {
		gap = 6
	}
	wrap := blkWrap
	if tight {
		wrap = 80
	}

	styleOf := func(b *Block) svg.ResolvedStyle {
		var decls []string
		add := func(styles []string) {
			for _, st := range styles {
				decls = append(decls, strings.Split(st, ";")...)
			}
		}
		classes := blkDefaultClass
		if len(b.Classes) > 0 {
			classes = b.Classes
		}
		for _, name := range classes {
			if def, ok := db.Classes.Get(name); ok {
				add(def.Styles)
			}
		}
		if len(b.Styles) > 0 {
			add(b.Styles)
		}
		return svg.ResolveStyle(decls)
	}

	makeView := func(b *Block, index int) *view {
		typ := b.Type
		var style svg.ResolvedStyle
		if typ != "space" {
			style = styleOf(b)
		}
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
		kind := kindLeaf
		shape := ""
		var label text.Label
		var nw, nh, head, dx, dy float64
		mask := 0
		switch typ {
		case "space":
			kind = kindSpace
			label = text.LayoutLabel("", false, false, measurer, fontSize, wrap, 0, rc)
		case "composite":
			kind = kindComposite
			tw := 4000.0
			if tight {
				tw = common.TitleRoom(rc)
			}
			label = text.LayoutLabel(b.Label, b.Label != "", false, measurer, fontSize, tw, textStyle, rc)
			if label.Height > 0 {
				head = label.Height + 4
			}
			nw = label.Width + 2*gap
			nh = head + 2*gap
		case "block_arrow":
			kind = kindArrow
			label = text.LayoutLabel(b.Label, b.Label != "", false, measurer, fontSize, wrap, textStyle, rc)
			blank := true
			for _, line := range label.Lines {
				for _, part := range line {
					if part.HasIcon || jsstr.Trim(part.Text) != "" {
						blank = false
					}
				}
			}
			mask = arrowMask(b.Directions)
			var s arrowSizeInfo
			if blank {
				s = computeArrowSize(mask, 0, 0)
			} else {
				s = computeArrowSize(mask, label.Width, label.Height)
			}
			nw, nh, dx, dy = s.w, s.h, s.dx, s.dy
		default:
			if mapped, ok := blkShapes[typ]; ok {
				shape = mapped
			} else {
				shape = "rect"
			}
			label = text.LayoutLabel(b.Label, b.Label != "", false, measurer, fontSize, wrap, textStyle, rc)
			s := svg.ComputeShapeSize(shape, label.Width, label.Height)
			nw = s.W
			nh = s.H
			if shape == "cyl" && label.Height+40 > nh {
				nh = label.Height + 40
			}
			dy = s.Dy
		}
		cols := -1
		if kind == kindComposite && b.HasColumns {
			cols = b.Columns
		}
		span := 1
		if kind != kindSpace && b.HasWidthInCols {
			span = b.WidthInColumns
		}
		return &view{
			cell: cell{
				columns: cols,
				span:    span,
				space:   kind == kindSpace,
				head:    head,
				nw:      nw,
				nh:      nh,
			},
			block: b,
			kind:  kind,
			index: index,
			shape: shape,
			label: label,
			style: style,
			mask:  mask,
			dx:    dx,
			dy:    dy,
		}
	}

	root := makeView(db.Root, 0)
	root.nw = 0
	root.nh = 0
	order := []*view{root}
	parents := []*view{nil}
	byID := make(map[string]*view)
	for i := 0; i < len(order); i++ {
		parent := order[i]
		if parent.kind != kindComposite {
			continue
		}
		for _, child := range parent.block.Children {
			v := makeView(child, len(order))
			parent.children = append(parent.children, v)
			parents = append(parents, parent)
			order = append(order, v)
			if v.kind != kindSpace {
				byID[child.ID] = v
			}
		}
	}

	var obstacles []*view
	var titles []boxRect
	widths := make([]float64, len(order))
	for _, v := range order {
		widths[v.index] = v.nw
	}
	place := func() (float64, float64) {
		for _, v := range order {
			v.nw = widths[v.index]
		}
		cw, ch := layoutCells(root, gap)
		obstacles = obstacles[:0]
		titles = titles[:0]
		for _, v := range order {
			if v.kind == kindLeaf && blkFixed[v.shape] {
				v.bw, v.bh = v.nw, v.nh
			} else if v.kind == kindArrow {
				if v.span > 1 {
					v.bw = v.w
				} else {
					v.bw = v.nw
				}
				v.bh = v.nh
			} else {
				v.bw = v.w
				if v.kind == kindLeaf && blkWide[v.shape] {
					v.bh = v.nh
				} else {
					v.bh = v.h
				}
			}
			if v.kind == kindLeaf && v.shape == "cyl" {
				v.dy = math.Min(12, math.Max(6, v.bw/14)) / 2
			}
			if v.kind == kindLeaf || v.kind == kindArrow {
				obstacles = append(obstacles, v)
			} else if v.head > 0 {
				titles = append(titles, boxRect{x: v.x, y: v.y - v.h/2 + (v.head+gap)/2 + 2, bw: v.label.Width, bh: v.label.Height})
			}
		}
		return cw, ch
	}
	contentW, contentH := place()

	pairs := make(map[int]int)
	labelled := make(map[int]bool)
	var ends [][2]*view
	var drawn []*Block
	for _, edge := range db.Edges {
		s, oks := byID[edge.Start]
		t, okt := byID[edge.End]
		if !oks || !okt {
			continue
		}
		key := min(s.index, t.index)*len(order) + max(s.index, t.index)
		pairs[key]++
		if edge.Label != "" {
			labelled[key] = true
		}
		ends = append(ends, [2]*view{s, t})
		drawn = append(drawn, edge)
	}
	var check []*view
	if len(drawn)*len(obstacles) <= blkObstacleBudget {
		check = obstacles
	}
	var routes []routeInfo
	stacks := make(map[int][]int)
	var stackKeys []int
	legs := make([][]float64, len(drawn))
	runRoute := func() {
		seen := make(map[int]int)
		routes = routes[:0]
		clear(stacks)
		stackKeys = stackKeys[:0]
		for i, edge := range drawn {
			s, t := ends[i][0], ends[i][1]
			key := min(s.index, t.index)*len(order) + max(s.index, t.index)
			total := pairs[key]
			if total == 0 {
				total = 1
			}
			k := seen[key]
			seen[key] = k + 1
			label := text.LayoutLabel(edge.Label, edge.Label != "", false, measurer, edgeSize, blkWrap, 0, rc)
			var pts []float64
			var lx, ly float64
			loop := 0
			if s == t {
				px, py, r, _, _ := loopArc(s, k+1)
				lx = px + r + 6 + label.Width/2
				ly = py - r/2
				loop = k + 1
			} else {
				step := 14.0
				if labelled[key] {
					step = jsmath.Round(edgeSize*1.5) + 2
				}
				pts = routeEdge(s, t, (float64(k)-float64(total-1)/2)*step, check)
				n := len(pts)
				firstLeg := math.Abs(pts[2]-pts[0]) + math.Abs(pts[3]-pts[1])
				lastLeg := math.Abs(pts[n-2]-pts[n-4]) + math.Abs(pts[n-1]-pts[n-3])
				at := 0
				if n == 6 && lastLeg > firstLeg {
					at = 2
				}
				spot := 0.5
				if label.Width > 0 {
					spot = labelSpot(pts, at, label.Width+8, label.Height, s, t, check)
				}
				lx = pts[at] + (pts[at+2]-pts[at])*spot
				ly = pts[at+1] + (pts[at+3]-pts[at+1])*spot
				if label.Width > 0 && total > 1 {
					legs[i] = append([]float64(nil), pts[at:at+4]...)
					if _, exists := stacks[key]; !exists {
						stackKeys = append(stackKeys, key)
					}
					stacks[key] = append(stacks[key], i)
				}
			}
			routes = append(routes, routeInfo{edge: edge, points: pts, loop: loop, label: label, lx: lx, ly: ly})
		}
	}

	settle := func(grow bool) bool {
		runRoute()
		var blocked []boxRect
		if check != nil {
			blocked = make([]boxRect, 0, len(check)+len(titles))
			for _, v := range check {
				blocked = append(blocked, boxRect{x: v.x, y: v.y, bw: v.bw, bh: v.bh})
			}
			blocked = append(blocked, titles...)
		}
		base := make(map[*[]float64][]float64)
		grown := false
		for _, key := range stackKeys {
			stack := stacks[key]
			if len(stack) < 2 {
				continue
			}
			s, t := ends[stack[0]][0], ends[stack[0]][1]
			short := stackLabels(stack, routes, legs, s, t, blocked)
			vertical := legs[stack[0]][0] == legs[stack[0]][2]
			if grow && short > 0 && (vertical || !tight) && widen(parents, s, t, vertical, math.Ceil(short), base) {
				grown = true
			}
		}
		return grown
	}

	overlap := func() float64 {
		var area float64
		for i := 0; i < len(routes); i++ {
			p := routes[i]
			for j := i + 1; j < len(routes); j++ {
				q := routes[j]
				pw := (p.label.Width + 8) / 2
				qw := (q.label.Width + 8) / 2
				w := math.Min(p.lx+pw, q.lx+qw) - math.Max(p.lx-pw, q.lx-qw)
				h := math.Min(p.ly+p.label.Height/2, q.ly+q.label.Height/2) - math.Max(p.ly-p.label.Height/2, q.ly-q.label.Height/2)
				if p.label.Width > 0 && q.label.Width > 0 && w > 0 && h > 0 {
					area += w * h
				}
			}
		}
		return area
	}

	var minX, minY, maxX, maxY float64
	growBound := func(x, y, w, h float64) {
		if x-w/2 < minX {
			minX = x - w/2
		}
		if x+w/2 > maxX {
			maxX = x + w/2
		}
		if y-h/2 < minY {
			minY = y - h/2
		}
		if y+h/2 > maxY {
			maxY = y + h/2
		}
	}
	bound := func() float64 {
		minX, minY = 0, 0
		maxX, maxY = contentW, contentH
		for i, r := range routes {
			if r.loop > 0 {
				px, py, rad, _, _ := loopArc(ends[i][0], r.loop)
				growBound(px, py, 2*rad+2, 2*rad+2)
			}
			if r.label.Width > 0 {
				growBound(r.lx, r.ly, r.label.Width+8, r.label.Height)
			}
		}
		return maxX - minX
	}

	if settle(len(drawn)*len(drawn) <= blkObstacleBudget) {
		before := overlap()
		narrow := bound()
		grown := true
		for round := 0; round < 3 && grown; round++ {
			contentW, contentH = place()
			grown = settle(round < 2)
		}
		wide := bound()
		room := math.Inf(1)
		if rc.Options.MaxWidth > 0 {
			room = rc.Options.MaxWidth
		}
		if overlap() > before-1 || (wide > narrow && math.Ceil(wide+2*pad) > room) {
			for _, v := range order {
				v.rowGaps = nil
				v.colGaps = nil
			}
			contentW, contentH = place()
			settle(false)
		}
	}
	bound()

	titleWrap := 4000.0
	if tight {
		titleWrap = common.TitleRoom(rc)
	}
	title := svg.TitleLabel(db.Title, db.HasTitle && db.Title != "", measurer, size, titleWrap, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 12
	}
	inner := math.Max(maxX-minX, title.Width)
	ox := pad - minX + (inner-(maxX-minX))/2
	oy := pad + titleHeight - minY
	for _, v := range order {
		v.x += ox
		v.y += oy
	}
	width := int(math.Ceil(inner + 2*pad))
	height := int(math.Ceil(maxY - minY + titleHeight + 2*pad))

	clusters, nodes := svg.NewLayer(rc), svg.NewLayer(rc)
	var fills []svg.Fill
	for i := 1; i < len(order); i++ {
		v := order[i]
		if v.kind == kindSpace {
			continue
		}
		classes := svg.ClassNames(strings.Join(v.block.Classes, " "))
		id := svg.EscText(v.block.ID)
		if v.kind == kindComposite {
			top := v.y - v.h/2
			if svg.Paints(v.style.Shape) {
				fills = append(fills, svg.Fill{Box: [4]float64{v.x - v.w/2, top, v.x + v.w/2, top + v.h}, Shape: v.style.Shape})
			}
			fo := ` fill-opacity="0.5"`
			if svg.SetsFill(v.style.Shape) {
				fo = ""
			}
			clusters.Begin(` class="pele-cluster` + classes + `" data-id="` + id + `"`)
			clusters.Rect(v.x-v.w/2, top, v.w, v.h, 0, ` fill="var(--_a)"`+fo+` stroke="var(--_b)"`+svg.ApplyRounded(v.style.Shape))
			clusters.Label(v.label, v.x, top+(v.head+gap)/2+2, ` class="pele-cluster-label"`+svg.InkFill(v.style, "var(--_m)")+v.style.Text, icons)
			clusters.End()
			continue
		}
		isArrow := v.kind == kindArrow
		label := v.label
		if v.span > 1 && v.label.Width > 0 && len(v.label.Lines) > 1 && v.bw > v.nw && (isArrow || !blkFixed[v.shape]) {
			textStyle := 0
			if v.style.Bold {
				textStyle |= text.StyleBold
			}
			if v.style.Italic {
				textStyle |= text.StyleItalic
			}
			room := v.label.Width + (v.bw - v.nw)
			label = text.LayoutLabel(v.block.Label, v.block.Label != "", false, measurer, v.label.Size, room, textStyle, rc)
		}
		shapeClass := v.shape
		if isArrow {
			shapeClass = "block-arrow"
		}
		var drawnShape string
		if isArrow {
			drawnShape = drawArrow(v.mask, v.bw, v.bh, blkShapeAttrs+v.style.Shape)
		} else {
			drawnShape = svg.DrawShape(v.shape, v.bw, v.bh, blkShapeAttrs+v.style.Shape, blkLineAttrs+v.style.Line)
		}
		ink := ""
		if isArrow || svg.ShapeFilled(v.shape) {
			ink = svg.InkFill(v.style, "")
		}
		nodes.Begin(` class="pele-node pele-shape-` + shapeClass + classes + `" data-id="` + id + `" transform="translate(` + svg.Num(v.x) + `,` + svg.Num(v.y) + `)"`)
		nodes.Raw(drawnShape)
		nodes.Label(label, v.dx, v.dy, ` class="pele-label"`+ink+v.style.Text, icons)
		nodes.End()
	}

	var casings strings.Builder
	edges, labels := svg.NewLayer(rc), svg.NewLayer(rc)
	for i, r := range routes {
		startType := r.edge.ArrowTypeStart
		endType := r.edge.ArrowTypeEnd
		var path svg.EdgePath
		if r.loop > 0 {
			path = loopPath(ends[i][0], r.loop, svg.MarkerTrim(startType), svg.MarkerTrim(endType))
		} else {
			pts := make([]float64, len(r.points))
			for k := 0; k < len(r.points); k += 2 {
				pts[k] = r.points[k] + ox
				pts[k+1] = r.points[k+1] + oy
			}
			path = tracePath(pts, svg.MarkerTrim(startType), svg.MarkerTrim(endType))
		}
		over, onFill := svg.OverFills(path.D, []float64{path.Sx, path.Sy, path.Ex, path.Ey}, fills, "", nil)
		if onFill && over == "" {
			casings.WriteString(svg.EdgeCasing(path, startType, endType, "", r.edge.Thickness == "thick"))
		}
		id := svg.EscText(r.edge.ID)
		strokeAttr := ""
		ink := over
		if ink != "" {
			strokeAttr = ` stroke="` + ink + `"`
		} else {
			ink = "var(--_l)"
		}
		thickAttr := ""
		if r.edge.Thickness == "thick" {
			thickAttr = ` stroke-width="2.5"`
		}
		dashAttr := ""
		if r.edge.Pattern == "dotted" {
			dashAttr = ` stroke-dasharray="3 4"`
		}
		edges.Begin(` class="pele-edge" data-id="` + id + `"` + strokeAttr)
		edges.RoutedPath(path, thickAttr+dashAttr)
		edges.Marker(startType, path.Sx, path.Sy, path.Sdx, path.Sdy, ink, "")
		edges.Marker(endType, path.Ex, path.Ey, path.Edx, path.Edy, ink, "")
		edges.End()
		if r.label.Width > 0 {
			labels.EdgeLabel(r.edge.ID, r.label, r.lx+ox, r.ly+oy, "", icons)
		}
	}

	content := svg.NewLayer(rc)
	content.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, icons)
	if clusters.Len() > 0 {
		content.Group(` class="pele-clusters"`, clusters)
	}
	content.Raw(svg.CasingsSVG(casings.String()))
	if edges.Len() > 0 {
		content.Group(` class="pele-edges" fill="none" stroke="var(--_l)" stroke-linecap="round"`, edges)
	}
	content.Group(` class="pele-nodes"`, nodes)
	if labels.Len() > 0 {
		content.Group(` class="pele-edge-labels" font-size="`+strconv.Itoa(int(edgeSize))+`"`, labels)
	}
	return content.Document("block", width, height, size, rc, svg.Accessible{AccTitle: db.AccTitle, AccDescr: db.AccDescr}, nil)
}
