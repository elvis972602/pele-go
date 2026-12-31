package kanban

import (
	"math"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
	"github.com/elvis972602/pele-go/internal/util"
)

const (
	columnGap = 12.0
	columnPad = 8.0
	cardPad   = 10.0
	cardGap   = 8.0
	metaGap   = 4.0
	iconGap   = 6.0
)

var priorityColor = map[string]string{
	"very high": `stroke="` + svg.Critical + `"`,
	"high":      `stroke="` + svg.Critical + `" opacity="0.5"`,
	"low":       `stroke="var(--_m)" opacity="0.5"`,
	"very low":  `stroke="var(--_m)"`,
}

// fitLabel lays out text for a fixed width, breaking overly long words between characters.
func fitLabel(raw string, hasRaw, markdown bool, measurer core.TextMeasurer, size, maxW float64, base int, rc *types.RenderContext) text.Label {
	label := text.LayoutLabel(raw, hasRaw, markdown, measurer, size, maxW, base, rc)
	if label.Width <= maxW {
		return label
	}
	var lines [][]text.Span
	var widths []float64
	widest := 0.0
	var line []text.Span
	width := 0.0
	commit := func() {
		lines = append(lines, line)
		widths = append(widths, width)
		if width > widest {
			widest = width
		}
		line = nil
		width = 0
	}
	for i := range label.Lines {
		if label.Widths[i] <= maxW {
			line = label.Lines[i]
			width = label.Widths[i]
			commit()
			continue
		}
		for _, sp := range label.Lines[i] {
			if sp.HasIcon || sp.Math != nil {
				if width > 0 && width+sp.Width > maxW {
					commit()
				}
				line = append(line, sp)
				width += sp.Width
				continue
			}
			var txt strings.Builder
			from := width
			for _, ch := range sp.Text {
				w := measurer.Width(string(ch), size, sp.Style)
				if width > 0 && width+w > maxW {
					if txt.Len() > 0 {
						line = append(line, text.Span{Text: txt.String(), Style: sp.Style, Width: width - from})
					}
					commit()
					txt.Reset()
					from = 0
				}
				txt.WriteRune(ch)
				width += w
			}
			if txt.Len() > 0 {
				line = append(line, text.Span{Text: txt.String(), Style: sp.Style, Width: width - from})
			}
		}
		commit()
	}
	fitted := label
	fitted.Lines = lines
	fitted.Widths = widths
	fitted.Width = widest
	fitted.Height = float64(len(lines)) * label.LineHeight
	if label.Heights != nil {
		return text.WithHeights(fitted)
	}
	return fitted
}

func textBlock(label text.Label, x, y float64, attrs string, icons core.IconResolver, end bool) string {
	var out strings.Builder
	for i, line := range label.Lines {
		cy := y + text.LineMiddle(label, i)
		if len(line) == 1 && !line[0].HasIcon && line[0].Math == nil && (line[0].Style&(text.StyleSub|text.StyleSup|text.StyleUnderline)) == 0 {
			anchor := ""
			if end {
				anchor = ` text-anchor="end"`
			}
			out.WriteString(`<text` + svg.TextStyle(attrs, line[0].Style) + ` x="` + svg.Num(x) + `" y="` + svg.Num(cy+label.Size*0.35) + `"` + anchor + `>` + svg.Esc(line[0].Text) + `</text>`)
		} else {
			w := label.Widths[i]
			dx := w / 2
			if end {
				dx = -w / 2
			}
			out.WriteString(svg.LabelSVG(text.LabelLine(label, i), x+dx, cy, attrs, icons))
		}
	}
	return out.String()
}

type cardView struct {
	item     *Node
	label    text.Label
	ticket   text.Label
	assigned text.Label
	meta     float64
	height   float64
}

func rawNum(v float64) string {
	return jsstr.FormatNumber(v)
}

