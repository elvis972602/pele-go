package svg

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/layout"
	"github.com/elvis972602/pele-go/internal/text"
)

const (
	Arrow      = 8.0
	edgeCorner = 12.0
	edgeHandle = 0.62
	Lead       = 6.0
	caseWidth  = 4.0
)

// EdgePath holds a formatted SVG path `d`, its cached numeric tokens, and endpoint tangents.
type EdgePath struct {
	D        string
	Tokens   []float64
	Sx, Sy   float64
	Sdx, Sdy float64
	Ex, Ey   float64
	Edx, Edy float64
}

// SideReach tracks how far from each side of each node edges start turning to clear markers.
type SideReach struct {
	reach map[int]float64
}

// NewSideReach creates a SideReach tracker.
func NewSideReach() *SideReach {
	return &SideReach{reach: make(map[int]float64)}
}

// Add registers a marker on (node, side).
func (sr *SideReach) Add(node, side int, markerType string) {
	trim := MarkerTrim(markerType)
	if side >= 0 && trim > 0 && trim+Lead > sr.reach[node*4+side] {
		sr.reach[node*4+side] = trim + Lead
	}
}

// Of returns the required turn reach for (node, side).
func (sr *SideReach) Of(node, side int) float64 {
	if side < 0 {
		return 0
	}
	return sr.reach[node*4+side]
}

// MarkerTrim returns how far an edge endpoint is trimmed back for a marker type.
func MarkerTrim(typ string) float64 {
	switch typ {
	case "arrow_point":
		return Arrow - 1
	case "arrow_circle":
		return Arrow
	case "arrow_cross":
		return 4
	default:
		return 0
	}
}

func writtenVal(v float64) float64 {
	n := jsmath.Round(v * 100)
	if n == 0 {
		return 0
	}
	return n / 100
}

