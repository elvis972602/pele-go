package treemap

import (
	"math"
	"sort"

	"github.com/elvis972602/pele-go/internal/jsmath"
)

type box struct {
	node     *Node
	parent   *box
	series   int
	value    float64
	children []*box
	headed   bool
	header   float64
	x        float64
	y        float64
	w        float64
	h        float64
}

type insets struct {
	gap    float64
	header float64
	short  float64
	side   float64
}

func newBox(node *Node, parent *box, series int) *box {
	val := 0.0
	if node.IsLeaf && node.HasValue && !math.IsInf(node.Value, 0) && !math.IsNaN(node.Value) && node.Value > 0 {
		val = node.Value
	}
	return &box{node: node, parent: parent, series: series, value: val}
}

func clampRange(v, low, high float64) float64 {
	if v >= low {
		return math.Min(v, high)
	}
	return low
}

func squarify(boxes []*box, total, x, y, w, h, gap float64) {
	rest := total
	from := 0
	for from < len(boxes) {
		scale := (w * h) / rest
		side := math.Min(w, h)
		sum := boxes[from].value * scale
		largest := sum
		worst := math.Max((side*side*largest)/(sum*sum), (sum*sum)/(side*side*largest))
		to := from + 1
		for to < len(boxes) {
			smallest := boxes[to].value * scale
			next := sum + smallest
			ratio := math.Max((side*side*largest)/(next*next), (next*next)/(side*side*smallest))
			if ratio > worst {
				break
			}
			worst = ratio
			sum = next
			to++
		}

		thickness := sum / side
		offset := 0.0
		for i := from; i < to; i++ {
			b := boxes[i]
			length := (b.value * scale) / thickness
			if i == to-1 {
				length = side - offset
			}
			var bx, by, bw, bh float64
			if w >= h {
				bx, by, bw, bh = x, y+offset, thickness, length
			} else {
				bx, by, bw, bh = x+offset, y, length, thickness
			}
			gx := 0.0
			if jsmath.Round(bx+bw-gap/2) > jsmath.Round(bx+gap/2) {
				gx = gap / 2
			}
			gy := 0.0
			if jsmath.Round(by+bh-gap/2) > jsmath.Round(by+gap/2) {
				gy = gap / 2
			}
			b.x = jsmath.Round(bx + gx)
			b.y = jsmath.Round(by + gy)
			b.w = jsmath.Round(bx+bw-gx) - b.x
			b.h = jsmath.Round(by+bh-gy) - b.y
			offset += length
			rest -= b.value
		}
		if w >= h {
			x += thickness
			w -= thickness
		} else {
			y += thickness
			h -= thickness
		}
		from = to
	}
}

func layoutTreemap(roots []*Node, width, height float64, ins insets) []*box {
	top := make([]*box, len(roots))
	all := make([]*box, len(roots))
	for i, node := range roots {
		b := newBox(node, nil, i)
		top[i] = b
		all[i] = b
	}
	for i := 0; i < len(all); i++ {
		parent := all[i]
		for _, node := range parent.node.Children {
			child := newBox(node, parent, parent.series)
			parent.children = append(parent.children, child)
			all = append(all, child)
		}
	}
	for i := len(all) - 1; i >= 0; i-- {
		b := all[i]
		if b.parent != nil {
			b.parent.value += b.value
		}
	}

	var placed []*box
	place := func(children []*box, x, y, w, h float64) {
		var shown []*box
		total := 0.0
		for _, b := range children {
			if b.value > 0 {
				shown = append(shown, b)
				total += b.value
			}
		}
		sort.SliceStable(shown, func(i, j int) bool {
			return shown[i].value > shown[j].value
		})
		if len(shown) == 0 || math.IsInf(total, 0) || math.IsNaN(total) {
			return
		}
		w = math.Max(0, w)
		h = math.Max(0, h)
		if w > 0 && h > 0 {
			squarify(shown, total, x-ins.gap/2, y-ins.gap/2, w+ins.gap, h+ins.gap, ins.gap)
		}
		for _, b := range shown {
			x0 := clampRange(b.x, x, x+w)
			y0 := clampRange(b.y, y, y+h)
			b.w = clampRange(b.x+b.w, x0, x+w) - x0
			b.h = clampRange(b.y+b.h, y0, y+h) - y0
			b.x = x0
			b.y = y0
			placed = append(placed, b)
		}
	}

	place(top, 0, 0, width, height)
	for i := 0; i < len(placed); i++ {
		b := placed[i]
		if len(b.children) == 0 {
			continue
		}
		hdr := ins.short
		if b.h-ins.header-ins.side >= 12 {
			hdr = ins.header
		}
		b.headed = b.w > math.Max(24, 2*ins.side) && b.h-hdr-ins.side >= 8
		if b.headed {
			b.header = hdr
			place(b.children, b.x+ins.side, b.y+hdr, b.w-2*ins.side, b.h-hdr-ins.side)
		} else {
			b.header = 0
			place(b.children, b.x, b.y, b.w, b.h)
		}
	}
	return placed
}
