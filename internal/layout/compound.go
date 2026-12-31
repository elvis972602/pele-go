package layout

import (
	"math"
	"slices"

	"github.com/elvis972602/pele-go/internal/jsmath"
)

// Dir is a graph layout direction.
type Dir string

const (
	DirTB Dir = "TB"
	DirBT Dir = "BT"
	DirLR Dir = "LR"
	DirRL Dir = "RL"
)

// Direction returns the direction named, or DirTB for anything else.
func Direction(dir string) Dir {
	switch dir {
	case "BT":
		return DirBT
	case "LR":
		return DirLR
	case "RL":
		return DirRL
	default:
		return DirTB
	}
}

// CNode is a node or group in compound layout.
type CNode struct {
	W         float64
	H         float64
	Parent    int
	IsGroup   bool
	Dir       Dir // "" means inherit from parent
	PadX      float64
	PadTop    float64
	PadBottom float64
	MinW      float64
	Seq       int
	Span      float64
	X         float64
	Y         float64
}

// CEdge is an edge in compound layout.
type CEdge struct {
	Src    int
	Dst    int
	Minlen int
	LabelW float64
	LabelH float64
	Route  []float64 // x, y, axis triples (0 = vertical, 1 = horizontal)
	LabelX float64
	LabelY float64
}

// CompoundResult is the bounding size of a compound layout.
type CompoundResult struct {
	Width  float64
	Height float64
}

// NewCNode creates a CNode with parent (default -1).
func NewCNode(w, h float64, parent int) CNode {
	return CNode{W: w, H: h, Parent: parent}
}

type side uint8

const (
	sideTop side = iota
	sideRight
	sideBottom
	sideLeft
)

type portEdge struct {
	e     int
	inner int
	out   bool
	side  side
	hint  float64
	px    float64
	py    float64
	route []float64
}

type levelEdge struct {
	e int
	a int
	b int
}

type level struct {
	id     int
	dir    Dir
	items  []int
	edges  []levelEdge
	ports  []*portEdge
	portOf map[int]*portEdge
	routes map[int][]float64
	x      float64
	y      float64
}

const (
	maxPorts        = 40000
	maxOrderedPorts = 400
	maxOrderedEdges = 500
	flatSlack       = 1.5
	flatSpare       = 4.0
	fanDist         = 24.0
	curvePieces     = 3
	cornerPieces    = 2
	stepPieces      = 3
	cornerHandle    = 0.62
	maxInsert       = 128
)

type layoutSnapshot struct {
	nodes  []float64
	routes [][]float64
	labels []float64
	levels []float64
	total  CompoundResult
}

func takeSnapshot(nodes []CNode, edges []CEdge, levels []*level, total CompoundResult) layoutSnapshot {
	at := make([]float64, 0, len(nodes)*4)
	for i := range nodes {
		c := &nodes[i]
		at = append(at, c.X, c.Y, c.W, c.H)
	}
	routes := make([][]float64, len(edges))
	labels := make([]float64, 0, len(edges)*2)
	for i := range edges {
		routes[i] = edges[i].Route
		labels = append(labels, edges[i].LabelX, edges[i].LabelY)
	}
	var places []float64
	for _, lv := range levels {
		places = append(places, lv.x, lv.y)
		for _, port := range lv.ports {
			places = append(places, port.px, port.py)
		}
	}
	return layoutSnapshot{nodes: at, routes: routes, labels: labels, levels: places, total: total}
}

func restoreSnapshot(s layoutSnapshot, nodes []CNode, edges []CEdge, levels []*level) CompoundResult {
	for i := range nodes {
		nodes[i].X = s.nodes[4*i]
		nodes[i].Y = s.nodes[4*i+1]
		nodes[i].W = s.nodes[4*i+2]
		nodes[i].H = s.nodes[4*i+3]
	}
	for i := range edges {
		edges[i].Route = s.routes[i]
		edges[i].LabelX = s.labels[2*i]
		edges[i].LabelY = s.labels[2*i+1]
	}
	k := 0
	for _, lv := range levels {
		lv.x = s.levels[k]
		lv.y = s.levels[k+1]
		k += 2
		for _, port := range lv.ports {
			port.px = s.levels[k]
			port.py = s.levels[k+1]
			k += 2
		}
	}
	return s.total
}

// RouteStyle identifies how routes are drawn for crossing estimation.
type RouteStyle uint8

const (
	StyleCurved RouteStyle = iota
	StyleStepped
	StyleLinear
)

// StyleOf returns the RouteStyle implied by LayeredOptions.
func StyleOf(opt LayeredOptions) RouteStyle {
	if opt.Tracks {
		return StyleStepped
	}
	if opt.Straight {
		return StyleLinear
	}
	return StyleCurved
}