func renderKanban(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	line := jsmath.Round(size * 1.5)
	smallLine := jsmath.Round(small * 1.5)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	icons := rc.Icons
	conf := types.ConfigRecord(config, "kanban")
	glyph := small * 1.25

	has := func(name string) bool { return name != "" && rc.IconMarkup(name) != "" }

	// Math can't break across lines, so columns widen to hold the widest expression.
	mathWidth := 0.0
	holds := func(raw string, fontSize, reserved float64) {
		if raw == "" || !strings.Contains(raw, "$$") {
			return
		}
		lbl := text.LayoutLabel(raw, true, true, measurer, fontSize, math.Inf(1), 0, rc)
		for _, spans := range lbl.Lines {
			for _, sp := range spans {
				if sp.Math != nil {
					if w := sp.Math.Width + reserved; w > mathWidth {
						mathWidth = w
					}
				}
			}
		}
	}
	for _, sec := range model.Sections {
		cntW := measurer.Width(strconv.Itoa(len(sec.Items)), small, 0)
		iconReserve := 0.0
		if has(sec.Icon) {
			iconReserve = glyph + iconGap
		}
		holds(sec.Label, size, 2*columnPad+8+cntW+12+iconReserve)
		for _, item := range sec.Items {
			reserved := 2 * (columnPad + cardPad)
			itemIcon := 0.0
			if has(item.Icon) {
				itemIcon = glyph + iconGap
			}
			holds(item.Label, small, reserved+itemIcon)
			holds(item.Ticket, small, reserved)
			holds(item.Assigned, small, reserved)
		}
	}

	baseOwnWidth := 200.0
	if sw, ok := types.ConfigNumber(conf, "sectionWidth"); ok && sw > 0 {
		baseOwnWidth = math.Min(math.Max(sw, 80), 2000)
	}
	ownWidth := math.Max(baseOwnWidth, math.Ceil(mathWidth))

	room := math.Inf(1)
	if rc.Options.MaxWidth > 0 {
		room = rc.Options.MaxWidth - 2*pad
	}
	count := len(model.Sections)
	fits := float64(count)*(ownWidth+columnGap)-columnGap <= room
	perRow := max(count, 1)
	if !fits {
		perRow = max(1, int(math.Floor((room+columnGap)/(ownWidth+columnGap))))
	}
	columnWidth := ownWidth
	if !fits {
		columnWidth = math.Max(
			math.Min(ownWidth, room),
			math.Max(
				math.Min(math.Floor((room+columnGap)/float64(perRow))-columnGap, ownWidth*2),
				math.Ceil(mathWidth),
			),
		)
	}

	baseURL, _ := types.ConfigString(conf, "ticketBaseUrl")
	cardWidth := columnWidth - 2*columnPad
	textWidth := cardWidth - 2*cardPad
	var links []core.LinkInfo

	sections := model.Sections
	titles := make([]text.Label, len(sections))
	countWidths := make([]float64, len(sections))
	cards := make([][]cardView, len(sections))
	headHeight := line
	bodyHeights := make([]float64, len(sections))

	for sIdx, sec := range sections {
		cntW := measurer.Width(strconv.Itoa(len(sec.Items)), small, 0)
		reserved := cntW + 12
		if has(sec.Icon) {
			reserved += glyph + iconGap
		}
		tLbl := fitLabel(sec.Label, true, true, measurer, size, cardWidth-8-reserved, text.StyleBold, rc)
		if tLbl.Height > headHeight {
			headHeight = tLbl.Height
		}
		countWidths[sIdx] = cntW
		titles[sIdx] = tLbl

		list := make([]cardView, 0, len(sec.Items))
		height := 0.0
		for _, item := range sec.Items {
			avail := textWidth
			if has(item.Icon) {
				avail -= glyph + iconGap
			}
			lbl := fitLabel(item.Label, true, true, measurer, small, avail, 0, rc)
			ticket := fitLabel(item.Ticket, item.Ticket != "", false, measurer, small, textWidth, 0, rc)
			assigned := fitLabel(item.Assigned, item.Assigned != "", false, measurer, small, textWidth, 0, rc)
			var meta float64
			if ticket.Width+assigned.Width+8 > textWidth {
				meta = ticket.Height + assigned.Height
			} else {
				meta = math.Max(ticket.Height, assigned.Height)
			}
			cardH := 2*cardPad + math.Max(lbl.Height, smallLine)
			if meta > 0 {
				cardH += metaGap + meta
			}
			list = append(list, cardView{
				item:     item,
				label:    lbl,
				ticket:   ticket,
				assigned: assigned,
				meta:     meta,
				height:   cardH,
			})
			height += cardH + cardGap
		}
		cards[sIdx] = list
		bodyHeights[sIdx] = height
	}
	headHeight += 2 * columnPad

	var rowHeights, rowTops []float64
	yPos := 0.0
	for first := 0; first < len(sections); first += perRow {
		tallest := cardGap
		end := min(first+perRow, len(sections))
		for idx := first; idx < end; idx++ {
			if bodyHeights[idx] > tallest {
				tallest = bodyHeights[idx]
			}
		}
		rowTops = append(rowTops, yPos)
		rowHeights = append(rowHeights, headHeight+tallest)
		yPos += headHeight + tallest + columnGap
	}
	boardHeight := 0.0
	if len(rowHeights) > 0 {
		boardHeight = rowTops[len(rowTops)-1] + rowHeights[len(rowHeights)-1]
	}

	title := svg.TitleLabel(model.Title, model.Title != "", measurer, size, common.TitleRoom(rc), rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 16
	}
	boardWidth := math.Max(float64(min(len(sections), perRow))*(columnWidth+columnGap)-columnGap, 0)
	width := math.Max(boardWidth, title.Width)
	left := pad + (width-boardWidth)/2
	edge := columnWidth - columnPad - 4

	colWStr := rawNum(columnWidth)
	cardWStr := rawNum(cardWidth)
	edgeStr := rawNum(edge)
	smallStr := rawNum(small)
	colPadStr := rawNum(columnPad)

	out := svg.NewLayer(rc)
	for index, sec := range sections {
		row := index / perRow
		var body strings.Builder
		body.WriteString(`<rect width="` + colWStr + `" height="` + svg.Num(rowHeights[row]) + `" fill="var(--_s)"` + svg.Rounded + `/>` +
			textBlock(titles[index], columnPad+4, columnPad, ` class="pele-cluster-label" font-weight="var(--_hw)"`, icons, false) +
			`<text class="pele-count" x="` + edgeStr + `" y="` + svg.Num(columnPad+line/2+small*0.35) +
			`" text-anchor="end" font-size="` + smallStr + `" fill="var(--_m)">` + strconv.Itoa(len(sec.Items)) + `</text>`)
		if has(sec.Icon) {
			body.WriteString(common.IconSVG(sec.Icon, edge-countWidths[index]-iconGap-glyph, columnPad+(line-glyph)/2, glyph, icons))
		}

		y := headHeight
		for _, card := range cards[index] {
			item := card.item
			priority := strings.ToLower(jsstr.Trim(item.Priority))
			color, hasPriority := priorityColor[priority]
			var inner strings.Builder
			inner.WriteString(`<rect width="` + cardWStr + `" height="` + svg.Num(card.height) + `" fill="var(--_bg)" stroke="var(--_b)"` + svg.Rounded + `/>`)
			if hasPriority {
				inner.WriteString(`<path class="pele-priority" d="M2.5,5V` + svg.Num(card.height-5) + `" fill="none" ` + color + ` stroke-width="3" stroke-linecap="round"/>`)
			}
			inner.WriteString(textBlock(card.label, cardPad, cardPad, ` class="pele-label"`, icons, false))
			if has(item.Icon) {
				inner.WriteString(common.IconSVG(item.Icon, cardWidth-cardPad-glyph, cardPad+(smallLine-glyph)/2, glyph, icons))
			}
			bottom := card.height - cardPad
			if item.Ticket != "" {
				top := bottom - card.meta
				var href string
				var ok bool
				if baseURL != "" {
					replaced := strings.Replace(baseURL, "#TICKET#", item.Ticket, 1)
					href, ok = util.LinkURL(util.SafeURL(replaced), &rc.Options)
				}
				if !ok {
					inner.WriteString(textBlock(card.ticket, cardPad, top, ` class="pele-ticket" fill="var(--_m)"`, icons, false))
				} else {
					inner.WriteString(`<a href="` + svg.Esc(href) + `" target="_blank"` + util.RelAttr(&rc.Options) + `>` +
						textBlock(card.ticket, cardPad, top, ` class="pele-ticket" fill="var(--_c)"`, icons, false) +
						`</a>`)
					links = append(links, core.LinkInfo{ID: item.ID, Href: href, Internal: false})
				}
			}
			if item.Assigned != "" {
				inner.WriteString(textBlock(card.assigned, cardWidth-cardPad, bottom-card.assigned.Height, ` class="pele-assigned" fill="var(--_m)"`, icons, true))
			}
			prioClass := ""
			if hasPriority {
				prioClass = " pele-priority-" + strings.Replace(priority, " ", "-", 1)
			}
			body.WriteString(`<g class="pele-node pele-card` + prioClass + svg.ClassNames(item.CSSClasses) +
				`" data-id="` + svg.EscText(item.ID) + `" transform="translate(` + colPadStr + `,` + svg.Num(y) + `)" font-size="` + smallStr + `">` +
				inner.String() + `</g>`)
			y += card.height + cardGap
		}

		out.Begin(` class="pele-cluster pele-column` + svg.ClassNames(sec.CSSClasses) + `" data-id="` + svg.EscText(sec.ID) + `" transform="translate(` + svg.Num(left+float64(index%perRow)*(columnWidth+columnGap)) + `,` + svg.Num(pad+titleHeight+rowTops[row]) + `)"`)
		out.Raw(body.String())
		out.End()
	}

	totalWidth := int(math.Ceil(width + 2*pad))
	totalHeight := int(math.Ceil(boardHeight + titleHeight + 2*pad))
	content := svg.NewLayer(rc)
	content.Label(title, float64(totalWidth)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)
	content.Append(out)

	return content.Document("kanban", totalWidth, totalHeight, size, rc, svg.Accessible{}, links), nil
}
