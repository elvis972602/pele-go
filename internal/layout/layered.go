package layout

import (
	"math"
	"slices"

	"github.com/elvis972602/pele-go/core"
)

// Kind identifies the role of an LNode in layered layout.
type Kind uint8

const (
	KindNode Kind = iota
	KindDummy
	KindLabel
	KindStartPort
	KindEndPort
)

// LNode is a node in a single flat layered graph.
type LNode struct {
	W    float64
	H    float64
	Kind Kind
	Pin  int
	Hint float64 // NaN if unknown
	Key  float64 // NaN if unknown
	Span float64
	X    float64
	Y    float64
	Rank int
}

// LEdge is a directed edge in a single flat layered graph.
type LEdge struct {
	Tail      int
	Head      int
	Minlen    int
	LabelW    float64
	LabelH    float64
	TailDx    float64
	HeadDx    float64
	TailFixed bool
	HeadFixed bool
	Reversed  bool
	Points    []float64
	LabelX    float64
	LabelY    float64
}

// Groups constrains nodes belonging to the same group to stay contiguous within ranks.
type Groups struct {
	Of     []int32
	Parent []int32
}

// LayeredOptions configures layered layout.
type LayeredOptions struct {
	NodeSep   float64
	EdgeSep   float64
	RankSep   float64
	PortSep   float64
	Tracks    bool
	Straight  bool
	Apart     bool
	HeadRoom  float64
	Groups    *Groups
	OrderOnly bool
}

// LayeredResult holds the laid-out graph size and optional crossing counts.
type LayeredResult struct {
	Width     float64
	Height    float64
	Crossings int
	Declared  int
}

// NewLNode creates an LNode with default NaN Hint and Key.
func NewLNode(w, h float64, kind Kind) LNode {
	return LNode{W: w, H: h, Kind: kind, Hint: math.NaN(), Key: math.NaN()}
}

// NewLEdge creates an LEdge.
func NewLEdge(tail, head, minlen int, labelW, labelH float64) LEdge {
	if minlen == 0 {
		minlen = 1
	}
	return LEdge{Tail: tail, Head: head, Minlen: minlen, LabelW: labelW, LabelH: labelH}
}

const (
	maxSweeps    = 24
	maxDummies   = 20000
	portPitch    = 16.0
	minPitch     = 8.0
	minSlope     = 0.125
	maxGap       = 3.0
	trackMargin  = 18.0
	trackPitch   = 10.0
	trackSpread  = 14.0
	levelWide    = 2.0
	levelMargin  = 28.0
	levelPitch   = 12.0
	levelLead    = 12.0
	levelClear   = 8.0
	levelTouch   = 4.0
	crossedSlope = 0.5
	inLineEps    = 0.5
	twinEps      = 1.0
	snapLimit    = 12.0
	bendSnap     = 24.0
	leanClear    = 40.0
	maxWeighed   = 400
	curveSamples = 16
)

const (
	endHeld    uint8 = 0
	endLeaves  uint8 = 1
	endArrives uint8 = 2
)

func isDummyKind(kind uint8) bool {
	return kind == uint8(KindDummy) || kind == uint8(KindLabel)
}

func sortRangeInt32(list []int32, from, to int, key []int32) {
	for i := from + 1; i < to; i++ {
		item := list[i]
		k := key[item]
		j := i - 1
		for j >= from && (key[list[j]] > k || (key[list[j]] == k && list[j] > item)) {
			list[j+1] = list[j]
			j--
		}
		list[j+1] = item
	}
}

func sortByBary(list []int32, count int, bary []float64, pos []int32, right bool, spare []int32) {
	before := func(a, b int32) bool {
		if bary[a] != bary[b] {
			return bary[a] < bary[b]
		}
		if right {
			return pos[a] > pos[b]
		}
		return pos[a] < pos[b]
	}
	const run = 8
	for s := 0; s < count; s += run {
		end := min(count, s+run)
		for i := s + 1; i < end; i++ {
			item := list[i]
			j := i - 1
			for j >= s && before(item, list[j]) {
				list[j+1] = list[j]
				j--
			}
			list[j+1] = item
		}
	}
	from := list
	to := spare
	for width := run; width < count; width *= 2 {
		for s := 0; s < count; s += 2 * width {
			mid := min(count, s+width)
			end := min(count, s+2*width)
			i, j, k := s, mid, s
			for i < mid && j < end {
				if before(from[j], from[i]) {
					to[k] = from[j]
					j++
				} else {
					to[k] = from[i]
					i++
				}
				k++
			}
			for i < mid {
				to[k] = from[i]
				i++
				k++
			}
			for j < end {
				to[k] = from[j]
				j++
				k++
			}
		}
		from, to = to, from
	}
	if &from[0] != &list[0] {
		copy(list[:count], from[:count])
	}
}

// Ease returns the handle ratio for an S-curve, matching upstream ease().
func Ease(across, along float64) float64 {
	denom := math.Abs(across)
	if denom == 0 {
		denom = 1
	}
	return math.Max(0.25, math.Min(0.5, (4*math.Abs(along))/denom))
}

type piecesData struct {
	from   []float64
	to     []float64
	rank   []int
	lower  []int
	track  []int
	levels []int
	wide   []uint8
}

type layeredGraph struct {
	n           int
	real        int
	maxRank     int
	W           []float64
	KIND        []uint8
	RANK        []int32
	EF          []int32
	ET          []int32
	EFD         []float64
	ETD         []float64
	succStart   []int32
	succE       []int32
	predStart   []int32
	predE       []int32
	layerStart  []int32
	order       []int32
	pos         []int32
	offsets     bool
	fixed       []uint8
	GRP         []int32
	groupParent []int32
}

