// Package sankey implements sankey diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package sankey

import (
	"math"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const (
	sankeyLabelGap  = 6.0
	sankeyValueGap  = 15.0
	sankeyLabelRoom = 1.8
	sankeyCareful   = 300
)

var (
	reStyleFill  = jsstr.Regexp(`^ style="fill:(.*);"$`)
	reSafePrefix = jsstr.Regexp(`^[\w-]+$`)
)

func contentID(s string) string {
	var a uint32 = 0x811c9dc5
	var b int32 = 5381
	for i := 0; i < len(s); i++ {
		c := uint32(s[i])
		a = (a ^ c) * 0x01000193
		b = b*33 + int32(c)
	}
	return strconv.FormatUint(uint64(a), 36) + strconv.FormatUint(uint64(uint32(b)), 36)
}

func numberOption(conf core.Config, key string, fallback, minVal, maxVal float64) float64 {
	if v, ok := types.ConfigNumber(conf, key); ok && v >= minVal {
		return math.Min(v, maxVal)
	}
	return fallback
}

func textOption(conf core.Config, key string) string {
	v, ok := types.ConfigGet(conf, key)
	if !ok || v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if !math.IsInf(x, 0) && !math.IsNaN(x) {
			return jsstr.FormatNumber(x)
		}
	case int:
		return strconv.Itoa(x)
	}
	return ""
}

func rounded(v float64) string {
	r := v
	if math.Abs(v) < 1e15 {
		r = jsmath.Round(v*100) / 100
	}
	return jsstr.FormatNumber(r)
}

func fillStyle(color any) string {
	s, ok := color.(string)
	if !ok {
		return ""
	}
	return svg.ResolveStyle([]string{"fill:" + s}).Shape
}

func renderSankey(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
	conf := types.ConfigRecord(config, "sankey")
	natural := numberOption(conf, "width", 600, 1, 10000)
	var renderErr error
	res := common.FitWidth(rc, natural, 160, func(chartWidth float64, _ bool) core.Rendered {
		r, err := drawSankey(model, conf, rc, chartWidth, natural)
		if err != nil {
			renderErr = err
		}
		return r
	})
	if renderErr != nil {
		return core.Rendered{}, renderErr
	}
	return res, nil
}