// RoutePath builds the SVG path for a route of (x, y, axis) triples, matching upstream routePath().
// Pass negative startReach/endReach to use the default (trim > 0 ? trim + Lead : 0).
func RoutePath(route []float64, curve string, startTrim, endTrim, startReach, endReach float64) EdgePath {
	if startReach < 0 {
		if startTrim > 0 {
			startReach = startTrim + Lead
		} else {
			startReach = 0
		}
	}
	if endReach < 0 {
		if endTrim > 0 {
			endReach = endTrim + Lead
		} else {
			endReach = 0
		}
	}
	linear := curve == "linear"
	stepped := curve == "step" || curve == "stepBefore" || curve == "stepAfter"
	var xs, ys, axes []float64
	near := func(ax, ay, bx, by float64) bool {
		return math.Abs(ax-bx) < 0.01 && math.Abs(ay-by) < 0.01
	}
	for i := 0; i < len(route); i += 3 {
		x, y, axis := route[i], route[i+1], route[i+2]
		last := len(xs) - 1
		if stepped && last >= 0 && math.Abs(x-xs[last]) >= 0.01 && math.Abs(y-ys[last]) >= 0.01 {
			px, py := xs[last], ys[last]
			var my, mx float64
			switch curve {
			case "stepBefore":
				my, mx = py, px
			case "stepAfter":
				my, mx = y, x
			default:
				my, mx = (py+y)/2, (px+x)/2
			}
			var turns [4]float64
			if axis == 0 {
				turns = [4]float64{px, my, x, my}
			} else {
				turns = [4]float64{mx, py, mx, y}
			}
			for k := 0; k < 4; k += 2 {
				if near(turns[k], turns[k+1], px, py) || near(turns[k], turns[k+1], x, y) {
					continue
				}
				xs = append(xs, turns[k])
				ys = append(ys, turns[k+1])
				axes = append(axes, axis)
			}
		}
		xs = append(xs, x)
		ys = append(ys, y)
		axes = append(axes, axis)
	}
	last := len(xs) - 1
	aligned := func(i int) bool {
		return math.Abs(xs[i]-xs[i-1]) < 0.01 || math.Abs(ys[i]-ys[i-1]) < 0.01
	}
	straight := func(i int) bool { return linear || aligned(i) }
	unit := func(i, j int, axis float64) (float64, float64) {
		m := max(i, j)
		if !straight(m) {
			if axis == 0 {
				s := jsmath.Sign(ys[j] - ys[i])
				if s == 0 {
					s = 1
				}
				return 0, s
			}
			s := jsmath.Sign(xs[j] - xs[i])
			if s == 0 {
				s = 1
			}
			return s, 0
		}
		dx := xs[j] - xs[i]
		dy := ys[j] - ys[i]
		l := math.Hypot(dx, dy)
		if l == 0 {
			l = 1
		}
		return dx / l, dy / l
	}
	sdx, sdy := unit(0, 1, axes[1])
	edx, edy := unit(last-1, last, axes[last])
	sx, sy := xs[0], ys[0]
	ex, ey := xs[last], ys[last]
	xs[0] += sdx * startTrim
	ys[0] += sdy * startTrim
	xs[last] -= edx * endTrim
	ys[last] -= edy * endTrim
	segLen := func(i int) float64 {
		return math.Abs(xs[i]-xs[i-1]) + math.Abs(ys[i]-ys[i-1])
	}
	turns := func(i int) bool {
		return !linear && i > 0 && i < last && aligned(i) && aligned(i+1) &&
			segLen(i) >= 0.01 && segLen(i+1) >= 0.01 &&
			(math.Abs(xs[i]-xs[i-1]) < 0.01) != (math.Abs(xs[i+1]-xs[i]) < 0.01)
	}
	along := func(i int, ux, uy float64) float64 {
		return math.Abs(xs[i]-xs[i-1])*math.Abs(ux) + math.Abs(ys[i]-ys[i-1])*math.Abs(uy)
	}
	lead := func(reach, trim, run float64) float64 {
		room := math.Min(math.Max(0, reach-Lead-trim), run/4)
		return room + math.Min(reach-trim-room, (run-room)/4)
	}
	arrives := 0.0
	if endReach > endTrim && (!straight(last) || turns(last-1)) {
		arrives = lead(endReach, endTrim, along(last, edx, edy))
	}
	leaves := 0.0
	if startReach > startTrim && (!straight(1) || turns(1)) {
		leaves = lead(startReach, startTrim, along(1, sdx, sdy))
	}
	if arrives >= 1 {
		xs = append(xs[:last], append([]float64{xs[last] - edx*arrives}, xs[last:]...)...)
		ys = append(ys[:last], append([]float64{ys[last] - edy*arrives}, ys[last:]...)...)
		axes = append(axes[:last], append([]float64{axes[last]}, axes[last:]...)...)
		last++
	}
	if leaves >= 1 {
		xs = append(xs[:1], append([]float64{xs[0] + sdx*leaves}, xs[1:]...)...)
		ys = append(ys[:1], append([]float64{ys[0] + sdy*leaves}, ys[1:]...)...)
		axes = append(axes[:1], append([]float64{axes[1]}, axes[1:]...)...)
		last++
	}

	tokens := make([]float64, 0, len(xs)*6)
	var d strings.Builder
	d.Grow(len(xs) * 20)
	tok := func(v float64) string {
		tokens = append(tokens, writtenVal(v))
		return Num(v)
	}
	tokens = append(tokens, 77, 2)
	d.WriteString("M" + tok(xs[0]) + "," + tok(ys[0]))
	atX, atY := xs[0], ys[0]
	lineTo := func(x, y float64) {
		if near(x, y, atX, atY) {
			return
		}
		tokens = append(tokens, 76, 2)
		d.WriteString("L" + tok(x) + "," + tok(y))
		atX, atY = x, y
	}
	for i := 1; i <= last; i++ {
		x, y := xs[i], ys[i]
		if !straight(i) {
			down := axes[i] == 0
			var alongDist, acrossDist float64
			if down {
				alongDist = y - atY
				acrossDist = x - atX
			} else {
				alongDist = x - atX
				acrossDist = y - atY
			}
			k := math.Abs(alongDist) * layout.Ease(acrossDist, alongDist)
			var ux, uy float64
			if down {
				uy = jsmath.Sign(alongDist) * k
			} else {
				ux = jsmath.Sign(alongDist) * k
			}
			tokens = append(tokens, 67, 6)
			d.WriteString("C" + tok(atX+ux) + "," + tok(atY+uy) + " " + tok(x-ux) + "," + tok(y-uy) + " " + tok(x) + "," + tok(y))
			atX, atY = x, y
			continue
		}
		if !turns(i) {
			if i < last && aligned(i) && aligned(i+1) && (x-xs[i-1])*(xs[i+1]-x)+(y-ys[i-1])*(ys[i+1]-y) > 0 {
				continue
			}
			lineTo(x, y)
			continue
		}
		before := segLen(i)
		if turns(i - 1) {
			before /= 2
		}
		after := segLen(i + 1)
		if turns(i + 1) {
			after /= 2
		}
		if stepped {
			before = math.Min(edgeCorner, math.Min(before, after))
			after = before
		}
		ux, uy := unit(i-1, i, axes[i])
		vx, vy := unit(i, i+1, axes[i+1])
		lineTo(x-ux*before, y-uy*before)
		atX = x + vx*after
		atY = y + vy*after
		if stepped {
			tokens = append(tokens, 81, 4)
			d.WriteString("Q" + tok(x) + "," + tok(y) + " " + tok(atX) + "," + tok(atY))
		} else {
			tokens = append(tokens, 67, 6)
			d.WriteString("C" + tok(x-ux*before*(1-edgeHandle)) + "," + tok(y-uy*before*(1-edgeHandle)) +
				" " + tok(x+vx*after*(1-edgeHandle)) + "," + tok(y+vy*after*(1-edgeHandle)) +
				" " + tok(atX) + "," + tok(atY))
		}
	}
	return EdgePath{D: d.String(), Tokens: tokens, Sx: sx, Sy: sy, Sdx: -sdx, Sdy: -sdy, Ex: ex, Ey: ey, Edx: edx, Edy: edy}
}

