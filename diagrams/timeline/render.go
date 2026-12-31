package timeline

import (
	"math"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const (
	padX        = 12.0
	padY        = 8.0
	minText     = 152.0
	maxText     = 216.0
	eventTextTD = 264.0
	gap         = 20.0
	axisGap     = 20.0
	spineGap    = 14.0
	eventGap    = 8.0
	sectionGap  = 8.0
	tailLen     = 12.0
	onColorDef  = ` fill="var(--_bg)"`
	lineAttrs   = ` fill="none" stroke="var(--_b)"`
)

type group struct {
	section int
	periods []int
}

func box(x, y, w, h float64, attrs string) string {
	return `<rect x="` + svg.Num(x) + `" y="` + svg.Num(y) + `" width="` + svg.Num(w) + `" height="` + svg.Num(h) + `"` + svg.ApplyRounded(attrs) + `/>`
}

func renderTimeline(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
	if model.Direction == "TD" {
		return drawTimeline(model, config, rc, true), nil
	}
	return common.TurnToFit(rc, func(down bool) core.Rendered {
		return drawTimeline(model, config, rc, down)
	}), nil
}

func drawTimeline(model *Model, config core.Config, rc *types.RenderContext, vertical bool) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	smallStr := svg.Num(small)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	tlCfg := types.ConfigRecord(config, "timeline")
	multicolor := true
	if dm, ok := types.ConfigBool(tlCfg, "disableMulticolor"); ok && dm {
		multicolor = false
	}
	periods := model.Periods
	hasSections := len(model.Sections) > 0

	// Mermaid draws nothing for periods that come before the first section; here they lead, in a neutral color.
	groups := make([]group, len(model.Sections))
	for s := range model.Sections {
		groups[s] = group{section: s}
	}
	leading := group{section: -1}
	for i, p := range periods {
		if p.SectionIndex >= 0 && p.SectionIndex < len(groups) {
			groups[p.SectionIndex].periods = append(groups[p.SectionIndex].periods, i)
		} else {
			leading.periods = append(leading.periods, i)
		}
	}
	if len(leading.periods) > 0 {
		groups = append([]group{leading}, groups...)
	}

	// Columns widen, up to a point, for a word that would not fit; past that the word is cut.
	// Running down, the two columns share the width the host has.
	room := math.Inf(1)
	if vertical && rc.Options.MaxWidth > 0 {
		room = rc.Options.MaxWidth - 2*pad
	}
	taken := axisGap + spineGap*2 + 4*padX
	periodText := math.Min(minText, math.Max(80, jsmath.Round((room-taken)*0.38)))
	eventText := math.Min(eventTextTD, math.Max(110, room-taken-periodText))
	textW := periodText
	eventTextW := func() float64 {
		if vertical {
			return eventText
		}
		return textW
	}

	periodLabels := make([]text.Label, len(periods))
	eventLabels := make([][]text.Label, len(periods))
	widest := 0.0
	for i, p := range periods {
		lbl := common.PlainLabel(p.Text, true, measurer, size, textW, 0, rc)
		periodLabels[i] = lbl
		if lbl.Width > widest {
			widest = lbl.Width
		}
		elbls := make([]text.Label, len(p.Events))
		etw := eventTextW()
		for j, e := range p.Events {
			elbl := common.PlainLabel(e, true, measurer, small, etw, 0, rc)
			elbls[j] = elbl
			if !vertical && elbl.Width > widest {
				widest = elbl.Width
			}
		}
		eventLabels[i] = elbls
	}

	overflow := widest > textW
	if vertical && !overflow {
		for _, elbls := range eventLabels {
			for _, elbl := range elbls {
				if elbl.Width > eventText {
					overflow = true
					break
				}
			}
			if overflow {
				break
			}
		}
	}
	if overflow {
		capW := periodText
		if math.IsInf(room, 1) {
			capW = maxText
		}
		textW = math.Min(math.Max(math.Ceil(widest), periodText), capW)
		etw := eventTextW()
		for i, p := range periods {
			periodLabels[i] = common.FitLabel(p.Text, true, measurer, size, textW, 0, rc)
			for j, e := range p.Events {
				eventLabels[i][j] = common.FitLabel(e, true, measurer, small, etw, 0, rc)
			}
		}
	}

	lineHeight := jsmath.Round(size * 1.5)
	smallLineHeight := jsmath.Round(small * 1.5)
	colW := textW + 2*padX
	eventW := eventTextW() + 2*padX
	chipHeight := func(lbl text.Label) float64 { return math.Max(lbl.Height, lineHeight) + 2*padY }
	eventHeight := func(lbl text.Label) float64 { return math.Max(lbl.Height, smallLineHeight) + 2*padY }

	seriesOf := func(g group, periodIdx int) (int, bool) {
		if g.section >= 0 {
			return g.section, true
		}
		if hasSections {
			return 0, false
		}
		if multicolor {
			return periodIdx, true
		}
		return 0, true
	}
	colorOf := func(g group, periodIdx int) string {
		if s, ok := seriesOf(g, periodIdx); ok {
			return svg.SeriesColor(s)
		}
		return "var(--_m)"
	}
	onColor := func(series int, hasSeries bool) string {
		if hasSeries {
			if ink := svg.SeriesInkFill(rc, series); ink != "" {
				return ink
			}
		}
		return onColorDef
	}

	hasEvents := false
	for _, elbls := range eventLabels {
		if len(elbls) > 0 {
			hasEvents = true
			break
		}
	}
	slots := 0
	for _, g := range groups {
		slots += max(len(g.periods), 1)
	}

	pitch := colW + gap
	drawn := len(periods) > 0
	var bodyW float64
	if vertical {
		bodyW = colW
		if hasEvents {
			bodyW += axisGap + spineGap*2 + eventW
		} else if drawn {
			bodyW += axisGap + tailLen
		}
	} else if slots > 0 {
		bodyW = float64(slots)*pitch - gap
		if drawn {
			bodyW += tailLen + svg.Arrow
		}
	}

	title := common.FitLabel(model.Title, model.Title != "", measurer, size, math.Max(bodyW, 320), text.StyleBold, rc)
	titleH := 0.0
	if title.Height > 0 {
		titleH = title.Height + 16
	}
	width := math.Max(bodyW, title.Width)
	left := pad + (width-bodyW)/2
	top := pad + titleH

	sectionLabel := func(g group, w float64) text.Label {
		return common.FitLabel(model.Sections[g.section], true, measurer, size, w-2*padX, text.StyleBold, rc)
	}
	header := func(g group, lbl text.Label, x, y, w, h float64) string {
		return box(x, y, w, h, ` fill="`+svg.SeriesColor(g.section)+`"`) +
			svg.LabelSVG(lbl, x+w/2, y+h/2, ` font-weight="var(--_hw)"`+onColor(g.section, true), nil)
	}
	periodBox := func(i int, g group, color string, x, y, h float64) string {
		s, ok := seriesOf(g, i)
		return box(x, y, colW, h, ` fill="`+color+`"`) +
			svg.LabelSVG(periodLabels[i], x+colW/2, y+h/2, onColor(s, ok), nil)
	}
	eventBox := func(lbl text.Label, color string, x, y, h float64) string {
		return `<g class="pele-node pele-event">` +
			box(x, y, eventW, h, ` fill="`+color+`" fill-opacity="0.16"`) +
			svg.LabelSVG(lbl, x+eventW/2, y+h/2, ` font-size="`+smallStr+`"`, nil) +
			`</g>`
	}
	dot := func(x, y float64, color string) string {
		return `<circle class="pele-dot" cx="` + svg.Num(x) + `" cy="` + svg.Num(y) + `" r="4" fill="` + color + `" stroke="var(--_bg)" stroke-width="2"/>`
	}
	openGroup := func(g group) string {
		if g.section >= 0 {
			return ` class="pele-cluster pele-section" data-id="` + svg.EscText(jsstr.Trim(model.Sections[g.section])) + `"`
		}
		return ""
	}
	openPeriod := func(i int) string {
		return ` class="pele-node pele-period" data-id="` + svg.EscText(jsstr.Trim(periods[i].Text)) + `"`
	}

	body, axis := svg.NewLayer(rc), svg.NewLayer(rc)
	var height float64

	if vertical {
		axisX := left + colW + axisGap
		spineX := axisX + spineGap
		eventsX := spineX + spineGap
		y := top
		for _, g := range groups {
			if g.section >= 0 {
				body.Begin(openGroup(g))
			}
			if g.section >= 0 {
				lbl := sectionLabel(g, bodyW)
				h := chipHeight(lbl)
				body.Raw(header(g, lbl, left, y, bodyW, h))
				y += h + sectionGap + 4
			}
			for _, i := range g.periods {
				color := colorOf(g, i)
				h := chipHeight(periodLabels[i])
				first := h
				if len(eventLabels[i]) > 0 {
					first = eventHeight(eventLabels[i][0])
				}
				cy := y + math.Max(h, first)/2
				var d, cards strings.Builder
				d.WriteString(`M` + svg.Num(left+colW) + `,` + svg.Num(cy) + `H` + svg.Num(axisX))
				ey := cy - first/2
				last := cy
				for _, elbl := range eventLabels[i] {
					eh := eventHeight(elbl)
					last = ey + eh/2
					d.WriteString(`M` + svg.Num(spineX) + `,` + svg.Num(last) + `H` + svg.Num(eventsX))
					cards.WriteString(eventBox(elbl, color, eventsX, ey, eh))
					ey += eh + eventGap
				}
				if cards.Len() > 0 {
					d.WriteString(`M` + svg.Num(axisX) + `,` + svg.Num(cy) + `H` + svg.Num(spineX) + `V` + svg.Num(last))
				}
				body.Begin(openPeriod(i))
				body.Raw(periodBox(i, g, color, left, cy-h/2, h))
				body.Element("path", ` class="pele-edge" d="`+d.String()+`"`+lineAttrs)
				body.Raw(dot(axisX, cy, color))
				body.Raw(cards.String())
				body.End()
				y = math.Max(cy+h/2, ey-eventGap) + gap
			}
			if len(g.periods) == 0 {
				y += gap - sectionGap - 4
			}
			if g.section >= 0 {
				body.End()
			}
		}
		if len(groups) > 0 {
			y -= gap
		}

		if drawn {
			tip := y + tailLen + svg.Arrow
			axis.Element("path", ` class="pele-axis" d="M`+svg.Num(axisX)+`,`+svg.Num(top)+`V`+svg.Num(tip-svg.Arrow+1)+`" fill="none" stroke="var(--_l)"`)
			axis.Marker("arrow_point", axisX, tip, 0, 1, "var(--_l)", "")
			y = tip
		}
		height = y + pad

	} else {
		headerH := 0.0
		sectionLabels := make([]*text.Label, len(groups))
		for gIdx, g := range groups {
			if g.section < 0 {
				continue
			}
			lbl := sectionLabel(g, float64(max(len(g.periods), 1))*pitch-gap)
			if ch := chipHeight(lbl); ch > headerH {
				headerH = ch
			}
			sectionLabels[gIdx] = &lbl
		}
		chipH := 0.0
		for _, lbl := range periodLabels {
			if ch := chipHeight(lbl); ch > chipH {
				chipH = ch
			}
		}
		periodsY := top
		if hasSections {
			periodsY += headerH + sectionGap
		}
		axisY := periodsY + chipH
		if chipH > 0 {
			axisY += axisGap
		}
		eventsY := axisY + axisGap
		bottom := top + headerH
		if drawn {
			bottom = axisY + tailLen
		}
		slot := 0
		for gIdx, g := range groups {
			span := max(len(g.periods), 1)
			gx := left + float64(slot)*pitch
			if g.section >= 0 {
				body.Begin(openGroup(g))
			}
			if lbl := sectionLabels[gIdx]; lbl != nil {
				body.Raw(header(g, *lbl, gx, top, float64(span)*pitch-gap, headerH))
			}
			for k, i := range g.periods {
				color := colorOf(g, i)
				x := gx + float64(k)*pitch
				cx := x + colW/2
				vEnd := axisY
				if len(eventLabels[i]) > 0 {
					vEnd = eventsY
				}
				var d, cards strings.Builder
				d.WriteString(`M` + svg.Num(cx) + `,` + svg.Num(periodsY+chipH) + `V` + svg.Num(vEnd))
				ey := eventsY
				for _, elbl := range eventLabels[i] {
					eh := eventHeight(elbl)
					if ey > eventsY {
						d.WriteString(`M` + svg.Num(cx) + `,` + svg.Num(ey-eventGap) + `V` + svg.Num(ey))
					}
					cards.WriteString(eventBox(elbl, color, x, ey, eh))
					ey += eh + eventGap
				}
				bottom = math.Max(bottom, ey-eventGap)
				body.Begin(openPeriod(i))
				body.Raw(periodBox(i, g, color, x, periodsY, chipH))
				body.Element("path", ` class="pele-edge" d="`+d.String()+`"`+lineAttrs)
				body.Raw(dot(cx, axisY, color))
				body.Raw(cards.String())
				body.End()
			}
			if g.section >= 0 {
				body.End()
			}
			slot += span
		}

		if drawn {
			tip := left + bodyW
			axis.Element("path", ` class="pele-axis" d="M`+svg.Num(left)+`,`+svg.Num(axisY)+`H`+svg.Num(tip-svg.Arrow+1)+`" fill="none" stroke="var(--_l)"`)
			axis.Marker("arrow_point", tip, axisY, 1, 0, "var(--_l)", "")
		}
		height = bottom + pad

	}

	totalWidth := int(math.Ceil(width + 2*pad))
	totalHeight := int(math.Ceil(math.Max(height, pad*2)))
	content := svg.NewLayer(rc)
	content.Label(title, float64(totalWidth)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	content.Append(axis)
	content.Append(body)
	return content.Document("timeline", totalWidth, totalHeight, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil)
}
