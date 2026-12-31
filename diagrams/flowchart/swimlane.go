package flowchart

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/layout"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const defaultLane = "__swimlane_default__"

// Nodes outside every lane share one unnamed lane, as in Mermaid. Lanes all run the same way,
// so a `direction` inside a subgraph has no effect.
func prepareLanes(graph *flowGraph) {
	loose := false
	for _, node := range graph.Nodes {
		if node.IsGroup {
			node.Dir = ""
		} else if !node.HasParent {
			loose = true
		}
	}
	if !loose {
		return
	}
	for _, node := range graph.Nodes {
		if !node.IsGroup && !node.HasParent {
			node.ParentID = defaultLane
			node.HasParent = true
		}
	}
	graph.Nodes = append(graph.Nodes, &graphNode{
		ID:        defaultLane,
		HasLabel:  false,
		LabelType: LabelText,
		Shape:     "rect",
		IsGroup:   true,
		HasParent: false,
	})
}

// A lane: an outline the length of the diagram, with its title in a band at the start.
func drawLane(c *layout.CNode, label text.Label, style svg.ResolvedStyle, classes, id string, dir layout.Dir, icons core.IconResolver) string {
	left := c.X - c.W/2
	top := c.Y - c.H/2
	sideways := dir == layout.DirLR || dir == layout.DirRL
	cx := c.X
	cy := top + c.PadTop/2
	bandW := c.W
	bandH := c.PadTop
	if sideways {
		cx = left + c.PadTop/2
		cy = c.Y
		bandW = c.PadTop
		bandH = c.H
	}
	txt := svg.LabelSVG(label, cx, cy, ` class="pele-cluster-label"`+svg.InkFill(style, "var(--_m)")+style.Text, icons)
	if sideways && txt != "" {
		txt = `<g transform="rotate(-90 ` + svg.Num(cx) + ` ` + svg.Num(cy) + `)">` + txt + `</g>`
	}
	return `<g class="pele-cluster pele-lane` + classes + `" data-id="` + id + `">` +
		`<rect x="` + svg.Num(left) + `" y="` + svg.Num(top) + `" width="` + svg.Num(c.W) + `" height="` + svg.Num(c.H) + `" fill="none" stroke="var(--_b)"/>` +
		`<rect x="` + svg.Num(left) + `" y="` + svg.Num(top) + `" width="` + svg.Num(bandW) + `" height="` + svg.Num(bandH) + `" fill="var(--_a)" stroke="var(--_b)"` + style.Shape + `/>` +
		txt + `</g>`
}

func laneBand(c *layout.CNode, dir layout.Dir) [4]float64 {
	left := c.X - c.W/2
	top := c.Y - c.H/2
	if dir == layout.DirLR || dir == layout.DirRL {
		return [4]float64{left, top, left + c.PadTop, top + c.H}
	}
	return [4]float64{left, top, left + c.W, top + c.PadTop}
}

var lanes = &flowVariant{
	Type:    "swimlane",
	Prepare: prepareLanes,
	Layout: func(nodes []layout.CNode, edges []layout.CEdge, dir layout.Dir, opt layout.LayeredOptions, tight bool) layout.CompoundResult {
		lanePad := 0.0
		if tight {
			lanePad = 12
		}
		return layout.LaneLayout(nodes, edges, dir, opt, lanePad)
	},
	DrawGroup: drawLane,
	FilledBox: laneBand,
}

// Package swimlane exports this as Diagram.
func init() {
	builtin.Swimlane = builtin.New(builtin.Spec[*Model]{
		Type:  core.TypeSwimlane,
		Math:  true,
		Parse: parse,
		Render: func(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
			return renderFlowchart(model, config, rc, lanes), nil
		},
	})
}
