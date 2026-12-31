package architecture

import (
	"fmt"
	"math"
	"sort"
)

// grid holds the cell coordinates of all nodes and groups.
type grid struct {
	Col         []int32
	Row         []int32
	GroupCol    []int32
	GroupRow    []int32
	GroupCols   []int32
	GroupRows   []int32
	GroupParent []int32
	GroupEmpty  []bool
	NodeParent  []int32
}

var (
	gridDX = [4]int32{-1, 1, 0, 0}
	gridDY = [4]int32{0, 0, -1, 1}
)

func sideIndex(side Side) int {
	switch side {
	case SideL:
		return 0
	case SideR:
		return 1
	case SideT:
		return 2
	default:
		return 3
	}
}

const smallBlock = 64

type cellKey struct {
	x, y int32
}

type slideKey struct {
	rx, ry, rw, rh, sx, sy int32
}

func placeOnGrid(nodes []*ArchNode, groups []*ArchGroup, edges []ArchEdge, hints []ArchLayoutHint) grid {
	N := len(nodes)
	G := len(groups)
	root := G
	nodeIndex := make(map[string]int, N)
	groupIndex := make(map[string]int, G)
	parent := make([]int, N+G)
	for i := range parent {
		parent[i] = root
	}
	depth := make([]int, G+1)
	kids := make([][]int, G+1)

	for g, group := range groups {
		groupIndex[group.ID] = g
		if group.HasIn {
			if p, ok := groupIndex[group.In]; ok && p != g {
				parent[N+g] = p
				depth[g] = depth[p] + 1
				continue
			}
		}
		depth[g] = 1
	}
	for i, node := range nodes {
		nodeIndex[node.ID] = i
		if node.HasIn {
			if p, ok := groupIndex[node.In]; ok {
				parent[i] = p
			}
		}
		kids[parent[i]] = append(kids[parent[i]], i)
	}
	for g := 0; g < G; g++ {
		kids[parent[N+g]] = append(kids[parent[N+g]], N+g)
	}

	var linkA, linkB, sideA, sideB, itemA, itemB []int
	hintLinks := make([][]int, N+G)
	edgeLinks := make([][]int, N+G)

	addLink := func(a, b, sa, sb int, lists [][]int) {
		if a == b {
			return
		}
		ia, ib := a, b
		ca, cb := parent[a], parent[b]
		for ca != cb {
			if depth[ca] >= depth[cb] {
				ia = N + ca
				ca = parent[ia]
			} else {
				ib = N + cb
				cb = parent[ib]
			}
		}
		k := len(linkA)
		linkA = append(linkA, a)
		linkB = append(linkB, b)
		sideA = append(sideA, sa)
		sideB = append(sideB, sb)
		itemA = append(itemA, ia)
		itemB = append(itemB, ib)
		lists[ia] = append(lists[ia], k)
		lists[ib] = append(lists[ib], k)
	}

	for _, hint := range hints {
		row := hint.Direction == "row"
		sa, sb := 3, 2
		if row {
			sa, sb = 1, 0
		}
		for i := 1; i < len(hint.Members); i++ {
			a, oka := nodeIndex[hint.Members[i-1]]
			b, okb := nodeIndex[hint.Members[i]]
			if oka && okb {
				addLink(a, b, sa, sb, hintLinks)
			}
		}
	}
	for _, likeSides := range [2]bool{false, true} {
		for _, edge := range edges {
			if (edge.LhsDir == edge.RhsDir) != likeSides {
				continue
			}
			a, oka := nodeIndex[edge.LhsID]
			b, okb := nodeIndex[edge.RhsID]
			if oka && okb {
				addLink(a, b, sideIndex(edge.LhsDir), sideIndex(edge.RhsDir), edgeLinks)
			}
		}
	}

	x := make([]int32, N+G)
	y := make([]int32, N+G)
	w := make([]int32, N+G)
	h := make([]int32, N+G)
	for i := range w {
		w[i] = 1
		h[i] = 1
	}
	placed := make([]bool, N+G)

	var order []int
	cells := make(map[cellKey]int)
	var large []int
	reach := make(map[slideKey]int32)
	var first int
	var ax, ay int32

	anchor := func(node, item int) {
		ax, ay = 0, 0
		for cur := node; cur != item; cur = N + parent[cur] {
			ax += x[cur]
			ay += y[cur]
		}
	}

	put := func(item int, px, py int32) {
		x[item] = px
		y[item] = py
		placed[item] = true
		order = append(order, item)
		if int(w[item])*int(h[item]) > smallBlock {
			large = append(large, item)
			return
		}
		for cy := py; cy < py+h[item]; cy++ {
			for cx := px; cx < px+w[item]; cx++ {
				cells[cellKey{cx, cy}] = item
			}
		}
	}

	overlaps := func(item int, rx, ry, rw, rh int32) bool {
		return x[item] < rx+rw && rx < x[item]+w[item] && y[item] < ry+rh && ry < y[item]+h[item]
	}

	collide := func(rx, ry, rw, rh int32) int {
		if int(rw)*int(rh) > smallBlock {
			for i := first; i < len(order); i++ {
				if overlaps(order[i], rx, ry, rw, rh) {
					return order[i]
				}
			}
			return -1
		}
		for cy := ry; cy < ry+rh; cy++ {
			for cx := rx; cx < rx+rw; cx++ {
				if hit, ok := cells[cellKey{cx, cy}]; ok {
					return hit
				}
			}
		}
		for _, item := range large {
			if overlaps(item, rx, ry, rw, rh) {
				return item
			}
		}
		return -1
	}

	slide := func(rx, ry, rw, rh, sx, sy int32) int32 {
		key := slideKey{rx, ry, rw, rh, sx, sy}
		k := reach[key]
		for {
			hit := collide(rx+k*sx, ry+k*sy, rw, rh)
			if hit < 0 {
				break
			}
			switch {
			case sx > 0:
				k = x[hit] + w[hit] - rx
			case sx < 0:
				k = rx + rw - x[hit]
			case sy > 0:
				k = y[hit] + h[hit] - ry
			default:
				k = ry + rh - y[hit]
			}
		}
		reach[key] = k
		return k
	}

	follow := func(from, k int) {
		forward := itemA[k] == from
		to := itemA[k]
		if forward {
			to = itemB[k]
		}
		if placed[to] {
			return
		}
		sp, sq := sideB[k], sideA[k]
		la, lb := linkB[k], linkA[k]
		if forward {
			sp, sq = sideA[k], sideB[k]
			la, lb = linkA[k], linkB[k]
		}
		anchor(la, from)
		pax, pay := ax, ay
		anchor(lb, to)
		dx, dy := gridDX[sp], gridDY[sp]
		var shiftX, shiftY int32
		facing := gridDX[sp]+gridDX[sq] == 0 && gridDY[sp]+gridDY[sq] == 0
		if sp == sq {
			if gridDX[sp] == 0 {
				dx = 1
			} else {
				dx = 0
			}
			dy = 1 - dx
		} else if !facing {
			shiftX = -gridDX[sq]
			shiftY = -gridDY[sq]
		}
		var bx, by int32
		if dx != 0 {
			if dx > 0 {
				bx = x[from] + w[from]
			} else {
				bx = x[from] - w[to]
			}
			by = y[from] + pay + shiftY - ay
		} else {
			if dy > 0 {
				by = y[from] + h[from]
			} else {
				by = y[from] - h[to]
			}
			bx = x[from] + pax + shiftX - ax
		}
		if facing {
			list := edgeLinks[to]
			if len(list) > 1 {
				var wanted []int
				for _, j := range list {
					toIsB := itemB[j] == to
					other := itemB[j]
					oSide, tSide := sideB[j], sideA[j]
					oLink, tLink := linkB[j], linkA[j]
					if toIsB {
						other = itemA[j]
						oSide, tSide = sideA[j], sideB[j]
						oLink, tLink = linkA[j], linkB[j]
					}
					if !placed[other] || oSide != sp || tSide != sq {
						continue
					}
					anchor(oLink, other)
					var at int32
					if dx != 0 {
						at = y[other] + ay
					} else {
						at = x[other] + ax
					}
					anchor(tLink, to)
					if dx != 0 {
						wanted = append(wanted, int(at-ay))
					} else {
						wanted = append(wanted, int(at-ax))
					}
				}
				if len(wanted) > 1 {
					sort.Ints(wanted)
					mid := int32(wanted[(len(wanted)-1)>>1])
					if dx != 0 {
						by = mid
					} else {
						bx = mid
					}
				}
			}
			var px int32
			if dx == 0 {
				px = 1
			}
			py := 1 - px
			forth := slide(bx, by, w[to], h[to], px, py)
			var back int32
			if forth != 0 {
				back = slide(bx, by, w[to], h[to], -px, -py)
			}
			near := forth
			if back < forth {
				near = -back
			}
			bx += px * near
			by += py * near
		} else {
			far := slide(bx, by, w[to], h[to], dx, dy)
			bx += dx * far
			by += dy * far
		}
		put(to, bx, by)
	}

	layoutContainer := func(c int) {
		items := kids[c]
		if len(items) == 0 {
			return
		}
		order = order[:0]
		var starts []int
		for _, start := range items {
			if placed[start] {
				continue
			}
			first = len(order)
			starts = append(starts, first)
			clear(cells)
			large = large[:0]
			clear(reach)
			put(start, 0, 0)
			hintAt, edgeAt, linkAt := first, first, 0
			for {
				if hintAt < len(order) {
					from := order[hintAt]
					hintAt++
					for _, k := range hintLinks[from] {
						follow(from, k)
					}
					continue
				}
				if edgeAt >= len(order) {
					break
				}
				list := edgeLinks[order[edgeAt]]
				if linkAt >= len(list) {
					edgeAt++
					linkAt = 0
					continue
				}
				follow(order[edgeAt], list[linkAt])
				linkAt++
			}
		}
		starts = append(starts, len(order))

		count := len(starts) - 1
		minX := make([]int32, count)
		minY := make([]int32, count)
		partW := make([]int32, count)
		partH := make([]int32, count)
		var area int64
		var widest int32
		for p := 0; p < count; p++ {
			var x0, y0 int32 = math.MaxInt32, math.MaxInt32
			var x1, y1 int32 = math.MinInt32, math.MinInt32
			for i := starts[p]; i < starts[p+1]; i++ {
				item := order[i]
				if x[item] < x0 {
					x0 = x[item]
				}
				if y[item] < y0 {
					y0 = y[item]
				}
				if x[item]+w[item] > x1 {
					x1 = x[item] + w[item]
				}
				if y[item]+h[item] > y1 {
					y1 = y[item] + h[item]
				}
			}
			minX[p] = x0
			minY[p] = y0
			partW[p] = x1 - x0
			partH[p] = y1 - y0
			area += int64(partW[p]) * int64(partH[p])
			if partW[p] > widest {
				widest = partW[p]
			}
		}
		limit := int32(math.Ceil(math.Sqrt(float64(area) * 2)))
		if widest > limit {
			limit = widest
		}
		var cx, cy, shelf, width int32
		for p := 0; p < count; p++ {
			if cx > 0 && cx+partW[p] > limit {
				cy += shelf
				cx = 0
				shelf = 0
			}
			for i := starts[p]; i < starts[p+1]; i++ {
				x[order[i]] += cx - minX[p]
				y[order[i]] += cy - minY[p]
			}
			cx += partW[p]
			if partH[p] > shelf {
				shelf = partH[p]
			}
			if cx > width {
				width = cx
			}
		}
		if c < G {
			w[N+c] = width
			h[N+c] = cy + shelf
		}
	}

	for c := G - 1; c >= 0; c-- {
		layoutContainer(c)
	}
	layoutContainer(root)

	groupCol := make([]int32, G)
	groupRow := make([]int32, G)
	groupParent := make([]int32, G)
	groupEmpty := make([]bool, G)
	for g := 0; g < G; g++ {
		p := parent[N+g]
		if p == root {
			groupParent[g] = -1
			groupCol[g] = x[N+g]
			groupRow[g] = y[N+g]
		} else {
			groupParent[g] = int32(p)
			groupCol[g] = x[N+g] + groupCol[p]
			groupRow[g] = y[N+g] + groupRow[p]
		}
		if len(kids[g]) == 0 {
			groupEmpty[g] = true
		}
	}
	col := make([]int32, N)
	row := make([]int32, N)
	nodeParent := make([]int32, N)
	for i := 0; i < N; i++ {
		p := parent[i]
		if p == root {
			nodeParent[i] = -1
			col[i] = x[i]
			row[i] = y[i]
		} else {
			nodeParent[i] = int32(p)
			col[i] = x[i] + groupCol[p]
			row[i] = y[i] + groupRow[p]
		}
	}

	// Keep unused fmt import out.
	_ = fmt.Sprintf

	return grid{
		Col:         col,
		Row:         row,
		GroupCol:    groupCol,
		GroupRow:    groupRow,
		GroupCols:   append([]int32(nil), w[N:]...),
		GroupRows:   append([]int32(nil), h[N:]...),
		GroupParent: groupParent,
		GroupEmpty:  groupEmpty,
		NodeParent:  nodeParent,
	}
}
