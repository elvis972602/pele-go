package layout

import (
	"math"

	"github.com/elvis972602/pele-go/core"
)

type compPart struct {
	nodes  []*CNode
	edges  []*CEdge
	left   float64
	top    float64
	right  float64
	bottom float64
}

// WrapComponents moves disconnected components into rows without changing internal layouts.
func WrapComponents(nodes []CNode, edges []CEdge, width, gap float64) (CompoundResult, bool) {
	parent := make([]int32, len(nodes))
	for i := range parent {
		parent[i] = int32(i)
	}
	root := func(i int) int {
		for int(parent[i]) != i {
			parent[i] = parent[parent[i]]
			i = int(parent[i])
		}
		return i
	}
	join := func(a, b int) { parent[root(a)] = int32(root(b)) }
	for i := range nodes {
		if nodes[i].Parent >= 0 {
			join(i, nodes[i].Parent)
		}
	}
	for i := range edges {
		join(edges[i].Src, edges[i].Dst)
	}

	parts := core.NewMap[int, *compPart]()
	include := func(p *compPart, x, y, w, h float64) {
		p.left = math.Min(p.left, x-w/2)
		p.top = math.Min(p.top, y-h/2)
		p.right = math.Max(p.right, x+w/2)
		p.bottom = math.Max(p.bottom, y+h/2)
	}
	for i := range nodes {
		id := root(i)
		part, ok := parts.Get(id)
		if !ok {
			part = &compPart{left: math.Inf(1), top: math.Inf(1), right: math.Inf(-1), bottom: math.Inf(-1)}
			parts.Set(id, part)
		}
		c := &nodes[i]
		part.nodes = append(part.nodes, c)
		include(part, c.X, c.Y, c.W, c.H)
	}
	if parts.Len() < 2 {
		return CompoundResult{}, false
	}
	for i := range edges {
		e := &edges[i]
		part, _ := parts.Get(root(e.Src))
		part.edges = append(part.edges, e)
		for k := 0; k < len(e.Route); k += 3 {
			include(part, e.Route[k], e.Route[k+1], 0, 0)
		}
		if e.LabelW > 0 {
			include(part, e.LabelX, e.LabelY, e.LabelW, e.LabelH)
		}
	}

	x, y, rowHeight, right := 0.0, 0.0, 0.0, 0.0
	from := math.Inf(1)
	to := math.Inf(-1)
	shifts := make([]float64, 0, parts.Len()*2)
	for _, entry := range parts.Entries() {
		part := entry.Value
		w := part.right - part.left
		h := part.bottom - part.top
		if x > 0 && x+w > width {
			y += rowHeight + gap
			x = 0
			rowHeight = 0
		}
		shifts = append(shifts, x-part.left, y-part.top)
		from = math.Min(from, part.left)
		to = math.Max(to, part.right)
		right = math.Max(right, x+w)
		rowHeight = math.Max(rowHeight, h)
		x += w + gap
	}
	if right >= to-from {
		return CompoundResult{}, false
	}
	k := 0
	for _, entry := range parts.Entries() {
		part := entry.Value
		ox, oy := shifts[k], shifts[k+1]
		k += 2
		for _, c := range part.nodes {
			c.X += ox
			c.Y += oy
		}
		for _, e := range part.edges {
			for i := 0; i < len(e.Route); i += 3 {
				e.Route[i] += ox
				e.Route[i+1] += oy
			}
			e.LabelX += ox
			e.LabelY += oy
		}
	}
	return CompoundResult{Width: right, Height: y + rowHeight}, true
}