// Layered performs Sugiyama-style layered layout on a flat graph, matching upstream layered().
func Layered(nodes []LNode, edges []LEdge, opt LayeredOptions) LayeredResult {
	real := len(nodes)
	if real == 0 {
		return LayeredResult{}
	}
	m := len(edges)
	if real == 1 && m == 0 && nodes[0].Kind == KindNode {
		nodes[0].Rank = 0
		nodes[0].X = nodes[0].W / 2
		nodes[0].Y = nodes[0].H / 2
		return LayeredResult{Width: nodes[0].W, Height: nodes[0].H}
	}

	step := 1
	if m > 0 {
		seen := make(map[int]struct{}, m)
		for i := range edges {
			e := &edges[i]
			a := min(e.Tail, e.Head)
			b := max(e.Tail, e.Head)
			key := a*real + b
			if e.LabelW > 0 {
				step = 2
				break
			}
			if _, ok := seen[key]; ok {
				step = 2
				break
			}
			seen[key] = struct{}{}
		}
	}

	Orient(nodes, edges)
	Rank(nodes, edges, step)

	span := make([]int32, m)
	dummies := 0
	for ei := 0; ei < m; ei++ {
		e := &edges[ei]
		d := nodes[e.Head].Rank - nodes[e.Tail].Rank
		if d < 0 {
			d = -d
		}
		span[ei] = int32(d)
		if d > 1 {
			dummies += d - 1
		}
	}
	direct := make([]uint8, m)
	if dummies > maxDummies {
		var longest []int
		for ei := 0; ei < m; ei++ {
			if span[ei] > 1 {
				longest = append(longest, ei)
			}
		}
		slices.SortStableFunc(longest, func(a, b int) int {
			if span[b] != span[a] {
				if span[b] > span[a] {
					return 1
				}
				return -1
			}
			return a - b
		})
		for _, ei := range longest {
			if dummies <= maxDummies {
				break
			}
			direct[ei] = 1
			dummies -= int(span[ei]) - 1
		}
	}

	n := real + dummies
	W := make([]float64, n)
	H := make([]float64, n)
	KIND := make([]uint8, n)
	RANK := make([]int32, n)
	maxRank := 0
	for i := 0; i < real; i++ {
		node := &nodes[i]
		W[i] = node.W
		H[i] = node.H
		KIND[i] = uint8(node.Kind)
		RANK[i] = int32(node.Rank)
		if node.Rank > maxRank {
			maxRank = node.Rank
		}
	}

	segments := 0
	for ei := 0; ei < m; ei++ {
		if direct[ei] == 0 {
			segments += int(span[ei])
		}
	}
	EF := make([]int32, segments)
	ET := make([]int32, segments)
	EFD := make([]float64, segments)
	ETD := make([]float64, segments)
	firstDummy := make([]int32, m)
	for i := range firstDummy {
		firstDummy[i] = -1
	}
	heads := make([]uint8, maxRank+1)
	labelNode := make([]int32, m)
	for i := range labelNode {
		labelNode[i] = -1
	}
	spans := false
	for i := 0; i < real; i++ {
		if nodes[i].Span > 0 && nodes[i].Kind == KindNode {
			spans = true
			break
		}
	}
	var EFK, ETK []uint8
	if spans {
		EFK = make([]uint8, segments)
		ETK = make([]uint8, segments)
	}
	firstSeg := make([]int32, m)
	lastSeg := make([]int32, m)
	for i := range firstSeg {
		firstSeg[i] = -1
		lastSeg[i] = -1
	}
	KEY := make([]float64, n)
	for i := range KEY {
		KEY[i] = math.NaN()
	}
	for i := 0; i < real; i++ {
		KEY[i] = nodes[i].Key
	}
	offsets := false
	{
		next := real
		ce := 0
		for ei := 0; ei < m; ei++ {
			if direct[ei] != 0 {
				continue
			}
			e := &edges[ei]
			a, b := e.Tail, e.Head
			aDx, bDx := e.TailDx, e.HeadDx
			if e.Reversed {
				a, b = e.Head, e.Tail
				aDx, bDx = e.HeadDx, e.TailDx
			}
			if aDx != 0 || bDx != 0 {
				offsets = true
			}
			ra := int(RANK[a])
			rb := int(RANK[b])
			labelRank := -1
			if e.LabelW > 0 {
				labelRank = ra + ((rb - ra) >> 1)
				if step == 2 && rb-ra >= 4 {
					if (labelRank & 1) == 1 {
						if e.Reversed {
							labelRank++
						} else {
							labelRank--
						}
					}
				} else if step == 2 && (labelRank&1) == 0 {
					if e.Reversed {
						labelRank++
					} else {
						labelRank--
					}
				}
			}
			prev := a
			if rb-ra > 1 {
				firstDummy[ei] = int32(next)
			}
			firstSeg[ei] = int32(ce)
			if EFK != nil {
				fixedA := e.TailFixed
				if e.Reversed {
					fixedA = e.HeadFixed
				}
				if !fixedA {
					if e.Reversed {
						EFK[ce] = endArrives
					} else {
						EFK[ce] = endLeaves
					}
				}
			}
			for r := ra + 1; r < rb; r++ {
				d := next
				next++
				RANK[d] = int32(r)
				KEY[d] = KEY[a] + ((KEY[b]-KEY[a])*float64(r-ra))/float64(rb-ra)
				if r == labelRank {
					W[d] = e.LabelW
					H[d] = e.LabelH
					KIND[d] = uint8(KindLabel)
					labelNode[ei] = int32(d)
					if e.Reversed {
						heads[r] |= 2
					} else {
						heads[r] |= 1
					}
				} else {
					KIND[d] = uint8(KindDummy)
				}
				EF[ce] = int32(prev)
				ET[ce] = int32(d)
				if prev == a {
					EFD[ce] = aDx
				}
				ce++
				prev = d
			}
			EF[ce] = int32(prev)
			ET[ce] = int32(b)
			if prev == a {
				EFD[ce] = aDx
			}
			ETD[ce] = bDx
			if ETK != nil {
				fixedB := e.HeadFixed
				if e.Reversed {
					fixedB = e.TailFixed
				}
				if !fixedB {
					if e.Reversed {
						ETK[ce] = endLeaves
					} else {
						ETK[ce] = endArrives
					}
				}
			}
			lastSeg[ei] = int32(ce)
			ce++
		}
	}

	var GRP []int32
	var groupParent []int32
	if opt.Groups != nil {
		of := opt.Groups.Of
		parent := opt.Groups.Parent
		groupParent = parent
		GRP = make([]int32, n)
		copy(GRP[:real], of[:real])
		depth := func(gr int32) int {
			d := 0
			for ; gr >= 0; gr = parent[gr] {
				d++
			}
			return d
		}
		lca := func(x, y int32) int32 {
			dx := depth(x)
			dy := depth(y)
			for ; dx > dy; dx-- {
				x = parent[x]
			}
			for ; dy > dx; dy-- {
				y = parent[y]
			}
			for x != y {
				x = parent[x]
				y = parent[y]
			}
			return x
		}
		for ei := 0; ei < m; ei++ {
			if firstDummy[ei] < 0 {
				continue
			}
			e := &edges[ei]
			gr := lca(of[e.Tail], of[e.Head])
			for d, end := int(firstDummy[ei]), int(firstDummy[ei])+int(span[ei])-1; d < end; d++ {
				GRP[d] = gr
			}
		}
	}

	succStart := make([]int32, n+1)
	predStart := make([]int32, n+1)
	for e := 0; e < segments; e++ {
		succStart[EF[e]+1]++
		predStart[ET[e]+1]++
	}
	for i := 0; i < n; i++ {
		succStart[i+1] += succStart[i]
		predStart[i+1] += predStart[i]
	}
	succE := make([]int32, segments)
	predE := make([]int32, segments)
	{
		sf := slices.Clone(succStart[:n])
		pf := slices.Clone(predStart[:n])
		for e := 0; e < segments; e++ {
			succE[sf[EF[e]]] = int32(e)
			sf[EF[e]]++
			predE[pf[ET[e]]] = int32(e)
			pf[ET[e]]++
		}
	}

	layerStart := make([]int32, maxRank+2)
	for i := 0; i < n; i++ {
		layerStart[RANK[i]+1]++
	}
	for r := 0; r <= maxRank; r++ {
		layerStart[r+1] += layerStart[r]
	}
	order := make([]int32, n)
	pos := make([]int32, n)

	{
		byRank := make([]int32, n)
		fill := slices.Clone(layerStart[:maxRank+1])
		for i := 0; i < n; i++ {
			byRank[fill[RANK[i]]] = int32(i)
			fill[RANK[i]]++
		}
		copy(fill, layerStart[:maxRank+1])
		visited := make([]uint8, n)
		stack := make([]int32, 0, n)
		for k := 0; k < n; k++ {
			if visited[byRank[k]] != 0 {
				continue
			}
			stack = append(stack, byRank[k])
			for len(stack) > 0 {
				v := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if visited[v] != 0 {
					continue
				}
				visited[v] = 1
				order[fill[RANK[v]]] = v
				fill[RANK[v]]++
				for j := succStart[v+1] - 1; j >= succStart[v]; j-- {
					w := ET[succE[j]]
					if visited[w] == 0 {
						stack = append(stack, w)
					}
				}
			}
		}
	}

	sortRank := func(r int, keyFn func(v int32) float64) bool {
		s := int(layerStart[r])
		e := int(layerStart[r+1])
		if e-s < 2 {
			return false
		}
		for i := s; i < e; i++ {
			if math.IsNaN(keyFn(order[i])) {
				return false
			}
		}
		layer := slices.Clone(order[s:e])
		idx := make(map[int32]int, len(layer))
		for i, v := range layer {
			idx[v] = i
		}
		slices.SortStableFunc(layer, func(a, b int32) int {
			ka, kb := keyFn(a), keyFn(b)
			if ka < kb {
				return -1
			}
			if ka > kb {
				return 1
			}
			return idx[a] - idx[b]
		})
		copy(order[s:e], layer)
		return true
	}
	for r := 0; r <= maxRank; r++ {
		sortRank(r, func(v int32) float64 { return KEY[v] })
	}

	pinned := false
	for i := 0; i < real; i++ {
		if nodes[i].Pin != 0 {
			pinned = true
			break
		}
	}
	if pinned {
		for r := 0; r <= maxRank; r++ {
			s, e := int(layerStart[r]), int(layerStart[r+1])
			layer := slices.Clone(order[s:e])
			idx := make(map[int32]int, len(layer))
			for i, v := range layer {
				idx[v] = i
			}
			pinOf := func(v int32) int {
				if int(v) < real {
					return nodes[v].Pin
				}
				return 0
			}
			slices.SortStableFunc(layer, func(a, b int32) int {
				if pa, pb := pinOf(a), pinOf(b); pa != pb {
					return pa - pb
				}
				return idx[a] - idx[b]
			})
			copy(order[s:e], layer)
		}
	}

	fixed := make([]uint8, maxRank+1)
	hintFn := func(v int32) float64 {
		if int(v) < real && (nodes[v].Kind == KindStartPort || nodes[v].Kind == KindEndPort) {
			return nodes[v].Hint
		}
		return math.NaN()
	}
	if sortRank(0, hintFn) {
		fixed[0] = 1
	}
	if maxRank > 0 && sortRank(maxRank, hintFn) {
		fixed[maxRank] = 1
	}
	setPositions := func() {
		for r := 0; r <= maxRank; r++ {
			s := int(layerStart[r])
			for i, e := s, int(layerStart[r+1]); i < e; i++ {
				pos[order[i]] = int32(i - s)
			}
		}
	}
	setPositions()

	g := &layeredGraph{
		n: n, real: real, maxRank: maxRank,
		W: W, KIND: KIND, RANK: RANK,
		EF: EF, ET: ET, EFD: EFD, ETD: ETD,
		succStart: succStart, succE: succE,
		predStart: predStart, predE: predE,
		layerStart: layerStart, order: order, pos: pos,
		offsets: offsets, fixed: fixed, GRP: GRP, groupParent: groupParent,
	}

	crossings, declared := 0, 0
	if segments > 0 && maxRank > 0 {
		crossings, declared = reduceCrossings(g, nodes)
		setPositions()
	}
	if opt.OrderOnly {
		at := position(g, opt)
		for i := 0; i < real; i++ {
			nodes[i].X = at[i]
		}
		for ei := 0; ei < m; ei++ {
			e := &edges[ei]
			a, b := e.Tail, e.Head
			if e.Reversed {
				a, b = e.Head, e.Tail
			}
			pts := make([]float64, 0, 4+int(span[ei])*2)
			pts = append(pts, float64(RANK[a]), at[a])
			if direct[ei] == 0 && firstDummy[ei] >= 0 {
				for d, end := int(firstDummy[ei]), int(firstDummy[ei])+int(span[ei])-1; d < end; d++ {
					pts = append(pts, float64(RANK[d]), at[d])
				}
			}
			pts = append(pts, float64(RANK[b]), at[b])
			e.Points = pts
		}
		return LayeredResult{Crossings: crossings, Declared: declared}
	}

	if EFK != nil && ETK != nil {
		spread(g, nodes, EFK, ETK)
	}

	xs := position(g, opt)

	empty := emptyRanks(g)
	if EFK != nil && ETK != nil {
		free := freeEnds(g, EFK, ETK)
		alignLabels(g, nodes, xs, free, opt, empty)
		settle(g, nodes, xs, EFK, ETK, free, empty)
		snap(g, xs, empty, opt)
		for ei := 0; ei < m; ei++ {
			if direct[ei] != 0 {
				continue
			}
			e := &edges[ei]
			aDx := EFD[firstSeg[ei]]
			bDx := ETD[lastSeg[ei]]
			if e.Reversed {
				e.TailDx = bDx
				e.HeadDx = aDx
			} else {
				e.TailDx = aDx
				e.HeadDx = bDx
			}
		}
	}

	alignPorts(g, xs, empty)

	onLine := make([]uint8, n)
	if empty != nil && !opt.Tracks {
		sep := opt.EdgeSep
		if opt.Apart {
			sep = 0
		}
		straighten(g, xs, empty, firstDummy, span, sep, onLine)
	}
	if !opt.Tracks {
		pastLabels(g, xs, firstDummy, span, opt.EdgeSep, onLine)
	}

	pieceStart := make([]int32, m+1)
	var pieces *piecesData
	if opt.Tracks || (EFK != nil && !opt.Straight) {
		pieces = &piecesData{}
	}
	trackCount := make([]int32, maxRank+1)
	if pieces != nil {
		for ei := 0; ei < m; ei++ {
			pieceStart[ei] = int32(len(pieces.from))
			if direct[ei] != 0 {
				continue
			}
			d0 := int(firstDummy[ei])
			twin := false
			if d0 >= 0 {
				for d, end := d0, d0+int(span[ei])-1; d < end; d++ {
					bare := empty != nil && empty[RANK[d]] == 1
					if !opt.Tracks && bare != (onLine[d] == 1) {
						twin = true
					}
				}
			}
			if twin {
				continue
			}
			x := xs[EF[firstSeg[ei]]] + EFD[firstSeg[ei]]
			rk := int(RANK[EF[firstSeg[ei]]])
			if d0 >= 0 {
				for d, end := d0, d0+int(span[ei])-1; d < end; d++ {
					if empty != nil && empty[RANK[d]] != 0 {
						continue
					}
					pieces.from = append(pieces.from, x)
					pieces.to = append(pieces.to, xs[d])
					pieces.rank = append(pieces.rank, rk)
					pieces.lower = append(pieces.lower, d)
					x = xs[d]
					rk = int(RANK[d])
				}
			}
			pieces.from = append(pieces.from, x)
			pieces.to = append(pieces.to, xs[ET[lastSeg[ei]]]+ETD[lastSeg[ei]])
			pieces.rank = append(pieces.rank, rk)
			pieces.lower = append(pieces.lower, -1)
		}
		pieceStart[m] = int32(len(pieces.from))
	}

	portOnly := func(r int, kind Kind) bool {
		found := false
		for i := int(layerStart[r]); i < int(layerStart[r+1]); i++ {
			k := Kind(KIND[order[i]])
			if k == kind {
				found = true
			} else if k != KindDummy {
				return false
			}
		}
		return found
	}
	startRanks := 0
	if portOnly(0, KindStartPort) {
		startRanks = step
	}
	endRanks := 0
	if portOnly(maxRank, KindEndPort) {
		endRanks = step
	}
	run := make([]float64, maxRank+1)
	for e := 0; e < segments; e++ {
		across := math.Abs(xs[EF[e]] + EFD[e] - xs[ET[e]] - ETD[e])
		if across > run[RANK[EF[e]]] {
			run[RANK[EF[e]]] = across
		}
	}
	bandTop := make([]float64, maxRank+1)
	bandBottom := make([]float64, maxRank+1)
	usual := func(r int) float64 {
		if r < startRanks || r >= maxRank-endRanks {
			return opt.PortSep / float64(step)
		}
		return opt.RankSep / float64(step)
	}
	gapUnder := make([]float64, maxRank+1)
	for r := 0; r < maxRank; r++ {
		if pieces != nil {
			gapUnder[r] = usual(r)
		} else {
			gapUnder[r] = math.Max(usual(r), math.Min((maxGap*opt.RankSep)/float64(step), run[r]*minSlope))
		}
	}
	between := make([]uint8, maxRank+1)
	for i := range between {
		between[i] = 1
	}
	for i := 0; i < real; i++ {
		between[RANK[i]] = 0
	}
	for r := 1; r < maxRank; r++ {
		if opt.Tracks || between[r] == 0 || (heads[r] != 1 && heads[r] != 2) {
			continue
		}
		ref := gapUnder[r]
		if heads[r] == 1 {
			ref = gapUnder[r-1]
		}
		shift := math.Min(opt.HeadRoom/2, ref/2)
		if heads[r] == 1 {
			gapUnder[r-1] -= shift
			gapUnder[r] += shift
		} else {
			gapUnder[r-1] += shift
			gapUnder[r] -= shift
		}
	}
	inset := func(d int) float64 {
		if KIND[d] == uint8(KindDummy) && between[RANK[d]] != 0 && !opt.Tracks {
			return (bandBottom[RANK[d]] - bandTop[RANK[d]]) / 4
		}
		return 0
	}
	margin := levelMargin
	leastPitch := levelPitch
	mostPitch := levelPitch
	if opt.Tracks {
		margin = trackMargin
		leastPitch = trackPitch
		mostPitch = trackSpread
	}
	below := make([]int32, maxRank+1)
	if pieces != nil {
		room := make([]float64, maxRank+1)
		for r := 0; r < maxRank; r++ {
			if empty != nil && empty[r] != 0 {
				continue
			}
			next := r + 1
			room[r] = gapUnder[r]
			for next < maxRank && empty != nil && empty[next] != 0 {
				room[r] += gapUnder[next]
				next++
			}
			below[r] = int32(next)
		}
		pieces.wide = make([]uint8, len(pieces.from))
		for k := 0; k < len(pieces.from); k++ {
			if math.Abs(pieces.from[k]-pieces.to[k]) > levelWide*room[pieces.rank[k]] {
				pieces.wide[k] = 1
			}
		}
		tall := make([]float64, maxRank+1)
		assignTracks(pieces, trackCount, !opt.Tracks, room, tall)
		for r := 0; r < maxRank; r++ {
			if trackCount[r] > 0 {
				gapUnder[r] += math.Max(0, 2*margin+float64(trackCount[r]-1)*leastPitch-room[r])
			} else if tall[r] > 0 {
				gapUnder[r] += math.Max(0, math.Min(maxGap*opt.RankSep, tall[r])-room[r])
			}
		}
	}
	y := 0.0
	for r := 0; r <= maxRank; r++ {
		h := 0.0
		for i := int(layerStart[r]); i < int(layerStart[r+1]); i++ {
			if H[order[i]] > h {
				h = H[order[i]]
			}
		}
		bandTop[r] = y
		bandBottom[r] = y + h
		y += h + gapUnder[r]
	}
	height := y

	trackY := func(piece int, onTrack int) float64 {
		r := pieces.rank[piece]
		top := bandBottom[r]
		bottom := bandTop[below[r]]
		count := pieces.levels[piece]
		if opt.Tracks {
			count = int(trackCount[r])
		}
		pitch := 0.0
		if count > 1 {
			pitch = math.Min(mostPitch, (bottom-top-2*margin)/float64(count-1))
		}
		return (top+bottom)/2 + (float64(onTrack)-float64(count-1)/2)*pitch
	}

	minX := math.Inf(1)
	maxX := math.Inf(-1)
	for i := 0; i < n; i++ {
		half := W[i] / 2
		if xs[i]-half < minX {
			minX = xs[i] - half
		}
		if xs[i]+half > maxX {
			maxX = xs[i] + half
		}
	}

	arrives := make([]uint8, maxRank+1)
	leaves := make([]uint8, maxRank+1)
	for i := 0; i < real; i++ {
		if KIND[i] != uint8(KindNode) || EFK == nil {
			continue
		}
		if predStart[i+1] > predStart[i] {
			arrives[RANK[i]] = 1
		}
		if succStart[i+1] > succStart[i] {
			leaves[RANK[i]] = 1
		}
	}
	for i := 0; i < real; i++ {
		node := &nodes[i]
		r := node.Rank
		node.X = xs[i] - minX
		if KIND[i] == uint8(KindNode) && leaves[r] != 0 && arrives[r] == 0 {
			node.Y = bandBottom[r] - node.H/2
		} else if KIND[i] == uint8(KindNode) && arrives[r] != 0 && leaves[r] == 0 {
			node.Y = bandTop[r] + node.H/2
		} else {
			node.Y = (bandTop[r] + bandBottom[r]) / 2
		}
	}

	for ei := 0; ei < m; ei++ {
		e := &edges[ei]
		first := &nodes[e.Tail]
		last := &nodes[e.Head]
		firstDx := e.TailDx
		lastDx := e.HeadDx
		if e.Reversed {
			first = &nodes[e.Head]
			last = &nodes[e.Tail]
			firstDx = e.HeadDx
			lastDx = e.TailDx
		}
		pts := []float64{first.X + firstDx, first.Y + first.H/2}
		d0 := int(firstDummy[ei])
		if pieces != nil && pieceStart[ei+1] > pieceStart[ei] {
			for k := int(pieceStart[ei]); k < int(pieceStart[ei+1]); k++ {
				if pieces.track[k] >= 0 && (opt.Tracks || pieces.wide[k] == 1) {
					across := trackY(k, pieces.track[k])
					pts = append(pts, pieces.from[k]-minX, across, pieces.to[k]-minX, across)
				} else if pieces.track[k] > 0 {
					pts = append(pts, pieces.from[k]-minX, trackY(k, pieces.track[k]-1))
				}
				d := pieces.lower[k]
				if d < 0 {
					continue
				}
				pts = append(pts, xs[d]-minX, bandTop[RANK[d]]+inset(d))
				if bandBottom[RANK[d]] > bandTop[RANK[d]] {
					pts = append(pts, xs[d]-minX, bandBottom[RANK[d]]-inset(d))
				}
			}
		} else if d0 >= 0 {
			for d, end := d0, d0+int(span[ei])-1; d < end; d++ {
				if onLine[d] != 0 {
					continue
				}
				x := xs[d] - minX
				top := bandTop[RANK[d]]
				bottom := bandBottom[RANK[d]]
				pts = append(pts, x, top+inset(d))
				if bottom > top {
					pts = append(pts, x, bottom-inset(d))
				}
			}
		}
		pts = append(pts, last.X+lastDx, last.Y-last.H/2)
		if e.Reversed {
			for i, j := 0, len(pts)-2; i < j; i, j = i+2, j-2 {
				pts[i], pts[j] = pts[j], pts[i]
				pts[i+1], pts[j+1] = pts[j+1], pts[i+1]
			}
		}
		e.Points = pts
		ln := labelNode[ei]
		if ln >= 0 {
			e.LabelX = xs[ln] - minX
			e.LabelY = (bandTop[RANK[ln]] + bandBottom[RANK[ln]]) / 2
		} else if e.LabelW > 0 {
			e.LabelX = (pts[0] + pts[len(pts)-2]) / 2
			e.LabelY = (pts[1] + pts[len(pts)-1]) / 2
		}
	}

	return LayeredResult{Width: maxX - minX, Height: height}
}

