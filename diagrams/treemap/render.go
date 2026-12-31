// Package treemap implements treemaps.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package treemap

import (
	"math"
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
	tmHeader      = 28.0
	tmShortHeader = 18.0
	tmSide        = 6.0
	tmLine        = 1.25
)

func titlePart(raw string) string {
	return jsstr.Trim(svg.Esc(jsstr.Trim(entity.DecodeEntities(raw))))
}

func leafCount(roots []*Node) int {
	count := 0
	stack := append([]*Node(nil), roots...)
	for len(stack) > 0 {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !node.IsLeaf {
			stack = append(stack, node.Children...)
		} else if node.HasValue && !math.IsInf(node.Value, 0) && !math.IsNaN(node.Value) && node.Value > 0 {
			count++
		}
	}
	return count
}

func corners(attrs string, b *box) string {
	capVal := math.Min(b.w, b.h) / 4
	if capVal < 4 {
		return strings.Replace(svg.ApplyRounded(attrs), "rx:var(--_r)", "rx:min(var(--_r),"+svg.Num(capVal)+"px)", 1)
	}
	return svg.ApplyRounded(attrs)
}

func tmOption(config core.Config, key string, fallback, minVal, maxVal float64) float64 {
	cfg := types.ConfigRecord(config, "treemap")
	if v, ok := types.ConfigNumber(cfg, key); ok && v >= minVal {
		return math.Min(v, maxVal)
	}
	return fallback
}

