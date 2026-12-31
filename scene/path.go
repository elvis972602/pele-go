package scene

import (
	"math"
	"strconv"
)

// ParsePath parses an SVG path `d` attribute into absolute PathCmds (Move, Line, Quad, Cube, Close).
// Elliptical arcs (A/a) are converted into exact cubic Bézier segments per SVG F.6.5/F.6.6.
func ParsePath(d string) []PathCmd {
	var cmds []PathCmd
	n := len(d)
	i := 0
	skipSep := func() {
		for i < n && (d[i] == ' ' || d[i] == '\t' || d[i] == '\n' || d[i] == '\r' || d[i] == ',') {
			i++
		}
	}
	hasNum := func() bool {
		skipSep()
		if i >= n {
			return false
		}
		c := d[i]
		return c == '-' || c == '+' || c == '.' || (c >= '0' && c <= '9')
	}
	readNum := func() (float64, bool) {
		skipSep()
		if i >= n {
			return 0, false
		}
		start := i
		if d[i] == '-' || d[i] == '+' {
			i++
		}
		digits := false
		for i < n && d[i] >= '0' && d[i] <= '9' {
			digits = true
			i++
		}
		if i < n && d[i] == '.' {
			i++
			for i < n && d[i] >= '0' && d[i] <= '9' {
				digits = true
				i++
			}
		}
		if !digits {
			i = start
			return 0, false
		}
		if i < n && (d[i] == 'e' || d[i] == 'E') {
			j := i + 1
			if j < n && (d[j] == '-' || d[j] == '+') {
				j++
			}
			expDigits := false
			for j < n && d[j] >= '0' && d[j] <= '9' {
				expDigits = true
				j++
			}
			if expDigits {
				i = j
			}
		}
		v, err := strconv.ParseFloat(d[start:i], 64)
		if err != nil {
			return 0, false
		}
		return v, true
	}
	readFlag := func() (float64, bool) {
		skipSep()
		if i >= n {
			return 0, false
		}
		if d[i] == '0' {
			i++
			return 0, true
		}
		if d[i] == '1' {
			i++
			return 1, true
		}
		return 0, false
	}

	var curX, curY, startX, startY float64
	var lastCtrlX, lastCtrlY float64
	var prevCmd byte

	for {
		skipSep()
		if i >= n {
			break
		}
		cmd := d[i]
		if (cmd >= 'A' && cmd <= 'Z') || (cmd >= 'a' && cmd <= 'z') {
			i++
		} else {
			break
		}
		switch cmd {
		case 'M', 'm':
			first := true
			for hasNum() {
				x, ok1 := readNum()
				y, ok2 := readNum()
				if !ok1 || !ok2 {
					break
				}
				if cmd == 'm' {
					x += curX
					y += curY
				}
				if first {
					cmds = append(cmds, PathCmd{Op: PathMove, X: x, Y: y})
					startX, startY = x, y
					first = false
				} else {
					cmds = append(cmds, PathCmd{Op: PathLine, X: x, Y: y})
				}
				curX, curY = x, y
				lastCtrlX, lastCtrlY = curX, curY
			}
		case 'L', 'l':
			for hasNum() {
				x, ok1 := readNum()
				y, ok2 := readNum()
				if !ok1 || !ok2 {
					break
				}
				if cmd == 'l' {
					x += curX
					y += curY
				}
				cmds = append(cmds, PathCmd{Op: PathLine, X: x, Y: y})
				curX, curY = x, y
				lastCtrlX, lastCtrlY = curX, curY
			}
		case 'H', 'h':
			for hasNum() {
				x, ok := readNum()
				if !ok {
					break
				}
				if cmd == 'h' {
					x += curX
				}
				cmds = append(cmds, PathCmd{Op: PathLine, X: x, Y: curY})
				curX = x
				lastCtrlX, lastCtrlY = curX, curY
			}
		case 'V', 'v':
			for hasNum() {
				y, ok := readNum()
				if !ok {
					break
				}
				if cmd == 'v' {
					y += curY
				}
				cmds = append(cmds, PathCmd{Op: PathLine, X: curX, Y: y})
				curY = y
				lastCtrlX, lastCtrlY = curX, curY
			}
		case 'C', 'c':
			for hasNum() {
				x1, ok1 := readNum()
				y1, ok2 := readNum()
				x2, ok3 := readNum()
				y2, ok4 := readNum()
				x, ok5 := readNum()
				y, ok6 := readNum()
				if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
					break
				}
				if cmd == 'c' {
					x1 += curX
					y1 += curY
					x2 += curX
					y2 += curY
					x += curX
					y += curY
				}
				cmds = append(cmds, PathCmd{Op: PathCube, X1: x1, Y1: y1, X2: x2, Y2: y2, X: x, Y: y})
				lastCtrlX, lastCtrlY = x2, y2
				curX, curY = x, y
			}
		case 'S', 's':
			for hasNum() {
				x2, ok1 := readNum()
				y2, ok2 := readNum()
				x, ok3 := readNum()
				y, ok4 := readNum()
				if !ok1 || !ok2 || !ok3 || !ok4 {
					break
				}
				x1, y1 := curX, curY
				if prevCmd == 'C' || prevCmd == 'c' || prevCmd == 'S' || prevCmd == 's' {
					x1 = 2*curX - lastCtrlX
					y1 = 2*curY - lastCtrlY
				}
				if cmd == 's' {
					x2 += curX
					y2 += curY
					x += curX
					y += curY
				}
				cmds = append(cmds, PathCmd{Op: PathCube, X1: x1, Y1: y1, X2: x2, Y2: y2, X: x, Y: y})
				lastCtrlX, lastCtrlY = x2, y2
				curX, curY = x, y
				prevCmd = cmd
			}
		case 'Q', 'q':
			for hasNum() {
				x1, ok1 := readNum()
				y1, ok2 := readNum()
				x, ok3 := readNum()
				y, ok4 := readNum()
				if !ok1 || !ok2 || !ok3 || !ok4 {
					break
				}
				if cmd == 'q' {
					x1 += curX
					y1 += curY
					x += curX
					y += curY
				}
				cmds = append(cmds, PathCmd{Op: PathQuad, X1: x1, Y1: y1, X: x, Y: y})
				lastCtrlX, lastCtrlY = x1, y1
				curX, curY = x, y
			}
		case 'T', 't':
			for hasNum() {
				x, ok1 := readNum()
				y, ok2 := readNum()
				if !ok1 || !ok2 {
					break
				}
				x1, y1 := curX, curY
				if prevCmd == 'Q' || prevCmd == 'q' || prevCmd == 'T' || prevCmd == 't' {
					x1 = 2*curX - lastCtrlX
					y1 = 2*curY - lastCtrlY
				}
				if cmd == 't' {
					x += curX
					y += curY
				}
				cmds = append(cmds, PathCmd{Op: PathQuad, X1: x1, Y1: y1, X: x, Y: y})
				lastCtrlX, lastCtrlY = x1, y1
				curX, curY = x, y
				prevCmd = cmd
			}
		case 'A', 'a':
			for hasNum() {
				rx, ok1 := readNum()
				ry, ok2 := readNum()
				rot, ok3 := readNum()
				large, ok4 := readFlag()
				sweep, ok5 := readFlag()
				x, ok6 := readNum()
				y, ok7 := readNum()
				if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 {
					break
				}
				if cmd == 'a' {
					x += curX
					y += curY
				}
				arcToCubics(&cmds, curX, curY, rx, ry, rot, large != 0, sweep != 0, x, y)
				curX, curY = x, y
				lastCtrlX, lastCtrlY = curX, curY
			}
		case 'Z', 'z':
			cmds = append(cmds, PathCmd{Op: PathClose})
			curX, curY = startX, startY
			lastCtrlX, lastCtrlY = curX, curY
		}
		prevCmd = cmd
	}
	return cmds
}