// Orient reverses back-edges found by DFS in declaration order.
func Orient(nodes []LNode, edges []LEdge) {
	n := len(nodes)
	m := len(edges)
	start := make([]int32, n+1)
	for i := 0; i < m; i++ {
		e := &edges[i]
		e.Reversed = nodes[e.Head].Kind == KindStartPort || nodes[e.Tail].Kind == KindEndPort
		if !e.Reversed {
			start[e.Tail+1]++
		}
	}
	for i := 0; i < n; i++ {
		start[i+1] += start[i]
	}
	out := make([]int32, start[n])
	{
		fill := slices.Clone(start[:n])
		for i := 0; i < m; i++ {
			if !edges[i].Reversed {
				out[fill[edges[i].Tail]] = int32(i)
				fill[edges[i].Tail]++
			}
		}
	}
	state := make([]uint8, n)
	cursor := slices.Clone(start[:n])
	stack := make([]int32, 0, n)
	for root := 0; root < n; root++ {
		if state[root] != 0 {
			continue
		}
		stack = append(stack, int32(root))
		state[root] = 1
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			if cursor[v] < start[v+1] {
				e := &edges[out[cursor[v]]]
				cursor[v]++
				w := e.Head
				if state[w] == 1 {
					e.Reversed = true
				} else if state[w] == 0 {
					state[w] = 1
					stack = append(stack, int32(w))
				}
			} else {
				state[v] = 2
				stack = stack[:len(stack)-1]
			}
		}
	}
}

