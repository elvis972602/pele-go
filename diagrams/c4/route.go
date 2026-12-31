package c4

import (
	"math"

	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/svg"
)

type box struct {
	x, y float64
	w, h float64
	form string
}

type routeResult struct {
	d        string
	sx, sy   float64
	sdx, sdy float64
	ex, ey   float64
	edx, edy float64
	x0, y0   float64
	x1, y1   float64
	nx, ny   float64
	lean     float64
	room     float64
	points   []float64
}

const (
	c4Loop     = 28.0
	c4Lane     = 20.0
	c4LaneStep = 7.0
	c4Corner   = 8.0
	c4Lean     = 30.0
	c4Narrow   = 88.0
	c4Wide     = 160.0
	c4LabelPad = 8.0
	c4Head     = 26.0
	c4Near     = 6.0
	c4FrameNr  = 3.0
	c4PortStep = 12.0
)

func cylRy(w float64) float64   { return math.Min(12, math.Max(6, w/14)) }
func queueRx(h float64) float64 { return math.Min(12, h/4) }

func hitRect(x0, y0, x1, y1, px, py, dx, dy float64) float64 {
	enter, leave := 0.0, 1.0
	if dx == 0 {
		if px < x0 || px > x1 {
			return math.Inf(1)
		}
	} else {
		a := (x0 - px) / dx
		b := (x1 - px) / dx
		enter = math.Max(enter, math.Min(a, b))
		leave = math.Min(leave, math.Max(a, b))
	}
	if dy == 0 {
		if py < y0 || py > y1 {
			return math.Inf(1)
		}
	} else {
		a := (y0 - py) / dy
		b := (y1 - py) / dy
		enter = math.Max(enter, math.Min(a, b))
		leave = math.Min(leave, math.Max(a, b))
	}
	if enter <= leave {
		return enter
	}
	return math.Inf(1)
}

func hitEllipse(cx, cy, rx, ry, px, py, dx, dy float64) float64 {
	ux, uy := dx/rx, dy/ry
	vx, vy := (px-cx)/rx, (py-cy)/ry
	a := ux*ux + uy*uy
	b := 2 * (ux*vx + uy*vy)
	c := vx*vx + vy*vy - 1
	disc := b*b - 4*a*c
	if a == 0 || disc < 0 {
		return math.Inf(1)
	}
	t := (-b - math.Sqrt(disc)) / (2 * a)
	if t >= 0 && t <= 1 {
		return t
	}
	if c <= 0 {
		return 0
	}
	return math.Inf(1)
}

func hitBox(b *box, px, py, qx, qy float64) float64 {
	x, y, w, h := b.x, b.y, b.w, b.h
	dx, dy := qx-px, qy-py
	switch b.form {
	case "person":
		return math.Min(hitRect(x, y+c4Head, x+w, y+h, px, py, dx, dy), hitEllipse(x+w/2, y+14, 13, 13, px, py, dx, dy))
	case "cyl":
		ry := cylRy(w)
		return math.Min(
			hitRect(x, y+ry, x+w, y+h-ry, px, py, dx, dy),
			math.Min(
				hitEllipse(x+w/2, y+ry, w/2, ry, px, py, dx, dy),
				hitEllipse(x+w/2, y+h-ry, w/2, ry, px, py, dx, dy),
			),
		)
	case "h-cyl":
		rx := queueRx(h)
		return math.Min(
			hitRect(x+rx, y, x+w-rx, y+h, px, py, dx, dy),
			math.Min(
				hitEllipse(x+rx, y+h/2, rx, h/2, px, py, dx, dy),
				hitEllipse(x+w-rx, y+h/2, rx, h/2, px, py, dx, dy),
			),
		)
	default:
		return hitRect(x, y, x+w, y+h, px, py, dx, dy)
	}
}

func crosses(points []float64, x0, y0, x1, y1 float64) bool {
	for i := 2; i < len(points); i += 2 {
		px, py := points[i-2], points[i-1]
		if hitRect(x0, y0, x1, y1, px, py, points[i]-px, points[i+1]-py) <= 1 {
			return true
		}
	}
	return false
}