// RouteCrossings estimates edge crossings along the rendered routes.
func RouteCrossings(nodes []CNode, edges []CEdge, style RouteStyle) int {
	size := 0
	for i := range edges {
		e := &edges[i]
		if e.Src != e.Dst && len(e.Route) > 3 {
			size += (len(e.Route)/3 - 1) * stepPieces
		}
	}
	ax := make([]float64, size)
	ay := make([]float64, size)
	bx := make([]float64, size)
	by := make([]float64, size)
	low := make([]float64, size)
	high := make([]float64, size)
	owner := make([]int32, size)
	ends := make([]uint8, size)
	count := 0
	top := math.Inf(1)
	bottom := math.Inf(-1)
	fromX, fromY, toX, toY := math.NaN(), math.NaN(), math.NaN(), math.NaN()

	add := func(ei int, part uint8, x0, y0, x1, y1 float64) {
		p := count - 1
		on := x0 == toX && y0 == toY && ((y1 == y0 && fromY == y0) || (x1 == x0 && fromX == x0))
		if p >= 0 && on && int(owner[p]) == ei && ends[p] == part && (x0-fromX)*(x1-x0)+(y0-fromY)*(y1-y0) > 0 {
			count--
			x0 = fromX
			y0 = fromY
		}
		fromX, fromY, toX, toY = x0, y0, x1, y1
		if count >= len(ax) {
			ax = append(ax, 0)
			ay = append(ay, 0)
			bx = append(bx, 0)
			by = append(by, 0)
			low = append(low, 0)
			high = append(high, 0)
			owner = append(owner, 0)
			ends = append(ends, 0)
		}
		ends[count] = part
		ax[count] = math.Min(x0, x1)
		bx[count] = math.Max(x0, x1)
		if x0 <= x1 {
			ay[count] = y0
			by[count] = y1
		} else {
			ay[count] = y1
			by[count] = y0
		}
		low[count] = math.Min(y0, y1)
		high[count] = math.Max(y0, y1)
		if low[count] < top {
			top = low[count]
		}
		if high[count] > bottom {
			bottom = high[count]
		}
		owner[count] = int32(ei)
		count++
	}

	for ei := range edges {
		e := &edges[ei]
		if e.Src == e.Dst || len(e.Route) < 6 {
			continue
		}
		r := e.Route
		aligned := func(k int) bool {
			return math.Abs(r[k]-r[k-3]) < 0.01 || math.Abs(r[k+1]-r[k-2]) < 0.01
		}
		segLen := func(k int) float64 {
			return math.Abs(r[k]-r[k-3]) + math.Abs(r[k+1]-r[k-2])
		}
		turns := func(k int) bool {
			return style == StyleCurved && k > 0 && k < len(r)-3 && aligned(k) && aligned(k+3) &&
				segLen(k) >= 0.01 && segLen(k+3) >= 0.01 &&
				(math.Abs(r[k]-r[k-3]) < 0.01) != (math.Abs(r[k+3]-r[k]) < 0.01)
		}
		atX, atY := r[0], r[1]
		for k := 3; k < len(r); k += 3 {
			var part uint8
			if k == 3 {
				part |= 1
			}
			if k == len(r)-3 {
				part |= 2
			}
			x0, y0 := atX, atY
			x1, y1 := r[k], r[k+1]
			atX, atY = x1, y1
			if aligned(k) || style == StyleLinear {
				if !turns(k) {
					add(ei, part, x0, y0, x1, y1)
					continue
				}
				before := segLen(k)
				if turns(k - 3) {
					before /= 2
				}
				after := segLen(k + 3)
				if turns(k + 3) {
					after /= 2
				}
				lk := segLen(k)
				lk3 := segLen(k + 3)
				ux := (x1 - r[k-3]) / lk
				uy := (y1 - r[k-2]) / lk
				vx := (r[k+3] - x1) / lk3
				vy := (r[k+4] - y1) / lk3
				sx := x1 - ux*before
				sy := y1 - uy*before
				add(ei, part, x0, y0, sx, sy)
				c1x := x1 - ux*before*(1-cornerHandle)
				c1y := y1 - uy*before*(1-cornerHandle)
				c2x := x1 + vx*after*(1-cornerHandle)
				c2y := y1 + vy*after*(1-cornerHandle)
				atX = x1 + vx*after
				atY = y1 + vy*after
				turn := part
				if k+3 == len(r)-3 {
					turn |= 2
				}
				px, py := sx, sy
				for i := 1; i <= cornerPieces; i++ {
					t := float64(i) / float64(cornerPieces)
					u := 1 - t
					x := u*u*u*sx + 3*u*u*t*c1x + 3*u*t*t*c2x + t*t*t*atX
					y := u*u*u*sy + 3*u*u*t*c1y + 3*u*t*t*c2y + t*t*t*atY
					add(ei, turn, px, py, x, y)
					px, py = x, y
				}
				continue
			}
			if style == StyleStepped {
				down := r[k+2] == 0
				mx, my := (x0+x1)/2, y0
				if down {
					mx, my = x0, (y0+y1)/2
				}
				add(ei, part, x0, y0, mx, my)
				if down {
					add(ei, part, mx, my, x1, my)
					add(ei, part, x1, my, x1, y1)
				} else {
					add(ei, part, mx, my, mx, y1)
					add(ei, part, mx, y1, x1, y1)
				}
				continue
			}
			down := r[k+2] == 0
			var c float64
			if down {
				c = Ease(x1-x0, y1-y0)
			} else {
				c = Ease(y1-y0, x1-x0)
			}
			px, py := x0, y0
			for i := 1; i <= curvePieces; i++ {
				t := float64(i) / float64(curvePieces)
				u := 1 - t
				across := t * t * (3 - 2*t)
				along := 3*c*t*u*u + 3*(1-c)*t*t*u + t*t*t
				var x, y float64
				if down {
					x = x0 + (x1-x0)*across
					y = y0 + (y1-y0)*along
				} else {
					x = x0 + (x1-x0)*along
					y = y0 + (y1-y0)*across
				}
				add(ei, part, px, py, x, y)
				px, py = x, y
			}
		}
	}

	if count < 2 {
		return 0
	}
	bands := 1
	scale := 0.0
	if bottom > top {
		bands = int(jsmath.Round(math.Sqrt(float64(count))))
		if bands < 1 {
			bands = 1
		}
		scale = float64(bands) / (bottom - top)
	}
	bandOf := func(y float64) int {
		b := int(math.Floor((y - top) * scale))
		if b < 0 {
			b = 0
		}
		if b >= bands {
			b = bands - 1
		}
		return b
	}
	first := make([]int32, count)
	bandStart := make([]int32, bands+1)
	for p := 0; p < count; p++ {
		f := bandOf(low[p])
		first[p] = int32(f)
		last := bandOf(high[p])
		for b := f; b <= last; b++ {
			bandStart[b+1]++
		}
	}
	for b := 0; b < bands; b++ {
		bandStart[b+1] += bandStart[b]
	}
	fill := slices.Clone(bandStart[:bands])
	inBand := make([]int32, bandStart[bands])
	for p := 0; p < count; p++ {
		last := bandOf(high[p])
		for b := int(first[p]); b <= last; b++ {
			inBand[fill[b]] = int32(p)
			fill[b]++
		}
	}

	runs := make([]float64, len(edges)*8)
	inLine := func(r []float64, a, b, c int) bool {
		return (math.Abs(r[a]-r[b]) < inLineEps && math.Abs(r[a]-r[c]) < inLineEps) ||
			(math.Abs(r[a+1]-r[b+1]) < inLineEps && math.Abs(r[a+1]-r[c+1]) < inLineEps)
	}
	for ei := range edges {
		r := edges[ei].Route
		if len(r) < 6 {
			continue
		}
		k := 3
		for k+3 < len(r) && inLine(r, 0, k, k+3) {
			k += 3
		}
		last := len(r) - 3
		j := last - 3
		for j >= 3 && inLine(r, last, j, j-3) {
			j -= 3
		}
		o := ei * 8
		runs[o], runs[o+1], runs[o+2], runs[o+3] = r[0], r[1], r[k], r[k+1]
		runs[o+4], runs[o+5], runs[o+6], runs[o+7] = r[j], r[j+1], r[last], r[last+1]
	}
	onRun := func(ei int, end uint8, x, y float64) bool {
		o := ei * 8
		if end != 1 {
			o += 4
		}
		x0, y0 := runs[o], runs[o+1]
		dx, dy := runs[o+2]-x0, runs[o+3]-y0
		l := dx*dx + dy*dy
		t := 0.0
		if l > 0 {
			t = math.Max(0, math.Min(1, ((x-x0)*dx+(y-y0)*dy)/l))
		}
		return math.Hypot(x-x0-t*dx, y-y0-t*dy) < inLineEps
	}

	total := 0
	for band := 0; band < bands; band++ {
		bs := int(bandStart[band])
		be := int(bandStart[band+1])
		if be-bs > maxInsert {
			slices.SortStableFunc(inBand[bs:be], func(p, q int32) int {
				if ax[p] < ax[q] {
					return -1
				}
				if ax[p] > ax[q] {
					return 1
				}
				return int(p - q)
			})
		} else {
			for i := bs + 1; i < be; i++ {
				p := inBand[i]
				j := i
				for ; j > bs && ax[inBand[j-1]] > ax[p]; j-- {
					inBand[j] = inBand[j-1]
				}
				inBand[j] = p
			}
		}
		for s := bs; s < be; s++ {
			p := inBand[s]
			dx := bx[p] - ax[p]
			dy := by[p] - ay[p]
			here := int(first[p]) == band
			for t := s + 1; t < be; t++ {
				q := inBand[t]
				if ax[q] > bx[p] {
					break
				}
				if high[q] < low[p] || low[q] > high[p] || owner[p] == owner[q] || (!here && int(first[q]) != band) {
					continue
				}
				d1 := dx*(ay[q]-ay[p]) - dy*(ax[q]-ax[p])
				d2 := dx*(by[q]-ay[p]) - dy*(bx[q]-ax[p])
				if (d1 > 0) == (d2 > 0) {
					continue
				}
				ex := bx[q] - ax[q]
				ey := by[q] - ay[q]
				d3 := ex*(ay[p]-ay[q]) - ey*(ax[p]-ax[q])
				d4 := ex*(by[p]-ay[q]) - ey*(bx[p]-ax[q])
				if (d3 > 0) == (d4 > 0) {
					continue
				}
				ep := &edges[owner[p]]
				eq := &edges[owner[q]]
				at := d3 / (d3 - d4)
				x := ax[p] + at*dx
				y := ay[p] + at*dy
				fan := func(v int, pe, qe uint8) bool {
					return ((ends[p]&pe) != 0 && (ends[q]&qe) != 0) ||
						(math.Abs(x-nodes[v].X) < nodes[v].W/2+fanDist && math.Abs(y-nodes[v].Y) < nodes[v].H/2+fanDist) ||
						(onRun(int(owner[p]), pe, x, y) && onRun(int(owner[q]), qe, x, y))
				}
				if ep.Src == eq.Src && fan(ep.Src, 1, 1) {
					continue
				}
				if ep.Src == eq.Dst && fan(ep.Src, 1, 2) {
					continue
				}
				if ep.Dst == eq.Src && fan(ep.Dst, 2, 1) {
					continue
				}
				if ep.Dst == eq.Dst && fan(ep.Dst, 2, 2) {
					continue
				}
				total++
			}
		}
	}
	return total
}