// Rank assigns ranks to nodes using longest-path ranking + tightening passes.
func Rank(nodes []LNode, edges []LEdge, step int) {
	n := len(nodes)
	m := len(edges)
	from := make([]int32, m)
	to := make([]int32, m)
	el := make([]int32, m)
	outStart := make([]int32, n+1)
	inStart := make([]int32, n+1)
	for i := 0; i < m; i++ {
		e := &edges[i]
		a, b := e.Tail, e.Head
		if e.Reversed {
			a, b = e.Head, e.Tail
		}
		from[i] = int32(a)
		to[i] = int32(b)
		ml := e.Minlen
		if ml < 1 {
			ml = 1
		}
		el[i] = int32(ml * step)
		outStart[a+1]++
		inStart[b+1]++
	}
	for i := 0; i < n; i++ {
		outStart[i+1] += outStart[i]
		inStart[i+1] += inStart[i]
	}
	outE := make([]int32, m)
	inE := make([]int32, m)
	{
		of := slices.Clone(outStart[:n])
		inf := slices.Clone(inStart[:n])
		for i := 0; i < m; i++ {
			outE[of[from[i]]] = int32(i)
			of[from[i]]++
			inE[inf[to[i]]] = int32(i)
			inf[to[i]]++
		}
	}

	r := make([]int32, n)
	for i := 0; i < n; i++ {
		if nodes[i].Kind == KindStartPort {
			r[i] = int32(-step)
		}
	}
	indeg := make([]int32, n)
	for i := 0; i < n; i++ {
		indeg[i] = inStart[i+1] - inStart[i]
	}
	topo := make([]int32, n)
	count := 0
	for i := 0; i < n; i++ {
		if indeg[i] == 0 {
			topo[count] = int32(i)
			count++
		}
	}
	for q := 0; q < count; q++ {
		v := topo[q]
		for k := outStart[v]; k < outStart[v+1]; k++ {
			ei := outE[k]
			w := to[ei]
			if r[v]+el[ei] > r[w] {
				r[w] = r[v] + el[ei]
			}
			indeg[w]--
			if indeg[w] == 0 {
				topo[count] = w
				count++
			}
		}
	}

	for pass := 0; pass < 8; pass++ {
		changed := false
		for q := count - 1; q >= 0; q-- {
			v := topo[q]
			ins := inStart[v+1] - inStart[v]
			outs := outStart[v+1] - outStart[v]
			if ins == 0 && outs == 0 {
				continue
			}
			lo := math.Inf(-1)
			hi := math.Inf(1)
			for k := inStart[v]; k < inStart[v+1]; k++ {
				ei := inE[k]
				cand := float64(r[from[ei]] + el[ei])
				if cand > lo {
					lo = cand
				}
			}
			for k := outStart[v]; k < outStart[v+1]; k++ {
				ei := outE[k]
				cand := float64(r[to[ei]] - el[ei])
				if cand < hi {
					hi = cand
				}
			}
			next := r[v]
			if outs > ins && !math.IsInf(hi, 1) {
				next = int32(hi)
			} else if ins > outs && !math.IsInf(lo, -1) {
				next = int32(lo)
			}
			if next != r[v] {
				r[v] = next
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	minR := int32(math.MaxInt32)
	maxR := int32(math.MinInt32)
	startPorts := false
	for i := 0; i < n; i++ {
		kind := nodes[i].Kind
		if kind == KindStartPort {
			startPorts = true
		}
		if kind == KindStartPort || kind == KindEndPort {
			continue
		}
		if r[i] < minR {
			minR = r[i]
		}
		if r[i] > maxR {
			maxR = r[i]
		}
	}
	if minR == math.MaxInt32 {
		minR = 0
		maxR = 0
	}
	for i := 0; i < n; i++ {
		if nodes[i].Kind == KindStartPort {
			r[i] = minR - int32(step)
		} else if nodes[i].Kind == KindEndPort {
			r[i] = maxR + int32(step)
		}
	}
	if startPorts {
		minR -= int32(step)
	}
	for i := 0; i < n; i++ {
		nodes[i].Rank = int(r[i] - minR)
	}
}

func sideEnds(g *layeredGraph, v, side int, span float64, kinds []uint8, ids *[]int32, room *[]float64) float64 {
	start := g.succStart
	list := g.succE
	other := g.ET
	if side == 0 {
		start = g.predStart
		list = g.predE
		other = g.EF
	}
	pos := g.pos
	for k := start[v]; k < start[v+1]; k++ {
		if kinds[list[k]] != endHeld {
			*ids = append(*ids, list[k])
		}
	}
	if len(*ids) < 2 {
		return 0
	}
	slices.SortStableFunc(*ids, func(a, b int32) int {
		if pos[other[a]] != pos[other[b]] {
			return int(pos[other[a]] - pos[other[b]])
		}
		return int(a - b)
	})
	*room = make([]float64, len(*ids))
	fill := func(share func(leaves, same bool) float64) float64 {
		total := 0.0
		(*room)[0] = 0
		for k := 1; k < len(*ids); k++ {
			same := kinds[(*ids)[k]] == kinds[(*ids)[k-1]]
			(*room)[k] = share(same && kinds[(*ids)[k]] == endLeaves, same)
			total += (*room)[k]
		}
		return total
	}
	total := fill(func(bool, bool) float64 { return 1 })
	if span/total < minPitch {
		total = fill(func(leaves, _ bool) float64 {
			if leaves {
				return 0.5
			}
			return 1
		})
	}
	if span/total < minPitch {
		total = fill(func(_, same bool) float64 {
			if same {
				return 0
			}
			return 1
		})
	}
	if total == 0 {
		return 0
	}
	pitch := math.Min(portPitch, span/total)
	for k := 1; k < len(*ids); k++ {
		(*room)[k] *= pitch
	}
	return total * pitch
}

func spread(g *layeredGraph, nodes []LNode, EFK, ETK []uint8) {
	for v := 0; v < g.real; v++ {
		span := math.Min(nodes[v].Span, g.W[v])
		if span <= 0 || nodes[v].Kind != KindNode {
			continue
		}
		for side := 0; side < 2; side++ {
			var ids []int32
			var room []float64
			kinds := EFK
			dx := g.EFD
			if side == 0 {
				kinds = ETK
				dx = g.ETD
			}
			total := sideEnds(g, v, side, span, kinds, &ids, &room)
			if total == 0 {
				continue
			}
			at := -total / 2
			for k, id := range ids {
				at += room[k]
				dx[id] = at
			}
		}
	}
}

func follow(g *layeredGraph, empty []uint8, e int32, side int) int32 {
	if empty == nil {
		return e
	}
	for hops := 0; hops < 100000; hops++ {
		u := g.ET[e]
		if side == 0 {
			u = g.EF[e]
		}
		if g.KIND[u] != uint8(KindDummy) || empty[g.RANK[u]] == 0 {
			break
		}
		if side == 0 {
			e = g.predE[g.predStart[u]]
		} else {
			e = g.succE[g.succStart[u]]
		}
	}
	return e
}

func alignPorts(g *layeredGraph, xs []float64, empty []uint8) {
	pairs := [2]struct {
		r    int
		kind Kind
	}{{0, KindStartPort}, {g.maxRank, KindEndPort}}
	for _, p := range pairs {
		s := int(g.layerStart[p.r])
		end := int(g.layerStart[p.r+1])
		to := make([]float64, 0, end-s)
		for i := s; i < end; i++ {
			v := g.order[i]
			start := p.kind == KindStartPort
			deg := g.predStart[v+1] - g.predStart[v]
			if start {
				deg = g.succStart[v+1] - g.succStart[v]
			}
			if Kind(g.KIND[v]) != p.kind || deg != 1 {
				break
			}
			var e int32
			var at float64
			if start {
				e = follow(g, empty, g.succE[g.succStart[v]], 1)
				at = xs[g.ET[e]] + g.ETD[e]
			} else {
				e = follow(g, empty, g.predE[g.predStart[v]], 0)
				at = xs[g.EF[e]] + g.EFD[e]
			}
			if len(to) > 0 && at < to[len(to)-1]+twinEps {
				break
			}
			to = append(to, at)
		}
		if len(to) == 0 || len(to) != end-s {
			continue
		}
		for i := s; i < end; i++ {
			xs[g.order[i]] = to[i-s]
		}
	}
}

func freeEnds(g *layeredGraph, EFK, ETK []uint8) [2][]int32 {
	free := [2][]int32{make([]int32, g.n), make([]int32, g.n)}
	for e := range g.EF {
		if ETK[e] != endHeld {
			free[0][g.ET[e]]++
		}
		if EFK[e] != endHeld {
			free[1][g.EF[e]]++
		}
	}
	return free
}

func alignLabels(g *layeredGraph, nodes []LNode, xs []float64, free [2][]int32, opt LayeredOptions, empty []uint8) {
	sep := opt.EdgeSep
	placed := func(v int32) bool {
		return g.KIND[v] == uint8(KindLabel) || (g.KIND[v] == uint8(KindDummy) && !(empty != nil && empty[g.RANK[v]] == 1))
	}
	endOf := func(e int32, side int) (float64, int32) {
		u := g.ET[e]
		x := xs[u] + g.ETD[e]
		if side == 0 {
			u = g.EF[e]
			x = xs[u] + g.EFD[e]
		}
		var cnt int32
		if int(u) < g.real && nodes[u].Kind == KindNode {
			cnt = free[1-side][u]
		}
		return x, cnt
	}
	roomOf := func(v int32) (float64, float64) {
		s := int(g.layerStart[g.RANK[v]])
		i := s + int(g.pos[v])
		clearDist := func(other int32) float64 {
			extra := sep / 2
			if g.KIND[other] == uint8(KindNode) {
				extra = opt.NodeSep/2 + sep/2
			} else if g.KIND[other] == g.KIND[v] {
				extra = sep
			}
			return g.W[other]/2 + g.W[v]/2 + extra
		}
		lo := math.Inf(-1)
		if i > s {
			lo = xs[g.order[i-1]] + clearDist(g.order[i-1])
		}
		hi := math.Inf(1)
		if i+1 < int(g.layerStart[g.RANK[v]+1]) {
			hi = xs[g.order[i+1]] - clearDist(g.order[i+1])
		}
		return lo, hi
	}
	choose := func(x, upX float64, upCnt int32, downX float64, downCnt int32, lo, hi float64) float64 {
		var upFirst bool
		if upCnt != downCnt {
			upFirst = upCnt < downCnt
		} else {
			upFirst = math.Abs(upX-x) <= math.Abs(downX-x)
		}
		c0, c1 := downX, upX
		if upFirst {
			c0, c1 = upX, downX
		}
		if c0 >= lo && c0 <= hi {
			return c0
		}
		if c1 >= lo && c1 <= hi {
			return c1
		}
		return math.Max(lo, math.Min(hi, c0))
	}
	done := make([]uint8, g.n)
	var chain []int32
	for r := 1; r < g.maxRank; r++ {
		for i := int(g.layerStart[r]); i < int(g.layerStart[r+1]); i++ {
			v0 := g.order[i]
			if !placed(v0) || done[v0] != 0 {
				continue
			}
			top := v0
			for isDummyKind(g.KIND[g.EF[g.predE[g.predStart[top]]]]) {
				top = g.EF[g.predE[g.predStart[top]]]
			}
			bottom := top
			lo := math.Inf(-1)
			hi := math.Inf(1)
			chain = chain[:0]
			for d := top; isDummyKind(g.KIND[d]); d = g.ET[g.succE[g.succStart[d]]] {
				bottom = d
				if !placed(d) {
					continue
				}
				done[d] = 1
				chain = append(chain, d)
				least, most := roomOf(d)
				if least > lo {
					lo = least
				}
				if most < hi {
					hi = most
				}
			}
			if lo <= hi {
				ux, uc := endOf(g.predE[g.predStart[top]], 0)
				dx, dc := endOf(g.succE[g.succStart[bottom]], 1)
				x := choose(xs[chain[0]], ux, uc, dx, dc, lo, hi)
				for _, d := range chain {
					xs[d] = x
				}
				continue
			}
			for _, d := range chain {
				least, most := roomOf(d)
				if least > most {
					continue
				}
				ux, uc := endOf(follow(g, empty, g.predE[g.predStart[d]], 0), 0)
				dx, dc := endOf(follow(g, empty, g.succE[g.succStart[d]], 1), 1)
				xs[d] = choose(xs[d], ux, uc, dx, dc, least, most)
			}
		}
	}
}

func settle(g *layeredGraph, nodes []LNode, xs []float64, EFK, ETK []uint8, free [2][]int32, empty []uint8) {
	wanted := func(e int32, side, v int, span float64, again bool) float64 {
		if free[side][v] < 2 {
			return 0
		}
		e = follow(g, empty, e, side)
		u := g.ET[e]
		point := xs[u] + g.ETD[e]
		if side == 0 {
			u = g.EF[e]
			point = xs[u] + g.EFD[e]
		}
		if again && math.Abs(point-xs[v]) <= span/2+inLineEps {
			return math.Max(-span/2, math.Min(span/2, point-xs[v]))
		}
		middle := point
		width := 0.0
		otherKinds := ETK
		if side == 0 {
			otherKinds = EFK
		}
		if int(u) < g.real && nodes[u].Kind == KindNode && otherKinds[e] != endHeld && free[1-side][u] >= 2 {
			width = math.Max(0, math.Min(nodes[u].Span, g.W[u]))
			if width > 0 {
				middle = xs[u]
			}
		}
		lo := math.Max(xs[v]-span/2, middle-width/2)
		hi := math.Min(xs[v]+span/2, middle+width/2)
		if lo > hi+inLineEps {
			lean := math.Max(0, span/2-leanClear)
			return math.Max(-lean, math.Min(lean, point-xs[v]))
		}
		place := (xs[v]*width + middle*span) / (width + span)
		return math.Max(lo, math.Min(hi, place)) - xs[v]
	}

	type sideInfo struct {
		v    int
		side int
		span float64
		ids  []int32
		room []float64
		all  []int32
	}
	var sides []sideInfo
	for v := 0; v < g.real; v++ {
		span := math.Min(nodes[v].Span, g.W[v])
		if span <= 0 || nodes[v].Kind != KindNode {
			continue
		}
		for side := 0; side < 2; side++ {
			other := g.ET
			start := g.succStart
			list := g.succE
			kinds := EFK
			if side == 0 {
				other = g.EF
				start = g.predStart
				list = g.predE
				kinds = ETK
			}
			var ids []int32
			var room []float64
			sideEnds(g, v, side, span, kinds, &ids, &room)
			if len(ids) == 0 {
				continue
			}
			if len(ids) == 1 {
				room = []float64{0}
			}
			all := make([]int32, 0, start[v+1]-start[v])
			for k := start[v]; k < start[v+1]; k++ {
				all = append(all, list[k])
			}
			slices.SortStableFunc(all, func(a, b int32) int {
				if g.pos[other[a]] != g.pos[other[b]] {
					return int(g.pos[other[a]] - g.pos[other[b]])
				}
				return int(a - b)
			})
			sides = append(sides, sideInfo{v: v, side: side, span: span, ids: ids, room: room, all: all})
		}
	}

	for pass, moved := 0, true; moved && pass < 6; pass++ {
		moved = false
		for _, si := range sides {
			kinds := EFK
			dx := g.EFD
			if si.side == 0 {
				kinds = ETK
				dx = g.ETD
			}
			k := 0
			lo := -si.span / 2
			for i := 0; i <= len(si.all); i++ {
				held := i < len(si.all) && kinds[si.all[i]] == endHeld
				if i < len(si.all) && !held {
					continue
				}
				size := 0
				for j := i - 1; j >= 0 && kinds[si.all[j]] != endHeld; j-- {
					size++
				}
				hi := si.span / 2
				if held {
					hi = dx[si.all[i]] - portPitch
				}
				if size > 0 {
					var sum []float64
					var count []int
					before := 0.0
					for j := 0; j < size; j++ {
						if j > 0 {
							before += si.room[k+j]
						}
						sum = append(sum, wanted(si.ids[k+j], si.side, si.v, si.span, pass > 0)-before)
						count = append(count, 1)
						together := j > 0 && si.room[k+j] == 0
						for len(sum) > 1 && (together || sum[len(sum)-2]/float64(count[len(count)-2]) > sum[len(sum)-1]/float64(count[len(count)-1])) {
							together = false
							top := sum[len(sum)-1]
							sum = sum[:len(sum)-1]
							pooled := count[len(count)-1]
							count = count[:len(count)-1]
							sum[len(sum)-1] += top
							count[len(count)-1] += pooled
						}
					}
					total := before
					j := 0
					before = 0
					for b := range sum {
						var level float64
						if hi-total < lo {
							level = (lo + hi - total) / 2
						} else {
							level = math.Max(lo, math.Min(hi-total, sum[b]/float64(count[b])))
						}
						for c := 0; c < count[b]; c, j = c+1, j+1 {
							if j > 0 {
								before += si.room[k+j]
							}
							if math.Abs(dx[si.ids[k+j]]-level-before) > 0.01 {
								moved = true
							}
							dx[si.ids[k+j]] = level + before
						}
					}
					k += size
				}
				if held {
					lo = dx[si.all[i]] + portPitch
				}
			}
		}
	}
}

func snap(g *layeredGraph, xs []float64, empty []uint8, opt LayeredOptions) {
	passed := func(u int32) bool {
		return empty != nil && g.KIND[u] == uint8(KindDummy) && empty[g.RANK[u]] == 1
	}
	var a, b []int32
	var da, db []float64
	for e := range g.EF {
		if passed(g.EF[e]) {
			continue
		}
		f := follow(g, empty, int32(e), 1)
		a = append(a, g.EF[e])
		b = append(b, g.ET[f])
		da = append(da, g.EFD[e])
		db = append(db, g.ETD[f])
	}
	off := func(k int) float64 {
		return xs[b[k]] + db[k] - xs[a[k]] - da[k]
	}
	block := make([]int32, g.n)
	members := make([][]int32, g.n)
	for i := 0; i < g.n; i++ {
		block[i] = int32(i)
		members[i] = []int32{int32(i)}
	}
	join := func(x, y int32) {
		keep := block[x]
		drop := block[y]
		if keep == drop {
			return
		}
		if len(members[keep]) < len(members[drop]) {
			keep, drop = drop, keep
		}
		for _, v := range members[drop] {
			block[v] = keep
			members[keep] = append(members[keep], v)
		}
		members[drop] = nil
	}
	var near []int
	for k := range a {
		d := math.Abs(off(k))
		if d < 0.01 {
			join(a[k], b[k])
		} else if d <= bendSnap {
			near = append(near, k)
		}
	}
	if len(near) == 0 {
		return
	}
	slices.SortStableFunc(near, func(x, y int) int {
		dx, dy := math.Abs(off(x)), math.Abs(off(y))
		if dx < dy {
			return -1
		}
		if dx > dy {
			return 1
		}
		return x - y
	})
	gap := func(v int32) float64 { return halfRoom(g, opt, v) }
	free := func(id int32, shift float64) bool {
		for _, v := range members[id] {
			s := int(g.layerStart[g.RANK[v]])
			end := int(g.layerStart[g.RANK[v]+1])
			i := s + int(g.pos[v])
			if i > s && block[g.order[i-1]] != id && xs[v]+shift-xs[g.order[i-1]] < gap(v)+gap(g.order[i-1])-0.01 {
				return false
			}
			if i+1 < end && block[g.order[i+1]] != id && xs[g.order[i+1]]-xs[v]-shift < gap(v)+gap(g.order[i+1])-0.01 {
				return false
			}
		}
		return true
	}
	for _, k := range near {
		d := off(k)
		if math.Abs(d) < 0.01 {
			join(a[k], b[k])
			continue
		}
		if math.Abs(d) > bendSnap || block[a[k]] == block[b[k]] {
			continue
		}
		upper := block[a[k]]
		lower := block[b[k]]
		first, second := lower, upper
		if len(members[upper]) <= len(members[lower]) {
			first, second = upper, lower
		}
		for _, id := range [2]int32{first, second} {
			shift := -d
			if id == upper {
				shift = d
			}
			if math.Abs(d) > snapLimit {
				allDummy := true
				for _, v := range members[id] {
					if g.KIND[v] != uint8(KindDummy) {
						allDummy = false
						break
					}
				}
				if !allDummy {
					continue
				}
			}
			if !free(id, shift) {
				continue
			}
			for _, v := range members[id] {
				xs[v] += shift
			}
			join(a[k], b[k])
			break
		}
	}
}

func emptyRanks(g *layeredGraph) []uint8 {
	empty := make([]uint8, g.maxRank+1)
	anyEmpty := false
	for r := 1; r < g.maxRank; r++ {
		only := g.layerStart[r+1] > g.layerStart[r]
		for i := int(g.layerStart[r]); only && i < int(g.layerStart[r+1]); i++ {
			if g.KIND[g.order[i]] != uint8(KindDummy) {
				only = false
			}
		}
		if only {
			empty[r] = 1
			anyEmpty = true
		}
	}
	if !anyEmpty {
		return nil
	}
	return empty
}

func assignTracks(pieces *piecesData, trackCount []int32, curved bool, room, tall []float64) {
	from := pieces.from
	to := pieces.to
	rank := pieces.rank
	wide := pieces.wide
	total := len(from)
	pieces.track = make([]int, total)
	pieces.levels = make([]int, total)
	byRank := core.NewMap[int, []int]()
	for k := 0; k < total; k++ {
		pieces.track[k] = -1
		if math.Abs(from[k]-to[k]) < inLineEps {
			continue
		}
		list, _ := byRank.Get(rank[k])
		byRank.Set(rank[k], append(list, k))
	}
	if byRank.Len() == 0 {
		return
	}
	LO := make([]float64, total)
	HI := make([]float64, total)
	for k := 0; k < total; k++ {
		LO[k] = math.Min(from[k], to[k])
		HI[k] = math.Max(from[k], to[k])
	}
	within := func(x float64, k int) int {
		if x >= LO[k]-inLineEps && x <= HI[k]+inLineEps {
			return 1
		}
		return 0
	}
	mates := func(a, b int) bool {
		return math.Abs(from[a]-from[b]) < inLineEps || math.Abs(to[a]-to[b]) < inLineEps
	}
	overlap := func(a, b int) bool {
		return LO[a] < HI[b]-inLineEps && LO[b] < HI[a]-inLineEps
	}
	clash := func(a, b int) bool { return overlap(a, b) && !mates(a, b) }
	meet := func(a, b int) bool {
		return overlap(a, b) || within(to[a], b)+within(from[b], a)+within(to[b], a)+within(from[a], b) > 0
	}
	crossingsCount := func(a, b int) int { return within(to[a], b) + within(from[b], a) }
	nearPairs := func(list []int) []int {
		byLo := make([]int, len(list))
		for i := range byLo {
			byLo[i] = i
		}
		slices.SortStableFunc(byLo, func(a, b int) int {
			la, lb := LO[list[a]], LO[list[b]]
			if la < lb {
				return -1
			}
			if la > lb {
				return 1
			}
			return 0
		})
		var pairs []int
		for x := 0; x < len(byLo); x++ {
			i := byLo[x]
			reach := HI[list[i]] + 4*inLineEps
			for y := x + 1; y < len(byLo) && LO[list[byLo[y]]] <= reach; y++ {
				j := byLo[y]
				pairs = append(pairs, min(i, j), max(i, j))
			}
		}
		return pairs
	}

	lay := func(list []int) int {
		slices.SortStableFunc(list, func(a, b int) int {
			da := HI[a] - LO[a]
			db := HI[b] - LO[b]
			if db != da {
				if db > da {
					return 1
				}
				return -1
			}
			if LO[a] != LO[b] {
				if LO[a] < LO[b] {
					return -1
				}
				return 1
			}
			return a - b
		})
		count := len(list)
		var above [][]int
		group := make([]int, count)
		for i := range group {
			group[i] = i
		}
		find := func(i int) int {
			for group[i] != i {
				group[i] = group[group[i]]
				i = group[i]
			}
			return i
		}
		weighed := count <= maxWeighed
		var pairs []int
		var clashes [][]int
		if weighed {
			pairs = nearPairs(list)
			clashes = make([][]int, count)
			for p := 0; p < len(pairs); p += 2 {
				i, j := pairs[p], pairs[p+1]
				if !clash(list[i], list[j]) {
					continue
				}
				clashes[i] = append(clashes[i], j)
				clashes[j] = append(clashes[j], i)
			}
		}
		sequence := make([]int, count)
		for i := range sequence {
			sequence[i] = i
		}
		if weighed {
			waiting := make([]int32, count)
			above = make([][]int, count)
			after := make([][]int, count)
			for p := 0; p < len(pairs); p += 2 {
				i, j := pairs[p], pairs[p+1]
				a, b := list[i], list[j]
				if !meet(a, b) {
					continue
				}
				group[find(i)] = find(j)
				ab := crossingsCount(a, b)
				ba := crossingsCount(b, a)
				if ab == ba {
					continue
				}
				first, second := j, i
				if ab < ba {
					first, second = i, j
				}
				above[second] = append(above[second], first)
				after[first] = append(after[first], second)
				waiting[second]++
			}
			placed := make([]uint8, count)
			sequence = sequence[:0]
			for done := 0; done < count; done++ {
				pick := -1
				for i := 0; i < count; i++ {
					if placed[i] != 0 {
						continue
					}
					if pick < 0 || waiting[i] < waiting[pick] {
						pick = i
					}
					if waiting[i] == 0 {
						break
					}
				}
				placed[pick] = 1
				sequence = append(sequence, pick)
				for _, j := range after[pick] {
					waiting[j]--
				}
			}
		}
		taken := make(map[int]struct{})
		var onTrack [][]int
		rows := 0
		for _, at := range sequence {
			k := list[at]
			t := 0
			if at < len(above) {
				for _, i := range above[at] {
					if pieces.track[list[i]] >= t {
						t = pieces.track[list[i]] + 1
					}
				}
			}
			if weighed {
				clear(taken)
				for _, i := range clashes[at] {
					taken[pieces.track[list[i]]] = struct{}{}
				}
				for {
					if _, ok := taken[t]; !ok {
						break
					}
					t++
				}
			} else {
				for t < len(onTrack) {
					hit := false
					for _, other := range onTrack[t] {
						if clash(k, other) {
							hit = true
							break
						}
					}
					if !hit {
						break
					}
					t++
				}
				for len(onTrack) <= t {
					onTrack = append(onTrack, nil)
				}
				onTrack[t] = append(onTrack[t], k)
			}
			pieces.track[k] = t
			if t >= rows {
				rows = t + 1
			}
		}
		first := make([]int, count)
		last := make([]int, count)
		for i := range first {
			first[i] = rows
			last[i] = -1
		}
		for i := 0; i < count; i++ {
			root := find(i)
			if pieces.track[list[i]] < first[root] {
				first[root] = pieces.track[list[i]]
			}
			if pieces.track[list[i]] > last[root] {
				last[root] = pieces.track[list[i]]
			}
		}
		for i := 0; i < count; i++ {
			root := find(i)
			pieces.levels[list[i]] = last[root] - first[root] + 1
			if curved {
				pieces.track[list[i]] -= first[root]
			}
		}
		return rows
	}

	var lineA [2*curveSamples + 2]float64
	var lineB [2*curveSamples + 2]float64
	sample := func(k int, h float64, out *[2*curveSamples + 2]float64) {
		c := Ease(to[k]-from[k], h)
		for i := 0; i <= curveSamples; i++ {
			t := float64(i) / float64(curveSamples)
			u := 1 - t
			out[2*i] = from[k] + (to[k]-from[k])*t*t*(3-2*t)
			out[2*i+1] = h * (3*c*t*u*u + 3*(1-c)*t*t*u + t*t*t)
		}
	}
	reaches := func(points, line *[2*curveSamples + 2]float64, limit float64) bool {
		bound := limit * limit * (1 + 1e-9)
		for i := 0; i <= curveSamples; i++ {
			px := points[2*i]
			py := points[2*i+1]
			for j := 0; j < curveSamples; j++ {
				dx := line[2*j+2] - line[2*j]
				dy := line[2*j+3] - line[2*j+1]
				denom := dx*dx + dy*dy
				if denom == 0 {
					denom = 1
				}
				t := math.Max(0, math.Min(1, ((px-line[2*j])*dx+(py-line[2*j+1])*dy)/denom))
				ex := px - line[2*j] - t*dx
				ey := py - line[2*j+1] - t*dy
				if ex*ex+ey*ey < bound && math.Hypot(ex, ey) < limit {
					return true
				}
			}
		}
		return false
	}
	near := func(a, b int, height, limit float64) bool {
		h := math.Max(height/2, height-2*levelLead)
		sample(a, h, &lineA)
		sample(b, h, &lineB)
		return reaches(&lineA, &lineB, limit) || reaches(&lineB, &lineA, limit)
	}

	for _, entry := range byRank.Entries() {
		r := entry.Key
		all := entry.Value
		if !curved {
			trackCount[r] = int32(lay(all))
			continue
		}
		if len(all) > maxWeighed {
			continue
		}
		var far []int
		for _, k := range all {
			if wide[k] == 1 {
				far = append(far, k)
			}
		}
		lay(far)
		level := make(map[int]bool)
		for _, k := range far {
			if pieces.levels[k] > 1 {
				level[k] = true
			}
		}
		pairs := nearPairs(all)
		for p := 0; p < len(pairs); p += 2 {
			a := all[pairs[p]]
			b := all[pairs[p+1]]
			if (level[a] && level[b]) || !clash(a, b) || (from[a] < to[a]) != (from[b] < to[b]) {
				continue
			}
			lim := levelTouch
			if wide[a] == 1 || wide[b] == 1 {
				lim = levelClear
			}
			if near(a, b, room[r], lim) {
				level[a] = true
				level[b] = true
			}
		}
		for _, k := range far {
			pieces.track[k] = -1
			pieces.levels[k] = 0
		}
		if len(level) == 0 {
			continue
		}
		crossing := 0
		alongside := 0
		beside := make(map[int]bool)
		for p := 0; p < len(pairs); p += 2 {
			a := all[pairs[p]]
			b := all[pairs[p+1]]
			if level[a] && level[b] {
				if !overlap(a, b) {
					continue
				}
				if (from[a] < to[a]) != (from[b] < to[b]) {
					crossing++
				} else if !mates(a, b) {
					alongside++
				}
			} else if (level[a] || level[b]) && meet(a, b) {
				beside[a] = true
				beside[b] = true
			}
		}
		if crossing > alongside {
			for _, k := range all {
				if v := (HI[k] - LO[k]) * crossedSlope; v > tall[r] {
					tall[r] = v
				}
			}
			continue
		}
		var members []int
		for _, k := range all {
			if level[k] || (wide[k] != 1 && beside[k]) {
				members = append(members, k)
			}
		}
		lay(members)
		most := 0
		for _, k := range members {
			if pieces.levels[k] > most {
				most = pieces.levels[k]
			}
		}
		trackCount[r] = int32(most)
	}
}

func straighten(g *layeredGraph, xs []float64, empty []uint8, firstDummy, span []int32, sep float64, onLine []uint8) {
	want := make([]float64, len(xs))
	from := make([]float64, len(xs))
	to := make([]float64, len(xs))
	for ei := range firstDummy {
		d0 := int(firstDummy[ei])
		if d0 < 0 {
			continue
		}
		end := d0 + int(span[ei]) - 1
		base := int(g.RANK[d0])
		for d := d0; d < end; d++ {
			if empty[base+d-d0] == 0 {
				continue
			}
			last := d
			for last+1 < end && empty[base+last+1-d0] != 0 {
				last++
			}
			above := g.predE[g.predStart[d]]
			below := g.succE[g.succStart[last]]
			x0 := xs[g.EF[above]] + g.EFD[above]
			x1 := xs[g.ET[below]] + g.ETD[below]
			steps := float64(last - d + 2)
			for k := d; k <= last; k++ {
				want[k] = x0 + ((x1-x0)*float64(k-d+1))/steps
				from[k] = x0
				to[k] = x1
			}
			d = last
		}
	}

	var twins []int32
	for r := 1; r < g.maxRank; r++ {
		if empty[r] == 0 {
			continue
		}
		s := int(g.layerStart[r])
		end := int(g.layerStart[r+1])
		row := slices.Clone(g.order[s:end])
		slices.SortStableFunc(row, func(a, b int32) int {
			if from[a] != from[b] {
				if from[a] < from[b] {
					return -1
				}
				return 1
			}
			if to[a] != to[b] {
				if to[a] < to[b] {
					return -1
				}
				return 1
			}
			return int(a - b)
		})
		for i := 0; i < len(row); {
			twins = twins[:0]
			j := i
			for ; j < len(row) && math.Abs(from[row[j]]-from[row[i]]) < twinEps && math.Abs(to[row[j]]-to[row[i]]) < twinEps; j++ {
				twins = append(twins, row[j])
			}
			slices.SortStableFunc(twins, func(a, b int32) int { return int(g.pos[a] - g.pos[b]) })
			for k, d := range twins {
				xs[d] = want[d] + (float64(k)-float64(len(twins)-1)/2)*sep
				if len(twins) == 1 || sep == 0 {
					onLine[d] = 1
				}
			}
			i = j
		}
	}
}

func pastLabels(g *layeredGraph, xs []float64, firstDummy, span []int32, clearDist float64, onLine []uint8) {
	labelled := make([]uint8, g.maxRank+1)
	anyLbl := false
	for r := 1; r < g.maxRank; r++ {
		labels := false
		others := false
		for i := int(g.layerStart[r]); i < int(g.layerStart[r+1]); i++ {
			kind := Kind(g.KIND[g.order[i]])
			if kind == KindLabel {
				labels = true
			} else if kind != KindDummy {
				others = true
			}
		}
		if labels && !others {
			labelled[r] = 1
			anyLbl = true
		}
	}
	if !anyLbl {
		return
	}
	for ei := range firstDummy {
		d0 := int(firstDummy[ei])
		if d0 < 0 {
			continue
		}
		for d, end := d0, d0+int(span[ei])-1; d < end; d++ {
			if g.KIND[d] != uint8(KindDummy) || labelled[g.RANK[d]] == 0 {
				continue
			}
			first := d
			last := d
			for first > d0 && onLine[first-1] != 0 {
				first--
			}
			for last+1 < end && onLine[last+1] != 0 {
				last++
			}
			above := g.predE[g.predStart[first]]
			below := g.succE[g.succStart[last]]
			fromX := xs[g.EF[above]] + g.EFD[above]
			toX := xs[g.ET[below]] + g.ETD[below]
			lo := math.Min(fromX, toX) - clearDist
			hi := math.Max(fromX, toX) + clearDist
			free := true
			r := g.RANK[d]
			for i := int(g.layerStart[r]); free && i < int(g.layerStart[r+1]); i++ {
				label := g.order[i]
				if g.KIND[label] == uint8(KindLabel) && xs[label]+g.W[label]/2 > lo && xs[label]-g.W[label]/2 < hi {
					free = false
				}
			}
			if !free {
				continue
			}
			onLine[d] = 1
			steps := float64(last - first + 2)
			for k := first; k <= last; k++ {
				xs[k] = fromX + ((toX-fromX)*float64(k-first+1))/steps
			}
		}
	}
}

func reduceCrossings(g *layeredGraph, nodes []LNode) (int, int) {
	n, real, maxRank := g.n, g.real, g.maxRank
	widest := 0
	for r := 0; r <= maxRank; r++ {
		if w := int(g.layerStart[r+1] - g.layerStart[r]); w > widest {
			widest = w
		}
	}
	if widest < 2 {
		return 0, 0
	}
	var place, placeIn, places []int32
	leaving := g.succE
	var mixed []uint8
	if g.offsets {
		place = make([]int32, len(g.EF))
		placeIn = make([]int32, len(g.EF))
		places = make([]int32, n)
		leaving = slices.Clone(g.succE)
		mixed = make([]uint8, n)
		arriving := slices.Clone(g.predE)
		byOffset := func(list []int32, from, to int32, dx []float64) bool {
			for k := from + 1; k < to; k++ {
				if dx[list[k]] == dx[list[from]] {
					continue
				}
				sub := list[from:to]
				slices.SortStableFunc(sub, func(a, b int32) int {
					if dx[a] < dx[b] {
						return -1
					}
					if dx[a] > dx[b] {
						return 1
					}
					return 0
				})
				return true
			}
			return false
		}
		for v := 0; v < n; v++ {
			places[v] = 1
			if byOffset(arriving, g.predStart[v], g.predStart[v+1], g.ETD) {
				for k := g.predStart[v] + 1; k < g.predStart[v+1]; k++ {
					if g.ETD[arriving[k]] != g.ETD[arriving[k-1]] {
						places[v]++
					}
					placeIn[arriving[k]] = places[v] - 1
				}
			}
			if byOffset(leaving, g.succStart[v], g.succStart[v+1], g.EFD) {
				mixed[v] = 1
			}
		}
	}
	size := 1
	limit := widest
	if place != nil {
		limit = widest + len(g.EF)
	}
	for size < limit {
		size <<= 1
	}
	tree := make([]int32, 2*size)
	targets := make([]int32, len(g.EF))

	count := func() int {
		total := 0
		for r := 0; r < maxRank; r++ {
			southLen := int(g.layerStart[r+2] - g.layerStart[r+1])
			if place != nil {
				var next int32
				for i := int(g.layerStart[r+1]); i < int(g.layerStart[r+2]); i++ {
					v := g.order[i]
					for k := g.predStart[v]; k < g.predStart[v+1]; k++ {
						place[g.predE[k]] = next + placeIn[g.predE[k]]
					}
					next += places[v]
				}
				southLen = int(next)
			}
			if southLen < 2 {
				continue
			}
			t := 0
			for i := int(g.layerStart[r]); i < int(g.layerStart[r+1]); i++ {
				v := g.order[i]
				from := int(g.succStart[v])
				to := int(g.succStart[v+1])
				t0 := t
				for k := from; k < to; k++ {
					if place != nil {
						targets[t] = place[leaving[k]]
					} else {
						targets[t] = g.pos[g.ET[g.succE[k]]]
					}
					t++
				}
				d := t - t0
				if d < 2 {
					continue
				}
				if place != nil && mixed[v] != 0 {
					for a := t0 + 1; a < t; a++ {
						item := targets[a]
						dx := g.EFD[leaving[from+a-t0]]
						b := a - 1
						for b >= t0 && g.EFD[leaving[from+b-t0]] == dx && targets[b] > item {
							targets[b+1] = targets[b]
							b--
						}
						targets[b+1] = item
					}
				} else if d <= 12 {
					for a := t0 + 1; a < t; a++ {
						item := targets[a]
						b := a - 1
						for b >= t0 && targets[b] > item {
							targets[b+1] = targets[b]
							b--
						}
						targets[b+1] = item
					}
				} else {
					slices.Sort(targets[t0:t])
				}
			}
			if t < 2 {
				continue
			}
			leaves := 1
			for leaves < southLen {
				leaves <<= 1
			}
			clear(tree[:2*leaves])
			for k := 0; k < t; k++ {
				i := int(targets[k]) + leaves
				tree[i]++
				for i > 1 {
					if (i & 1) == 0 {
						total += int(tree[i+1])
					}
					i >>= 1
					tree[i]++
				}
			}
		}
		return total
	}

	declared := count()
	bary := make([]float64, n)
	moving := make([]int32, widest)
	spare := make([]int32, widest)

	groups := len(g.groupParent)
	depth := make([]int32, groups)
	for gr := 0; gr < groups; gr++ {
		for p := int32(gr); p >= 0; p = g.groupParent[p] {
			depth[gr]++
		}
	}
	groupSum := make([]float64, groups)
	groupCount := make([]int32, groups)
	groupFirst := make([]int32, groups)
	arrange := func(r int, key []float64) {
		s := int(g.layerStart[r])
		e := int(g.layerStart[r+1])
		for i := s; i < e; i++ {
			for gr := g.GRP[g.order[i]]; gr >= 0; gr = g.groupParent[gr] {
				groupSum[gr] = 0
				groupCount[gr] = 0
			}
		}
		for i := s; i < e; i++ {
			v := g.order[i]
			for gr := g.GRP[v]; gr >= 0; gr = g.groupParent[gr] {
				if groupCount[gr] == 0 {
					groupFirst[gr] = int32(i)
				}
				groupSum[gr] += key[v]
				groupCount[gr]++
			}
		}
		value := func(item int32) float64 {
			if int(item) >= n {
				idx := int(item) - n
				return groupSum[idx] / float64(groupCount[idx])
			}
			return key[item]
		}
		firstPos := func(item int32) int32 {
			if int(item) >= n {
				return groupFirst[int(item)-n]
			}
			return int32(s) + g.pos[item]
		}
		row := slices.Clone(g.order[s:e])
		slices.SortStableFunc(row, func(a, b int32) int {
			ia, ib := a, b
			ca, cb := g.GRP[a], g.GRP[b]
			var da, db int32
			if ca >= 0 {
				da = depth[ca]
			}
			if cb >= 0 {
				db = depth[cb]
			}
			for ; da > db; da-- {
				ia = int32(n) + ca
				ca = g.groupParent[ca]
			}
			for ; db > da; db-- {
				ib = int32(n) + cb
				cb = g.groupParent[cb]
			}
			for ca != cb {
				ia = int32(n) + ca
				ca = g.groupParent[ca]
				ib = int32(n) + cb
				cb = g.groupParent[cb]
			}
			va, vb := value(ia), value(ib)
			if va < vb {
				return -1
			}
			if va > vb {
				return 1
			}
			return int(firstPos(ia) - firstPos(ib))
		})
		copy(g.order[s:e], row)
		for i := s; i < e; i++ {
			g.pos[g.order[i]] = int32(i - s)
		}
	}
	if g.GRP != nil {
		at := make([]float64, n)
		for r := 0; r <= maxRank; r++ {
			for i := int(g.layerStart[r]); i < int(g.layerStart[r+1]); i++ {
				at[g.order[i]] = float64(i - int(g.layerStart[r]))
			}
			arrange(r, at)
		}
	}
	best := declared
	if g.GRP != nil {
		best = count()
	}
	if best == 0 {
		return 0, declared
	}
	bestOrder := slices.Clone(g.order)
	startBest := min(best, declared)

	sweep := func(down, biasRight bool) {
		start := g.succStart
		list := g.succE
		other := g.ET
		otherDx := g.ETD
		if down {
			start = g.predStart
			list = g.predE
			other = g.EF
			otherDx = g.EFD
		}
		for step := 1; step <= maxRank; step++ {
			r := maxRank - step
			if down {
				r = step
			}
			if g.fixed[r] != 0 {
				continue
			}
			s := int(g.layerStart[r])
			e := int(g.layerStart[r+1])
			movable := 0
			for i := s; i < e; i++ {
				v := g.order[i]
				pin := 0
				if int(v) < real {
					pin = nodes[v].Pin
				}
				if pin != 0 {
					bary[v] = float64(pin) * 1e9
					moving[movable] = v
					movable++
					continue
				}
				from := int(start[v])
				to := int(start[v+1])
				if from == to {
					if g.GRP != nil {
						var across int32
						if down {
							across = g.layerStart[r] - g.layerStart[r-1]
						} else {
							across = g.layerStart[r+2] - g.layerStart[r+1]
						}
						bary[v] = float64(i-s) * float64(across) / float64(e-s)
						continue
					}
					bary[v] = -1
					continue
				}
				sum := 0.0
				for k := from; k < to; k++ {
					u := other[list[k]]
					sum += float64(g.pos[u])
					if g.offsets && g.W[u] > 0 {
						sum += otherDx[list[k]] / g.W[u]
					}
				}
				bary[v] = sum / float64(to-from)
				moving[movable] = v
				movable++
			}
			if g.GRP != nil {
				arrange(r, bary)
				continue
			}
			if movable < 2 {
				continue
			}
			sortByBary(moving, movable, bary, g.pos, biasRight, spare)
			k := 0
			for i := s; i < e; i++ {
				if bary[g.order[i]] != -1 {
					g.order[i] = moving[k]
					k++
				}
			}
			for i := s; i < e; i++ {
				g.pos[g.order[i]] = int32(i - s)
			}
		}
	}

	outOfOrder := func() int {
		total := 0
		for r := 0; r <= maxRank; r++ {
			for i := int(g.layerStart[r]); i < int(g.layerStart[r+1]); i++ {
				if int(g.order[i]) >= real {
					continue
				}
				for j := i + 1; j < int(g.layerStart[r+1]); j++ {
					if g.order[j] < g.order[i] {
						total++
					}
				}
			}
		}
		return total
	}
	settlePositions := func() {
		for r := 0; r <= maxRank; r++ {
			for i := int(g.layerStart[r]); i < int(g.layerStart[r+1]); i++ {
				g.pos[g.order[i]] = int32(i) - g.layerStart[r]
			}
		}
	}
	pinOf := func(v int32) int {
		if int(v) < real {
			return nodes[v].Pin
		}
		return 0
	}
	atPos := func(e int32, up bool) float64 {
		u := g.ET[e]
		dx := g.ETD[e]
		if up {
			u = g.EF[e]
			dx = g.EFD[e]
		}
		if g.offsets && g.W[u] > 0 {
			return float64(g.pos[u]) + dx/g.W[u]
		}
		return float64(g.pos[u])
	}
	betweenPair := func(a, b int32) int {
		c := 0
		for k := g.predStart[a]; k < g.predStart[a+1]; k++ {
			x := atPos(g.predE[k], true)
			for j := g.predStart[b]; j < g.predStart[b+1]; j++ {
				if x > atPos(g.predE[j], true) {
					c++
				}
			}
		}
		for k := g.succStart[a]; k < g.succStart[a+1]; k++ {
			x := atPos(g.succE[k], false)
			for j := g.succStart[b]; j < g.succStart[b+1]; j++ {
				if x > atPos(g.succE[j], false) {
					c++
				}
			}
		}
		return c
	}
	transpose := func() {
		for pass := 0; pass < 8; pass++ {
			improved := false
			for r := 0; r <= maxRank; r++ {
				if g.fixed[r] != 0 {
					continue
				}
				s := int(g.layerStart[r])
				for i := s; i+1 < int(g.layerStart[r+1]); i++ {
					a := g.order[i]
					b := g.order[i+1]
					if pinOf(a) != pinOf(b) || (g.GRP != nil && g.GRP[a] != g.GRP[b]) {
						continue
					}
					if betweenPair(b, a) >= betweenPair(a, b) {
						continue
					}
					g.order[i] = b
					g.order[i+1] = a
					g.pos[b] = int32(i - s)
					g.pos[a] = int32(i + 1 - s)
					improved = true
				}
			}
			if !improved {
				break
			}
		}
	}

	initial := slices.Clone(g.order)
	small := n <= 600
	chosen := bestOrder
	chosenOut := math.MaxInt
	attempts := 1
	if small {
		attempts = 2
	}
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			copy(g.order, initial)
			settlePositions()
		}
		found := startBest
		foundOrder := slices.Clone(initial)
		for i, stale := 0, 0; stale < 4 && i < maxSweeps; i, stale = i+1, stale+1 {
			sweep((i+attempt)%2 == 0, i%4 >= 2)
			c := count()
			if c < found {
				found = c
				copy(foundOrder, g.order)
				stale = 0
				if c == 0 {
					break
				}
			}
		}
		copy(g.order, foundOrder)
		if small && found > 0 {
			settlePositions()
			transpose()
			c := count()
			if c < found {
				found = c
				copy(foundOrder, g.order)
			}
		}
		out := 0
		if small {
			out = outOfOrder()
		}
		if attempt == 0 || found < best || (found == best && out < chosenOut) {
			best = found
			chosen = foundOrder
			chosenOut = out
		}
	}
	copy(g.order, chosen)
	settlePositions()
	copy(bestOrder, chosen)
	if g.GRP != nil {
		best = count()
	}

	if !small {
		return best, declared
	}
	for i := 0; i < real; i++ {
		if nodes[i].Pin != 0 {
			return best, declared
		}
	}
	if chosenOut == 0 || g.fixed[0] != 0 || g.fixed[maxRank] != 0 {
		return best, declared
	}
	for r := 0; r <= maxRank; r++ {
		slices.Reverse(g.order[g.layerStart[r]:g.layerStart[r+1]])
	}
	settlePositions()
	if count() > best || outOfOrder() >= chosenOut {
		copy(g.order, bestOrder)
	}
	return best, declared
}

func halfRoom(g *layeredGraph, opt LayeredOptions, v int32) float64 {
	sep := opt.EdgeSep
	if g.KIND[v] == uint8(KindNode) {
		sep = opt.NodeSep
	}
	return g.W[v]/2 + sep/2
}

func position(g *layeredGraph, opt LayeredOptions) []float64 {
	n, maxRank := g.n, g.maxRank
	segments := len(g.EF)
	gap := make([]float64, n)
	for i := 0; i < n; i++ {
		gap[i] = halfRoom(g, opt, int32(i))
	}

	key := make([]int32, segments)
	for e := 0; e < segments; e++ {
		key[e] = g.pos[g.ET[e]]
	}
	for v := 0; v < n; v++ {
		if g.succStart[v+1]-g.succStart[v] > 1 {
			sortRangeInt32(g.succE, int(g.succStart[v]), int(g.succStart[v+1]), key)
		}
	}
	for e := 0; e < segments; e++ {
		key[e] = g.pos[g.EF[e]]
	}
	for v := 0; v < n; v++ {
		if g.predStart[v+1]-g.predStart[v] > 1 {
			sortRangeInt32(g.predE, int(g.predStart[v]), int(g.predStart[v+1]), key)
		}
	}

	conflict := make([]uint8, segments)
	for r := 1; r <= maxRank; r++ {
		prevLen := g.layerStart[r] - g.layerStart[r-1]
		s := int(g.layerStart[r])
		end := int(g.layerStart[r+1])
		var k0 int32
		scan := s
		for i := s; i < end; i++ {
			v := g.order[i]
			inner := int32(-1)
			if isDummyKind(g.KIND[v]) {
				u := g.EF[g.predE[g.predStart[v]]]
				if isDummyKind(g.KIND[u]) {
					inner = u
				}
			}
			k1 := prevLen
			if inner >= 0 {
				k1 = g.pos[inner]
			}
			if inner >= 0 || i == end-1 {
				for j := scan; j <= i; j++ {
					w := g.order[j]
					wDummy := isDummyKind(g.KIND[w])
					for k := g.predStart[w]; k < g.predStart[w+1]; k++ {
						e := g.predE[k]
						up := g.pos[g.EF[e]]
						if (up < k0 || k1 < up) && !(wDummy && isDummyKind(g.KIND[g.EF[e]])) {
							conflict[e] = 1
						}
					}
				}
				scan = i + 1
				k0 = k1
			}
		}
	}

	var results [4][]float64
	root := make([]int32, n)
	align := make([]int32, n)
	shift := make([]float64, n)
	eFrom := make([]int32, n)
	eTo := make([]int32, n)
	eW := make([]float64, n)
	indeg := make([]int32, n)
	outStart := make([]int32, n+1)
	outE := make([]int32, n)
	fill := make([]int32, n)
	topo := make([]int32, n)
	x := make([]float64, n)

	for variant := 0; variant < 4; variant++ {
		up := variant < 2
		right := (variant & 1) == 1
		start := g.succStart
		list := g.succE
		other := g.ET
		ownDx := g.EFD
		otherDx := g.ETD
		if up {
			start = g.predStart
			list = g.predE
			other = g.EF
			ownDx = g.ETD
			otherDx = g.EFD
		}
		for i := 0; i < n; i++ {
			root[i] = int32(i)
			align[i] = int32(i)
			shift[i] = 0
			indeg[i] = 0
			outStart[i+1] = 0
			x[i] = 0
		}

		for step := 0; step <= maxRank; step++ {
			r := maxRank - step
			if up {
				r = step
			}
			s := int(g.layerStart[r])
			end := int(g.layerStart[r+1])
			adjacent := r + 1
			if up {
				adjacent = r - 1
			}
			var adjacentLast int32
			if adjacent >= 0 && adjacent <= maxRank {
				adjacentLast = g.layerStart[adjacent+1] - g.layerStart[adjacent] - 1
			}
			prevIdx := int32(-1)
			iStart, iCond, iStep := s, func(i int) bool { return i < end }, 1
			if right {
				iStart, iCond, iStep = end-1, func(i int) bool { return i >= s }, -1
			}
			for i := iStart; iCond(i); i += iStep {
				v := g.order[i]
				from := int(start[v])
				d := int(start[v+1]) - from
				if d == 0 {
					continue
				}
				lo := from + ((d - 1) >> 1)
				hi := from + (d >> 1)
				for pass := 0; pass < 2; pass++ {
					if pass == 1 && lo == hi {
						break
					}
					idxChoice := hi
					if (pass == 0) != right {
						idxChoice = lo
					}
					e := list[idxChoice]
					w := other[e]
					idx := g.pos[w]
					if right {
						idx = adjacentLast - g.pos[w]
					}
					if align[v] == v && prevIdx < idx && conflict[e] == 0 {
						align[w] = v
						root[v] = root[w]
						align[v] = root[w]
						shift[v] = shift[w] + otherDx[e] - ownDx[e]
						prevIdx = idx
					}
				}
			}
		}

		blockEdges := 0
		for r := 0; r <= maxRank; r++ {
			s := int(g.layerStart[r])
			end := int(g.layerStart[r+1])
			for i := s + 1; i < end; i++ {
				a := g.order[i-1]
				b := g.order[i]
				if right {
					a, b = b, a
				}
				sep := gap[a] + gap[b]
				eFrom[blockEdges] = root[a]
				eTo[blockEdges] = root[b]
				if right {
					eW[blockEdges] = sep - shift[a] + shift[b]
				} else {
					eW[blockEdges] = sep + shift[a] - shift[b]
				}
				indeg[root[b]]++
				outStart[root[a]+1]++
				blockEdges++
			}
		}
		for i := 0; i < n; i++ {
			outStart[i+1] += outStart[i]
		}
		copy(fill, outStart[:n])
		for e := 0; e < blockEdges; e++ {
			outE[fill[eFrom[e]]] = int32(e)
			fill[eFrom[e]]++
		}

		count := 0
		for i := 0; i < n; i++ {
			if root[i] == int32(i) && indeg[i] == 0 {
				topo[count] = int32(i)
				count++
			}
		}
		for q := 0; q < count; q++ {
			v := topo[q]
			for k := outStart[v]; k < outStart[v+1]; k++ {
				e := outE[k]
				w := eTo[e]
				if x[v]+eW[e] > x[w] {
					x[w] = x[v] + eW[e]
				}
				indeg[w]--
				if indeg[w] == 0 {
					topo[count] = w
					count++
				}
			}
		}
		for q := count - 1; q >= 0; q-- {
			v := topo[q]
			minVal := math.Inf(1)
			for k := outStart[v]; k < outStart[v+1]; k++ {
				e := outE[k]
				cand := x[eTo[e]] - eW[e]
				if cand < minVal {
					minVal = cand
				}
			}
			if !math.IsInf(minVal, 1) && minVal > x[v] {
				x[v] = minVal
			}
		}
		xs := make([]float64, n)
		for i := 0; i < n; i++ {
			if right {
				xs[i] = -x[root[i]] + shift[i]
			} else {
				xs[i] = x[root[i]] + shift[i]
			}
		}
		results[variant] = xs
	}

	narrowest := 0
	bestWidth := math.Inf(1)
	var mins, maxs [4]float64
	for k := 0; k < 4; k++ {
		lo := math.Inf(1)
		hi := math.Inf(-1)
		xs := results[k]
		for i := 0; i < n; i++ {
			half := g.W[i] / 2
			if xs[i]-half < lo {
				lo = xs[i] - half
			}
			if xs[i]+half > hi {
				hi = xs[i] + half
			}
		}
		mins[k] = lo
		maxs[k] = hi
		if hi-lo < bestWidth {
			bestWidth = hi - lo
			narrowest = k
		}
	}
	for k := 0; k < 4; k++ {
		var delta float64
		if (k & 1) == 0 {
			delta = mins[narrowest] - mins[k]
		} else {
			delta = maxs[narrowest] - maxs[k]
		}
		if delta != 0 {
			xs := results[k]
			for i := 0; i < n; i++ {
				xs[i] += delta
			}
		}
	}

	out := make([]float64, n)
	for i := 0; i < n; i++ {
		a := results[0][i]
		b := results[1][i]
		c := results[2][i]
		d := results[3][i]
		if a > b {
			a, b = b, a
		}
		if c > d {
			c, d = d, c
		}
		if a > c {
			a, c = c, a
		}
		if b > d {
			b, d = d, b
		}
		if b > c {
			b, c = c, b
		}
		out[i] = (b + c) / 2
	}
	return out
}