// Marker draws an arrow, circle, or cross marker whose tip is at (x, y) pointing along (dx, dy).
func Marker(typ string, x, y, dx, dy float64, color, stroke string) string {
	if stroke == "" {
		stroke = "none"
	}
	nx, ny := -dy, dx
	switch typ {
	case "arrow_point":
		return `<path class="pele-marker" d="` + markerPoint(x, y, dx, dy).path() + `" fill="` + color + `" stroke="` + stroke + `"/>`
	case "arrow_circle":
		return `<circle class="pele-marker" cx="` + Num(x-dx*4) + `" cy="` + Num(y-dy*4) + `" r="3.5" fill="` + color + `" stroke="` + stroke + `"/>`
	case "arrow_cross":
		cx := x - dx*4
		cy := y - dy*4
		const a = 3.5
		ux := (dx + nx) * a
		uy := (dy + ny) * a
		vx := (dx - nx) * a
		vy := (dy - ny) * a
		return `<path class="pele-marker" d="M` + Num(cx-ux) + `,` + Num(cy-uy) + `L` + Num(cx+ux) + `,` + Num(cy+uy) + `M` + Num(cx-vx) + `,` + Num(cy-vy) + `L` + Num(cx+vx) + `,` + Num(cy+vy) + `"/>`
	default:
		return ""
	}
}

var tens = func() [23]float64 {
	var t [23]float64
	v := 1.0
	for i := range t {
		t[i] = v
		v *= 10
	}
	return t
}()