// InheritCrossedDirections clears explicit group directions on groups crossed by edges.
func InheritCrossedDirections(nodes []CNode, ends [][2]int) {
	ancestors := func(i int) map[int]bool {
		set := make(map[int]bool)
		for p := nodes[i].Parent; p >= 0 && !set[p]; p = nodes[p].Parent {
			set[p] = true
		}
		return set
	}
	for _, pair := range ends {
		src, dst := pair[0], pair[1]
		if src < 0 || dst < 0 || src == dst {
			continue
		}
		a := ancestors(src)
		b := ancestors(dst)
		for g := range a {
			if !b[g] {
				nodes[g].Dir = ""
			}
		}
		for g := range b {
			if !a[g] {
				nodes[g].Dir = ""
			}
		}
	}
}

// ShiftLayout translates all nodes, routes, and edge labels by (ox, oy).
func ShiftLayout(nodes []CNode, edges []CEdge, ox, oy float64) {
	for i := range nodes {
		nodes[i].X += ox
		nodes[i].Y += oy
	}
	for i := range edges {
		e := &edges[i]
		for k := 0; k < len(e.Route); k += 3 {
			e.Route[k] += ox
			e.Route[k+1] += oy
		}
		e.LabelX += ox
		e.LabelY += oy
	}
}

