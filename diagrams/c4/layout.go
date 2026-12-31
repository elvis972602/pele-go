package c4

import (
	"math"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const (
	c4ShapeW    = 216.0
	c4ShapeMinH = 64.0
	c4PadX      = 14.0
	c4PadY      = 12.0
	c4GapX      = c4Narrow + c4LabelPad + 3*svg.Arrow
	c4GapY      = 88.0
	c4GroupPad  = c4Lane + 8
	c4GroupGap  = 48.0
	c4HeadLeft  = 16.0
	c4HeadTop   = 10.0
)

var c4Forms = map[string]string{
	"person":    "person",
	"box":       "rect",
	"rounded":   "rect",
	"component": "rect",
	"cylinder":  "cyl",
	"database":  "cyl",
	"db":        "cyl",
	"queue":     "h-cyl",
	"pipe":      "h-cyl",
}

type layoutNode struct {
	box
	shape  *C4Shape
	labels [4]text.Label
	textH  float64
}

type layoutGroup struct {
	box
	boundary *C4Boundary
	kids     []*layoutGroup
	nodes    []*layoutNode
	labels   []text.Label
	head     float64
	headW    float64
	headX    float64
}

type c4Layout struct {
	order  []*layoutGroup
	shapes map[*C4Shape]*box
	bounds map[*C4Boundary]*box
}

func formOf(sh *C4Shape) string {
	if f, ok := c4Forms[strings.ToLower(sh.Shape)]; ok {
		return f
	}
	if f, ok := c4Forms[strings.ToLower(sh.Sprite)]; ok {
		return f
	}
	if sh.Tags != "" {
		for _, tag := range strings.Split(sh.Tags, ",") {
			if f, ok := c4Forms[strings.ToLower(jsstr.Trim(tag))]; ok {
				return f
			}
		}
	}
	k := sh.Kind
	switch {
	case strings.HasSuffix(k, "person"):
		return "person"
	case strings.HasSuffix(k, "_db"):
		return "cyl"
	case strings.HasSuffix(k, "_queue"):
		return "h-cyl"
	default:
		return "rect"
	}
}

func measureShape(sh *C4Shape, measurer core.TextMeasurer, size, small, width float64, rc *types.RenderContext) *layoutNode {
	form := formOf(sh)
	capW := 0.0
	if form == "h-cyl" {
		capW = 36
	}
	capH := 0.0
	switch form {
	case "person":
		capH = c4Head
	case "cyl":
		capH = 24
	}
	inner := width - 2*c4PadX - capW
	techn := ""
	if sh.Techn != "" {
		techn = "[" + sh.Techn + "]"
	}
	labels := [4]text.Label{
		text.LayoutLabel("«"+strings.ReplaceAll(sh.Kind, "_", " ")+"»", true, false, measurer, small-1, inner, 0, rc),
		text.LayoutLabel(sh.Label, sh.Label != "", false, measurer, size, inner, text.StyleBold, rc),
		text.LayoutLabel(techn, techn != "", false, measurer, small, inner, 0, rc),
		text.LayoutLabel(sh.Descr, sh.Descr != "", false, measurer, small, inner, 0, rc),
	}
	var tw float64
	textH := 0.0
	if labels[3].Height > 0 {
		textH = 4
	}
	for _, lbl := range labels {
		if lbl.Width > tw {
			tw = lbl.Width
		}
		textH += lbl.Height
	}
	return &layoutNode{
		box: box{
			w:    math.Max(width, tw+2*c4PadX+capW),
			h:    math.Max(c4ShapeMinH, textH+2*c4PadY+capH),
			form: form,
		},
		shape:  sh,
		labels: labels,
		textH:  textH,
	}
}

func placeRows(boxes []*box, perRow int, gapX, gapY float64, stretch bool) (float64, float64) {
	var width, y float64
	for from := 0; from < len(boxes); from += perRow {
		to := min(len(boxes), from+perRow)
		var x, rowH float64
		for i := from; i < to; i++ {
			if boxes[i].h > rowH {
				rowH = boxes[i].h
			}
		}
		for i := from; i < to; i++ {
			b := boxes[i]
			b.x = x
			b.y = y
			if stretch {
				b.h = rowH
			}
			x += b.w + gapX
		}
		if x-gapX > width {
			width = x - gapX
		}
		y += rowH + gapY
	}
	if len(boxes) > 0 {
		return width, y - gapY
	}
	return width, 0
}

func layoutC4(db *Model, measurer core.TextMeasurer, size, small float64, room float64, hasRoom bool, gap float64, rc *types.RenderContext) c4Layout {
	groupPad := c4GroupPad
	if hasRoom {
		groupPad = 12
	}
	groups := make(map[*C4Boundary]*layoutGroup, len(db.Boundaries))
	for _, boundary := range db.Boundaries {
		labelRoom := 4000.0
		if hasRoom {
			labelRoom = math.Max(80, room-2*c4HeadLeft-2*c4GroupPad*2)
		}
		var labels []text.Label
		if boundary.Parent != nil {
			bType := ""
			if boundary.Type != "" {
				bType = "[" + boundary.Type + "]"
			}
			labels = []text.Label{
				text.LayoutLabel(boundary.Label, boundary.Label != "", false, measurer, size, labelRoom, text.StyleBold, rc),
				text.LayoutLabel(bType, bType != "", false, measurer, small, labelRoom, 0, rc),
				text.LayoutLabel(boundary.Descr, boundary.Descr != "", false, measurer, small, labelRoom, 0, rc),
			}
		}
		var head, headW float64
		for _, lbl := range labels {
			head += lbl.Height
			if lbl.Width > headW {
				headW = lbl.Width
			}
		}
		headH := groupPad
		if head > 0 {
			headH = head + c4HeadTop + 6 + c4Lane
		}
		groups[boundary] = &layoutGroup{
			box:      box{form: "rect"},
			boundary: boundary,
			labels:   labels,
			head:     headH,
			headW:    headW,
			headX:    c4HeadLeft,
		}
	}
	root := groups[db.Boundaries[0]]
	for _, b := range db.Boundaries {
		g := groups[b]
		if b.Parent != nil {
			if p, ok := groups[b.Parent]; ok {
				p.kids = append(p.kids, g)
			}
		}
	}
	order := []*layoutGroup{root}
	depths := map[*C4Boundary]int{root.boundary: 0}
	for i := 0; i < len(order); i++ {
		for _, kid := range order[i].kids {
			depths[kid.boundary] = depths[order[i].boundary] + 1
			order = append(order, kid)
		}
	}
	for _, sh := range db.Shapes {
		if sh.Parent != nil {
			depth := depths[sh.Parent]
			nodeW := c4ShapeW
			if hasRoom {
				nodeW = math.Max(100, math.Min(c4ShapeW, room-2*float64(depth)*groupPad-32))
			}
			if g, ok := groups[sh.Parent]; ok {
				g.nodes = append(g.nodes, measureShape(sh, measurer, size, small, nodeW, rc))
			}
		}
	}

	perRow := max(1, db.ShapeInRow)
	groupsPerRow := max(1, db.BoundaryInRow)
	kidsTop := make(map[*layoutGroup]float64, len(order))
	for i := len(order) - 1; i >= 0; i-- {
		g := order[i]
		gapX := c4GapX
		if hasRoom {
			gapX = gap
		}
		count := func(boxes []*box, limit int, gp float64) int {
			if !hasRoom {
				return limit
			}
			widest := 1.0
			for _, b := range boxes {
				if b.w > widest {
					widest = b.w
				}
			}
			fit := int(math.Floor((room + gp - 2*groupPad) / (widest + gp)))
			return max(1, min(limit, fit))
		}
		nodeBoxes := make([]*box, len(g.nodes))
		for j, n := range g.nodes {
			nodeBoxes[j] = &n.box
		}
		kidBoxes := make([]*box, len(g.kids))
		for j, k := range g.kids {
			kidBoxes[j] = &k.box
		}
		gridW, gridH := placeRows(nodeBoxes, count(nodeBoxes, perRow, gapX), gapX, c4GapY, true)
		kidsW, kidsH := placeRows(kidBoxes, count(kidBoxes, groupsPerRow, c4GroupGap), c4GroupGap, c4GroupGap, false)
		between := 0.0
		if gridH > 0 && kidsH > 0 {
			between = c4GroupGap
		}
		frame := groupPad
		if g == root {
			frame = 0
		}
		kidsTop[g] = gridH + between
		g.w = math.Max(math.Max(gridW, kidsW), g.headW+2*c4HeadLeft-2*frame) + 2*frame
		headPart := 0.0
		if frame != 0 {
			headPart = g.head
		}
		g.h = headPart + gridH + between + kidsH + frame
	}

	shapeBoxes := make(map[*C4Shape]*box, len(db.Shapes))
	boundBoxes := make(map[*C4Boundary]*box, len(order))
	for _, g := range order {
		left := g.x
		top := g.y
		if g != root {
			left += groupPad
			top += g.head
		}
		for _, n := range g.nodes {
			n.x += left
			n.y += top
			shapeBoxes[n.shape] = &n.box
		}
		kt := kidsTop[g]
		for _, kid := range g.kids {
			kid.x += left
			kid.y += top + kt
		}
		if g != root {
			boundBoxes[g.boundary] = &g.box
		}
	}
	return c4Layout{order: order, shapes: shapeBoxes, bounds: boundBoxes}
}
