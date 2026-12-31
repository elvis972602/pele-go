package mindmap

import (
	"math"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

var mmShapes = [7]string{"", "rounded", "rect", "circle", "cloud", "bang", "hex"}

const (
	mmRootShape  = "stadium"
	mmGapX       = 36.0
	mmGapY       = 8.0
	mmGroupGap   = 18.0
	mmBranchGapX = 52.0
	mmBranchGapY = 28.0
	mmTextPad    = 6.0
	mmPillPad    = 12.0
	mmTint       = "0.22"
	mmIconGap    = 6.0
	mmIndent     = 28.0
	mmStem       = 12.0
	mmBend       = 8.0
	mmRowGap     = 10.0
)

func leftLabel(label text.Label, left, cy float64, icons core.IconResolver) string {
	if len(label.Lines) < 2 {
		return svg.LabelSVG(label, left+label.Width/2, cy, ` class="pele-label"`, icons)
	}
	var out strings.Builder
	top := cy - label.Height/2
	for k := 0; k < len(label.Lines); k++ {
		out.WriteString(svg.LabelSVG(text.LabelLine(label, k), left+label.Widths[k]/2, top+text.LineMiddle(label, k), ` class="pele-label"`, icons))
	}
	return out.String()
}

// renderMindmap renders a Model to SVG.
func renderMindmap(model *Model, config core.Config, rc *types.RenderContext) core.Rendered {
	return common.TurnToFit(rc, func(down bool) core.Rendered {
		return drawMindmap(model, config, rc, down)
	})
}

func drawMindmap(model *Model, config core.Config, rc *types.RenderContext, down bool) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	icons := rc.Options.Icons

	wrap := 200.0
	if mmCfg := types.ConfigRecord(config, "mindmap"); mmCfg != nil {
		if maxNW, ok := types.ConfigNumber(mmCfg, "maxNodeWidth"); ok && maxNW > 0 {
			wrap = math.Min(maxNW, 2000)
		}
	}
	glyph := size * 1.25

	nodes := model.Nodes
	n := len(nodes)
	parent := make([]int32, n)
	depth := make([]int32, n)
	for i := 0; i < n; i++ {
		for _, child := range nodes[i].Children {
			parent[child.ID] = int32(i)
			depth[child.ID] = depth[i] + 1
		}
	}

	room := math.Inf(1)
	if down && rc.Options.MaxWidth > 0 {
		room = rc.Options.MaxWidth - 2*pad
	}
	labels := make([]text.Label, n)
	shapes := make([]string, n)
	w := make([]float64, n)
	h := make([]float64, n)
	dy := make([]float64, n)
	anchor := make([]float64, n)
	drawn := make([]uint8, n)

	for i := 0; i < n; i++ {
		node := nodes[i]
		if node.HasIcon && rc.IconMarkup(node.Icon) != "" {
			drawn[i] = 1
		}
		iconRoom := 0.0
		if drawn[i] != 0 {
			iconRoom = glyph + mmIconGap
		}
		fit := math.Min(wrap, math.Max(72, room-float64(depth[i])*mmIndent-2*mmTextPad-iconRoom))
		label := text.LayoutLabel(node.Descr, true, true, measurer, size, fit, 0, rc)
		labels[i] = label
		tw := label.Width
		if drawn[i] != 0 {
			tw += glyph
			if label.Width > 0 {
				tw += mmIconGap
			}
		}
		th := math.Max(label.Height, jsmath.Round(size*1.5))
		shape := ""
		if node.Type >= 0 && node.Type < len(mmShapes) {
			shape = mmShapes[node.Type]
		}
		if shape == "" && i == 0 {
			shape = mmRootShape
		}
		if down && i == 0 && shape != "rect" && shape != "rounded" {
			shape = mmRootShape
		}
		shapes[i] = shape
		if shape == "" {
			pill := len(node.Children) > 0
			padX := mmTextPad
			extraH := 0.0
			if pill {
				padX = mmPillPad
				extraH = 6
			}
			w[i] = tw + 2*padX
			h[i] = th + extraH
			anchor[i] = h[i] / 2
		} else {
			s := svg.ComputeShapeSize(shape, tw, th)
			w[i] = s.W
			h[i] = s.H
			dy[i] = s.Dy
			anchor[i] = s.H / 2
		}
	}

	extent := make([]float64, n)
	rel := make([]float64, n)
	own := make([]float64, n)
	kids := make([]float64, n)
	stacked := 0.0

	stack := func(list []*MindmapNode, from, to int, gap float64) float64 {
		y := 0.0
		last := 0.0
		for k := from; k < to; k++ {
			c := list[k].ID
			rel[c] = y
			grouped := len(list[k].Children) > 0 || (k+1 < to && len(list[k+1].Children) > 0)
			if grouped {
				last = math.Max(gap, mmGroupGap)
			} else {
				last = gap
			}
			y += extent[c] + last
		}
		stacked = y - last
		a := list[from].ID
		b := list[to-1].ID
		return (rel[a] + own[a] + anchor[a] + rel[b] + own[b] + anchor[b]) / 2
	}

	for i := n - 1; i > 0; i-- {
		children := nodes[i].Children
		if len(children) == 0 {
			extent[i] = h[i]
			continue
		}
		top := stack(children, 0, len(children), mmGapY) - anchor[i]
		low := math.Min(0, top)
		extent[i] = math.Max(stacked, top+h[i]) - low
		own[i] = top - low
		kids[i] = -low
	}

	x := make([]float64, n)
	y := make([]float64, n)
	band := make([]float64, n)
	side := make([]int8, n)
	trunk := make([]float64, n)

	if down {
		row := 0.0
		for i := 0; i < n; i++ {
			if i > 0 && parent[i] == 0 {
				row += mmRowGap
			}
			x[i] = float64(depth[i])*mmIndent + w[i]/2
			y[i] = row
			row += h[i] + mmRowGap
		}
	} else if n > 0 {
		branches := nodes[0].Children
		count := len(branches)
		total := 0.0
		for _, branch := range branches {
			total += extent[branch.ID]
		}
		split := count
		best := math.Inf(1)
		right := 0.0
		for k := 1; k < count; k++ {
			right += extent[branches[k-1].ID]
			diff := math.Abs(2*right - total + float64(2*k-count)*mmBranchGapY)
			if diff < best {
				best = diff
				split = k
			}
		}
		for from, to, dir := 0, split, int8(1); from < count; from, to, dir = to, count, -1 {
			middle := stack(branches, from, to, mmBranchGapY)
			for k := from; k < to; k++ {
				c := branches[k].ID
				band[c] = rel[c] - middle
				side[c] = dir
			}
		}
		y[0] = -h[0] / 2
		for i := 0; i < n; i++ {
			if i > 0 {
				y[i] = band[i] + own[i]
			}
			for _, child := range nodes[i].Children {
				c := child.ID
				if i > 0 {
					side[c] = side[i]
					band[c] = band[i] + kids[i] + rel[c]
				}
				gap := mmBranchGapX
				if i > 0 {
					gap = mmGapX
				}
				x[c] = x[i] + float64(side[c])*(w[i]/2+gap+w[c]/2)
			}
		}
	}

	minX, maxX, minY, maxY := 0.0, 0.0, 0.0, 0.0
	var edges, body strings.Builder
	out := svg.NewLayer(rc)
	color := ""
	flush := func(section int) {
		if body.Len() == 0 {
			return
		}
		out.Begin(` class="pele-branch pele-section-` + strconv.Itoa(section) + `"`)
		out.Begin(` class="pele-edges" fill="none" stroke="` + color + `" stroke-width="1.5"`)
		out.Raw(edges.String())
		out.End()
		out.Raw(body.String())
		out.End()
		edges.Reset()
		body.Reset()
	}

	for k := 1; k <= n; k++ {
		i := k % n
		node := nodes[i]
		shape := shapes[i]
		label := labels[i]
		cx := x[i]
		top := y[i]
		minX = math.Min(minX, cx-w[i]/2)
		maxX = math.Max(maxX, cx+w[i]/2)
		minY = math.Min(minY, top)
		maxY = math.Max(maxY, top+h[i])

		if i == 0 || parent[i] == 0 {
			sec := 0
			if nodes[k-1].HasSection {
				sec = nodes[k-1].Section
			}
			flush(sec)
		}
		if i > 0 && down {
			if parent[i] == 0 {
				sec := 0
				if node.HasSection {
					sec = node.Section
				}
				color = svg.SeriesColor(sec)
			}
			p := int(parent[i])
			stem := mmStem
			if p == 0 {
				stem = math.Min(math.Max(mmStem, h[0]/2), mmIndent-mmBend)
			}
			x1 := x[p] - w[p]/2 + math.Min(stem, w[p]/2)
			y1 := trunk[p]
			if y1 == 0 {
				y1 = y[p] + h[p]
			}
			left := cx - w[i]/2
			x2 := left
			if shape != "" {
				x2 += svg.ShapeInset(shape, w[i], h[i], 3, 0)
			}
			y2 := top + anchor[i]
			bend := math.Max(0, math.Min(mmBend, math.Min(x2-x1, y2-y1)))
			trunk[p] = y2 - bend
			edges.WriteString(`<path class="pele-edge" d="M` + svg.Num(x1) + `,` + svg.Num(y1) + `V` + svg.Num(y2-bend) + `Q` + svg.Num(x1) + `,` + svg.Num(y2) + ` ` + svg.Num(x1+bend) + `,` + svg.Num(y2) + `H` + svg.Num(x2) + `"/>`)
		} else if i > 0 {
			if parent[i] == 0 {
				sec := 0
				if node.HasSection {
					sec = node.Section
				}
				color = svg.SeriesColor(sec)
			}
			p := int(parent[i])
			dir := float64(side[i])
			from := 3
			if dir > 0 {
				from = 1
			}
			pInset := 0.0
			if shapes[p] != "" {
				pInset = svg.ShapeInset(shapes[p], w[p], h[p], from, 0)
			}
			x1 := x[p] + dir*(w[p]/2-pInset)
			y1 := y[p] + anchor[p]
			near := cx - (dir*w[i])/2
			nInset := 0.0
			if shape != "" {
				nInset = dir * svg.ShapeInset(shape, w[i], h[i], 4-from, 0)
			}
			x2 := near + nInset
			y2 := top + anchor[i]
			mid := svg.Num((x1 + x2) / 2)
			edges.WriteString(`<path class="pele-edge" d="M` + svg.Num(x1) + `,` + svg.Num(y1) + `C` + mid + `,` + svg.Num(y1) + ` ` + mid + `,` + svg.Num(y2) + ` ` + svg.Num(x2) + `,` + svg.Num(y2) + `"/>`)
		}

		pill := shape == "" && len(node.Children) > 0
		tint := ` fill="` + color + `" fill-opacity="` + mmTint + `" stroke="` + color + `"`
		inner := ""
		if shape != "" {
			if i > 0 {
				inner = svg.DrawShape(shape, w[i], h[i], tint, ` stroke="`+color+`"`)
			} else {
				inner = svg.DrawShape(shape, w[i], h[i], ` fill="var(--_s)" stroke="var(--_b)"`, ` stroke="var(--_b)"`)
			}
		} else if pill {
			inner = `<rect x="` + svg.Num(-w[i]/2) + `" y="` + svg.Num(-h[i]/2) + `" width="` + svg.Num(w[i]) + `" height="` + svg.Num(h[i]) + `" rx="` + svg.Num(h[i]/2) + `"` + tint + `/>`
		}
		shift := 0.0
		if node.HasIcon && drawn[i] != 0 {
			gap := 0.0
			if label.Width > 0 {
				gap = mmIconGap
			}
			shift = (glyph + gap) / 2
			inner += common.IconSVG(node.Icon, -shift-label.Width/2, dy[i]-glyph/2, glyph, icons)
		}
		shapeCls := shape
		if shapeCls == "" {
			if pill {
				shapeCls = "branch"
			} else {
				shapeCls = "text"
			}
		}
		rootCls := ""
		if i == 0 {
			rootCls = " pele-root"
		}
		var labelOut string
		if down && shape == "" {
			labelOut = leftLabel(label, shift-label.Width/2, dy[i], icons)
		} else {
			labelOut = svg.LabelSVG(label, shift, dy[i], ` class="pele-label"`, icons)
		}
		group := `<g class="pele-node pele-shape-` + shapeCls + rootCls + svg.ClassNames(node.Class) + `" data-id="` + svg.EscText(node.NodeID) +
			`" transform="translate(` + svg.Num(cx) + `,` + svg.Num(top+h[i]/2) + `)">` +
			inner + labelOut + `</g>`
		if i > 0 {
			body.WriteString(group)
		} else {
			out.Raw(group)
		}
	}

	title := svg.TitleLabel(model.Title, model.Title != "", measurer, size, common.TitleRoom(rc), rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 16
	}
	width := math.Max(maxX-minX, title.Width)
	totalWidth := int(math.Ceil(width + 2*pad))
	totalHeight := int(math.Ceil(maxY - minY + titleHeight + 2*pad))
	content := svg.NewLayer(rc)
	content.Label(title, float64(totalWidth)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	content.Group(` transform="translate(`+svg.Num(pad-minX+(width-maxX+minX)/2)+`,`+svg.Num(pad+titleHeight-minY)+`)"`, out)

	return content.Document("mindmap", totalWidth, totalHeight, size, rc, svg.Accessible{}, nil)
}