func startSide(dir Dir) side {
	switch dir {
	case DirBT:
		return sideBottom
	case DirLR:
		return sideLeft
	case DirRL:
		return sideRight
	default:
		return sideTop
	}
}

func oppositeSide(s side) side { return (s + 2) & 3 }

func sameFloat(a, b float64) bool {
	if math.IsNaN(a) && math.IsNaN(b) {
		return true
	}
	return math.Float64bits(a) == math.Float64bits(b)
}

// CompoundLayout lays out a graph with nested groups and border ports, matching upstream compoundLayout().
func CompoundLayout(nodes []CNode, edges []CEdge, rootDir Dir, opt LayeredOptions) CompoundResult {
	n := len(nodes)
	levelOf := make(map[int]*level)
	var order []*level
	makeLevel := func(id int, dir Dir) *level {
		lv := &level{id: id, dir: dir, portOf: make(map[int]*portEdge), routes: make(map[int][]float64)}
		levelOf[id] = lv
		return lv
	}
	root := makeLevel(-1, rootDir)

	children := make([][]int, n)
	var rootItems []int
	for i := 0; i < n; i++ {
		p := nodes[i].Parent
		if p >= 0 && p < n && p != i && nodes[p].IsGroup {
			children[p] = append(children[p], i)
		} else {
			nodes[i].Parent = -1
			rootItems = append(rootItems, i)
		}
	}
	root.items = rootItems
	order = append(order, root)
	depth := make([]int32, n)
	placed := make([]uint8, n)
	descend := func(from int) {
		for q := from; q < len(order); q++ {
			lv := order[q]
			for _, item := range lv.items {
				placed[item] = 1
				if lv.id < 0 {
					depth[item] = 0
				} else {
					depth[item] = depth[lv.id] + 1
				}
				if nodes[item].IsGroup {
					d := nodes[item].Dir
					if d == "" {
						d = lv.dir
					}
					child := makeLevel(item, d)
					child.items = children[item]
					order = append(order, child)
				}
			}
		}
	}
	descend(0)

	for i := 0; i < n; i++ {
		if placed[i] != 0 {
			continue
		}
		former := nodes[i].Parent
		filtered := children[former][:0]
		for _, c := range children[former] {
			if c != i {
				filtered = append(filtered, c)
			}
		}
		children[former] = filtered
		nodes[i].Parent = -1
		root.items = append(root.items, i)
		placed[i] = 1
		depth[i] = 0
		if nodes[i].IsGroup {
			from := len(order)
			d := nodes[i].Dir
			if d == "" {
				d = rootDir
			}
			child := makeLevel(i, d)
			child.items = children[i]
			order = append(order, child)
			descend(from)
		}
	}

	for q := len(order) - 1; q > 0; q-- {
		lv := order[q]
		seq := math.MaxInt
		for _, item := range lv.items {
			if nodes[item].Seq < seq {
				seq = nodes[item].Seq
			}
		}
		if seq != math.MaxInt {
			nodes[lv.id].Seq = seq
		}
	}
	for _, lv := range order {
		slices.SortStableFunc(lv.items, func(a, b int) int {
			if nodes[a].Seq != nodes[b].Seq {
				return nodes[a].Seq - nodes[b].Seq
			}
			return a - b
		})
	}

	ports := 0
	for i := range edges {
		e := &edges[i]
		a, b := e.Src, e.Dst
		crossed := 0
		for ; depth[a] > depth[b]; crossed++ {
			a = nodes[a].Parent
		}
		for ; depth[b] > depth[a]; crossed++ {
			b = nodes[b].Parent
		}
		for ; a != b && nodes[a].Parent != nodes[b].Parent; crossed += 2 {
			a = nodes[a].Parent
			b = nodes[b].Parent
		}
		if a == b {
			continue
		}
		if ports+crossed > maxPorts {
			e.Src = a
			e.Dst = b
		} else {
			ports += crossed
		}
	}

	var loops, stray []int
	for ei := range edges {
		e := &edges[ei]
		e.Route = nil
		if e.Src == e.Dst {
			loops = append(loops, ei)
			continue
		}
		a, b := e.Src, e.Dst
		var aPath, bPath []int
		for depth[a] > depth[b] {
			aPath = append(aPath, a)
			a = nodes[a].Parent
		}
		for depth[b] > depth[a] {
			bPath = append(bPath, b)
			b = nodes[b].Parent
		}
		if a == b {
			stray = append(stray, ei)
			continue
		}
		for nodes[a].Parent != nodes[b].Parent {
			aPath = append(aPath, a)
			bPath = append(bPath, b)
			a = nodes[a].Parent
			b = nodes[b].Parent
		}
		levelOf[nodes[a].Parent].edges = append(levelOf[nodes[a].Parent].edges, levelEdge{e: ei, a: a, b: b})
		for _, pathInfo := range [2]struct {
			path []int
			out  bool
		}{{aPath, true}, {bPath, false}} {
			for _, inner := range pathInfo.path {
				lv := levelOf[nodes[inner].Parent]
				port := &portEdge{e: ei, inner: inner, out: pathInfo.out, side: sideTop, hint: math.NaN()}
				lv.ports = append(lv.ports, port)
				key := ei * 2
				if !pathInfo.out {
					key++
				}
				lv.portOf[key] = port
			}
		}
	}

	local := make([]int32, n)
	endpointBelow := func(item int, e *CEdge, out bool) bool {
		if out {
			return e.Src != item
		}
		return e.Dst != item
	}

	ordered := ports > 1 && ports <= maxOrderedPorts && len(edges) <= maxOrderedEdges

	key := make([]float64, n)
	for i := range key {
		key[i] = math.NaN()
	}
	keyed := false
	flatCrossings := 0
	var farHint func(lv *level, port *portEdge) float64
	flat := len(order) > 1 && ordered
	for _, lv := range order {
		if lv.dir != rootDir {
			flat = false
		}
	}
	if flat {
		vertical := rootDir == DirTB || rootDir == DirBT
		leaf := make([]int32, n)
		group := make([]int32, n)
		for i := range leaf {
			leaf[i] = -1
			group[i] = -1
		}
		var lnodes []LNode
		var of, parent []int32
		for i := 0; i < n; i++ {
			if !nodes[i].IsGroup {
				continue
			}
			group[i] = int32(len(parent))
			parent = append(parent, -1)
		}
		for i := 0; i < n; i++ {
			p := nodes[i].Parent
			if nodes[i].IsGroup {
				if p >= 0 {
					parent[group[i]] = group[p]
				} else {
					parent[group[i]] = -1
				}
			} else {
				leaf[i] = int32(len(lnodes))
				w, h := nodes[i].H, nodes[i].W
				if vertical {
					w, h = nodes[i].W, nodes[i].H
				}
				lnodes = append(lnodes, NewLNode(w, h, KindNode))
				if p >= 0 {
					of = append(of, group[p])
				} else {
					of = append(of, -1)
				}
			}
		}
		var ledges []LEdge
		ledgeOf := make([]int32, len(edges))
		for i := range ledgeOf {
			ledgeOf[i] = -1
		}
		for ei := range edges {
			e := &edges[ei]
			if e.Src == e.Dst || leaf[e.Src] < 0 || leaf[e.Dst] < 0 {
				continue
			}
			ledgeOf[ei] = int32(len(ledges))
			lw, lh := e.LabelH, e.LabelW
			if vertical {
				lw, lh = e.LabelW, e.LabelH
			}
			ledges = append(ledges, NewLEdge(int(leaf[e.Src]), int(leaf[e.Dst]), e.Minlen, lw, lh))
		}
		flatOpt := opt
		flatOpt.Groups = &Groups{Of: of, Parent: parent}
		flatOpt.OrderOnly = true
		flatRes := Layered(lnodes, ledges, flatOpt)
		flatCrossings = min(flatRes.Crossings, flatRes.Declared)
		sum := make([]float64, n)
		cnt := make([]int32, n)
		lastRank := make([]int32, n)
		for i := range lastRank {
			lastRank[i] = -1
		}
		for i := 0; i < n; i++ {
			if leaf[i] < 0 {
				continue
			}
			key[i] = lnodes[leaf[i]].X
			for p := nodes[i].Parent; p >= 0; p = nodes[p].Parent {
				sum[p] += key[i]
				cnt[p]++
				if int32(lnodes[leaf[i]].Rank) > lastRank[p] {
					lastRank[p] = int32(lnodes[leaf[i]].Rank)
				}
			}
		}
		for i := 0; i < n; i++ {
			if cnt[i] > 0 {
				key[i] = sum[i] / float64(cnt[i])
			}
		}
		farHint = func(lv *level, port *portEdge) float64 {
			le := ledgeOf[port.e]
			if le < 0 || lv.id < 0 || !port.out || port.side != oppositeSide(startSide(lv.dir)) {
				return math.NaN()
			}
			pts := ledges[le].Points
			inside := key[edges[port.e].Src]
			outside := 0.0
			lr := float64(lastRank[lv.id])
			for k := 0; k < len(pts); k += 2 {
				if pts[k] == lr {
					inside = pts[k+1]
				}
				if pts[k] == lr+1 {
					outside = pts[k+1]
				}
			}
			return inside + outside*1e-6
		}
	}

	build := func(lv *level, sized bool) ([]LNode, []LEdge, []int32) {
		vertical := lv.dir == DirTB || lv.dir == DirBT
		start := startSide(lv.dir)
		lnodes := make([]LNode, 0, len(lv.items)+len(lv.ports))
		ledges := make([]LEdge, 0, len(lv.edges)+len(lv.ports))
		for i, item := range lv.items {
			local[item] = int32(i)
			node := &nodes[item]
			var ln LNode
			if sized {
				if vertical {
					ln = NewLNode(node.W, node.H, KindNode)
				} else {
					ln = NewLNode(node.H, node.W, KindNode)
				}
			} else {
				ln = NewLNode(0, 0, KindNode)
			}
			if node.IsGroup {
				ln.Span = math.Min(node.Span, ln.W-2*node.PadX)
			} else {
				ln.Span = node.Span
			}
			if keyed {
				ln.Key = key[item]
			}
			lnodes = append(lnodes, ln)
		}
		held := func(item, ei int, out bool) bool {
			return nodes[item].IsGroup && endpointBelow(item, &edges[ei], out)
		}
		offset := func(item, ei int, out bool) float64 {
			if !sized || !nodes[item].IsGroup || !endpointBelow(item, &edges[ei], out) {
				return 0
			}
			pk := ei * 2
			if !out {
				pk++
			}
			port := levelOf[item].portOf[pk]
			if vertical {
				return port.px - nodes[item].W/2
			}
			return port.py - nodes[item].H/2
		}
		for _, le := range lv.edges {
			e := &edges[le.e]
			edge := NewLEdge(int(local[le.a]), int(local[le.b]), e.Minlen, 0, 0)
			if sized {
				if vertical {
					edge.LabelW = e.LabelW
					edge.LabelH = e.LabelH
				} else {
					edge.LabelW = e.LabelH
					edge.LabelH = e.LabelW
				}
				edge.TailDx = offset(le.a, le.e, true)
				edge.HeadDx = offset(le.b, le.e, false)
				edge.TailFixed = held(le.a, le.e, true)
				edge.HeadFixed = held(le.b, le.e, false)
			}
			ledges = append(ledges, edge)
		}
		dummies := make([]int32, len(lv.ports))
		for i := range dummies {
			dummies[i] = -1
		}
		for i, port := range lv.ports {
			if port.side == start || port.side == oppositeSide(start) {
				d := len(lnodes)
				kind := KindEndPort
				if port.side == start {
					kind = KindStartPort
				}
				ln := NewLNode(0, 0, kind)
				if keyed {
					if port.out {
						ln.Key = key[edges[port.e].Dst]
					} else {
						ln.Key = key[edges[port.e].Src]
					}
				}
				if math.IsNaN(port.hint) && keyed && farHint != nil {
					ln.Hint = farHint(lv, port)
				} else {
					ln.Hint = port.hint
				}
				lnodes = append(lnodes, ln)
				dummies[i] = int32(d)
				var edge LEdge
				if port.out {
					edge = NewLEdge(int(local[port.inner]), d, 1, 0, 0)
					edge.TailDx = offset(port.inner, port.e, true)
					edge.TailFixed = held(port.inner, port.e, true)
				} else {
					edge = NewLEdge(d, int(local[port.inner]), 1, 0, 0)
					edge.HeadDx = offset(port.inner, port.e, false)
					edge.HeadFixed = held(port.inner, port.e, false)
				}
				ledges = append(ledges, edge)
			} else {
				if port.side == sideTop || port.side == sideLeft {
					lnodes[local[port.inner]].Pin = -1
				} else {
					lnodes[local[port.inner]].Pin = 1
				}
			}
		}
		return lnodes, ledges, dummies
	}

	type cachedLayout struct {
		given  []float64
		lnodes []LNode
		ledges []LEdge
		size   LayeredResult
	}
	laid := make(map[int][]cachedLayout)
	layOut := func(lv *level, lnodes []LNode, ledges []LEdge) ([]LNode, []LEdge, LayeredResult) {
		if !ordered {
			res := Layered(lnodes, ledges, opt)
			return lnodes, ledges, res
		}
		given := make([]float64, 0, len(lnodes)*7+len(ledges)*9)
		for i := range lnodes {
			ln := &lnodes[i]
			given = append(given, ln.W, ln.H, float64(ln.Kind), float64(ln.Pin), ln.Hint, ln.Key, ln.Span)
		}
		for i := range ledges {
			le := &ledges[i]
			tf, hf := 0.0, 0.0
			if le.TailFixed {
				tf = 1
			}
			if le.HeadFixed {
				hf = 1
			}
			given = append(given, float64(le.Tail), float64(le.Head), float64(le.Minlen), le.LabelW, le.LabelH, le.TailDx, le.HeadDx, tf, hf)
		}
		for _, p := range laid[lv.id] {
			if len(p.given) != len(given) {
				continue
			}
			same := true
			for i := range given {
				if !sameFloat(p.given[i], given[i]) {
					same = false
					break
				}
			}
			if same {
				return p.lnodes, p.ledges, p.size
			}
		}
		res := Layered(lnodes, ledges, opt)
		laid[lv.id] = append(laid[lv.id], cachedLayout{given: given, lnodes: lnodes, ledges: ledges, size: res})
		return lnodes, ledges, res
	}

	var total CompoundResult
	place := func() {
		for _, lv := range order {
			for _, port := range lv.ports {
				if nodes[port.inner].IsGroup && endpointBelow(port.inner, &edges[port.e], port.out) {
					pk := port.e * 2
					if !port.out {
						pk++
					}
					levelOf[port.inner].portOf[pk].side = port.side
				}
			}
			if len(lv.edges) == 0 {
				continue
			}
			needed := false
			for _, le := range lv.edges {
				e := &edges[le.e]
				if (nodes[le.a].IsGroup && e.Src != le.a) || (nodes[le.b].IsGroup && e.Dst != le.b) {
					needed = true
					break
				}
			}
			if !needed {
				continue
			}
			lnodes, ledges, _ := build(lv, false)
			Orient(lnodes, ledges)
			Rank(lnodes, ledges, 1)
			start := startSide(lv.dir)
			for i, le := range lv.edges {
				e := &edges[le.e]
				aAbove := !ledges[i].Reversed
				if nodes[le.a].IsGroup && e.Src != le.a {
					if aAbove {
						levelOf[le.a].portOf[le.e*2].side = oppositeSide(start)
					} else {
						levelOf[le.a].portOf[le.e*2].side = start
					}
				}
				if nodes[le.b].IsGroup && e.Dst != le.b {
					if aAbove {
						levelOf[le.b].portOf[le.e*2+1].side = start
					} else {
						levelOf[le.b].portOf[le.e*2+1].side = oppositeSide(start)
					}
				}
			}
		}

		for q := len(order) - 1; q >= 0; q-- {
			lv := order[q]
			var group *CNode
			if lv.id >= 0 {
				group = &nodes[lv.id]
			}
			vertical := lv.dir == DirTB || lv.dir == DirBT
			flip := lv.dir == DirBT || lv.dir == DirRL
			builtNodes, builtEdges, dummies := build(lv, true)
			lnodes, ledges, size := layOut(lv, builtNodes, builtEdges)
			contentW, contentH := size.Height, size.Width
			if vertical {
				contentW, contentH = size.Width, size.Height
			}
			padX, padTop, padBottom, minW := 0.0, 0.0, 0.0, 0.0
			if group != nil {
				padX = group.PadX
				padTop = group.PadTop
				padBottom = group.PadBottom
				minW = group.MinW
			}
			boxW := math.Max(contentW+2*padX, minW)
			boxH := contentH + padTop + padBottom
			offX := (boxW - contentW) / 2
			offY := padTop
			tx := func(lx, ly float64) float64 {
				if vertical {
					return offX + lx
				}
				if flip {
					return offX + size.Height - ly
				}
				return offX + ly
			}
			ty := func(lx, ly float64) float64 {
				if vertical {
					if flip {
						return offY + size.Height - ly
					}
					return offY + ly
				}
				return offY + lx
			}
			axis := 1.0
			if vertical {
				axis = 0
			}
			convert := func(points []float64) []float64 {
				out := make([]float64, 0, len(points)/2*3)
				for i := 0; i < len(points); i += 2 {
					out = append(out, tx(points[i], points[i+1]), ty(points[i], points[i+1]), axis)
				}
				return out
			}

			for i, item := range lv.items {
				nodes[item].X = tx(lnodes[i].X, lnodes[i].Y)
				nodes[item].Y = ty(lnodes[i].X, lnodes[i].Y)
			}
			for i, le := range lv.edges {
				edge := &ledges[i]
				lv.routes[le.e] = convert(edge.Points)
				e := &edges[le.e]
				if e.LabelW > 0 {
					e.LabelX = tx(edge.LabelX, edge.LabelY)
					e.LabelY = ty(edge.LabelX, edge.LabelY)
				}
			}
			k := len(lv.edges)
			for i, port := range lv.ports {
				item := &nodes[port.inner]
				if dummies[i] >= 0 {
					route := convert(ledges[k].Points)
					k++
					at := 0
					if port.out {
						at = len(route) - 3
					}
					bx := route[at]
					by := route[at+1]
					switch port.side {
					case sideTop:
						by = 0
					case sideBottom:
						by = boxH
					case sideLeft:
						bx = 0
					default:
						bx = boxW
					}
					if port.out {
						route = append(route, bx, by, axis)
					} else {
						route = append([]float64{bx, by, axis}, route...)
					}
					port.px = bx
					port.py = by
					port.route = route
					continue
				}
				ix, iy := item.X, item.Y
				if item.IsGroup && endpointBelow(port.inner, &edges[port.e], port.out) {
					pk := port.e * 2
					if !port.out {
						pk++
					}
					innerPort := levelOf[port.inner].portOf[pk]
					ix += innerPort.px - item.W/2
					iy += innerPort.py - item.H/2
				} else {
					switch port.side {
					case sideTop:
						iy -= item.H / 2
					case sideBottom:
						iy += item.H / 2
					case sideLeft:
						ix -= item.W / 2
					default:
						ix += item.W / 2
					}
				}
				bx, by := ix, iy
				switch port.side {
				case sideTop:
					by = 0
				case sideBottom:
					by = boxH
				case sideLeft:
					bx = 0
				default:
					bx = boxW
				}
				a := 1.0
				if port.side == sideTop || port.side == sideBottom {
					a = 0
				}
				port.px = bx
				port.py = by
				if port.out {
					port.route = []float64{ix, iy, a, bx, by, a}
				} else {
					port.route = []float64{bx, by, a, ix, iy, a}
				}
			}

			if group != nil {
				group.W = boxW
				group.H = boxH
			} else {
				total = CompoundResult{Width: boxW, Height: boxH}
			}
		}

		for _, lv := range order {
			ox, oy := lv.x, lv.y
			for _, item := range lv.items {
				node := &nodes[item]
				node.X += ox
				node.Y += oy
				if node.IsGroup {
					child := levelOf[item]
					child.x = node.X - node.W/2
					child.y = node.Y - node.H/2
				}
			}
		}

		appendRoute := func(route *[]float64, part []float64, ox, oy float64) {
			for i := 0; i < len(part); i += 3 {
				x := part[i] + ox
				y := part[i+1] + oy
				l := len(*route)
				if l >= 3 && math.Abs((*route)[l-3]-x) < 0.01 && math.Abs((*route)[l-2]-y) < 0.01 {
					continue
				}
				*route = append(*route, x, y, part[i+2])
			}
		}

		for _, lv := range order {
			for _, le := range lv.edges {
				e := &edges[le.e]
				var route []float64
				var outward []*level
				for item := e.Src; nodes[item].Parent != lv.id; item = nodes[item].Parent {
					outward = append(outward, levelOf[nodes[item].Parent])
				}
				for _, olv := range outward {
					appendRoute(&route, olv.portOf[le.e*2].route, olv.x, olv.y)
				}
				appendRoute(&route, lv.routes[le.e], lv.x, lv.y)
				var inward []*level
				for item := e.Dst; nodes[item].Parent != lv.id; item = nodes[item].Parent {
					inward = append(inward, levelOf[nodes[item].Parent])
				}
				for i := len(inward) - 1; i >= 0; i-- {
					appendRoute(&route, inward[i].portOf[le.e*2+1].route, inward[i].x, inward[i].y)
				}
				e.Route = route
				if e.LabelW > 0 {
					e.LabelX += lv.x
					e.LabelY += lv.y
				}
			}
		}
	}

	style := StyleOf(opt)
	keyed = flat
	place()
	crossings := -1
	if flat {
		crossings = RouteCrossings(nodes, edges, style)
		if float64(crossings) > float64(flatCrossings)*flatSlack+flatSpare {
			first := takeSnapshot(nodes, edges, order, total)
			keyed = false
			place()
			own := RouteCrossings(nodes, edges, style)
			if own >= crossings {
				keyed = true
				total = restoreSnapshot(first, nodes, edges, order)
			} else {
				crossings = own
			}
		}
	}

	if keyed == flat && ordered {
		again := false
		for _, lv := range order {
			if lv.id < 0 {
				continue
			}
			box := &nodes[lv.id]
			vertical := lv.dir == DirTB || lv.dir == DirBT
			end := oppositeSide(startSide(lv.dir))
			var seen [][2]float64
			for _, port := range lv.ports {
				if port.side != end {
					continue
				}
				route := edges[port.e].Route
				bx := lv.x + port.px
				by := lv.y + port.py
				at := -1
				for k := 0; k < len(route) && (at < 0 || port.out); k += 3 {
					if math.Abs(route[k]-bx) < 0.01 && math.Abs(route[k+1]-by) < 0.01 {
						at = k
					}
				}
				if at < 0 {
					continue
				}
				a := 1
				if vertical {
					a = 0
				}
				step := -3
				if port.out {
					step = 3
				}
				next := at + step
				for next >= 0 && next < len(route) && math.Abs(route[next+a]-route[at+a]) < inLineEps {
					next += step
				}
				if next < 0 || next >= len(route) {
					continue
				}
				base := box.Y - box.H/2
				posVal := port.py
				if vertical {
					base = box.X - box.W/2
					posVal = port.px
				}
				port.hint = route[next+a] - base
				seen = append(seen, [2]float64{posVal, port.hint})
			}
			slices.SortStableFunc(seen, func(p, q [2]float64) int {
				if p[0] < q[0] {
					return -1
				}
				if p[0] > q[0] {
					return 1
				}
				return 0
			})
			for i := 1; i < len(seen); i++ {
				if seen[i-1][1] > seen[i][1] {
					again = true
				}
			}
		}
		if again {
			before := crossings
			if before < 0 {
				before = RouteCrossings(nodes, edges, style)
			}
			if before > 0 {
				first := takeSnapshot(nodes, edges, order, total)
				place()
				if RouteCrossings(nodes, edges, style) >= before {
					total = restoreSnapshot(first, nodes, edges, order)
				}
			}
		}
	}

	for _, ei := range stray {
		e := &edges[ei]
		a, b := &nodes[e.Src], &nodes[e.Dst]
		e.Route = []float64{a.X, a.Y, 0, b.X, b.Y, 0}
		e.LabelX = (a.X + b.X) / 2
		e.LabelY = (a.Y + b.Y) / 2
	}
	for _, ei := range loops {
		e := &edges[ei]
		node := &nodes[e.Src]
		e.LabelX = node.X + node.W/2 + 28 + e.LabelW/2
		e.LabelY = node.Y
	}

	return total
}