func arcToCubics(out *[]PathCmd, x1, y1, rx, ry, xRotDeg float64, largeArc, sweep bool, x2, y2 float64) {
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 || (x1 == x2 && y1 == y2) {
		*out = append(*out, PathCmd{Op: PathLine, X: x2, Y: y2})
		return
	}
	phi := xRotDeg * math.Pi / 180
	cosPhi, sinPhi := math.Cos(phi), math.Sin(phi)
	dx2 := (x1 - x2) / 2
	dy2 := (y1 - y2) / 2
	x1p := cosPhi*dx2 + sinPhi*dy2
	y1p := -sinPhi*dx2 + cosPhi*dy2

	rx2 := rx * rx
	ry2 := ry * ry
	x1p2 := x1p * x1p
	y1p2 := y1p * y1p

	lambda := x1p2/rx2 + y1p2/ry2
	if lambda > 1 {
		s := math.Sqrt(lambda)
		rx *= s
		ry *= s
		rx2 = rx * rx
		ry2 = ry * ry
	}
	num := math.Max(0, rx2*ry2-rx2*y1p2-ry2*x1p2)
	den := rx2*y1p2 + ry2*x1p2
	coef := 0.0
	if den > 0 {
		coef = math.Sqrt(num / den)
	}
	if largeArc == sweep {
		coef = -coef
	}
	cxp := coef * rx * y1p / ry
	cyp := -coef * ry * x1p / rx

	cx := cosPhi*cxp - sinPhi*cyp + (x1+x2)/2
	cy := sinPhi*cxp + cosPhi*cyp + (y1+y2)/2

	vecAngle := func(ux, uy, vx, vy float64) float64 {
		dot := ux*vx + uy*vy
		l := math.Hypot(ux, uy) * math.Hypot(vx, vy)
		if l == 0 {
			return 0
		}
		c := math.Max(-1, math.Min(1, dot/l))
		ang := math.Acos(c)
		if ux*vy-uy*vx < 0 {
			ang = -ang
		}
		return ang
	}
	theta1 := vecAngle(1, 0, (x1p-cxp)/rx, (y1p-cyp)/ry)
	dTheta := vecAngle((x1p-cxp)/rx, (y1p-cyp)/ry, (-x1p-cxp)/rx, (-y1p-cyp)/ry)
	if !sweep && dTheta > 0 {
		dTheta -= 2 * math.Pi
	} else if sweep && dTheta < 0 {
		dTheta += 2 * math.Pi
	}

	segs := int(math.Ceil(math.Abs(dTheta) / (math.Pi / 2)))
	if segs < 1 {
		segs = 1
	}
	delta := dTheta / float64(segs)
	alpha := (4.0 / 3.0) * math.Tan(delta/4.0)

	t := theta1
	for s := 0; s < segs; s++ {
		t2 := t + delta
		cos1, sin1 := math.Cos(t), math.Sin(t)
		cos2, sin2 := math.Cos(t2), math.Sin(t2)

		p1x := cos1 - alpha*sin1
		p1y := sin1 + alpha*cos1
		p2x := cos2 + alpha*sin2
		p2y := sin2 - alpha*cos2

		mapPt := func(ux, uy float64) (float64, float64) {
			return cosPhi*(rx*ux) - sinPhi*(ry*uy) + cx, sinPhi*(rx*ux) + cosPhi*(ry*uy) + cy
		}
		c1x, c1y := mapPt(p1x, p1y)
		c2x, c2y := mapPt(p2x, p2y)
		ex, ey := mapPt(cos2, sin2)
		if s == segs-1 {
			ex, ey = x2, y2
		}
		*out = append(*out, PathCmd{Op: PathCube, X1: c1x, Y1: c1y, X2: c2x, Y2: c2y, X: ex, Y: ey})
		t = t2
	}
}