func tokenizePath(d string) []float64 {
	var out []float64
	at := -1
	for i := 0; i < len(d); {
		c := d[i]
		if c >= 'A' && c <= 'Z' && c != 'E' {
			at = len(out) + 1
			out = append(out, float64(c), 0)
			i++
		} else if c == '-' || c == '.' || (c >= '0' && c <= '9') {
			j := i
			if c == '-' {
				j++
			}
			var m uint64
			places := -1
			for j < len(d) {
				k := d[j]
				if k >= '0' && k <= '9' {
					m = m*10 + uint64(k-'0')
					if places >= 0 {
						places++
					}
					j++
				} else if k == '.' && places < 0 {
					places = 0
					j++
				} else {
					break
				}
			}
			var v float64
			if (j < len(d) && (d[j]|32) == 'e') || m > (1<<53)-1 || places > 22 {
				for j < len(d) {
					k := d[j]
					if k == '.' || k == 'e' || k == 'E' || (k >= '0' && k <= '9') || ((k == '-' || k == '+') && j > i && (d[j-1]|32) == 'e') {
						j++
					} else {
						break
					}
				}
				v, _ = strconv.ParseFloat(d[i:j], 64)
			} else {
				if places > 0 {
					v = float64(m) / tens[places]
				} else {
					v = float64(m)
				}
				if c == '-' {
					v = -v
				}
			}
			if at >= 0 {
				out = append(out, v)
				out[at]++
			}
			i = j
		} else {
			i++
		}
	}
	return out
}

func samplePath(tokens []float64) []float64 {
	var out []float64
	x, y := 0.0, 0.0
	for i := 0; i < len(tokens); {
		cmd := int(tokens[i])
		count := int(tokens[i+1])
		s := i + 2
		e := s + count
		i = e
		switch cmd {
		case 'H', 'V':
			for k := s; k < e; k++ {
				if cmd == 'H' {
					x = tokens[k]
				} else {
					y = tokens[k]
				}
				out = append(out, x, y)
			}
		case 'C', 'Q':
			cubic := cmd == 'C'
			step := 4
			if cubic {
				step = 6
			}
			for k := s; k+step <= e; k += step {
				x1, y1 := tokens[k], tokens[k+1]
				x2, y2 := tokens[k+2], tokens[k+3]
				x3, y3 := x2, y2
				if cubic {
					x3, y3 = tokens[k+4], tokens[k+5]
				}
				for t := 0.125; t <= 1; t += 0.125 {
					ax := x + (x1-x)*t
					ay := y + (y1-y)*t
					bx := x1 + (x2-x1)*t
					by := y1 + (y2-y1)*t
					if cubic {
						cx := x2 + (x3-x2)*t
						cy := y2 + (y3-y2)*t
						ax += (bx - ax) * t
						ay += (by - ay) * t
						bx += (cx - bx) * t
						by += (cy - by) * t
					}
					out = append(out, ax+(bx-ax)*t, ay+(by-ay)*t)
				}
				x, y = x3, y3
			}
		case 'A':
			for k := s; k+7 <= e; k += 7 {
				sampleArc(&out, x, y, tokens[k], tokens[k+1], tokens[k+3], tokens[k+4], tokens[k+5], tokens[k+6])
				x, y = tokens[k+5], tokens[k+6]
			}
		default:
			for k := s; k+2 <= e; k += 2 {
				if cmd == 'M' && k == s && len(out) > 0 {
					out = append(out, math.NaN(), math.NaN())
				}
				x, y = tokens[k], tokens[k+1]
				out = append(out, x, y)
			}
		}
	}
	return out
}