func containsBox(outer, inner *box) bool {
	return outer.x <= inner.x &&
		outer.y <= inner.y &&
		outer.x+outer.w >= inner.x+inner.w &&
		outer.y+outer.h >= inner.y+inner.h
}

func connectBoxes(a, b *box, shift float64) (float64, float64, float64, float64) {
	ax, ay := a.x+a.w/2, a.y+a.h/2
	bx, by := b.x+b.w/2, b.y+b.h/2
	down := containsBox(a, b)
	if down || containsBox(b, a) {
		outer, inner := b, a
		if down {
			outer, inner = a, b
		}
		ix, iy := inner.x+inner.w/2, inner.y+inner.h/2
		left := inner.x - outer.x
		right := outer.x + outer.w - inner.x - inner.w
		top := inner.y - outer.y
		bottom := outer.y + outer.h - inner.y - inner.h
		least := math.Min(math.Min(left, right), math.Min(top, bottom))
		ox := ix
		switch least {
		case left:
			ox = outer.x
		case right:
			ox = outer.x + outer.w
		}
		oy := iy
		if least != left && least != right {
			if least == bottom {
				oy = outer.y + outer.h
			} else {
				oy = outer.y
			}
		}
		t := math.Min(hitBox(inner, ox, oy, ix, iy), 1)
		mx := ox + (ix-ox)*t
		my := oy + (iy-oy)*t
		if down {
			return ox, oy, mx, my
		}
		return mx, my, ox, oy
	}

	px, py, qx, qy := ax, ay, bx, by
	x0, x1 := math.Max(a.x, b.x), math.Min(a.x+a.w, b.x+b.w)
	y0, y1 := math.Max(a.y, b.y), math.Min(a.y+a.h, b.y+b.h)
	if x0 < x1 {
		px = (x0 + x1) / 2
		qx = px
	} else if y0 < y1 {
		py = (y0 + y1) / 2
		qy = py
	}
	l := math.Hypot(qx-px, qy-py)
	if l == 0 {
		l = 1
	}
	nx := (-(qy - py) / l) * shift
	ny := ((qx - px) / l) * shift
	ta := hitBox(a, qx+nx, qy+ny, px+nx, py+ny)
	tb := hitBox(b, px+nx, py+ny, qx+nx, qy+ny)
	if ta <= 1 && tb <= 1 {
		px += nx
		py += ny
		qx += nx
		qy += ny
	} else {
		px, py, qx, qy = ax, ay, bx, by
		ta = math.Min(hitBox(a, qx, qy, px, py), 1)
		tb = math.Min(hitBox(b, px, py, qx, qy), 1)
	}
	return qx + (px-qx)*ta, qy + (py-qy)*ta, px + (qx-px)*tb, py + (qy-py)*tb
}

type laneSet struct {
	upright  []float64
	level    []float64
	frames   [2][]float64
	taken    map[*box][]float64
	squeezed int
}

func newLaneSet() *laneSet {
	return &laneSet{taken: make(map[*box][]float64)}
}

func (ls *laneSet) free(upright bool, at, a0, a1 float64) bool {
	lo, hi := math.Min(a0, a1), math.Max(a0, a1)
	near := func(list []float64, gap float64) bool {
		for i := 0; i < len(list); i += 3 {
			if math.Abs(list[i]-at) < gap && list[i+1] < hi && list[i+2] > lo {
				return true
			}
		}
		return false
	}
	if upright {
		return !near(ls.upright, c4Near) && !near(ls.frames[0], c4FrameNr)
	}
	return !near(ls.level, c4Near) && !near(ls.frames[1], c4FrameNr)
}

func (ls *laneSet) crossings(points []float64) int {
	count := 0
	for i := 2; i < len(points); i += 2 {
		upright := points[i] == points[i-2]
		at := points[i+1]
		lo, hi := math.Min(points[i-2], points[i]), math.Max(points[i-2], points[i])
		list := ls.upright
		if upright {
			at = points[i]
			lo, hi = math.Min(points[i-1], points[i+1]), math.Max(points[i-1], points[i+1])
			list = ls.level
		}
		for j := 0; j < len(list); j += 3 {
			if list[j] > lo && list[j] < hi && list[j+1] < at && list[j+2] > at {
				count++
			}
		}
	}
	return count
}

