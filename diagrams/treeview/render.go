package treeview

import (
	"math"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const (
	tvIconGap           = 6.0
	tvDescGap           = 16.0
	tvGuideInset        = 7.0
	tvElbow             = 4.0
	tvHighlightOverhang = 4.0
)

func tvSetting(config core.Config, key string, fallback, minVal, maxVal float64) float64 {
	sec := types.ConfigRecord(config, "treeView")
	if v, ok := types.ConfigNumber(sec, key); ok && v >= minVal && v <= maxVal {
		return v
	}
	return fallback
}

type treeRow struct {
	node        *TreeNode
	x           float64
	cy          float64
	icon        string
	hasIcon     bool
	text        string
	labelX      float64
	highlighted bool
	label       *text.Label
	description *text.Label
	top         float64
	height      float64
}

// renderTreeView renders a treeView Model to SVG.
func renderTreeView(model *Model, config core.Config, rc *types.RenderContext) core.Rendered {
	return common.Tighten(rc, func(tight bool) core.Rendered {
		return drawTreeView(model, config, rc, tight)
	})
}

func hasHighlightClass(cssClass string) bool {
	if cssClass == "" {
		return false
	}
	for _, f := range strings.Fields(cssClass) {
		if f == "highlight" {
			return true
		}
	}
	return false
}

func drawTreeView(model *Model, config core.Config, rc *types.RenderContext, tight bool) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	icons := loadIconConfig(config)
	mono := rc.Options.HasMonospace(core.MonospaceFiles)
	family := ""
	if mono {
		family = ` font-family="` + svg.FontMono + `"`
	}

	paddingX := tvSetting(config, "paddingX", 5, 0, 100)
	paddingY := tvSetting(config, "paddingY", 2, 0, 100)
	rowIndent := tvSetting(config, "rowIndent", 15, 0, 400)
	lineThickness := tvSetting(config, "lineThickness", 1, 0.25, 12)

	maxDepth := 0
	if tight {
		type dn struct {
			node  *TreeNode
			depth int
		}
		depths := make([]dn, 0, len(model.Root.Children))
		for _, ch := range model.Root.Children {
			depths = append(depths, dn{ch, 0})
		}
		for i := 0; i < len(depths); i++ {
			cur := depths[i]
			if cur.depth > maxDepth {
				maxDepth = cur.depth
			}
			for _, ch := range cur.node.Children {
				depths = append(depths, dn{ch, cur.depth + 1})
			}
		}
	}
	maxWOpt := rc.Options.MaxWidth
	if maxWOpt <= 0 {
		maxWOpt = 320
	}
	step := rowIndent + paddingX
	if tight {
		denom := float64(max(1, maxDepth))
		step = math.Min(rowIndent+paddingX, math.Max(2, (maxWOpt-120)/denom))
	}
	rowHeight := jsmath.Round(size*1.5) + 2*paddingY
	iconSize := size

	titleRoom := 4000.0
	if tight {
		titleRoom = common.TitleRoom(rc)
	}
	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, titleRoom, text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 12
	}

	hasAnyIcon := func(list []*TreeNode) bool {
		for _, child := range list {
			if _, ok := getNodeIcon(child, icons); ok {
				return true
			}
		}
		return false
	}

	type pendingItem struct {
		node  *TreeNode
		depth int
		slot  bool
	}
	var rows []*treeRow
	rowOf := make(map[*TreeNode]*treeRow)
	var pending []pendingItem
	push := func(list []*TreeNode, depth int) {
		slot := hasAnyIcon(list)
		for i := len(list) - 1; i >= 0; i-- {
			pending = append(pending, pendingItem{list[i], depth, slot})
		}
	}
	push(model.Root.Children, 0)
	labelRight := 0.0
	anyHighlight := false
	rowsHeight := 0.0
	for len(pending) > 0 {
		item := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		node := item.node
		x := float64(item.depth) * step
		txt := entity.DecodeEntities(node.Name)
		labelX := x
		if item.slot {
			labelX += iconSize + tvIconGap
		}
		room := math.Max(40, maxWOpt-2*pad-2*tvHighlightOverhang-labelX)
		style := 0
		if node.NodeType == "directory" {
			style |= text.StyleBold
		}
		if mono {
			style |= text.StyleMono
		}
		var label *text.Label
		var desc *text.Label
		var width float64
		if tight {
			l := common.LiteralLabel(txt, measurer, size, room, style)
			label = &l
			width = l.Width
			if node.Description != "" {
				d := common.LiteralLabel(entity.DecodeEntities(node.Description), measurer, size, room, text.StyleItalic)
				desc = &d
			}
		} else {
			width = measurer.Width(txt, size, style)
		}
		if labelX+width > labelRight {
			labelRight = labelX + width
		}
		highlighted := hasHighlightClass(node.CSSClass)
		if highlighted {
			anyHighlight = true
		}
		height := rowHeight
		var cy float64
		if tight {
			lh := 0.0
			if label != nil {
				lh = label.Height
			}
			dh := 0.0
			if desc != nil {
				dh = desc.Height
			}
			height = math.Max(rowHeight, lh+dh+2*paddingY)
			cy = rowsHeight + paddingY + math.Max(iconSize, lh)/2
		} else {
			cy = rowsHeight + height/2
		}
		ic, hasIc := getNodeIcon(node, icons)
		row := &treeRow{
			node:        node,
			x:           x,
			cy:          cy,
			icon:        ic,
			hasIcon:     hasIc,
			text:        txt,
			labelX:      labelX,
			highlighted: highlighted,
			label:       label,
			description: desc,
			top:         rowsHeight,
			height:      height,
		}
		rowsHeight += height
		rows = append(rows, row)
		rowOf[node] = row
		push(node.Children, item.depth+1)
	}

	descX := labelRight + tvDescGap
	width := labelRight
	for _, row := range rows {
		if row.node.Description == "" {
			continue
		}
		var w float64
		if row.description != nil {
			w = row.description.Width
		} else {
			w = measurer.Width(entity.DecodeEntities(row.node.Description), size, text.StyleItalic)
		}
		base := descX
		if tight {
			base = row.labelX
		}
		width = math.Max(width, base+w)
	}
	width = math.Max(width, title.Width)
	inset := pad
	if anyHighlight {
		inset += tvHighlightOverhang
	}
	top := pad + titleHeight
	totalWidth := int(math.Ceil(width + 2*inset))
	totalHeight := int(math.Ceil(top + rowsHeight + pad))

	guides := svg.NewLayer(rc)
	for _, row := range rows {
		children := row.node.Children
		if len(children) == 0 {
			continue
		}
		gx := inset + row.x + tvGuideInset
		tick := math.Max(gx, inset+row.x+step-paddingX)
		last := top + rowOf[children[len(children)-1]].cy
		r := math.Min(tvElbow, tick-gx)
		var d strings.Builder
		d.WriteString(`M` + svg.Num(gx) + `,` + svg.Num(top+row.top+row.height-2) + `V` + svg.Num(last-r))
		if r > 0 {
			d.WriteString(`Q` + svg.Num(gx) + `,` + svg.Num(last) + ` ` + svg.Num(gx+r) + `,` + svg.Num(last) + `H` + svg.Num(tick))
		}
		for i := 0; i < len(children)-1 && tick > gx; i++ {
			d.WriteString(`M` + svg.Num(gx) + `,` + svg.Num(top+rowOf[children[i]].cy) + `H` + svg.Num(tick))
		}
		guides.Path(d.String(), "")
	}

	baseline := size * 0.35
	body := svg.NewLayer(rc)
	for _, row := range rows {
		node := row.node
		cy := top + row.cy
		directory := node.NodeType == "directory"
		var inner strings.Builder
		if row.highlighted {
			x := inset + row.x - tvHighlightOverhang
			inner.WriteString(`<rect class="pele-tree-highlight" x="` + svg.Num(x) + `" y="` + svg.Num(top+row.top+1) +
				`" width="` + svg.Num(float64(totalWidth)-inset+tvHighlightOverhang-x) + `" height="` + svg.Num(row.height-2) +
				`" fill="var(--_c)" fill-opacity="0.14"` + svg.Rounded + `/>`)
		}
		if row.hasIcon {
			name := ""
			if strings.HasPrefix(row.icon, builtinPack+":") {
				name = row.icon[len(builtinPack)+1:]
			}
			glyph, ok := builtinGlyphs[name]
			if !ok {
				if directory {
					glyph = builtinGlyphs["folder"]
				} else {
					glyph = builtinGlyphs["file"]
				}
			}
			drawn := ""
			if rc.Options.Icons != nil {
				drawn = rc.Options.Icons(row.icon)
			}
			if drawn == "" {
				drawn = `<path d="` + glyph + `" stroke="var(--_m)" stroke-width="1.5"/>`
			}
			inner.WriteString(`<svg class="pele-icon" data-icon="` + svg.EscText(row.icon) + `" x="` + svg.Num(inset+row.x) + `" y="` + svg.Num(cy-iconSize/2) +
				`" width="` + svg.Num(iconSize) + `" height="` + svg.Num(iconSize) +
				`" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + drawn + `</svg>`)
		}
		fw := ""
		if directory {
			fw = ` font-weight="var(--_hw)"`
		}
		if row.label != nil {
			inner.WriteString(common.LeftLabelSVG(*row.label, inset+row.labelX, top+row.top+paddingY, ` class="pele-label"`+fw+family, nil))
		} else if row.text != "" {
			inner.WriteString(`<text class="pele-label" x="` + svg.Num(inset+row.labelX) + `" y="` + svg.Num(cy+baseline) + `"` + fw + family + ` xml:space="preserve">` + svg.Esc(row.text) + `</text>`)
		}
		if row.description != nil {
			lh := 0.0
			if row.label != nil {
				lh = row.label.Height
			}
			inner.WriteString(common.LeftLabelSVG(*row.description, inset+row.labelX, top+row.top+paddingY+lh, ` class="pele-tree-description" font-style="italic" fill="var(--_m)"`, nil))
		} else if node.Description != "" {
			inner.WriteString(`<text class="pele-tree-description" x="` + svg.Num(inset+descX) + `" y="` + svg.Num(cy+baseline) + `" font-style="italic" fill="var(--_m)" xml:space="preserve">` + svg.Esc(entity.DecodeEntities(node.Description)) + `</text>`)
		}
		kindCls := "file"
		if directory {
			kindCls = "dir"
		}
		body.Begin(` class="pele-node pele-tree-` + kindCls + svg.ClassNames(node.CSSClass) + `" data-id="` + svg.EscText(node.Name) + `"`)
		body.Raw(inner.String())
		body.End()
	}

	content := svg.NewLayer(rc)
	content.Label(title, float64(totalWidth)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	if guides.Len() > 0 {
		content.Group(` class="pele-tree-guides" fill="none" stroke="var(--_b)" stroke-width="`+svg.Num(lineThickness)+`"`, guides)
	}
	content.Append(body)

	return content.Document("treeView", totalWidth, totalHeight, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil)
}