func sampleArc(out *[]float64, x1, y1, rx, ry, large, sweep, x2, y2 float64) {
	hx := (x1 - x2) / 2
	hy := (y1 - y2) / 2
	if rx == 0 || ry == 0 || (hx == 0 && hy == 0) {
		*out = append(*out, x2, y2)
		return
	}
	scale := math.Max(1, math.Sqrt((hx*hx)/(rx*rx)+(hy*hy)/(ry*ry)))
	rx *= scale
	ry *= scale
	sign := 1.0
	if large == sweep {
		sign = -1
	}
	k := sign * math.Sqrt(math.Max(0, (rx*rx*ry*ry-rx*rx*hy*hy-ry*ry*hx*hx)/(rx*rx*hy*hy+ry*ry*hx*hx)))
	cx := (k*rx*hy)/ry + (x1+x2)/2
	cy := (-k*ry*hx)/rx + (y1+y2)/2
	from := math.Atan2((y1-cy)/ry, (x1-cx)/rx)
	turn := math.Atan2((y2-cy)/ry, (x2-cx)/rx) - from
	if sweep != 0 && turn < 0 {
		turn += 2 * math.Pi
	} else if sweep == 0 && turn > 0 {
		turn -= 2 * math.Pi
	}
	for i := 1; i <= 8; i++ {
		ang := from + (turn*float64(i))/8
		*out = append(*out, cx+rx*math.Cos(ang), cy+ry*math.Sin(ang))
	}
}

func clipsBox(x, y, dx, dy, l, t, r, b float64) bool {
	lo, hi := 0.0, 1.0
	for side := 0; side < 4; side++ {
		var p, q float64
		switch side {
		case 0:
			p, q = -dx, x-l
		case 1:
			p, q = dx, r-x
		case 2:
			p, q = -dy, y-t
		default:
			p, q = dy, b-y
		}
		if p == 0 {
			if q < 0 {
				hi = -1
			}
		} else if p < 0 {
			lo = math.Max(lo, q/p)
		} else {
			hi = math.Min(hi, q/p)
		}
	}
	return lo < hi
}

func entersBox(points []float64, l, t, r, b float64) bool {
	for k := 0; k+2 < len(points); k += 2 {
		x, y, x2, y2 := points[k], points[k+1], points[k+2], points[k+3]
		if (x < l && x2 < l) || (x > r && x2 > r) || (y < t && y2 < t) || (y > b && y2 > b) {
			continue
		}
		if clipsBox(x, y, x2-x, y2-y, l, t, r, b) {
			return true
		}
	}
	return false
}

// Fill describes a filled region's bounds [left, top, right, bottom] and resolved CSS shape style.
type Fill struct {
	Box   [4]float64
	Shape string
}

// FillUnderResult distinguishes off-fills (None), crosses-border (Crosses), or inside a single Fill.
type FillUnderResult struct {
	Fill    *Fill
	Crosses bool
}