func (ls *laneSet) frame(b *box) {
	ls.frames[0] = append(ls.frames[0], b.x, b.y, b.y+b.h, b.x+b.w, b.y, b.y+b.h)
	ls.frames[1] = append(ls.frames[1], b.y, b.x, b.x+b.w, b.y+b.h, b.x, b.x+b.w)
}

func (ls *laneSet) take(points []float64) {
	for i := 2; i < len(points); i += 2 {
		if points[i] == points[i-2] {
			ls.upright = append(ls.upright, points[i], math.Min(points[i-1], points[i+1]), math.Max(points[i-1], points[i+1]))
		} else if points[i+1] == points[i-1] {
			ls.level = append(ls.level, points[i+1], math.Min(points[i-2], points[i]), math.Max(points[i-2], points[i]))
		}
	}
}

func (ls *laneSet) ports(b *box, side int, want, lo, hi float64) []float64 {
	used := ls.taken[b]
	var out []float64
	for k := 0; k < 9 && len(out) < 4; k++ {
		sign := -1.0
		if k&1 != 0 {
			sign = 1
		}
		at := want + sign*math.Ceil(float64(k)/2)*c4PortStep
		if at < lo || at > hi {
			continue
		}
		clear := true
		for i := 0; i < len(used); i += 2 {
			if int(used[i]) == side && math.Abs(used[i+1]-at) < c4PortStep {
				clear = false
			}
		}
		if clear {
			out = append(out, at)
		}
	}
	if len(out) == 0 {
		return []float64{want}
	}
	return out
}

func (ls *laneSet) claim(b *box, side int, at float64) {
	ls.taken[b] = append(ls.taken[b], float64(side), at)
}

func routePathD(points []float64, startTrim, endTrim float64) string {
	n := len(points)
	ux := jsmath.Sign(points[2] - points[0])
	uy := jsmath.Sign(points[3] - points[1])
	d := "M" + svg.Num(points[0]+ux*startTrim) + "," + svg.Num(points[1]+uy*startTrim)
	for i := 2; i < n-2; i += 2 {
		x, y := points[i], points[i+1]
		ix := jsmath.Sign(x - points[i-2])
		iy := jsmath.Sign(y - points[i-1])
		ox := jsmath.Sign(points[i+2] - x)
		oy := jsmath.Sign(points[i+3] - y)
		r := math.Min(
			c4Corner,
			math.Min(
				math.Abs(x-points[i-2]+y-points[i-1])/2,
				math.Abs(points[i+2]-x+points[i+3]-y)/2,
			),
		)
		if ix != 0 {
			d += "H" + svg.Num(x-ix*r)
		} else {
			d += "V" + svg.Num(y-iy*r)
		}
		d += "Q" + svg.Num(x) + "," + svg.Num(y) + " " + svg.Num(x+ox*r) + "," + svg.Num(y+oy*r)
	}
	lx := jsmath.Sign(points[n-2] - points[n-4])
	ly := jsmath.Sign(points[n-1] - points[n-3])
	if lx != 0 {
		return d + "H" + svg.Num(points[n-2]-lx*endTrim)
	}
	return d + "V" + svg.Num(points[n-1]-ly*endTrim)
}

func clearOf(points []float64, others []*box, a, b *box) bool {
	for _, other := range others {
		if other != a && other != b && crosses(points, other.x, other.y, other.x+other.w, other.y+other.h) {
			return false
		}
	}
	return true
}

func acrossLanes(lo, hi float64) []float64 {
	var out []float64
	mid := (lo + hi) / 2
	step := math.Max(c4LaneStep, (hi-lo)/4)
	for k := 0; k < 9; k++ {
		sign := -1.0
		if k&1 != 0 {
			sign = 1
		}
		at := mid + sign*math.Ceil(float64(k)/2)*step
		if at >= lo+c4Near && at <= hi-c4Near {
			out = append(out, at)
		}
	}
	return out
}

