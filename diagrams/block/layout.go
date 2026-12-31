package block

import (
	"math"
	"strconv"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/perr"
)

const maxSpan = 1000

type cell struct {
	children []*view
	columns  int
	span     int
	space    bool
	head     float64
	nw, nh   float64
	col, row int
	cols     int
	heights  []float64
	rowGaps  []float64
	colGaps  []float64
	x, y     float64
	w, h     float64
}

func calculateBlockPosition(columns, position int) (int, int) {
	if columns == 0 {
		perr.Throw(perr.Of("block", perr.New("Columns must be an integer !== 0.", core.ErrSemantic)))
	}
	if position < 0 {
		perr.Throw(perr.Of("block", perr.New("Position must be a non-negative integer."+strconv.Itoa(position), core.ErrSemantic)))
	}
	if columns < 0 {
		return position, 0
	}
	return position % columns, position / columns
}

func sumGaps(gaps []float64) float64 {
	var sum float64
	for _, g := range gaps {
		sum += g
	}
	return sum
}

func measureCell(box *view, gap, inset float64) {
	columns := box.columns
	var heights []float64
	position := 0
	cols := 0
	var cw, tallest float64
	for _, child := range box.children {
		px, py := calculateBlockPosition(columns, position)
		span := 1
		if child.span >= 1 {
			span = child.span
			if span > maxSpan {
				span = maxSpan
			}
		}
		if columns > 0 && span > columns-px {
			span = columns - px
		}
		child.span = span
		child.col = px
		child.row = py
		position += span
		if px+span > cols {
			cols = px + span
		}
		if py == len(heights) {
			heights = append(heights, 0)
		}
		if len(child.children) == 0 {
			heights[py] = -1
		} else if heights[py] >= 0 && child.nh > heights[py] {
			heights[py] = child.nh
		}
		if child.space {
			continue
		}
		width := (child.nw - gap*float64(span-1)) / float64(span)
		if width > cw {
			cw = width
		}
		if child.nh > tallest {
			tallest = child.nh
		}
	}
	height := float64(len(heights)-1)*gap + sumGaps(box.rowGaps)
	for row := range heights {
		if heights[row] < 0 {
			heights[row] = tallest
		}
		height += heights[row]
	}
	box.cols = cols
	box.heights = heights
	box.nw = math.Max(box.nw, float64(cols)*cw+float64(cols-1)*gap+sumGaps(box.colGaps)+2*inset)
	box.nh = height + 2*inset + box.head
}

func arrangeCell(box *view, gap, inset float64) {
	cols := box.cols
	heights := box.heights
	rowGaps := box.rowGaps
	colGaps := box.colGaps
	rows := len(heights)
	cw := (box.w - 2*inset - float64(cols-1)*gap - sumGaps(colGaps)) / float64(cols)
	room := box.h - 2*inset - box.head - float64(rows-1)*gap - sumGaps(rowGaps)
	var offsets []float64
	if len(colGaps) > 0 {
		var sum float64
		offsets = make([]float64, cols)
		for col := 0; col < cols; col++ {
			offsets[col] = sum
			if col < len(colGaps) {
				sum += colGaps[col]
			}
		}
	}
	var needed float64
	for _, h := range heights {
		needed += h
	}
	scale := 0.0
	share := 0.0
	if needed > 0 {
		scale = room / needed
	} else {
		share = room / float64(rows)
	}
	left := box.x - box.w/2 + inset
	top := box.y - box.h/2 + inset + box.head
	row := 0
	for _, child := range box.children {
		for ; row < child.row; row++ {
			rg := 0.0
			if row < len(rowGaps) {
				rg = rowGaps[row]
			}
			top += heights[row]*scale + share + gap + rg
		}
		before := 0.0
		if child.col < len(offsets) {
			before = offsets[child.col]
		}
		after := 0.0
		if end := child.col + child.span - 1; end < len(offsets) {
			after = offsets[end]
		}
		child.w = cw*float64(child.span) + gap*float64(child.span-1) + after - before
		child.h = heights[row]*scale + share
		child.x = left + float64(child.col)*(cw+gap) + before + child.w/2
		child.y = top + child.h/2
	}
}

func layoutCells(root *view, gap float64) (float64, float64) {
	order := []*view{root}
	for i := 0; i < len(order); i++ {
		order = append(order, order[i].children...)
	}
	for i := len(order) - 1; i >= 0; i-- {
		box := order[i]
		if len(box.children) > 0 {
			inset := gap
			if i == 0 {
				inset = 0
			}
			measureCell(box, gap, inset)
		}
	}
	root.w = root.nw
	root.h = root.nh
	root.x = root.w / 2
	root.y = root.h / 2
	for i, box := range order {
		if len(box.children) > 0 {
			inset := gap
			if i == 0 {
				inset = 0
			}
			arrangeCell(box, gap, inset)
		}
	}
	return root.w, root.h
}