// FillUnder finds the innermost fill containing an edge and its marker tips.
func FillUnder(d string, tips []float64, fills []Fill, tokens []float64) FillUnderResult {
	if len(fills) == 0 {
		return FillUnderResult{}
	}
	var points []float64
	if tokens != nil {
		points = samplePath(tokens)
	} else {
		points = samplePath(tokenizePath(d))
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for k := 0; k < len(points)+len(tips); k += 2 {
		var x, y float64
		if k < len(points) {
			x, y = points[k], points[k+1]
		} else {
			x, y = tips[k-len(points)], tips[k+1-len(points)]
		}
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
	}
	var holder *Fill
	least := math.Inf(1)
	for i := range fills {
		fill := &fills[i]
		l, t, r, b := fill.Box[0], fill.Box[1], fill.Box[2], fill.Box[3]
		if maxX < l+0.5 || minX > r-0.5 || maxY < t+0.5 || minY > b-0.5 {
			continue
		}
		touched := entersBox(points, l+0.5, t+0.5, r-0.5, b-0.5)
		for k := 0; k < len(tips) && !touched; k += 2 {
			touched = tips[k] > l+0.5 && tips[k] < r-0.5 && tips[k+1] > t+0.5 && tips[k+1] < b-0.5
		}
		if !touched {
			continue
		}
		if minX < l || maxX > r || minY < t || maxY > b {
			return FillUnderResult{Crosses: true}
		}
		area := (r - l) * (b - t)
		if area < least {
			least = area
			holder = fill
		}
	}
	return FillUnderResult{Fill: holder}
}

var reHasStroke = jsstr.Regexp(`[";]stroke:`)

// EdgeInk returns the contrasting ink for an edge inside fill, or "" when a casing is needed.
func EdgeInk(fill *Fill, line string) string {
	if reHasStroke.MatchString(line) {
		return ""
	}
	return Ink(fill.Shape, "")
}

// HollowOn replaces var(--_bg) fills inside hollow markers with the fill's color.
func HollowOn(markers string, fill *Fill) string {
	m := reInkFill.FindStringSubmatch(fill.Shape)
	if m == nil {
		return markers
	}
	color := jsstr.Trim(m[1])
	if color == "" {
		return markers
	}
	return strings.ReplaceAll(markers, ` fill="var(--_bg)"`, ` fill="`+color+`"`)
}

// OverFills returns (ink, onFill):
// - onFill=false when off fills (undefined in TS)
// - onFill=true, ink="" when casing is needed
// - onFill=true, ink!="" when edge uses ink color on a fill
func OverFills(d string, tips []float64, fills []Fill, line string, tokens []float64) (string, bool) {
	res := FillUnder(d, tips, fills, tokens)
	if res.Crosses {
		return "", true
	}
	if res.Fill != nil {
		return EdgeInk(res.Fill, line), true
	}
	return "", false
}

var reCasingNum = jsstr.Regexp(`^[\d.]+(?:px)?$`)

func extractCSSDecl(line, prop string) (string, bool) {
	if !strings.Contains(line, prop) {
		return "", false
	}
	re := jsstr.Regexp(`[";]` + regexp.QuoteMeta(prop) + `:([^;"]+);`)
	m := re.FindStringSubmatch(line)
	if m == nil {
		return "", false
	}
	return jsstr.Trim(m[1]), true
}

// Casing returns a page-colored stroke under an edge path and its markers.
func Casing(d, markers, line string, thick bool) string {
	if stroke, ok := extractCSSDecl(line, "stroke"); ok && (stroke == "none" || stroke == "transparent") {
		return ""
	}
	width, hasWidth := "", false
	if thick {
		width, hasWidth = "2.5", true
	} else {
		width, hasWidth = extractCSSDecl(line, "stroke-width")
	}
	var attrs, style strings.Builder
	if hasWidth {
		if reCasingNum.MatchString(width) {
			numPart := strings.TrimSuffix(width, "px")
			if v, err := strconv.ParseFloat(numPart, 64); err == nil && v != 1 {
				attrs.WriteString(` stroke-width="` + Num(v+caseWidth) + `"`)
			}
		} else {
			style.WriteString(`stroke-width:calc(` + width + ` + ` + Num(caseWidth) + `px);`)
		}
	}
	for _, prop := range [2]string{"opacity", "stroke-opacity"} {
		if val, ok := extractCSSDecl(line, prop); ok {
			style.WriteString(prop + ":" + val + ";")
		}
	}
	body := `<path d="` + d + `"/>` + strings.ReplaceAll(markers, ` class="pele-marker"`, "")
	if attrs.Len() > 0 || style.Len() > 0 {
		st := ""
		if style.Len() > 0 {
			st = ` style="` + style.String() + `"`
		}
		return `<g` + attrs.String() + st + `>` + body + `</g>`
	}
	return body
}

// EdgeCasing builds a casing for an EdgePath and its start/end markers.
func EdgeCasing(p EdgePath, startType, endType, line string, thick bool) string {
	return Casing(
		p.D,
		Marker(startType, p.Sx, p.Sy, p.Sdx, p.Sdy, "var(--_bg)", "var(--_bg)")+
			Marker(endType, p.Ex, p.Ey, p.Edx, p.Edy, "var(--_bg)", "var(--_bg)"),
		line,
		thick,
	)
}

// CasingsSVG wraps all edge casings in a <g class="pele-casings"> group.
func CasingsSVG(casings string) string {
	if casings == "" {
		return ""
	}
	return `<g class="pele-casings" fill="none" stroke="var(--_bg)" stroke-width="` + Num(1+caseWidth) + `" stroke-linecap="round" stroke-linejoin="round" pointer-events="none">` + casings + `</g>`
}

// EdgeLabelSVG draws an edge label over a background patch.
func EdgeLabelSVG(id string, label text.Label, x, y float64, attrs string, icons core.IconResolver) string {
	w := label.Width + 8
	h := label.Height
	return `<g class="pele-edge-label" data-id="` + EscText(id) + `">` +
		`<rect x="` + Num(x-w/2) + `" y="` + Num(y-h/2) + `" width="` + Num(w) + `" height="` + Num(h) + `" rx="3" fill="var(--_bg)"/>` +
		LabelSVG(label, x, y, attrs, icons) +
		`</g>`
}

func loopGeometry(cx, cy, w, h float64, k int, sideways bool, base float64, e *layout.CEdge) (spread, reach float64) {
	half := h / 2
	if sideways {
		half = w / 2
	}
	spread = math.Min(half-4, 8+float64(k)*6)
	reach = base + float64(k)*8
	if sideways {
		e.LabelX = cx
		e.LabelY = cy + h/2 + reach + 4 + e.LabelH/2
	} else {
		e.LabelX = cx + w/2 + reach + 4 + e.LabelW/2
		e.LabelY = cy
	}
	return spread, reach
}

// StepLoopPath applies the same corner and marker constraints as a step edge.
func StepLoopPath(cx, cy, w, h float64, k int, sideways bool, base, startTrim, endTrim float64, e *layout.CEdge) EdgePath {
	s, r := loopGeometry(cx, cy, w, h, k, sideways, base, e)
	var route []float64
	if sideways {
		y := cy + h/2
		route = []float64{cx - s, y, 0, cx - s, y + r, 0, cx + s, y + r, 1, cx + s, y, 0}
	} else {
		x := cx + w/2
		route = []float64{x, cy - s, 1, x + r, cy - s, 1, x + r, cy + s, 0, x, cy + s, 1}
	}
	return RoutePath(route, "step", startTrim, endTrim, -1, -1)
}

// LoopPath draws a self-loop beside a node and updates e.LabelX/LabelY.
func LoopPath(cx, cy, w, h float64, k int, sideways bool, base, trim float64, e *layout.CEdge) EdgePath {
	spread, reach := loopGeometry(cx, cy, w, h, k, sideways, base, e)
	l := math.Hypot(reach, spread)
	if l == 0 {
		l = 1
	}
	at := func(out, along float64) string {
		if sideways {
			return Num(cx+along) + "," + Num(cy+h/2+out)
		}
		return Num(cx+w/2+out) + "," + Num(cy+along)
	}
	tx := (reach / l) * trim
	ty := (spread / l) * trim
	d := `M` + at(0, -spread) + `C` + at(reach, -spread*2) + ` ` + at(reach, spread*2) + ` ` + at(tx, spread+ty)
	if sideways {
		return EdgePath{
			D: d, Sx: cx - spread, Sy: cy + h/2, Sdx: 0, Sdy: -1,
			Ex: cx + spread, Ey: cy + h/2, Edx: -spread / l, Edy: -reach / l,
		}
	}
	return EdgePath{
		D: d, Sx: cx + w/2, Sy: cy - spread, Sdx: -1, Sdy: 0,
		Ex: cx + w/2, Ey: cy + spread, Edx: -reach / l, Edy: -spread / l,
	}
}

// The SVG path and native triangle use exactly the same tip and base.
type arrowPoints [6]float64

func markerPoint(x, y, dx, dy float64) arrowPoints {
	bx, by := x-dx*Arrow, y-dy*Arrow
	half := Arrow * 0.42
	return arrowPoints{x, y, bx - dy*half, by + dx*half, bx + dy*half, by - dx*half}
}

func (p arrowPoints) path() string {
	return "M" + Num(p[0]) + "," + Num(p[1]) + "L" + Num(p[2]) + "," + Num(p[3]) + "L" + Num(p[4]) + "," + Num(p[5]) + "Z"
}
