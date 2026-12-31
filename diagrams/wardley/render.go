package wardley

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

var defaultStages = []string{"Genesis", "Custom Built", "Product", "Commodity"}

const (
	canvasMargin = 48.0
	nodeR        = 6.0
	nodeSquare   = 10.0
	labelOffset  = 8.0
	pipelinePad  = 15.0
	forceWidth   = 60.0
	forceHeight  = 30.0
	forceHead    = 20.0
	accentColor  = "var(--_c)"
	lineColor    = "var(--_l)"
)

type placed struct {
	x    float64
	y    float64
	node *Node
}

func setting(cfg core.Config, key string, fallback, minV, maxV float64) float64 {
	sub := types.ConfigRecord(cfg, "wardley-beta")
	if v, ok := types.ConfigNumber(sub, key); ok && v >= minV && v <= maxV {
		return v
	}
	return fallback
}

func clamp(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func startLabel(lbl text.Label, x, y float64, attrs string) string {
	shared := svg.SharedStyle(lbl)
	var body strings.Builder
	baseline := y
	for _, line := range lbl.Lines {
		first := true
		for _, sp := range line {
			if sp.HasIcon {
				continue
			}
			st := svg.SpanStyle(sp.Style &^ shared)
			pos := ""
			if first {
				pos = ` x="` + svg.Num(x) + `" y="` + svg.Num(baseline) + `"`
			}
			body.WriteString(`<tspan` + pos + st + `>` + svg.Esc(sp.Text) + `</tspan>`)
			first = false
		}
		baseline += lbl.LineHeight
	}
	if body.Len() == 0 {
		return ""
	}
	return `<text` + svg.TextStyle(attrs, shared) + ` xml:space="preserve">` + body.String() + `</text>`
}

func dimension(cfg core.Config, given int, hasGiven bool, key string, fallback float64) float64 {
	v := setting(cfg, key, fallback, 1, 1e6)
	if hasGiven {
		v = float64(given)
	}
	return clamp(v, 200, 10000) - 2*canvasMargin
}

func renderWardley(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
	hasSize := model.Size != nil
	wVal := 0
	if hasSize {
		wVal = model.Size.Width
	}
	natural := dimension(config, wVal, hasSize, "width", 900)
	return common.FitWidth(rc, natural, 160, func(plotW float64, tight bool) core.Rendered {
		return draw(model, config, rc, plotW, natural, tight)
	}), nil
}

func draw(model *Model, config core.Config, rc *types.RenderContext, plotW, naturalW float64, tight bool) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.8125)
	tiny := jsmath.Round(size * 0.6875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()

	hasSize := model.Size != nil
	hVal := 0
	if hasSize {
		hVal = model.Size.Height
	}
	plotH := dimension(config, hVal, hasSize, "height", 600) * math.Max(0.75, plotW/naturalW)
	showGrid := false
	if sub := types.ConfigRecord(config, "wardley-beta"); sub != nil {
		if b, ok := types.ConfigBool(sub, "showGrid"); ok {
			showGrid = b
		}
	}

	minX, minY, maxX, maxY := 0.0, 0.0, plotW, plotH
	grow := func(x0, y0, x1, y1 float64) {
		if x0 < minX {
			minX = x0
		}
		if y0 < minY {
			minY = y0
		}
		if x1 > maxX {
			maxX = x1
		}
		if y1 > maxY {
			maxY = y1
		}
	}
	centered := func(lbl text.Label, cx, cy float64, attrs string) string {
		grow(cx-lbl.Width/2, cy-lbl.Height/2, cx+lbl.Width/2, cy+lbl.Height/2)
		return svg.LabelSVG(lbl, cx, cy, attrs, rc.Icons)
	}
	starting := func(lbl text.Label, x, y float64, attrs string) string {
		grow(x, y-lbl.Size, x+lbl.Width, y-lbl.Size+lbl.Height+4)
		return startLabel(lbl, x, y, attrs)
	}
	layoutTxt := func(raw string, fs, maxW float64, style int) text.Label {
		return text.LayoutLabel(raw, true, false, measurer, fs, maxW, style, rc)
	}
	defaultMaxW := func() float64 {
		if tight {
			return math.Max(64, math.Min(120, plotW/2))
		}
		return 4000
	}
	projectX := func(v float64) float64 { return (v / 100) * plotW }
	projectY := func(v float64) float64 { return plotH - (v/100)*plotH }

	stages := model.Axes.Stages
	if len(stages) == 0 {
		stages = defaultStages
	}
	boundaries := model.Axes.StageBoundaries
	custom := len(boundaries) == len(stages)
	frame, stageLabels := svg.NewLayer(rc), svg.NewLayer(rc)
	stageBottom := plotH
	previous := 0.0
	smallStr := svg.Num(small)
	tinyStr := svg.Num(tiny)
	tinyPlusStr := svg.Num(tiny + 1)

	for i, stage := range stages {
		start := float64(i) / float64(len(stages))
		end := float64(i+1) / float64(len(stages))
		if custom {
			start = previous
			end = clamp(boundaries[i], 0, 1)
		}
		previous = end
		if i > 0 {
			frame.Element("path", ` class="pele-wardley-stage" d="M`+svg.Num(start*plotW)+`,0V`+svg.Num(plotH)+`" stroke="var(--_b)" stroke-dasharray="4 4"`)
		}
		lbl := layoutTxt(stage, small, math.Max(48, math.Abs(end-start)*plotW-12), 0)
		stageLabels.Raw(centered(lbl, ((start+end)/2)*plotW, plotH+8+lbl.Height/2, ` class="pele-wardley-stage-label" font-size="`+smallStr+`" fill="var(--_m)"`))
		stageBottom = math.Max(stageBottom, plotH+8+lbl.Height)
	}
	if showGrid {
		for i := 1; i < 4; i++ {
			frame.Element("path", ` class="pele-wardley-grid" d="M`+svg.Num((plotW*float64(i))/4)+`,0V`+svg.Num(plotH)+`M0,`+svg.Num((plotH*float64(i))/4)+`H`+svg.Num(plotW)+`" stroke="var(--_b)" stroke-dasharray="2 6"`)
		}
	}
	frame.Element("path", ` class="pele-wardley-axis" d="M0,0V`+svg.Num(plotH)+`H`+svg.Num(plotW)+`" stroke="`+lineColor+`"`)

	xTitleRaw := model.Axes.XLabel
	if xTitleRaw == "" {
		xTitleRaw = "Evolution"
	}
	yTitleRaw := model.Axes.YLabel
	if yTitleRaw == "" {
		yTitleRaw = "Visibility"
	}
	xTitle := layoutTxt(xTitleRaw, small, defaultMaxW(), 0)
	yTitle := layoutTxt(yTitleRaw, small, defaultMaxW(), 0)
	axisAttrs := ` class="pele-wardley-axis-label" font-size="` + smallStr + `" font-weight="var(--_hw)"`
	axisLabels := centered(xTitle, plotW/2, stageBottom+6+xTitle.Height/2, axisAttrs) +
		svg.LabelSVG(yTitle, -16, plotH/2, axisAttrs+` transform="rotate(-90 -16 `+svg.Num(plotH/2)+`)"`, rc.Icons)
	grow(-16-yTitle.Height/2, 0, 0, 0)
	legendTop := stageBottom + 6 + xTitle.Height + 10

	positions := make(map[string]*placed, len(model.Nodes))
	for _, nd := range model.Nodes {
		positions[nd.ID] = &placed{x: projectX(nd.X), y: projectY(nd.Y), node: nd}
	}

	pipelines := svg.NewLayer(rc)
	members := make(map[string]map[string]bool, len(model.Pipelines))
	for _, pl := range model.Pipelines {
		mset := make(map[string]bool, len(pl.ComponentIDs))
		var parts []*placed
		for _, id := range pl.ComponentIDs {
			mset[id] = true
			if p := positions[id]; p != nil {
				parts = append(parts, p)
			}
		}
		members[pl.NodeID] = mset
		if len(parts) == 0 {
			continue
		}
		sort.Slice(parts, func(i, j int) bool { return parts[i].x < parts[j].x })
		left := parts[0].x
		right := parts[len(parts)-1].x
		y := parts[0].y
		top := y - 2*nodeR
		if parent := positions[pl.NodeID]; parent != nil {
			parent.x = (left + right) / 2
			parent.y = top - nodeSquare/6
		}
		grow(left-pipelinePad, top, right+pipelinePad, top+4*nodeR)
		pipelines.Begin(` class="pele-wardley-pipeline" data-id="` + svg.EscText(pl.NodeID) + `"`)
		pipelines.Rect(left-pipelinePad, top, right-left+2*pipelinePad, 4*nodeR, 0, ` fill="var(--_s)" stroke="var(--_b)"`+svg.Rounded)
		if len(parts) > 1 {
			pipelines.Path(`M`+svg.Num(left)+`,`+svg.Num(y)+`H`+svg.Num(right), ` stroke="`+lineColor+`" stroke-dasharray="4 4"`)
		}
		pipelines.End()
	}

	anchorLabels := make(map[*Node]text.Label)
	reach := func(at *placed, ux, uy float64) float64 {
		nd := at.node
		if nd.ClassName == "anchor" {
			lbl, ok := anchorLabels[nd]
			if !ok {
				mw := 4000.0
				if tight {
					mw = math.Max(64, plotW/2)
				}
				lbl = layoutTxt(nd.Label, small, mw, text.StyleBold)
				anchorLabels[nd] = lbl
			}
			return 1 / math.Hypot(ux/(lbl.Width/2+5), uy/(small*0.8))
		}
		if nd.IsPipelineParent {
			return nodeSquare / math.Sqrt2
		}
		if nd.SourceStrategy != "" {
			return 2 * nodeR
		}
		return nodeR
	}

	taken := make(map[*placed]int)
	occupy := func(at *placed, ux, uy float64) {
		if math.Abs(ux) < 0.25 || math.Abs(uy) < 0.25 {
			return
		}
		bit := 8
		if ux > 0 {
			if uy < 0 {
				bit = 1
			} else {
				bit = 2
			}
		} else if uy < 0 {
			bit = 4
		}
		taken[at] |= bit
	}

	linksOut := svg.NewLayer(rc)
	trim := svg.MarkerTrim("arrow_point")
	for _, lk := range model.Links {
		from := positions[lk.Source]
		to := positions[lk.Target]
		if from == nil || to == nil || from == to {
			continue
		}
		if mset := members[lk.Target]; mset != nil && mset[lk.Source] {
			continue
		}
		dx := to.x - from.x
		dy := to.y - from.y
		dist := math.Hypot(dx, dy)
		if dist < 0.01 {
			continue
		}
		ux, uy := dx/dist, dy/dist
		start := reach(from, ux, uy)
		end := reach(to, ux, uy)
		if start+end >= dist {
			continue
		}
		occupy(from, ux, uy)
		occupy(to, -ux, -uy)
		x1, y1 := from.x+ux*start, from.y+uy*start
		x2, y2 := to.x-ux*end, to.y-uy*end
		var heads strings.Builder
		if lk.Flow == "forward" || lk.Flow == "bidirectional" {
			heads.WriteString(svg.Marker("arrow_point", x2, y2, ux, uy, lineColor, ""))
			x2 -= ux * trim
			y2 -= uy * trim
		}
		if lk.Flow == "backward" || lk.Flow == "bidirectional" {
			heads.WriteString(svg.Marker("arrow_point", x1, y1, -ux, -uy, lineColor, ""))
			x1 += ux * trim
			y1 += uy * trim
		}
		caption := ""
		if lk.Label != "" {
			lbl := layoutTxt(lk.Label, tiny+1, 200, 0)
			side := -1.0
			if ux >= 0 {
				side = 1
			}
			px, py := uy*side, -ux*side
			away := 5 + (math.Abs(px)*lbl.Width)/2 + (math.Abs(py)*lbl.Height)/2
			caption = centered(lbl, (from.x+to.x)/2+px*away, (from.y+to.y)/2+py*away, ` class="pele-edge-label" font-size="`+tinyPlusStr+`" fill="var(--_m)"`)
		}
		cls := ` class="pele-edge"`
		dash := ""
		if lk.Dashed {
			cls = ` class="pele-edge pele-wardley-dashed"`
			dash = ` stroke-dasharray="6 6"`
		}
		linksOut.Begin(cls + ` data-id="` + svg.EscText(lk.Source) + `-` + svg.EscText(lk.Target) + `"`)
		linksOut.Path(`M`+svg.Num(x1)+`,`+svg.Num(y1)+`L`+svg.Num(x2)+`,`+svg.Num(y2), ` stroke="`+lineColor+`"`+dash)
		linksOut.Raw(heads.String())
		linksOut.Raw(caption)
		linksOut.End()
	}

	trendsOut := svg.NewLayer(rc)
	for _, tr := range model.Trends {
		origin := positions[tr.NodeID]
		if origin == nil {
			continue
		}
		tx, ty := projectX(tr.TargetX), projectY(tr.TargetY)
		dx, dy := tx-origin.x, ty-origin.y
		dist := math.Hypot(dx, dy)
		arrow := ""
		start := 0.0
		if dist > 0 {
			start = reach(origin, dx/dist, dy/dist)
		}
		if dist > start+nodeR+4 {
			ux, uy := dx/dist, dy/dist
			ex, ey := tx-ux*(nodeR+2), ty-uy*(nodeR+2)
			arrow = `<path d="M` + svg.Num(origin.x+ux*start) + `,` + svg.Num(origin.y+uy*start) + `L` + svg.Num(ex-ux*trim) + `,` + svg.Num(ey-uy*trim) + `" stroke="` + accentColor + `" stroke-dasharray="4 4"/>` +
				svg.Marker("arrow_point", ex, ey, ux, uy, accentColor, "")
		}
		grow(tx-nodeR, ty-nodeR, tx+nodeR, ty+nodeR)
		trendsOut.Begin(` class="pele-wardley-trend" data-id="` + svg.EscText(tr.NodeID) + `"`)
		trendsOut.Raw(arrow)
		trendsOut.Element("circle", ` cx="`+svg.Num(tx)+`" cy="`+svg.Num(ty)+`" r="`+svg.Num(nodeR)+`" fill="var(--_bg)" stroke="`+accentColor+`"`)
		trendsOut.End()
	}

	nodesOut := svg.NewLayer(rc)
	tri := 1.2 * nodeR
	dot := 0.7 * nodeR
	for _, nd := range model.Nodes {
		at := positions[nd.ID]
		x, y := at.x, at.y
		anchor := nd.ClassName == "anchor"
		strategy := nd.SourceStrategy
		var shape strings.Builder
		if strategy != "" {
			fill := "var(--_bg)"
			switch strategy {
			case "outsource":
				fill = "var(--_m)"
			case "buy":
				fill = "var(--_a)"
			case "build":
				fill = "var(--_s)"
			}
			shape.WriteString(`<circle class="pele-wardley-` + strategy + `" cx="` + svg.Num(x) + `" cy="` + svg.Num(y) + `" r="` + svg.Num(2*nodeR) + `" fill="` + fill + `" stroke="` + lineColor + `"/>`)
		}
		if strategy == "market" {
			bx := tri * math.Cos(math.Pi/6)
			by := y + tri*math.Sin(math.Pi/6)
			shape.WriteString(`<path d="M` + svg.Num(x) + `,` + svg.Num(y-tri) + `L` + svg.Num(x-bx) + `,` + svg.Num(by) + `H` + svg.Num(x+bx) + `Z" fill="none" stroke="` + lineColor + `"/>`)
			for _, pt := range [3][2]float64{{x, y - tri}, {x - bx, by}, {x + bx, by}} {
				shape.WriteString(`<circle cx="` + svg.Num(pt[0]) + `" cy="` + svg.Num(pt[1]) + `" r="` + svg.Num(dot) + `" fill="var(--_bg)" stroke="` + lineColor + `"/>`)
			}
		} else if nd.IsPipelineParent {
			shape.WriteString(`<rect x="` + svg.Num(x-nodeSquare/2) + `" y="` + svg.Num(y-nodeSquare/2) + `" width="` + svg.Num(nodeSquare) + `" height="` + svg.Num(nodeSquare) + `" fill="var(--_bg)" stroke="` + lineColor + `"/>`)
		} else if !anchor {
			shape.WriteString(`<circle cx="` + svg.Num(x) + `" cy="` + svg.Num(y) + `" r="` + svg.Num(nodeR) + `" fill="var(--_bg)" stroke="` + lineColor + `"/>`)
		}
		if nd.Inertia {
			off := nodeR + 10
			if nd.IsPipelineParent {
				off = nodeSquare/2 + 10
			}
			if strategy != "" {
				off += nodeR + 4
			}
			shape.WriteString(`<rect class="pele-wardley-inertia" x="` + svg.Num(x+off) + `" y="` + svg.Num(y-nodeR) + `" width="4" height="` + svg.Num(2*nodeR) + `" fill="` + lineColor + `"/>`)
		}

		var caption string
		if anchor {
			lbl, ok := anchorLabels[nd]
			if !ok {
				mw := 4000.0
				if tight {
					mw = math.Max(64, plotW/2)
				}
				lbl = layoutTxt(nd.Label, small, mw, text.StyleBold)
			}
			ox := 0.0
			if nd.HasLabelOffsetX {
				ox = clamp(nd.LabelOffsetX, -5000, 5000)
			}
			oy := -3.0
			if nd.HasLabelOffsetY {
				oy = clamp(nd.LabelOffsetY, -5000, 5000)
			}
			caption = centered(lbl, x+ox, y+oy, ` class="pele-label" font-size="`+smallStr+`" font-weight="var(--_hw)"`)
		} else {
			lbl := layoutTxt(nd.Label, small, defaultMaxW(), 0)
			attrs := ` class="pele-label" font-size="` + smallStr + `"`
			lift := labelOffset
			if strategy != "" {
				lift += 10
			}
			if nd.HasLabelOffsetX || nd.HasLabelOffsetY {
				ox := lift
				if nd.HasLabelOffsetX {
					ox = clamp(nd.LabelOffsetX, -5000, 5000)
				}
				oy := -lift
				if nd.HasLabelOffsetY {
					oy = clamp(nd.LabelOffsetY, -5000, 5000)
				}
				caption = starting(lbl, x+ox, y+oy, attrs)
			} else if nd.InPipeline {
				caption = centered(lbl, x, y+2*nodeR+4+lbl.Height/2, attrs)
			} else {
				busy := taken[at]
				corner := 1
				switch {
				case busy&1 == 0:
					corner = 1
				case busy&2 == 0:
					corner = 2
				case busy&4 == 0:
					corner = 4
				case busy&8 == 0:
					corner = 8
				}
				lx := x - lift - lbl.Width
				if corner == 1 || corner == 2 {
					lx = x + lift
				}
				ly := y + lift + small*0.75
				if corner == 1 || corner == 4 {
					ly = y - lift
				}
				caption = starting(lbl, lx, ly, attrs)
			}
		}
		grow(x-2*nodeR, y-2*nodeR, x+2*nodeR+20, y+2*nodeR)
		cls := "component"
		if anchor {
			cls = "anchor"
		} else if nd.IsPipelineParent {
			cls = "pipeline-parent"
		} else if nd.InPipeline {
			cls = "pipeline-component"
		}
		nodesOut.Begin(` class="pele-node pele-wardley-` + cls + `" data-id="` + svg.EscText(nd.ID) + `"`)
		nodesOut.Raw(shape.String())
		nodesOut.Raw(caption)
		nodesOut.End()
	}

	annotationsOut := svg.NewLayer(rc)
	var listed []Annotation
	for _, a := range model.Annotations {
		numStr := strconv.Itoa(a.Number)
		lbl := layoutTxt(numStr, tiny, 4000, text.StyleBold)
		var marks strings.Builder
		for _, c := range a.Coordinates {
			x, y := projectX(c[0]), projectY(c[1])
			r := math.Max(10, lbl.Width/2+4)
			grow(x-r, y-r, x+r, y+r)
			marks.WriteString(`<circle cx="` + svg.Num(x) + `" cy="` + svg.Num(y) + `" r="` + svg.Num(r) + `" fill="var(--_bg)" stroke="` + lineColor + `"/>` +
				svg.LabelSVG(lbl, x, y, ` font-size="`+tinyStr+`" font-weight="var(--_hw)"`, rc.Icons))
		}
		annotationsOut.Begin(` class="pele-wardley-annotation" data-id="` + svg.EscText(numStr) + `"`)
		annotationsOut.Raw(marks.String())
		annotationsOut.End()
		if a.Text != "" {
			listed = append(listed, a)
		}
	}
	if len(listed) > 0 {
		sort.SliceStable(listed, func(i, j int) bool { return listed[i].Number < listed[j].Number })
		mw := 320.0
		if tight {
			mw = math.Max(80, plotW-20)
		}
		lines := make([]text.Label, len(listed))
		w, h := 0.0, 0.0
		for i, a := range listed {
			lines[i] = layoutTxt(strconv.Itoa(a.Number)+". "+a.Text, small, mw, 0)
			w = math.Max(w, lines[i].Width)
			h += lines[i].Height
		}
		w += 20
		h += 14
		bx, by := 0.0, legendTop
		if model.AnnotationsBox != nil {
			bx = clamp(projectX(model.AnnotationsBox[0]), 0, math.Max(0, plotW-w))
			by = clamp(projectY(model.AnnotationsBox[1]), 0, math.Max(0, plotH-h))
		}
		grow(bx, by, bx+w, by+h)
		var rows strings.Builder
		y := by + 7
		for _, ln := range lines {
			rows.WriteString(startLabel(ln, bx+10, y+ln.LineHeight/2+small*0.35, ` font-size="`+smallStr+`"`))
			y += ln.Height
		}
		annotationsOut.Begin(` class="pele-wardley-annotations"`)
		annotationsOut.Rect(bx, by, w, h, 0, ` fill="var(--_bg)" stroke="var(--_b)"`+svg.Rounded)
		annotationsOut.Raw(rows.String())
		annotationsOut.End()
	}

	notesOut := svg.NewLayer(rc)
	for _, n := range model.Notes {
		notesOut.Raw(starting(layoutTxt(n.Text, small, math.Min(360, plotW*0.6), text.StyleBold), projectX(n.X), projectY(n.Y), ` class="pele-wardley-note" font-size="`+smallStr+`" font-weight="var(--_hw)"`))
	}

	forcesOut := svg.NewLayer(rc)
	drawForce := func(name string, px, py float64, forward bool) {
		x, y := projectX(px), projectY(py)
		half := forceHeight / 2
		tip, tail, neck := x, x+forceWidth, x+forceHead
		cls := "deaccelerator"
		if forward {
			tip, tail, neck = x+forceWidth, x, x+forceWidth-forceHead
			cls = "accelerator"
		}
		d := `M` + svg.Num(tail) + `,` + svg.Num(y-half) + `H` + svg.Num(neck) + `V` + svg.Num(y-half-8) + `L` + svg.Num(tip) + `,` + svg.Num(y) + `L` + svg.Num(neck) + `,` + svg.Num(y+half+8) + `V` + svg.Num(y+half) + `H` + svg.Num(tail) + `Z`
		grow(x, y-half-8, x+forceWidth, y+half+8)
		forcesOut.Begin(` class="pele-wardley-` + cls + `" data-id="` + svg.EscText(name) + `"`)
		forcesOut.Path(d, ` fill="var(--_s)" stroke="`+lineColor+`"`)
		forcesOut.Raw(centered(layoutTxt(name, tiny+1, 160, text.StyleBold), x+forceWidth/2, y+half+8+12, ` font-size="`+tinyPlusStr+`" font-weight="var(--_hw)"`))
		forcesOut.End()
	}
	for _, a := range model.Accelerators {
		drawForce(a.Name, a.X, a.Y, true)
	}
	for _, d := range model.Deaccelerators {
		drawForce(d.Name, d.X, d.Y, false)
	}

	titleMaxW := 4000.0
	if tight {
		titleMaxW = math.Max(80, plotW)
	}
	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, titleMaxW, text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 12
	}
	left := math.Min(minX, plotW/2-title.Width/2)
	right := math.Max(maxX, plotW/2+title.Width/2)
	tx := pad - left
	ty := pad + titleHeight - minY
	totalWidth := int(math.Ceil(right - left + 2*pad))
	totalHeight := int(math.Ceil(maxY - minY + titleHeight + 2*pad))

	content := svg.NewLayer(rc)
	content.Label(title, tx+plotW/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, rc.Icons)
	content.Begin(` transform="translate(` + svg.Num(tx) + `,` + svg.Num(ty) + `)"`)
	content.Group(` class="pele-wardley-frame" fill="none"`, frame)
	content.Append(stageLabels)
	content.Raw(axisLabels)
	content.Append(pipelines)
	if linksOut.Len() > 0 {
		content.Group(` class="pele-edges" fill="none"`, linksOut)
	}
	if trendsOut.Len() > 0 {
		content.Group(` class="pele-wardley-trends" fill="none"`, trendsOut)
	}
	content.Append(nodesOut)
	content.Append(annotationsOut)
	content.Append(notesOut)
	content.Append(forcesOut)
	content.End()

	return content.Document("wardley", totalWidth, totalHeight, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil)
}
