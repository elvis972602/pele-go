package layout

import (
	"math"
	"slices"

	"github.com/elvis972602/pele-go/internal/jsmath"
)

const (
	laneHead    = 34.0
	LanePad     = 24.0
	laneSweeps  = 8
	laneMaxHops = 10000
	routeBudget = 2000000
	laneNear    = 4.0
	laneRounds  = 3
	laneRelay   = 8
	laneTurn    = 20.0
	laneMargin  = 20.0
	laneLeg     = 14.0
	laneClose   = 3.0
)

// LaneLayout lays out swimlanes matching upstream src/layout/lanes.ts laneLayout().
func LaneLayout(nodes []CNode, edges []CEdge, dir Dir, opt LayeredOptions, lanePad float64) CompoundResult {
	n := len(nodes)
	if n == 0 {
		return CompoundResult{}
	}
	if lanePad <= 0 {
		lanePad = LanePad
	}
	sideways := dir == DirLR || dir == DirRL
	flipped := dir == DirBT || dir == DirRL

	var lanes []int
	for i := n - 1; i >= 0; i-- {
		if nodes[i].Parent < 0 && nodes[i].IsGroup {
			lanes = append(lanes, i)
		}
	}
	laneCount := max(1, len(lanes))
	laneSlot := make([]int32, n)
	for i := range laneSlot {
		laneSlot[i] = -1
	}
	for k, id := range lanes {
		laneSlot[id] = int32(k)
	}
	hasChild := make([]uint8, n)
	for i := 0; i < n; i++ {
		if nodes[i].Parent >= 0 {
			hasChild[nodes[i].Parent] = 1
		}
	}
	lanePads := make([]float64, laneCount)
	for i := range lanePads {
		lanePads[i] = lanePad
	}
	endPad := lanePad
	laneOf := func(i int) int {
		t := i
		room := lanePad
		for hops := 0; nodes[t].Parent >= 0 && hops < laneMaxHops; hops++ {
			t = nodes[t].Parent
			if laneSlot[t] < 0 {
				room += math.Max(nodes[t].PadX, math.Max(nodes[t].PadTop, nodes[t].PadBottom))
			}
		}
		lane := max(0, int(laneSlot[t]))
		if room > lanePads[lane] {
			lanePads[lane] = room
		}
		if room > endPad {
			endPad = room
		}
		return lane
	}

	itemOf := make([]int32, n)
	for i := range itemOf {
		itemOf[i] = -1
	}
	var real []int
	for i := 0; i < n; i++ {
		if laneSlot[i] >= 0 {
			continue
		}
		if !nodes[i].IsGroup || hasChild[i] == 0 {
			itemOf[i] = int32(len(real))
			real = append(real, i)
		}
	}
	along := func(c *CNode) float64 {
		if sideways {
			return c.W
		}
		return c.H
	}
	cross := func(c *CNode) float64 {
		if sideways {
			return c.H
		}
		return c.W
	}

	lnodes := make([]LNode, len(real))
	for i, id := range real {
		lnodes[i] = NewLNode(cross(&nodes[id]), along(&nodes[id]), KindNode)
	}
	var ledges []LEdge
	var edgeOf []int
	step := 1
	{
		seen := make(map[int]struct{}, len(edges))
		for ei := range edges {
			e := &edges[ei]
			a := int(itemOf[e.Src])
			b := int(itemOf[e.Dst])
			if a < 0 || b < 0 || a == b {
				continue
			}
			key := min(a, b)*len(real) + max(a, b)
			if e.LabelW > 0 {
				step = 2
			}
			if _, ok := seen[key]; ok {
				step = 2
			}
			seen[key] = struct{}{}
			lw, lh := e.LabelW, e.LabelH
			if sideways {
				lw, lh = e.LabelH, e.LabelW
			}
			ledges = append(ledges, NewLEdge(a, b, e.Minlen, lw, lh))
			edgeOf = append(edgeOf, ei)
		}
	}
	Orient(lnodes, ledges)
	Rank(lnodes, ledges, step)

	m := len(ledges)
	itemLane := make([]int32, len(real))
	for i, id := range real {
		itemLane[i] = int32(laneOf(id))
	}

	type placeResult struct {
		width   float64
		height  float64
		routed  []uint8
		margins []uint8
		work    int
	}

	place := func(plain, margins []uint8) placeResult {
		pad := make([]float64, laneCount)
		for lane, room := range lanePads {
			if margins[lane] != 0 {
				pad[lane] = math.Max(room, laneMargin)
			} else {
				pad[lane] = room
			}
		}
		used := make([]uint8, laneCount)
		dummies := 0
		span := make([]int32, m)
		for k := 0; k < m; k++ {
			d := lnodes[ledges[k].Head].Rank - lnodes[ledges[k].Tail].Rank
			if d < 0 {
				d = -d
			}
			span[k] = int32(d)
			if plain[k] == 0 {
				dummies += d - 1
			}
		}
		direct := dummies > maxDummies
		total := len(real)
		if !direct {
			total += dummies
		}
		RANK := make([]int32, total)
		LANE := make([]int32, total)
		SIZE := make([]float64, total)
		DEPTH := make([]float64, total)
		DUMMY := make([]uint8, total)
		maxRank := 0
		for k := 0; k < len(real); k++ {
			RANK[k] = int32(lnodes[k].Rank)
			LANE[k] = itemLane[k]
			SIZE[k] = lnodes[k].W
			DEPTH[k] = lnodes[k].H
			if int(RANK[k]) > maxRank {
				maxRank = int(RANK[k])
			}
		}
		firstDummy := make([]int32, m)
		labelItem := make([]int32, m)
		for k := 0; k < m; k++ {
			firstDummy[k] = -1
			labelItem[k] = -1
		}
		var links []int32
		{
			next := len(real)
			for k := 0; k < m; k++ {
				e := &ledges[k]
				a, b := e.Tail, e.Head
				if e.Reversed {
					a, b = e.Head, e.Tail
				}
				if direct || span[k] < 2 || plain[k] != 0 {
					links = append(links, int32(a), int32(b))
					continue
				}
				ra, rb := int(RANK[a]), int(RANK[b])
				labelRank := -1
				if e.LabelW > 0 {
					labelRank = ra + ((rb - ra) >> 1)
					if step == 2 && (labelRank&1) == 0 {
						labelRank--
					}
				}
				firstDummy[k] = int32(next)
				prev := a
				for r := ra + 1; r < rb; r++ {
					d := next
					next++
					RANK[d] = int32(r)
					LANE[d] = LANE[a] + int32(jsmath.Round(float64(LANE[b]-LANE[a])*float64(r-ra)/float64(rb-ra)))
					DUMMY[d] = 1
					if r == labelRank {
						SIZE[d] = e.LabelW
						DEPTH[d] = e.LabelH
						labelItem[k] = int32(d)
					}
					links = append(links, int32(prev), int32(d))
					prev = d
				}
				links = append(links, int32(prev), int32(b))
			}
		}

		upStart := make([]int32, total+1)
		downStart := make([]int32, total+1)
		for k := 0; k < len(links); k += 2 {
			downStart[links[k]+1]++
			upStart[links[k+1]+1]++
		}
		for i := 0; i < total; i++ {
			upStart[i+1] += upStart[i]
			downStart[i+1] += downStart[i]
		}
		up := make([]int32, len(links)/2)
		down := make([]int32, len(links)/2)
		{
			uf := slices.Clone(upStart[:total])
			df := slices.Clone(downStart[:total])
			for k := 0; k < len(links); k += 2 {
				down[df[links[k]]] = links[k+1]
				df[links[k]]++
				up[uf[links[k+1]]] = links[k]
				uf[links[k+1]]++
			}
		}

		rows := make([][]int, maxRank+1)
		for i := 0; i < total; i++ {
			rows[RANK[i]] = append(rows[RANK[i]], i)
		}
		pos := make([]float64, total)
		key := make([]float64, total)
		settleRow := func(row []int) {
			slices.SortStableFunc(row, func(a, b int) int {
				if LANE[a] != LANE[b] {
					return int(LANE[a] - LANE[b])
				}
				if key[a] < key[b] {
					return -1
				}
				if key[a] > key[b] {
					return 1
				}
				return a - b
			})
			for k, v := range row {
				pos[v] = float64(k)
			}
		}
		for _, row := range rows {
			for k, v := range row {
				key[v] = float64(k)
			}
			settleRow(row)
		}
		for sweep := 0; sweep < laneSweeps && maxRank > 0; sweep++ {
			downward := (sweep & 1) == 0
			for s := 1; s <= maxRank; s++ {
				r := maxRank - s
				start := downStart
				list := down
				if downward {
					r = s
					start = upStart
					list = up
				}
				row := rows[r]
				for _, i := range row {
					sum := 0.0
					cnt := start[i+1] - start[i]
					for k := start[i]; k < start[i+1]; k++ {
						sum += pos[list[k]]
					}
					if cnt > 0 {
						key[i] = sum / float64(cnt)
					} else {
						key[i] = pos[i]
					}
				}
				settleRow(row)
			}
		}

		gap := func(a, b int) float64 {
			if DUMMY[a] != 0 || DUMMY[b] != 0 {
				return opt.EdgeSep
			}
			return opt.NodeSep
		}
		eachRun := func(row []int, visit func(row []int, from, to int)) {
			from := 0
			for from < len(row) {
				to := from
				for to+1 < len(row) && LANE[row[to+1]] == LANE[row[from]] {
					to++
				}
				visit(row, from, to)
				from = to + 1
			}
		}
		runSize := func(row []int, from, to int) float64 {
			size := SIZE[row[from]]
			for k := from; k < to; k++ {
				size += gap(row[k], row[k+1]) + SIZE[row[k+1]]
			}
			return size
		}

		breadth := make([]float64, laneCount)
		head := 0.0
		if len(lanes) > 0 {
			head = laneHead
		}
		for k, id := range lanes {
			lane := &nodes[id]
			breadth[k] = math.Max(0, lane.MinW-2*pad[k])
			if lane.PadTop > head {
				head = lane.PadTop
			}
		}
		for _, row := range rows {
			eachRun(row, func(r []int, from, to int) {
				size := runSize(r, from, to)
				if size > breadth[LANE[r[from]]] {
					breadth[LANE[r[from]]] = size
				}
			})
		}
		laneStart := make([]float64, laneCount+1)
		for k := 0; k < laneCount; k++ {
			laneStart[k+1] = laneStart[k] + breadth[k] + 2*pad[k]
		}

		C := make([]float64, total)
		want := make([]float64, total)
		center := func(row []int, from, to int) {
			lane := LANE[row[from]]
			at := (laneStart[lane] + pad[lane] + (laneStart[lane+1] - pad[lane]) - runSize(row, from, to)) / 2
			for k := from; k <= to; k++ {
				C[row[k]] = at + SIZE[row[k]]/2
				if k < to {
					at += SIZE[row[k]] + gap(row[k], row[k+1])
				}
			}
		}
		align := func(row []int, from, to int) {
			lane := LANE[row[from]]
			floor := laneStart[lane] + pad[lane]
			for k := from; k <= to; k++ {
				i := row[k]
				C[i] = math.Max(want[i], floor+SIZE[i]/2)
				if k < to {
					floor = C[i] + SIZE[i]/2 + gap(i, row[k+1])
				}
			}
			ceil := laneStart[lane+1] - pad[lane]
			for k := to; k >= from; k-- {
				i := row[k]
				C[i] = math.Min(C[i], ceil-SIZE[i]/2)
				if k > from {
					ceil = C[i] - SIZE[i]/2 - gap(row[k-1], i)
				}
			}
		}
		for _, row := range rows {
			eachRun(row, center)
		}
		for pass := 0; pass < 4 && maxRank > 0; pass++ {
			downward := (pass & 1) == 0
			for s := 1; s <= maxRank; s++ {
				r := maxRank - s
				start := downStart
				list := down
				if downward {
					r = s
					start = upStart
					list = up
				}
				row := rows[r]
				for _, i := range row {
					sum := 0.0
					cnt := 0
					for k := start[i]; k < start[i+1]; k++ {
						if LANE[list[k]] != LANE[i] {
							continue
						}
						sum += C[list[k]]
						cnt++
					}
					if cnt > 0 {
						want[i] = sum / float64(cnt)
					} else {
						want[i] = C[i]
					}
				}
				eachRun(row, align)
			}
		}

		bandStart := make([]float64, maxRank+1)
		bandEnd := make([]float64, maxRank+1)
		sep := make([]float64, maxRank+1)
		full := opt.RankSep / float64(step)
		for i := range sep {
			sep[i] = full
		}
		anyPlain := false
		for _, on := range plain {
			if on == 1 {
				anyPlain = true
				break
			}
		}
		if anyPlain {
			for i := range sep {
				sep[i] = full / laneClose
			}
			for k := 0; k < m; k++ {
				e := &ledges[k]
				a, b := e.Tail, e.Head
				if e.Reversed {
					a, b = e.Head, e.Tail
				}
				if plain[k] != 0 {
					if e.LabelH <= 0 || int(span[k]) > step {
						continue
					}
					room := math.Min(full, (e.LabelH+2*laneTurn-math.Min(DEPTH[a], DEPTH[b])/2)/float64(span[k]))
					for r := int(RANK[a]); r < int(RANK[b]); r++ {
						if room > sep[r] {
							sep[r] = room
						}
					}
					continue
				}
				d0 := int(firstDummy[k])
				if d0 < 0 || int(span[k]) <= step*e.Minlen {
					for r := int(RANK[a]); r < int(RANK[b]); r++ {
						sep[r] = full
					}
					continue
				}
				for d := d0 - 1; d < d0+int(span[k])-1; d++ {
					u := d
					if d < d0 {
						u = a
					}
					v := d + 1
					if d+1 >= d0+int(span[k])-1 {
						v = b
					}
					if LANE[u] != LANE[v] || math.Abs(C[u]-C[v]) >= 0.5 {
						sep[RANK[u]] = full
					}
				}
			}
		}

		at := head + endPad
		for r := 0; r <= maxRank; r++ {
			depth := 0.0
			for _, i := range rows[r] {
				if DEPTH[i] > depth {
					depth = DEPTH[i]
				}
			}
			bandStart[r] = at
			bandEnd[r] = at + depth
			if r < maxRank {
				at += depth + sep[r]
			} else {
				at += depth
			}
		}
		length := at + endPad
		breadthTotal := laneStart[laneCount]
		flipCoord := func(a float64) float64 {
			if flipped {
				return head + length - a
			}
			return a
		}
		px := func(c, a float64) float64 {
			if sideways {
				return flipCoord(a)
			}
			return c
		}
		py := func(c, a float64) float64 {
			if sideways {
				return c
			}
			return flipCoord(a)
		}
		axis := 0.0
		if sideways {
			axis = 1
		}

		for k, id := range real {
			node := &nodes[id]
			a := (bandStart[RANK[k]] + bandEnd[RANK[k]]) / 2
			node.X = px(C[k], a)
			node.Y = py(C[k], a)
		}
		for k, id := range lanes {
			lane := &nodes[id]
			c := (laneStart[k] + laneStart[k+1]) / 2
			sz := laneStart[k+1] - laneStart[k]
			if sideways {
				lane.X = length / 2
				lane.Y = c
				lane.W = length
				lane.H = sz
			} else {
				lane.X = c
				lane.Y = length / 2
				lane.W = sz
				lane.H = length
			}
			lane.PadTop = head
		}

		depthOf := make([]int32, n)
		var inner []int
		for i := 0; i < n; i++ {
			if !nodes[i].IsGroup || laneSlot[i] >= 0 || itemOf[i] >= 0 {
				continue
			}
			d := int32(0)
			for p := nodes[i].Parent; p >= 0 && int(d) < laneMaxHops; p = nodes[p].Parent {
				d++
			}
			depthOf[i] = d
			inner = append(inner, i)
		}
		slices.SortStableFunc(inner, func(a, b int) int {
			if depthOf[b] != depthOf[a] {
				return int(depthOf[b] - depthOf[a])
			}
			return a - b
		})
		box := make([]float64, n*4)
		for i := 0; i < n; i++ {
			box[i*4] = math.Inf(1)
			box[i*4+1] = math.Inf(1)
			box[i*4+2] = math.Inf(-1)
			box[i*4+3] = math.Inf(-1)
		}
		grow := func(g int, c *CNode) {
			if c.X-c.W/2 < box[g*4] {
				box[g*4] = c.X - c.W/2
			}
			if c.Y-c.H/2 < box[g*4+1] {
				box[g*4+1] = c.Y - c.H/2
			}
			if c.X+c.W/2 > box[g*4+2] {
				box[g*4+2] = c.X + c.W/2
			}
			if c.Y+c.H/2 > box[g*4+3] {
				box[g*4+3] = c.Y + c.H/2
			}
		}
		for _, i := range real {
			if nodes[i].Parent >= 0 && laneSlot[nodes[i].Parent] < 0 {
				grow(nodes[i].Parent, &nodes[i])
			}
		}
		for _, g := range inner {
			c := &nodes[g]
			if math.IsInf(box[g*4], 1) {
				continue
			}
			w := math.Max(box[g*4+2]-box[g*4]+2*c.PadX, c.MinW)
			c.X = (box[g*4] + box[g*4+2]) / 2
			c.W = w
			c.Y = (box[g*4+1] - c.PadTop + box[g*4+3] + c.PadBottom) / 2
			c.H = box[g*4+3] - box[g*4+1] + c.PadTop + c.PadBottom
			if c.Parent >= 0 && laneSlot[c.Parent] < 0 {
				grow(c.Parent, c)
			}
		}

		for i := range edges {
			edges[i].Route = nil
		}
		for k := 0; k < m; k++ {
			e := &ledges[k]
			out := &edges[edgeOf[k]]
			a, b := e.Tail, e.Head
			if e.Reversed {
				a, b = e.Head, e.Tail
			}
			pts := []float64{C[a], bandEnd[RANK[a]] - (bandEnd[RANK[a]]-bandStart[RANK[a]]-DEPTH[a])/2}
			d0 := int(firstDummy[k])
			if d0 >= 0 {
				for d := d0; d < d0+int(span[k])-1; d++ {
					pts = append(pts, C[d], bandStart[RANK[d]])
					if bandEnd[RANK[d]] > bandStart[RANK[d]] {
						pts = append(pts, C[d], bandEnd[RANK[d]])
					}
				}
			}
			pts = append(pts, C[b], bandStart[RANK[b]]+(bandEnd[RANK[b]]-bandStart[RANK[b]]-DEPTH[b])/2)
			route := make([]float64, 0, len(pts)/2*3)
			for p := 0; p < len(pts); p += 2 {
				route = append(route, px(pts[p], pts[p+1]), py(pts[p], pts[p+1]), axis)
			}
			if e.Reversed {
				for i, j := 0, len(route)-3; i < j; i, j = i+3, j-3 {
					route[i], route[j] = route[j], route[i]
					route[i+1], route[j+1] = route[j+1], route[i+1]
				}
			}
			out.Route = route
			lbl := labelItem[k]
			if lbl >= 0 {
				mid := (bandStart[RANK[lbl]] + bandEnd[RANK[lbl]]) / 2
				out.LabelX = px(C[lbl], mid)
				out.LabelY = py(C[lbl], mid)
			} else {
				out.LabelX = (route[0] + route[len(route)-3]) / 2
				out.LabelY = (route[1] + route[len(route)-2]) / 2
			}
		}

		for i := range edges {
			e := &edges[i]
			if len(e.Route) > 0 || e.Src == e.Dst {
				continue
			}
			a, b := &nodes[e.Src], &nodes[e.Dst]
			ax, ay := laneBorder(a, b)
			bx, by := laneBorder(b, a)
			flatAx := 0.0
			if math.Abs(bx-ax) > math.Abs(by-ay) {
				flatAx = 1
			}
			e.Route = []float64{ax, ay, flatAx, bx, by, flatAx}
			e.LabelX = (ax + bx) / 2
			e.LabelY = (ay + by) / 2
		}

		routed := make([]uint8, m)
		routePoints := 0
		for i := range edges {
			routePoints += len(edges[i].Route) / 3
		}
		work := m * (len(real) + len(edges) + routePoints)
		if work <= routeBudget {
			amid := func(i int) float64 { return (bandStart[RANK[i]] + bandEnd[RANK[i]]) / 2 }
			labels := make([][2]float64, len(edges))
			for i := range edges {
				e := &edges[i]
				if sideways {
					labels[i] = [2]float64{e.LabelY, flipCoord(e.LabelX)}
				} else {
					labels[i] = [2]float64{e.LabelX, flipCoord(e.LabelY)}
				}
			}
			overlaps := func(c0, a0, c1, a1, lc, la, cw, ah float64) bool {
				return c1 > lc-cw/2 && c0 < lc+cw/2 && a1 > la-ah/2 && a0 < la+ah/2
			}
			clearBox := func(c0, a0, c1, a1 float64, src, dst, ei int) bool {
				for i := 0; i < len(real); i++ {
					if i != src && i != dst && overlaps(c0, a0, c1, a1, C[i], amid(i), SIZE[i]+8, DEPTH[i]+8) {
						return false
					}
				}
				for i := range edges {
					e := &edges[i]
					if i != ei && e.LabelW > 0 && e.Src != e.Dst {
						lw, lh := e.LabelW, e.LabelH
						if sideways {
							lw, lh = e.LabelH, e.LabelW
						}
						if overlaps(c0, a0, c1, a1, labels[i][0], labels[i][1], lw, lh) {
							return false
						}
					}
				}
				return true
			}
			crossingsBox := func(x0, y0, x1, y1 float64, ei int) int {
				cnt := 0
				for i := range edges {
					if i == ei {
						continue
					}
					route := edges[i].Route
					for j := 3; j < len(route); j += 3 {
						if math.Max(route[j-3], route[j]) > x0 && math.Min(route[j-3], route[j]) < x1 &&
							math.Max(route[j-2], route[j+1]) > y0 && math.Min(route[j-2], route[j+1]) < y1 {
							cnt++
							break
						}
					}
				}
				return cnt
			}
			meets := func(x, y float64, ei int) int {
				cnt := 0
				for i := range edges {
					route := edges[i].Route
					if i == ei || len(route) == 0 {
						continue
					}
					last := len(route) - 3
					if (math.Abs(route[0]-x) < 1 && math.Abs(route[1]-y) < 1) ||
						(math.Abs(route[last]-x) < 1 && math.Abs(route[last+1]-y) < 1) {
						cnt++
					}
				}
				return cnt
			}
			retraces := func(x0, y0, x1, y1 float64, ei int) bool {
				upright := math.Abs(x1-x0) < 0.5
				var lo, hi, line float64
				if upright {
					lo, hi, line = math.Min(y0, y1), math.Max(y0, y1), x0
				} else {
					lo, hi, line = math.Min(x0, x1), math.Max(x0, x1), y0
				}
				for i := range edges {
					other := &edges[i]
					if i == ei || other.Src == edges[ei].Src || other.Dst == edges[ei].Dst {
						continue
					}
					route := other.Route
					for j := 3; j < len(route); j += 3 {
						var u0, u1, v0, v1 float64
						if upright {
							u0, u1 = route[j-3], route[j]
							v0, v1 = route[j-2], route[j+1]
						} else {
							u0, u1 = route[j-2], route[j+1]
							v0, v1 = route[j-3], route[j]
						}
						if math.Abs(u0-line) >= laneNear || math.Abs(u1-line) >= laneNear {
							continue
						}
						if math.Min(hi, math.Max(v0, v1))-math.Max(lo, math.Min(v0, v1)) > 1 {
							return true
						}
					}
				}
				return false
			}

			for k := 0; k < m; k++ {
				e := &ledges[k]
				ei := edgeOf[k]
				out := &edges[ei]
				a, b := e.Tail, e.Head
				if LANE[a] == LANE[b] || math.Abs(C[b]-C[a]) < 1 {
					continue
				}
				ac, bc, aa, ba := C[a], C[b], amid(a), amid(b)
				dc, da := jsmath.Sign(bc-ac), jsmath.Sign(ba-aa)
				attempt := func(pts []float64, margin float64) bool {
					for p := 2; p < len(pts); p += 2 {
						if !clearBox(math.Min(pts[p-2], pts[p])-margin, math.Min(pts[p-1], pts[p+1])-margin,
							math.Max(pts[p-2], pts[p])+margin, math.Max(pts[p-1], pts[p+1])+margin, a, b, ei) {
							return false
						}
						if retraces(px(pts[p-2], pts[p-1]), py(pts[p-2], pts[p-1]), px(pts[p], pts[p+1]), py(pts[p], pts[p+1]), ei) {
							return false
						}
					}
					lc, la, longest := 0.0, 0.0, -1.0
					if out.LabelW > 0 {
						cw, ah := e.LabelW, e.LabelH
						for p := 2; p < len(pts); p += 2 {
							cc := (pts[p-2] + pts[p]) / 2
							ca := (pts[p-1] + pts[p+1]) / 2
							across := math.Abs(pts[p] - pts[p-2])
							alongDist := math.Abs(pts[p+1] - pts[p-1])
							run := across + alongDist
							if run <= longest {
								continue
							}
							if across > 0 {
								if across < cw+8 {
									continue
								}
							} else if alongDist < ah+8 {
								continue
							}
							if cc-cw/2 < 0 || cc+cw/2 > breadthTotal || ca-ah/2 < 0 || ca+ah/2 > length {
								continue
							}
							if !clearBox(cc-cw/2, ca-ah/2, cc+cw/2, ca+ah/2, -1, -1, ei) {
								continue
							}
							lx, ly := px(cc, ca), py(cc, ca)
							if crossingsBox(lx-out.LabelW/2, ly-out.LabelH/2, lx+out.LabelW/2, ly+out.LabelH/2, ei) > 0 {
								continue
							}
							lc, la, longest = cc, ca, run
						}
						if longest < 0 {
							return false
						}
					}
					way := []float64{pts[0], pts[1]}
					for p := 2; p < len(pts); p += 2 {
						dx, dy := pts[p]-pts[p-2], pts[p+1]-pts[p-1]
						run := math.Abs(dx) + math.Abs(dy)
						firstT, lastT := 0.0, 0.0
						if p > 2 {
							firstT = laneTurn
						}
						if p+2 < len(pts) {
							lastT = laneTurn
						}
						if run > firstT+lastT+1 {
							if firstT > 0 {
								way = append(way, pts[p-2]+(dx/run)*firstT, pts[p-1]+(dy/run)*firstT)
							}
							if lastT > 0 {
								way = append(way, pts[p]-(dx/run)*lastT, pts[p+1]-(dy/run)*lastT)
							}
						}
						way = append(way, pts[p], pts[p+1])
					}
					out.Route = make([]float64, 0, len(way)/2*3)
					for p := 0; p < len(way); p += 2 {
						var crosswise bool
						if p == 0 {
							crosswise = way[0] != way[2]
						} else {
							crosswise = way[p] != way[p-2]
						}
						ax := axis
						if crosswise {
							ax = 1 - axis
						}
						out.Route = append(out.Route, px(way[p], way[p+1]), py(way[p], way[p+1]), ax)
					}
					if out.LabelW > 0 {
						out.LabelX = px(lc, la)
						out.LabelY = py(lc, la)
						labels[ei] = [2]float64{lc, la}
					}
					routed[k] = 1
					return true
				}
				if attempt([]float64{ac + dc*SIZE[a]/2, aa, bc, aa, bc, ba - da*DEPTH[b]/2}, 2) {
					continue
				}
				if attempt([]float64{ac, aa + da*DEPTH[a]/2, ac, ba, bc - dc*SIZE[b]/2, ba}, 2) {
					continue
				}
				if work > routeBudget/laneRelay {
					continue
				}
				type aroundCand struct {
					pts  []float64
					cost float64
					lane int
				}
				var around []aroundCand
				lanePair := [2]int{int(LANE[a]), int(LANE[b])}
				if LANE[a] < LANE[b] {
					lanePair = [2]int{int(LANE[b]), int(LANE[a])}
				}
				for _, lane := range lanePair {
					inset := math.Max(pad[lane]-laneLeg, math.Min(pad[lane]/2, laneMargin-laneLeg))
					for _, ch := range [2]float64{laneStart[lane] + inset, laneStart[lane+1] - inset} {
						if math.Abs(ch-ac) < SIZE[a]/2+4 || math.Abs(ch-bc) < SIZE[b]/2+4 {
							continue
						}
						pts := []float64{ac + jsmath.Sign(ch-ac)*SIZE[a]/2, aa, ch, aa, ch, ba, bc + jsmath.Sign(ch-bc)*SIZE[b]/2, ba}
						cost := float64(meets(px(pts[0], pts[1]), py(pts[0], pts[1]), ei)+meets(px(pts[6], pts[7]), py(pts[6], pts[7]), ei)) * 1e6
						for p := 2; p < len(pts); p += 2 {
							x0, y0 := px(pts[p-2], pts[p-1]), py(pts[p-2], pts[p-1])
							x1, y1 := px(pts[p], pts[p+1]), py(pts[p], pts[p+1])
							cost += float64(crossingsBox(math.Min(x0, x1), math.Min(y0, y1), math.Max(x0, x1), math.Max(y0, y1), ei))*1e6 + math.Abs(x1-x0) + math.Abs(y1-y0)
						}
						around = append(around, aroundCand{pts: pts, cost: cost, lane: lane})
					}
				}
				slices.SortStableFunc(around, func(p, q aroundCand) int {
					if p.cost < q.cost {
						return -1
					}
					if p.cost > q.cost {
						return 1
					}
					return 0
				})
				for _, way := range around {
					if !attempt(way.pts, 1) {
						continue
					}
					used[way.lane] = 1
					break
				}
			}
		}

		if sideways {
			return placeResult{width: length, height: breadthTotal, routed: routed, margins: used, work: work}
		}
		return placeResult{width: breadthTotal, height: length, routed: routed, margins: used, work: work}
	}

	plain := make([]uint8, m)
	margins := make([]uint8, laneCount)
	placed := place(plain, margins)
	for round := 0; round < laneRounds && placed.work <= routeBudget/laneRelay; round++ {
		next := make([]uint8, m)
		if round == 0 {
			copy(next, placed.routed)
		} else {
			for k := 0; k < m; k++ {
				next[k] = plain[k] & placed.routed[k]
			}
		}
		if slices.Equal(next, plain) && slices.Equal(placed.margins, margins) {
			break
		}
		plain = next
		margins = placed.margins
		placed = place(plain, margins)
	}
	lost := false
	for k := 0; k < m; k++ {
		if plain[k] != 0 && placed.routed[k] == 0 {
			lost = true
			break
		}
	}
	if lost {
		placed = place(make([]uint8, m), make([]uint8, laneCount))
	}
	return CompoundResult{Width: placed.width, Height: placed.height}
}

func laneBorder(from, to *CNode) (float64, float64) {
	dx := to.X - from.X
	dy := to.Y - from.Y
	hw := math.Max(from.W/2, 0.5)
	hh := math.Max(from.H/2, 0.5)
	if math.Abs(dx) < hw && math.Abs(dy) < hh {
		toSide := hw - math.Abs(dx)
		toEnd := hh - math.Abs(dy)
		if toSide < toEnd {
			if dx < 0 {
				return from.X - hw, to.Y
			}
			return from.X + hw, to.Y
		}
		if dy < 0 {
			return to.X, from.Y - hh
		}
		return to.X, from.Y + hh
	}
	sx := math.Inf(1)
	if dx != 0 {
		sx = hw / math.Abs(dx)
	}
	sy := math.Inf(1)
	if dy != 0 {
		sy = hh / math.Abs(dy)
	}
	scale := math.Min(sx, sy)
	return from.X + dx*scale, from.Y + dy*scale
}
