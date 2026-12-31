package flowchart

import (
	"math"
	"slices"

	"github.com/elvis972602/pele-go/internal/layout"
)

// Try alternative sibling orders. Each trial lays out the entire hierarchy,
// including its border ports. Never move a group independently of its routes.
func enhancedLayout(nodes []layout.CNode, edges []layout.CEdge, dir layout.Dir, opt layout.LayeredOptions) layout.CompoundResult {
	if len(edges) < 2 || len(edges) > 500 || len(nodes) > 500 {
		return layout.CompoundLayout(nodes, edges, dir, opt)
	}
	original := slices.Clone(nodes)
	input := slices.Clone(edges)
	best := layout.CompoundLayout(nodes, edges, dir, opt)
	style := layout.StyleOf(opt)
	score := layout.RouteCrossings(nodes, edges, style)
	if score == 0 {
		return best
	}
	// Order leaves by the mean cross-axis position of their neighbours.
	// Reversing the declaration order supplies a second deterministic tie break.
	sum := make([]float64, len(nodes))
	degree := make([]int, len(nodes))
	across := func(n int) float64 {
		if dir == layout.DirLR || dir == layout.DirRL {
			return nodes[n].Y
		}
		return nodes[n].X
	}
	for _, e := range edges {
		sum[e.Src] += across(e.Dst)
		sum[e.Dst] += across(e.Src)
		degree[e.Src]++
		degree[e.Dst]++
	}
	order := make([]int, len(nodes))
	for i := range nodes {
		order[i] = i
		if degree[i] > 0 {
			sum[i] /= float64(degree[i])
		} else {
			sum[i] = across(i)
		}
	}
	slices.SortStableFunc(order, func(i, j int) int {
		if sum[i] < sum[j] {
			return -1
		}
		if sum[i] > sum[j] {
			return 1
		}
		return 0
	})
	maxArea := best.Width * best.Height * 1.25
	for attempt := 0; attempt < 2 && score > 0; attempt++ {
		trial := slices.Clone(original)
		routes := slices.Clone(input)
		for i, j := range order {
			if attempt == 0 {
				trial[j].Seq = i
			} else {
				trial[i].Seq = len(order) - 1 - i
			}
		}
		result := layout.CompoundLayout(trial, routes, dir, opt)
		if result.Width*result.Height > maxArea {
			continue
		}
		if n := layout.RouteCrossings(trial, routes, style); n < score {
			copy(nodes, trial)
			copy(edges, routes)
			best, score = result, n
		}
	}
	return best
}

type labelBox struct{ x, y, w, h float64 }

func (a labelBox) overlaps(b labelBox) bool {
	return math.Abs(a.x-b.x) < (a.w+b.w)/2 && math.Abs(a.y-b.y) < (a.h+b.h)/2
}

// Run after loop routing has placed self-loop labels. Reserve every label,
// including those yet to be processed, so fixing one pair cannot create
// another overlap. Do not detach a label arbitrarily far from its route.
func separateLabels(nodes []layout.CNode, edges []layout.CEdge, views []nodeView, width, height, top float64) {
	var boxes []labelBox
	var ids []int
	for i, e := range edges {
		if e.LabelW > 0 {
			ids = append(ids, i)
			boxes = append(boxes, labelBox{e.LabelX, e.LabelY, e.LabelW, e.LabelH})
		}
	}
	if len(ids) == 0 {
		return
	}
	for i, n := range nodes {
		if n.IsGroup {
			if views[i].label.Height > 0 {
				boxes = append(boxes, labelBox{n.X, n.Y - n.H/2 + n.PadTop/2, n.W, n.PadTop})
			}
		} else {
			boxes = append(boxes, labelBox{n.X, n.Y, views[i].w + 4, views[i].h + 4})
		}
	}
	for i, id := range ids {
		start := boxes[i]
		// Only nearby obstacles can intersect the bounded search area.
		var near []labelBox
		conflict := false
		radius := min(80.0, max(32.0, start.h*2))
		region := labelBox{start.x, start.y, start.w + 2*radius, start.h + 2*radius}
		for j, b := range boxes {
			if j != i && region.overlaps(b) {
				near = append(near, b)
				conflict = conflict || start.overlaps(b)
			}
		}
		// Avoid a quadratic candidate scan within a single dense neighbourhood.
		if !conflict || len(near) > 64 {
			continue
		}
		best := start
		distance := radius*radius + 1
		try := func(x, y float64) {
			d := (x-start.x)*(x-start.x) + (y-start.y)*(y-start.y)
			if d >= distance || x < start.w/2 || x > width-start.w/2 || y < top+start.h/2 || y > height-start.h/2 {
				return
			}
			candidate := labelBox{x, y, start.w, start.h}
			for _, b := range near {
				if candidate.overlaps(b) {
					return
				}
			}
			best, distance = candidate, d
		}
		for _, b := range near {
			if !start.overlaps(b) {
				continue
			}
			dx, dy := (b.w+start.w)/2+0.5, (b.h+start.h)/2+0.5
			try(start.x, b.y-dy)
			try(start.x, b.y+dy)
			try(b.x-dx, start.y)
			try(b.x+dx, start.y)
		}
		boxes[i] = best
		edges[id].LabelX, edges[id].LabelY = best.x, best.y
	}
}