func renderTreemap(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	tiny := jsmath.Round(size * 0.75)
	least := jsmath.Round(size * 0.5625)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	tmCfg := types.ConfigRecord(config, "treemap")
	pad := rc.Options.EffectivePadding()
	if rc.Options.Padding == nil {
		pad = tmOption(config, "diagramPadding", 8, 0, 2000)
	}

	width := jsmath.Round(common.CapWidth(rc, tmOption(config, "nodeWidth", 64, 1, 400)*10, 200, 2*pad))
	height := jsmath.Round(tmOption(config, "nodeHeight", 40, 1, 400) * 10)
	showValues := true
	if sv, ok := types.ConfigBool(tmCfg, "showValues"); ok && !sv {
		showValues = false
	}
	fmtSpec := ","
	if vf, ok := types.ConfigString(tmCfg, "valueFormat"); ok {
		fmtSpec = vf
	}
	format := newFormatter(fmtSpec)
	leavesN := math.Max(1, float64(leafCount(model.Roots)))
	crowd := math.Min(1, math.Max(0, math.Log10((width*height)/leavesN/800)))
	boxes := layoutTreemap(model.Roots, width, height, insets{
		gap:    tmOption(config, "padding", jsmath.Round(2+2*crowd), 0, 200),
		header: tmHeader,
		short:  tmShortHeader,
		side:   jsmath.Round(3 + 3*crowd),
	})

	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, common.TitleRoom(rc), text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 8
	}
	left := pad + math.Max(0, (title.Width-width)/2)
	top := pad + titleHeight

	sections, leaves := svg.NewLayer(rc), svg.NewLayer(rc)
	for _, b := range boxes {
		node := b.node
		style := svg.ResolveStyle(node.CSSCompiledStyles)
		color := svg.SeriesColor(b.series)
		x := left + b.x
		y := top + b.y
		name := jsstr.Trim(entity.DecodeEntities(node.Name))
		valStr := ""
		if showValues {
			valStr = format(b.value)
		}
		group := `data-id="` + svg.EscText(node.Name) + `"`

		own := titlePart(node.Name)
		var path []string
		if own != "" {
			path = append(path, own)
		}
		for p := b.parent; p != nil && !p.headed; p = p.parent {
			sec := titlePart(p.node.Name)
			if sec != "" {
				path = append([]string{sec}, path...)
			}
		}
		full := strings.Join(path, " › ")
		tooltip := func(layer *svg.Layer, drawn string, hasDrawn bool) {
			if full != "" && (!hasDrawn || drawn != name || full != own) {
				layer.EscapedTitle(full)
			}
		}
		fill := ` fill="` + color + `"`
		textStyle := 0
		if style.Bold {
			textStyle |= text.StyleBold
		}
		if style.Italic {
			textStyle |= text.StyleItalic
		}
		ink := svg.SeriesInkFill(rc, b.series)
		if svg.SetsFill(style.Shape) {
			ink = svg.InkFill(style, "")
		}

		if !node.IsLeaf {
			var txt strings.Builder
			drawn := ""
			hasDrawn := false
			if b.headed {
				short := b.header < tmHeader
				labelSize := small
				if short {
					labelSize = tiny
				}
				if style.HasFontSize {
					labelSize = style.FontSize
				}
				valueSize := tiny
				if style.HasFontSize {
					valueSize = style.FontSize
				}
				room := b.w - 2*tmSide - 4
				valueWidth := 0.0
				if valStr != "" {
					valueWidth = measurer.Width(valStr, valueSize, textStyle)
				}
				withValue := !short && valueWidth > 0 && room-valueWidth-12 >= 3*labelSize
				var lbl common.Fitted
				ok := false
				if labelSize*tmLine < b.header {
					maxRoom := room
					if withValue {
						maxRoom = room - valueWidth - 12
					}
					lbl, ok = common.FitText(name, maxRoom, labelSize, labelSize, measurer, textStyle|text.StyleBold)
				}
				baseline := y + b.header/2 + 1
				if ok {
					drawn = lbl.Text
					hasDrawn = true
					fsAttr := ""
					if short {
						fsAttr = ` font-size="` + svg.Num(labelSize) + `"`
					}
					txt.WriteString(`<text x="` + svg.Num(x+tmSide+2) + `" y="` + svg.Num(baseline+labelSize*0.35) + `" font-weight="var(--_hw)"` + fsAttr + ink + style.Text + `>` + svg.Esc(lbl.Text) + `</text>`)
				}
				if withValue && valueSize*tmLine <= tmHeader {
					valInk := ink
					if valInk == "" {
						valInk = ` fill="var(--_m)"`
					}
					txt.WriteString(`<text class="pele-value" x="` + svg.Num(x+b.w-tmSide-2) + `" y="` + svg.Num(baseline+valueSize*0.35) + `" font-size="` + svg.Num(tiny) + `" text-anchor="end"` + valInk + style.Text + `>` + svg.Esc(valStr) + `</text>`)
				}
			}
			tint := ` fill-opacity="0.12"`
			if svg.SetsFill(style.Shape) {
				tint = ""
			}
			attrs := ` fill="none"`
			if b.headed {
				attrs = fill + corners(tint+` stroke="`+color+`"`+style.Shape, b)
			}
			sections.Begin(` class="pele-node pele-section` + svg.ClassNames(node.ClassSelector) + `" ` + group)
			tooltip(sections, drawn, hasDrawn)
			sections.Rect(x, y, b.w, b.h, 0, attrs)
			sections.Raw(txt.String())
			sections.End()
			continue
		}

		var txt strings.Builder
		room := b.w - 8
		smallest := least
		if style.HasFontSize {
			smallest = style.FontSize
		}
		tallest := math.Min(size, math.Floor((b.h-4)/tmLine))
		if style.HasFontSize {
			if style.FontSize*tmLine <= b.h-4 {
				tallest = style.FontSize
			} else {
				tallest = 0
			}
		}
		var lbl common.Fitted
		ok := false
		if tallest >= smallest {
			lbl, ok = common.FitText(name, room, tallest, smallest, measurer, textStyle)
		}
		if ok {
			cx := svg.Num(x + b.w/2)
			cy := y + b.h/2
			valueSize := math.Max(least, jsmath.Round(lbl.Size*0.8))
			if style.HasFontSize {
				valueSize = style.FontSize
			}
			linesH := (lbl.Size + valueSize) * tmLine
			if valStr != "" && linesH <= b.h-4 && measurer.Width(valStr, valueSize, textStyle) <= room {
				first := cy - linesH/2 + (lbl.Size*tmLine)/2
				second := cy + linesH/2 - (valueSize*tmLine)/2
				txt.WriteString(`<text x="` + cx + `" y="` + svg.Num(first+lbl.Size*0.35) + `" font-size="` + svg.Num(lbl.Size) + `"` + ink + style.Text + `>` + svg.Esc(lbl.Text) + `</text>` +
					`<text class="pele-value" x="` + cx + `" y="` + svg.Num(second+valueSize*0.35) + `" font-size="` + svg.Num(valueSize) + `"` + ink + style.Text + `>` + svg.Esc(valStr) + `</text>`)
			} else {
				txt.WriteString(`<text x="` + cx + `" y="` + svg.Num(cy+lbl.Size*0.35) + `" font-size="` + svg.Num(lbl.Size) + `"` + ink + style.Text + `>` + svg.Esc(lbl.Text) + `</text>`)
			}
		}
		leaves.Begin(` class="pele-node pele-leaf` + svg.ClassNames(node.ClassSelector) + `" ` + group)
		tooltip(leaves, lbl.Text, ok)
		leaves.Rect(x, y, b.w, b.h, 0, fill+corners(style.Shape, b))
		leaves.Raw(txt.String())
		leaves.End()
	}

	totalWidth := int(math.Ceil(math.Max(width, title.Width) + 2*pad))
	totalHeight := int(math.Ceil(height + titleHeight + 2*pad))
	content := svg.NewLayer(rc)
	content.Label(title, float64(totalWidth)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	if sections.Len() > 0 {
		content.Group(` class="pele-sections" font-size="`+svg.Num(small)+`"`, sections)
	}
	if leaves.Len() > 0 {
		content.Group(` class="pele-leaves" text-anchor="middle" fill="var(--_bg)"`, leaves)
	}

	return content.Document("treemap", totalWidth, totalHeight, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil), nil
}

// Diagram is the treemap diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeTreemap,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		ast, err := parseTreemap(in.Source, origin)
		if err != nil {
			return nil, err
		}
		return buildTreemap(ast, in.Title), nil
	},
	Render: renderTreemap,
}
