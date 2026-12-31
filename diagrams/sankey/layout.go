package sankey

import (
	"fmt"
	"math"
	"sort"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/perr"
)

type alignment string

const (
	alignJustify alignment = "justify"
	alignLeft    alignment = "left"
	alignRight   alignment = "right"
	alignCenter  alignment = "center"
)

type layoutOptions struct {
	width       float64
	height      float64
	nodeWidth   float64
	nodePadding float64
	labelHeight float64
	alignment   alignment
}

type placedNode struct {
	layer  int
	value  float64
	x      float64
	y      float64
	height float64
}

type placedLink struct {
	source    int
	target    int
	value     float64
	thickness float64
	sourceY   float64
	targetY   float64
}

type sankeyLayout struct {
	nodes []placedNode
	links []placedLink
}

const layoutPasses = 6

func sortInts(list []int, compare func(a, b int) float64) {
	if len(list) > 8 {
		sort.SliceStable(list, func(i, j int) bool {
			return compare(list[i], list[j]) < 0
		})
		return
	}
	for i := 1; i < len(list); i++ {
		item := list[i]
		j := i - 1
		for j >= 0 && compare(list[j], item) > 0 {
			list[j+1] = list[j]
			j--
		}
		list[j+1] = item
	}
}

func layoutSankey(model *Model, options layoutOptions) (sankeyLayout, error) {
	n := len(model.Nodes)
	links := make([]placedLink, len(model.Links))
	for i, link := range model.Links {
		val := 0.0
		if !math.IsInf(link.Value, 0) && !math.IsNaN(link.Value) && link.Value > 0 {
			val = link.Value
		}
		links[i] = placedLink{
			source: link.Source.Index,
			target: link.Target.Index,
			value:  val,
		}
	}
	outgoing := make([][]int, n)
	incoming := make([][]int, n)
	for k, link := range links {
		outgoing[link.source] = append(outgoing[link.source], k)
		incoming[link.target] = append(incoming[link.target], k)
	}

	depth := make([]int, n)
	pending := make([]int, n)
	order := make([]int, 0, n)
	for i := 0; i < n; i++ {
		pending[i] = len(incoming[i])
		if pending[i] == 0 {
			order = append(order, i)
		}
	}
	for q := 0; q < len(order); q++ {
		i := order[q]
		for _, k := range outgoing[i] {
			t := links[k].target
			if depth[t] < depth[i]+1 {
				depth[t] = depth[i] + 1
			}
			pending[t]--
			if pending[t] == 0 {
				order = append(order, t)
			}
		}
	}
	if len(order) < n {
		stuck := 0
		for pending[stuck] == 0 {
			stuck++
		}
		seen := make([]bool, n)
		for !seen[stuck] {
			seen[stuck] = true
			for _, k := range incoming[stuck] {
				if pending[links[k].source] > 0 {
					stuck = links[k].source
					break
				}
			}
		}
		return sankeyLayout{}, perr.Of("sankey", perr.New(
			fmt.Sprintf("Sankey diagrams cannot have circular links, and \"%s\" is part of one.", model.Nodes[stuck].ID),
			core.ErrSemantic,
		))
	}

	layers := 1
	for i := 0; i < n; i++ {
		if depth[i]+1 > layers {
			layers = depth[i] + 1
		}
	}
	reach := make([]int, n)
	for q := n - 1; q >= 0; q-- {
		i := order[q]
		for _, k := range outgoing[i] {
			if reach[i] < reach[links[k].target]+1 {
				reach[i] = reach[links[k].target] + 1
			}
		}
	}

	largest := 0.0
	for _, link := range links {
		if link.value > largest {
			largest = link.value
		}
	}
	unit := 0.0
	if largest > 0 {
		unit = 1 / largest
	}

	nodes := make([]placedNode, n)
	flow := make([]float64, n)
	columns := make([][]int, layers)
	step := 0.0
	if layers > 1 {
		step = (options.width - options.nodeWidth) / float64(layers-1)
	}
	for i := 0; i < n; i++ {
		var layer int
		switch options.alignment {
		case alignLeft:
			layer = depth[i]
		case alignRight:
			layer = layers - 1 - reach[i]
		case alignCenter:
			layer = depth[i]
			if len(incoming[i]) == 0 && len(outgoing[i]) > 0 {
				layer = layers
				for _, k := range outgoing[i] {
					if depth[links[k].target]-1 < layer {
						layer = depth[links[k].target] - 1
					}
				}
			}
		default:
			if len(outgoing[i]) > 0 {
				layer = depth[i]
			} else {
				layer = layers - 1
			}
		}
		into, out, value, valueOut := 0.0, 0.0, 0.0, 0.0
		for _, k := range incoming[i] {
			into += links[k].value * unit
			value += links[k].value
		}
		for _, k := range outgoing[i] {
			out += links[k].value * unit
			valueOut += links[k].value
		}
		flow[i] = math.Max(into, out)
		nodes[i] = placedNode{
			layer: layer,
			value: math.Max(value, valueOut),
			x:     float64(layer) * step,
		}
		columns[layer] = append(columns[layer], i)
	}

	tallest := 1
	for _, col := range columns {
		if len(col) > tallest {
			tallest = len(col)
		}
	}
	gap := options.nodePadding
	if tallest > 1 {
		gap = math.Min(options.nodePadding, options.height/float64(tallest-1))
	}
	scale := math.Inf(1)
	for _, col := range columns {
		sum := 0.0
		for _, i := range col {
			sum += flow[i]
		}
		if sum > 0 {
			scale = math.Min(scale, (options.height-float64(len(col)-1)*gap)/sum)
		}
	}
	if math.IsInf(scale, 0) || math.IsNaN(scale) || scale < 0 {
		scale = 0
	}

	claim := math.Max(0, options.labelHeight-gap)
	fits := func(s float64) bool {
		for _, col := range columns {
			extent := float64(len(col)-1) * gap
			for _, i := range col {
				extent += math.Max(flow[i]*s, claim)
			}
			if extent > options.height+1e-6 {
				return false
			}
		}
		return true
	}
	if claim > 0 && !fits(scale) {
		if fits(0) {
			low := 0.0
			for k := 0; k < 40; k++ {
				mid := (low + scale) / 2
				if fits(mid) {
					low = mid
				} else {
					scale = mid
				}
			}
			scale = low
		} else {
			claim = 0
		}
	}

	margin := make([]float64, n)
	for k := range links {
		links[k].thickness = links[k].value * unit * scale
	}
	for _, col := range columns {
		y := 0.0
		for _, i := range col {
			nodes[i].height = flow[i] * scale
			margin[i] = math.Max(0, claim-nodes[i].height) / 2
			nodes[i].y = y + margin[i]
			y += nodes[i].height + 2*margin[i] + gap
		}
		spare := (options.height - y + gap) / float64(len(col)+1)
		for k, i := range col {
			nodes[i].y += spare * float64(k+1)
		}
	}

	center := func(i int) float64 { return nodes[i].y + nodes[i].height/2 }

	sourceOffset := make([]float64, len(links))
	targetOffset := make([]float64, len(links))
	byTarget := func(a, b int) float64 {
		if d := center(links[a].target) - center(links[b].target); d != 0 {
			return d
		}
		return float64(a - b)
	}
	bySource := func(a, b int) float64 {
		if d := center(links[a].source) - center(links[b].source); d != 0 {
			return d
		}
		return float64(a - b)
	}
	byCenter := func(a, b int) float64 {
		if d := center(a) - center(b); d != 0 {
			return d
		}
		return float64(a - b)
	}
	stackOut := func(i int) {
		y := 0.0
		sortInts(outgoing[i], byTarget)
		for _, k := range outgoing[i] {
			sourceOffset[k] = y + links[k].thickness/2
			y += links[k].thickness
		}
	}
	stackIn := func(i int) {
		y := 0.0
		sortInts(incoming[i], bySource)
		for _, k := range incoming[i] {
			targetOffset[k] = y + links[k].thickness/2
			y += links[k].thickness
		}
	}
	stackAll := func() {
		for i := 0; i < n; i++ {
			stackOut(i)
			stackIn(i)
		}
	}

	settle := func(col []int, pull float64, forward bool) {
		for _, i := range col {
			list := outgoing[i]
			if forward {
				list = incoming[i]
			}
			if len(list) == 0 {
				continue
			}
			if forward {
				stackIn(i)
			} else {
				stackOut(i)
			}
			weighted, weight, plain := 0.0, 0.0, 0.0
			for _, k := range list {
				var level float64
				if forward {
					level = nodes[links[k].source].y + sourceOffset[k] - targetOffset[k]
					plain += center(links[k].source) - nodes[i].height/2
				} else {
					level = nodes[links[k].target].y + targetOffset[k] - sourceOffset[k]
					plain += center(links[k].target) - nodes[i].height/2
				}
				weighted += level * links[k].thickness
				weight += links[k].thickness
			}
			wanted := plain / float64(len(list))
			if weight > 0 {
				wanted = weighted / weight
			}
			nodes[i].y += (wanted - nodes[i].y) * pull
		}
		sortInts(col, byCenter)
		y := 0.0
		for _, i := range col {
			if nodes[i].y-margin[i] < y {
				nodes[i].y = y + margin[i]
			}
			y = nodes[i].y + nodes[i].height + margin[i] + gap
		}
		y = options.height
		for k := len(col) - 1; k >= 0; k-- {
			i := col[k]
			if nodes[i].y+nodes[i].height+margin[i] > y {
				nodes[i].y = y - nodes[i].height - margin[i]
			}
			y = nodes[i].y - margin[i] - gap
		}
	}

	stackAll()
	for pass := 0; pass < layoutPasses; pass++ {
		pull := math.Pow(0.99, float64(pass))
		for l := layers - 2; l >= 0; l-- {
			settle(columns[l], pull, false)
		}
		stackAll()
		for l := 1; l < layers; l++ {
			settle(columns[l], pull, true)
		}
		stackAll()
	}
	for k := range links {
		links[k].sourceY = nodes[links[k].source].y + sourceOffset[k]
		links[k].targetY = nodes[links[k].target].y + targetOffset[k]
	}
	return sankeyLayout{nodes: nodes, links: links}, nil
}