func bentRoute(points []float64, along int, startTrim, endTrim, nx, ny, lean, room float64) routeResult {
	n := len(points)
	return routeResult{
		d:      routePathD(points, startTrim, endTrim),
		sx:     points[0],
		sy:     points[1],
		sdx:    -jsmath.Sign(points[2] - points[0]),
		sdy:    -jsmath.Sign(points[3] - points[1]),
		ex:     points[n-2],
		ey:     points[n-1],
		edx:    jsmath.Sign(points[n-2] - points[n-4]),
		edy:    jsmath.Sign(points[n-1] - points[n-3]),
		x0:     points[along],
		y0:     points[along+1],
		x1:     points[along+2],
		y1:     points[along+3],
		nx:     nx,
		ny:     ny,
		lean:   lean,
		room:   room,
		points: points,
	}
}

func elbowRoute(a, b *box, others []*box, lanes *laneSet, startTrim, endTrim float64) (routeResult, bool) {
	ax, ay := a.x+a.w/2, a.y+a.h/2
	bx, by := b.x+b.w/2, b.y+b.h/2
	type cand struct {
		points  []float64
		cost    float64
		upright bool
		sides   [2]int
	}
	var best *cand
	consider := func(points []float64, upright bool, sides [2]int) {
		if !clearOf(points, others, a, b) {
			return
		}
		for i := 2; i < len(points); i += 2 {
			up := points[i] == points[i-2]
			at := points[i+1]
			a0, a1 := points[i-2], points[i]
			if up {
				at = points[i]
				a0, a1 = points[i-1], points[i+1]
			}
			if !lanes.free(up, at, a0, a1) {
				return
			}
		}
		cost := float64(lanes.crossings(points)) * 1e6
		for i := 2; i < len(points); i += 2 {
			cost += math.Abs(points[i]-points[i-2]) + math.Abs(points[i+1]-points[i-1])
		}
		if best == nil || cost < best.cost {
			best = &cand{points: points, cost: cost, upright: upright, sides: sides}
		}
	}
	if a.x+a.w <= b.x || b.x+b.w <= a.x {
		right := bx > ax
		down := jsmath.Sign(by - ay)
		sides := [2]int{0, 1}
		lo, hi := b.x+b.w, a.x
		if right {
			sides = [2]int{1, 0}
			lo, hi = a.x+a.w, b.x
		}
		lanesAcross := acrossLanes(lo, hi)
	searchX:
		for _, y0 := range lanes.ports(a, sides[0], ay+(down*a.h)/4, a.y+8, a.y+a.h-8) {
			for _, y1 := range lanes.ports(b, sides[1], by-(down*b.h)/4, b.y+8, b.y+b.h-8) {
				for _, lane := range lanesAcross {
					x0 := lane + (ax-lane)*math.Min(hitBox(a, lane, y0, ax, y0), 1)
					x1 := lane + (bx-lane)*math.Min(hitBox(b, lane, y1, bx, y1), 1)
					before := best
					consider([]float64{x0, y0, lane, y0, lane, y1, x1, y1}, true, sides)
					if best != before {
						break searchX
					}
				}
			}
		}
	}
	if a.y+a.h <= b.y || b.y+b.h <= a.y {
		below := by > ay
		sideways := jsmath.Sign(bx - ax)
		sides := [2]int{2, 3}
		lo, hi := b.y+b.h, a.y
		if below {
			sides = [2]int{3, 2}
			lo, hi = a.y+a.h, b.y
		}
		lanesAcross := acrossLanes(lo, hi)
	searchY:
		for _, x0 := range lanes.ports(a, sides[0], ax+(sideways*a.w)/4, a.x+8, a.x+a.w-8) {
			for _, x1 := range lanes.ports(b, sides[1], bx-(sideways*b.w)/4, b.x+8, b.x+b.w-8) {
				for _, lane := range lanesAcross {
					y0 := lane + (ay-lane)*math.Min(hitBox(a, x0, lane, x0, ay), 1)
					y1 := lane + (by-lane)*math.Min(hitBox(b, x1, lane, x1, by), 1)
					before := best
					consider([]float64{x0, y0, x0, lane, x1, lane, x1, y1}, false, sides)
					if best != before {
						break searchY
					}
				}
			}
		}
	}
	if best == nil {
		return routeResult{}, false
	}
	lanes.take(best.points)
	if best.upright {
		lanes.claim(a, best.sides[0], best.points[1])
		lanes.claim(b, best.sides[1], best.points[7])
		return bentRoute(best.points, 2, startTrim, endTrim, 0, 0, 0, c4Narrow), true
	}
	lanes.claim(a, best.sides[0], best.points[0])
	lanes.claim(b, best.sides[1], best.points[6])
	return bentRoute(best.points, 2, startTrim, endTrim, 0, 0, 0, c4Wide), true
}

