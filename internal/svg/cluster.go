package svg

import (
	"math"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/layout"
	"github.com/elvis972602/pele-go/internal/text"
)

// Crossings maps rounded y coordinate to x coordinates of route points at that y.
type Crossings map[int][]float64

// MarkCrossings records route points into crossings.
func MarkCrossings(crossings Crossings, route []float64) {
	for k := 0; k < len(route); k += 3 {
		key := int(jsmath.Round(route[k+1]))
		crossings[key] = append(crossings[key], route[k])
	}
}

// ClusterTitleX chooses a horizontal position for a cluster title avoiding crossing edges.
func ClusterTitleX(c *layout.CNode, width float64, crossings Crossings, pad float64) float64 {
	if width == 0 {
		return c.X
	}
	top := c.Y - c.H/2
	left := c.X - c.W/2
	half := width / 2
	candidates := [3]float64{left + pad - 6 + half, c.X, left + c.W - pad + 6 - half}
	xs, ok := crossings[int(jsmath.Round(top))]
	if !ok {
		return candidates[0]
	}
	best := candidates[0]
	bestGap := -1.0
	for _, x := range candidates {
		gap := math.Inf(1)
		for _, cx := range xs {
			if cx > left && cx < left+c.W {
				gap = math.Min(gap, math.Abs(cx-x)-half)
			}
		}
		if gap >= 6 {
			return x
		}
		if gap > bestGap+0.5 {
			bestGap = gap
			best = x
		}
	}
	return best
}

// TitleCrossed reports whether an edge crossing the cluster top runs through a title at x.
func TitleCrossed(c *layout.CNode, width, x float64, crossings Crossings) bool {
	if width <= 0 {
		return false
	}
	xs, ok := crossings[int(jsmath.Round(c.Y-c.H/2))]
	if !ok {
		return false
	}
	left := c.X - c.W/2
	for _, cx := range xs {
		if cx > left && cx < left+c.W && math.Abs(cx-x) < width/2+4 {
			return true
		}
	}
	return false
}

// StruckTitle renders a cluster title over edges with a tinted background halo.
func StruckTitle(label text.Label, x, y float64, attrs, id string, nodes []layout.CNode, index int, icons core.IconResolver) string {
	depth := 1
	for p := nodes[index].Parent; p >= 0 && depth < 8; p = nodes[p].Parent {
		depth++
	}
	pct := 100 * (1 - math.Pow(0.5, float64(depth)))
	fill := `color-mix(in srgb,var(--_a) ` + Num(pct) + `%,var(--_bg))`
	return `<g class="pele-cluster-title" data-id="` + id + `">` +
		LabelSVG(label, x, y, ` fill="none" stroke="`+fill+`" stroke-width="5" stroke-linejoin="round"`, icons) +
		LabelSVG(label, x, y, attrs, icons) +
		`</g>`
}