// walkPath samples curves once, without allocating a point buffer for bounds.
func walkPath(cmds []PathCmd, m Affine, visit func(x, y float64)) {
	started := false
	var cx, cy, sx, sy float64
	push := func(x, y float64) {
		wx, wy := m.Apply(x, y)
		visit(wx, wy)
	}
	for _, cmd := range cmds {
		switch cmd.Op {
		case PathMove:
			if started {
				visit(math.NaN(), math.NaN())
			}
			started = true
			cx, cy = cmd.X, cmd.Y
			sx, sy = cx, cy
			push(cx, cy)
		case PathLine:
			cx, cy = cmd.X, cmd.Y
			push(cx, cy)
		case PathQuad:
			const steps = 8
			for i := 1; i <= steps; i++ {
				t := float64(i) / steps
				u := 1 - t
				x := u*u*cx + 2*u*t*cmd.X1 + t*t*cmd.X
				y := u*u*cy + 2*u*t*cmd.Y1 + t*t*cmd.Y
				push(x, y)
			}
			cx, cy = cmd.X, cmd.Y
		case PathCube:
			const steps = 8
			for i := 1; i <= steps; i++ {
				t := float64(i) / steps
				u := 1 - t
				x := u*u*u*cx + 3*u*u*t*cmd.X1 + 3*u*t*t*cmd.X2 + t*t*t*cmd.X
				y := u*u*u*cy + 3*u*u*t*cmd.Y1 + 3*u*t*t*cmd.Y2 + t*t*t*cmd.Y
				push(x, y)
			}
			cx, cy = cmd.X, cmd.Y
		case PathClose:
			cx, cy = sx, sy
			push(cx, cy)
		}
	}
}

func flattenPath(cmds []PathCmd, m Affine) []float64 {
	var out []float64
	walkPath(cmds, m, func(x, y float64) { out = append(out, x, y) })
	return out
}

func pathBounds(cmds []PathCmd, m Affine) Rect {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	walkPath(cmds, m, func(x, y float64) {
		if math.IsNaN(x) || math.IsNaN(y) {
			return
		}
		minX, minY = min(minX, x), min(minY, y)
		maxX, maxY = max(maxX, x), max(maxY, y)
	})
	if minX > maxX {
		return Rect{}
	}
	return Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
}