func routeRel(a, b *box, shift float64, others []*box, lanes *laneSet, startTrim, endTrim float64) routeResult {
	if a == b {
		spread := math.Min(a.h/2-4, 10)
		l := math.Hypot(c4Loop, spread)
		x := a.x + a.w
		cy := a.y + a.h/2
		ux, uy := c4Loop/l, spread/l
		return routeResult{
			d: "M" + svg.Num(x+ux*startTrim) + "," + svg.Num(cy-spread-uy*startTrim) +
				"C" + svg.Num(x+c4Loop) + "," + svg.Num(cy-spread*2) + " " +
				svg.Num(x+c4Loop) + "," + svg.Num(cy+spread*2) + " " +
				svg.Num(x+ux*endTrim) + "," + svg.Num(cy+spread+uy*endTrim),
			sx: x, sy: cy - spread, sdx: -ux, sdy: uy,
			ex: x, ey: cy + spread, edx: -ux, edy: -uy,
			x0: x + c4Loop + 4, y0: cy, x1: x + c4Loop + 4, y1: cy,
			nx: 1, ny: 0, room: 64,
		}
	}

	sx, sy, ex, ey := connectBoxes(a, b, shift)
	upright := sx == ex
	blocked := false
	if others != nil && !containsBox(a, b) && !containsBox(b, a) {
		for _, other := range others {
			if other != a && other != b && hitRect(other.x, other.y, other.x+other.w, other.y+other.h, sx, sy, ex-sx, ey-sy) <= 1 {
				blocked = true
			}
		}
	}
	if others != nil && blocked && !upright && sy != ey {
		if around, ok := elbowRoute(a, b, others, lanes, startTrim, endTrim); ok {
			return around
		}
		lanes.squeezed++
	}
	if others != nil && blocked && (upright || sy == ey) {
		laneOn := func(forward bool) float64 {
			lane := math.Inf(1)
			if forward {
				lane = math.Inf(-1)
			}
			widen := func(bx *box) {
				edge := bx.y
				span := bx.h
				if upright {
					edge = bx.x
					span = bx.w
				}
				if forward {
					lane = math.Max(lane, edge+span)
				} else {
					lane = math.Min(lane, edge)
				}
			}
			widen(a)
			widen(b)
			for _, other := range others {
				if other != a && other != b && hitRect(other.x, other.y, other.x+other.w, other.y+other.h, sx, sy, ex-sx, ey-sy) <= 1 {
					widen(other)
				}
			}
			return lane
		}
		lo, hi := math.Min(a.x, b.x), math.Max(a.x+a.w, b.x+b.w)
		if upright {
			lo, hi = math.Min(a.y, b.y), math.Max(a.y+a.h, b.y+b.h)
		}
		outside := func(forward bool, lane float64) bool {
			for _, other := range others {
				if other == a || other == b {
					continue
				}
				var near bool
				var start, end float64
				if upright {
					near = other.y < hi && other.y+other.h > lo
					start = other.x
					end = start + other.w
				} else {
					near = other.x < hi && other.x+other.w > lo
					start = other.y
					end = start + other.h
				}
				if near && ((forward && end > lane) || (!forward && start < lane)) {
					return false
				}
			}
			return true
		}
		ax, ay := a.x+a.w/2, a.y+a.h/2
		bx, by := b.x+b.w/2, b.y+b.h/2
		towards := jsmath.Sign(bx - ax)
		if upright {
			towards = jsmath.Sign(by - ay)
		}
		type detour struct {
			points []float64
			side   int
			p0, p1 float64
			step   int
		}
		along := func(forward bool) detour {
			lane := laneOn(forward)
			sign := -1.0
			if forward {
				sign = 1
			}
			side := 2
			if upright {
				if forward {
					side = 1
				} else {
					side = 0
				}
			} else if forward {
				side = 3
			}
			var p0, p1 float64
			if upright {
				p0 = lanes.ports(a, side, ay+(towards*a.h)/4, a.y+8, a.y+a.h-8)[0]
				p1 = lanes.ports(b, side, by-(towards*b.h)/4, b.y+8, b.y+b.h-8)[0]
			} else {
				p0 = lanes.ports(a, side, ax+(towards*a.w)/4, a.x+8, a.x+a.w-8)[0]
				p1 = lanes.ports(b, side, bx-(towards*b.w)/4, b.x+8, b.x+b.w-8)[0]
			}
			pointsAt := func(at float64) []float64 {
				if upright {
					x0 := at + (ax-at)*math.Min(hitBox(a, at, p0, ax, p0), 1)
					x1 := at + (bx-at)*math.Min(hitBox(b, at, p1, bx, p1), 1)
					return []float64{x0, p0, at, p0, at, p1, x1, p1}
				}
				y0 := at + (ay-at)*math.Min(hitBox(a, p0, at, p0, ay), 1)
				y1 := at + (by-at)*math.Min(hitBox(b, p1, at, p1, by), 1)
				return []float64{p0, y0, p0, at, p1, at, p1, y1}
			}
			pts := pointsAt(lane + sign*c4Lane)
			for k := 0; k <= 4; k++ {
				at := lane + sign*(c4Lane+float64(k)*c4LaneStep)
				tried := pointsAt(at)
				if !clearOf(tried, others, a, b) {
					continue
				}
				pts = tried
				if lanes.free(upright, at, p0, p1) {
					return detour{points: pts, side: side, p0: p0, p1: p1, step: k}
				}
			}
			return detour{points: pts, side: side, p0: p0, p1: p1, step: 5}
		}
		natural := ex < sx
		if upright {
			natural = ey > sy
		}
		out := outside(natural, laneOn(natural))
		back := outside(!natural, laneOn(!natural))
		first := along(natural)
		var other *detour
		if out == back {
			d := along(!natural)
			other = &d
		}
		cost := func(w detour) int { return lanes.crossings(w.points)*8 + w.step }
		forward := natural
		if back && !out {
			forward = !natural
		} else if other != nil && cost(*other) < cost(first) {
			forward = !natural
		}
		chosen := first
		if forward != natural {
			if other != nil {
				chosen = *other
			} else {
				chosen = along(!natural)
			}
		}
		sign := -1.0
		if forward {
			sign = 1
		}
		if chosen.step > 4 {
			lanes.squeezed++
		}
		lanes.take(chosen.points)
		lanes.claim(a, chosen.side, chosen.p0)
		lanes.claim(b, chosen.side, chosen.p1)
		if upright {
			return bentRoute(chosen.points, 2, startTrim, endTrim, sign, 0, c4Lean, c4Narrow)
		}
		return bentRoute(chosen.points, 2, startTrim, endTrim, 0, 0, 0, c4Wide)
	}

	l := math.Hypot(ex-sx, ey-sy)
	if l == 0 {
		l = 1
	}
	dx, dy := (ex-sx)/l, (ey-sy)/l
	if upright || sy == ey {
		lanes.take([]float64{sx, sy, ex, ey})
	}
	nx, ny := 0.0, 0.0
	if shift != 0 {
		nx, ny = -dy, dx
	}
	room := c4Wide
	if math.Abs(dx) > math.Abs(dy) {
		room = c4Narrow
	}
	return routeResult{
		d:      "M" + svg.Num(sx+dx*startTrim) + "," + svg.Num(sy+dy*startTrim) + "L" + svg.Num(ex-dx*endTrim) + "," + svg.Num(ey-dy*endTrim),
		sx:     sx,
		sy:     sy,
		sdx:    -dx,
		sdy:    -dy,
		ex:     ex,
		ey:     ey,
		edx:    dx,
		edy:    dy,
		x0:     sx,
		y0:     sy,
		x1:     ex,
		y1:     ey,
		nx:     nx,
		ny:     ny,
		room:   room,
		points: []float64{sx, sy, ex, ey},
	}
}
