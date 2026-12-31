package block

import (
	"math"
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/svg"
)

const (
	dirRight = 1
	dirLeft  = 2
	dirUp    = 4
	dirDown  = 8

	arrowOverhang = 7.0
	arrowMaxDepth = 20.0
	arrowNub      = 12.0
)

type arrowSizeInfo struct {
	w, h   float64
	dx, dy float64
}

func arrowMask(directions []string) int {
	mask := 0
	for _, direction := range directions {
		switch jsstr.Trim(direction) {
		case "right":
			mask |= dirRight
		case "left":
			mask |= dirLeft
		case "up":
			mask |= dirUp
		case "down":
			mask |= dirDown
		case "x":
			mask |= dirRight | dirLeft
		case "y":
			mask |= dirUp | dirDown
		}
	}
	return mask
}

func dirBit(mask, flag int) float64 {
	if mask&flag != 0 {
		return 1
	}
	return 0
}

func arrowAxis(mask int) string {
	if mask != 0 && mask&(dirUp|dirDown) == 0 {
		return "x"
	}
	if mask != 0 && mask&(dirRight|dirLeft) == 0 {
		return "y"
	}
	return ""
}

func computeArrowSize(mask int, tw, th float64) arrowSizeInfo {
	axis := arrowAxis(mask)
	across := dirBit(mask, dirLeft) - dirBit(mask, dirRight)
	along := dirBit(mask, dirUp) - dirBit(mask, dirDown)
	if axis == "x" {
		h := math.Max(th+8, 14) + 2*arrowOverhang
		depth := math.Min(h/2, arrowMaxDepth)
		heads := 1.0
		if mask == dirRight|dirLeft {
			heads = 2.0
		}
		return arrowSizeInfo{
			w:  math.Max(tw+12, 16) + depth*heads,
			h:  h,
			dx: (across * depth) / 2,
		}
	}
	if axis == "y" {
		w := math.Max(tw+16, 14) + 2*arrowOverhang
		depth := math.Min(w/2, arrowMaxDepth)
		heads := 1.0
		if mask == dirUp|dirDown {
			heads = 2.0
		}
		return arrowSizeInfo{
			w:  w,
			h:  math.Max(th+8, 16) + depth*heads,
			dy: (along * depth) / 2,
		}
	}
	return arrowSizeInfo{
		w:  math.Max(tw+16, 24) + arrowNub*(dirBit(mask, dirLeft)+dirBit(mask, dirRight)),
		h:  math.Max(th+8, 24) + arrowNub*(dirBit(mask, dirUp)+dirBit(mask, dirDown)),
		dx: (across * arrowNub) / 2,
		dy: (along * arrowNub) / 2,
	}
}

func drawArrow(mask int, w, h float64, attrs string) string {
	axis := arrowAxis(mask)
	x := w / 2
	y := h / 2
	var p []float64
	if axis == "x" {
		depth := math.Min(y, arrowMaxDepth)
		s := y - arrowOverhang
		x0 := -x
		if mask&dirLeft != 0 {
			x0 = -x + depth
		}
		x1 := x
		if mask&dirRight != 0 {
			x1 = x - depth
		}
		p = append(p, x0, -s, x1, -s)
		if mask&dirRight != 0 {
			p = append(p, x1, -y, x, 0, x1, y)
		}
		p = append(p, x1, s, x0, s)
		if mask&dirLeft != 0 {
			p = append(p, x0, y, -x, 0, x0, -y)
		}
	} else if axis == "y" {
		depth := math.Min(x, arrowMaxDepth)
		s := x - arrowOverhang
		y0 := -y
		if mask&dirUp != 0 {
			y0 = -y + depth
		}
		y1 := y
		if mask&dirDown != 0 {
			y1 = y - depth
		}
		p = append(p, s, y0, s, y1)
		if mask&dirDown != 0 {
			p = append(p, x, y1, 0, y, -x, y1)
		}
		p = append(p, -s, y1, -s, y0)
		if mask&dirUp != 0 {
			p = append(p, -x, y0, 0, -y, x, y0)
		}
	} else {
		x0 := -x
		if mask&dirLeft != 0 {
			x0 = -x + arrowNub
		}
		x1 := x
		if mask&dirRight != 0 {
			x1 = x - arrowNub
		}
		y0 := -y
		if mask&dirUp != 0 {
			y0 = -y + arrowNub
		}
		y1 := y
		if mask&dirDown != 0 {
			y1 = y - arrowNub
		}
		cx := (x0 + x1) / 2
		cy := (y0 + y1) / 2
		kx := math.Min(10, (x1-x0)/2)
		ky := math.Min(10, (y1-y0)/2)
		p = append(p, x0, y0)
		if mask&dirUp != 0 {
			p = append(p, cx-kx, y0, cx, -y, cx+kx, y0)
		}
		p = append(p, x1, y0)
		if mask&dirRight != 0 {
			p = append(p, x1, cy-ky, x, cy, x1, cy+ky)
		}
		p = append(p, x1, y1)
		if mask&dirDown != 0 {
			p = append(p, cx+kx, y1, cx, y, cx-kx, y1)
		}
		p = append(p, x0, y1)
		if mask&dirLeft != 0 {
			p = append(p, x0, cy+ky, -x, cy, x0, cy-ky)
		}
	}
	var pts strings.Builder
	for i := 0; i < len(p); i += 2 {
		if i > 0 {
			pts.WriteByte(' ')
		}
		pts.WriteString(svg.Num(p[i]) + "," + svg.Num(p[i+1]))
	}
	return `<polygon points="` + pts.String() + `" stroke-linejoin="round"` + attrs + `/>`
}