func drawSankey(model *Model, conf core.Config, rc *types.RenderContext, chartWidth, natural float64) (core.Rendered, error) {
	size := rc.Options.EffectiveFontSize()
	least := jsmath.Round(size * 0.625)
	small := math.Max(least, jsmath.Round(size*0.875*math.Min(1, chartWidth/natural)))
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()

	chartHeight := numberOption(conf, "height", 400, 1, 10000)
	nodeWidth := math.Min(numberOption(conf, "nodeWidth", 10, 1, 200), chartWidth)
	showValues := true
	if sv, ok := types.ConfigBool(conf, "showValues"); ok && !sv {
		showValues = false
	}
	prefix := entity.DecodeEntities(textOption(conf, "prefix"))
	suffix := entity.DecodeEntities(textOption(conf, "suffix"))
	labelStyle, _ := types.ConfigString(conf, "labelStyle")
	outlined := labelStyle == "outlined"
	alignStr, _ := types.ConfigString(conf, "nodeAlignment")
	align := alignJustify
	if alignStr == "left" || alignStr == "right" || alignStr == "center" {
		align = alignment(alignStr)
	}
	linkColor := "gradient"
	if lc, ok := types.ConfigString(conf, "linkColor"); ok {
		linkColor = lc
	}

	lay := func(labelSize float64) (sankeyLayout, error) {
		valPad := 0.0
		if showValues {
			valPad = sankeyValueGap
		}
		return layoutSankey(model, layoutOptions{
			width:       chartWidth,
			height:      chartHeight,
			nodeWidth:   nodeWidth,
			nodePadding: numberOption(conf, "nodePadding", 12, 0, 200) + valPad,
			labelHeight: labelSize * 1.15,
			alignment:   align,
		})
	}
	layout, err := lay(small)
	if err != nil {
		return core.Rendered{}, err
	}
	rows := make(map[int]int)
	fullest := 1
	for _, node := range layout.nodes {
		rows[node.layer]++
		if rows[node.layer] > fullest {
			fullest = rows[node.layer]
		}
	}
	crowded := math.Max(least, jsmath.Round(chartHeight/float64(fullest)/sankeyLabelRoom))
	if crowded < small {
		small = crowded
		layout, err = lay(small)
		if err != nil {
			return core.Rendered{}, err
		}
	}
	nodes := layout.nodes
	links := layout.links
	lineHeight := small * 1.5

	custom := make(map[string]string)
	if nc := types.ConfigRecord(conf, "nodeColors"); nc != nil {
		for _, e := range nc.Entries() {
			if st := fillStyle(e.Value); st != "" {
				custom[e.Key] = st
			}
		}
	}
	nodeStyle := func(i int) string { return custom[model.Nodes[i].ID] }
	nodeColor := func(i int) string {
		if m := reStyleFill.FindStringSubmatch(nodeStyle(i)); m != nil {
			return m[1]
		}
		return svg.SeriesColor(i)
	}

	central := 0
	most := 0.0
	for _, node := range nodes {
		if node.value > most {
			most = node.value
			central = node.layer
		}
	}

	minX, maxX, minY, maxY := 0.0, chartWidth, 0.0, chartHeight
	type sankeyLabel struct {
		value string
		width float64
		after bool
		left  float64
		y     float64
	}
	labels := make([]*sankeyLabel, len(nodes))
	for i, node := range nodes {
		name := entity.DecodeEntities(model.Nodes[i].ID)
		val := ""
		if showValues {
			val = prefix + rounded(node.value) + suffix
		}
		txt := name
		if val != "" {
			txt = name + " " + val
		}
		w := measurer.Width(txt, small, 0)
		after := node.x < chartWidth/2
		if outlined {
			after = node.layer >= central
		}
		x := node.x - sankeyLabelGap
		left := x - w
		if after {
			x = node.x + nodeWidth + sankeyLabelGap
			left = x
		}
		y := node.y + node.height/2
		if after {
			maxX = math.Max(maxX, x+w)
			minX = math.Min(minX, x)
		} else {
			minX = math.Min(minX, x-w)
			maxX = math.Max(maxX, x)
		}
		minY = math.Min(minY, y-small*0.75)
		maxY = math.Max(maxY, y+small*0.75)
		labels[i] = &sankeyLabel{value: val, width: w, after: after, left: left, y: y}
	}

	bands := make(map[int][]*sankeyLabel)
	if len(nodes) <= sankeyCareful {
		for _, lbl := range labels {
			band := int(math.Floor(lbl.y / lineHeight))
			for key := band - 2; key <= band+2; key++ {
				bands[key] = append(bands[key], lbl)
			}
		}
	}

	labelsOut, nodesOut := svg.NewLayer(rc), svg.NewLayer(rc)
	for i, node := range nodes {
		id := model.Nodes[i].ID
		name := entity.DecodeEntities(id)
		h := math.Max(node.height, 1)
		nodesOut.Element("rect", ` class="pele-sankey-node" data-id="`+svg.EscText(id)+`" x="`+svg.Num(node.x)+`" y="`+svg.Num(node.y)+`" width="`+svg.Num(nodeWidth)+`" height="`+svg.Num(h)+`" rx="`+svg.Num(math.Min(2, h/2))+`" fill="`+svg.SeriesColor(i)+`"`+nodeStyle(i))

		lbl := labels[i]
		overlapsLabel := func(left, y float64) bool {
			for _, other := range bands[int(math.Floor(y/lineHeight))] {
				if other != lbl && math.Abs(other.y-y) < lineHeight && left < other.left+other.width+sankeyLabelGap && left+lbl.width > other.left-sankeyLabelGap {
					return true
				}
			}
			return false
		}
		if len(nodes) <= sankeyCareful && overlapsLabel(lbl.left, lbl.y) {
		place:
			for _, dy := range []float64{0, -lineHeight, lineHeight} {
				for _, after := range []bool{lbl.after, !lbl.after} {
					left := node.x - sankeyLabelGap - lbl.width
					if after {
						left = node.x + nodeWidth + sankeyLabelGap
					}
					y := lbl.y + dy
					if overlapsLabel(left, y) || left < minX || left+lbl.width > maxX || y-small*0.75 < minY || y+small*0.75 > maxY {
						continue
					}
					hitsBar := false
					for j, bar := range nodes {
						if j != i && left < bar.x+nodeWidth+sankeyLabelGap && left+lbl.width > bar.x-sankeyLabelGap && y-small*0.75 < bar.y+bar.height && y+small*0.75 > bar.y {
							hitsBar = true
							break
						}
					}
					if hitsBar {
						continue
					}
					own := math.Max(0, math.Max(node.y-y, y-node.y-node.height))
					closerToOther := false
					for j, bar := range nodes {
						if j != i && bar.x == node.x && math.Max(0, math.Max(bar.y-y, y-bar.y-bar.height)) <= own {
							closerToOther = true
							break
						}
					}
					if closerToOther {
						continue
					}
					lbl.left = left
					lbl.y = y
					lbl.after = after
					break place
				}
			}
		}

		x := node.x - sankeyLabelGap
		anchor := "end"
		if lbl.after {
			x = node.x + nodeWidth + sankeyLabelGap
			anchor = "start"
		}
		pos := ` x="` + svg.Num(x) + `" y="` + svg.Num(lbl.y+small*0.35) + `" text-anchor="` + anchor + `"`
		txt := svg.Esc(name)
		if lbl.value != "" {
			txt += ` <tspan class="pele-sankey-value" fill="var(--_m)">` + svg.Esc(lbl.value) + `</tspan>`
		}
		labelsOut.Begin(` class="pele-label" data-id="` + svg.EscText(id) + `"`)
		if outlined {
			plainVal := ""
			if lbl.value != "" {
				plainVal = " " + svg.Esc(lbl.value)
			}
			labelsOut.Text(pos+` fill="none" stroke="var(--_bg)" stroke-width="3" stroke-linejoin="round"`, svg.Esc(name)+plainVal)
		}
		labelsOut.Text(pos, txt)
		labelsOut.End()
	}

	fixed := ""
	if linkColor != "gradient" && linkColor != "source" && linkColor != "target" {
		fixed = fillStyle(linkColor)
	}
	idPrefix := rc.Options.IDPrefix
	gradient := linkColor == "gradient" && reSafePrefix.MatchString(idPrefix)
	gradients := core.NewMap[string, string]()
	linksOut := svg.NewLayer(rc)
	for _, link := range links {
		end := link.source
		if linkColor == "target" {
			end = link.target
		}
		half := math.Max(link.thickness, 1) / 2
		x0 := nodes[link.source].x + nodeWidth
		x1 := nodes[link.target].x
		paintStyle := fixed
		if paintStyle == "" {
			paintStyle = nodeStyle(end)
		}
		paint := `fill="` + svg.SeriesColor(end) + `"` + paintStyle
		if gradient {
			stops := `x1="` + svg.Num(x0) + `" x2="` + svg.Num(x1) + `"><stop offset="0" stop-color="` + nodeColor(link.source) + `"/>` +
				`<stop offset="1" stop-color="` + nodeColor(link.target) + `"/>`
			id := idPrefix + "-sankey-" + contentID(stops)
			gradients.Set(id, `<linearGradient id="`+id+`" gradientUnits="userSpaceOnUse" `+stops+`</linearGradient>`)
			paint = `fill="url(#` + id + `) ` + nodeColor(link.source) + `"`
		}
		mid := svg.Num((x0 + x1) / 2)
		from := svg.EscText(model.Nodes[link.source].ID)
		to := svg.EscText(model.Nodes[link.target].ID)
		linksOut.Raw(`<path class="pele-sankey-link" data-id="` + from + `-&gt;` + to + `" d="M` + svg.Num(x0) + `,` + svg.Num(link.sourceY-half) + `C` + mid + `,` + svg.Num(link.sourceY-half) + ` ` + mid + `,` + svg.Num(link.targetY-half) + ` ` + svg.Num(x1) + `,` + svg.Num(link.targetY-half) + `L` + svg.Num(x1) + `,` + svg.Num(link.targetY+half) + `C` + mid + `,` + svg.Num(link.targetY+half) + ` ` + mid + `,` + svg.Num(link.sourceY+half) + ` ` + svg.Num(x0) + `,` + svg.Num(link.sourceY+half) + `Z" ` + paint + `>` +
			`<title>` + from + ` → ` + to + `: ` + svg.Esc(prefix) + rounded(link.value) + svg.Esc(suffix) + `</title></path>`)
	}

	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, common.TitleRoom(rc), text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 12
	}
	inner := math.Max(maxX-minX, title.Width)
	ox := pad - minX + (inner-(maxX-minX))/2
	oy := pad + titleHeight - minY
	width := int(math.Ceil(inner + 2*pad))
	height := int(math.Ceil(maxY - minY + titleHeight + 2*pad))

	var defs strings.Builder
	if gradients.Len() > 0 {
		defs.WriteString(`<defs>`)
		for _, e := range gradients.Entries() {
			defs.WriteString(e.Value)
		}
		defs.WriteString(`</defs>`)
	}

	content := svg.NewLayer(rc)
	content.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	content.Begin(` transform="translate(` + svg.Num(ox) + `,` + svg.Num(oy) + `)"`)
	content.Raw(defs.String())
	content.Group(` class="pele-sankey-links" fill-opacity="0.4"`, linksOut)
	content.Group(` class="pele-sankey-nodes"`, nodesOut)
	content.Group(` class="pele-labels" font-size="`+svg.Num(small)+`"`, labelsOut)
	content.End()

	return content.Document("sankey", width, height, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil), nil
}

// Diagram is the sankey diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeSankey,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		db := newModel()
		if in.Title != "" {
			db.Title = in.Title
		}
		if err := parseSankey(in.Source, db, origin); err != nil {
			return nil, err
		}
		return db, nil
	},
	Render: renderSankey,
}
