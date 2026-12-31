package eventmodeling

import (
	"math"
	"sort"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

var kindSeries = map[string]int{
	"command":   0,
	"event":     1,
	"readmodel": 2,
	"processor": 6,
}

const (
	boxPadX     = 12.0
	boxPadY     = 10.0
	boxMinWidth = 96.0
	boxGap      = 16.0
	staggerDist = 80.0
	lanePad     = 12.0
	laneGap     = 8.0
	dataColumns = 48
	noteColumns = 80
	cardGap     = 8.0
	railGap     = 8.0
	cardMin     = 120.0
	arrowRoom   = 20.0
)

type placedBox struct {
	box  *EmBox
	name text.Label
	data []string
	x    float64
	y    float64
	w    float64
	h    float64
}

type laneBand struct {
	lane  *EmLane
	label text.Label
	right float64
	y     float64
	h     float64
}

func hardWrap(s string, columns int) []string {
	var out []string
	for _, line := range strings.Split(entity.DecodeEntities(s), "\n") {
		if len(line) <= columns {
			out = append(out, line)
			continue
		}
		chars := []rune(line)
		if len(chars) <= columns {
			out = append(out, line)
			continue
		}
		for i := 0; i < len(chars); i += columns {
			end := i + columns
			if end > len(chars) {
				end = len(chars)
			}
			out = append(out, string(chars[i:end]))
		}
	}
	return out
}

func renderLines(rows []string, x, y, step float64, attrs string) string {
	var body strings.Builder
	for i, row := range rows {
		if row != "" {
			body.WriteString(`<tspan x="` + svg.Num(x) + `" y="` + svg.Num(y+float64(i)*step) + `">` + svg.Esc(row) + `</tspan>`)
		}
	}
	if body.Len() == 0 {
		return ""
	}
	return `<text` + attrs + ` xml:space="preserve">` + body.String() + `</text>`
}

func renderEventModel(model *Model, _ core.Config, rc *types.RenderContext) (core.Rendered, error) {
	return common.TurnToFit(rc, func(down bool) core.Rendered {
		if down {
			return verticalEventModel(model, rc)
		}
		return horizontalEventModel(model, rc)
	}), nil
}

func horizontalEventModel(model *Model, rc *types.RenderContext) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	nameSize := jsmath.Round(size * 0.875)
	small := jsmath.Round(size * 0.8125)
	mono := jsmath.Round(size * 0.75)
	monoStep := jsmath.Round(mono * 1.4)
	smallStep := jsmath.Round(small * 1.5)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	widest := func(rows []string, fontSize float64, style int) float64 {
		w := 0.0
		for _, row := range rows {
			if rw := measurer.Width(row, fontSize, style); rw > w {
				w = rw
			}
		}
		return w
	}

	bands := make(map[*EmLane]*laneBand, len(model.Lanes))
	bandOrder := make([]*laneBand, 0, len(model.Lanes))
	labelColumn := 0.0
	for _, lane := range model.Lanes {
		lbl := text.LayoutLabel(lane.Label, true, false, measurer, small, 4000, text.StyleBold, rc)
		if lbl.Width > labelColumn {
			labelColumn = lbl.Width
		}
		b := &laneBand{lane: lane, label: lbl, right: math.Inf(-1)}
		bands[lane] = b
		bandOrder = append(bandOrder, b)
	}
	labelColumn += 2 * lanePad

	placed := make([]*placedBox, 0, len(model.Boxes))
	byBox := make(map[*EmBox]*placedBox, len(model.Boxes))
	var prev *placedBox
	for _, box := range model.Boxes {
		band := bands[box.Lane]
		name := text.LayoutLabel(box.Name, true, false, measurer, nameSize, 4000, text.StyleBold, rc)
		var data []string
		if box.HasData && box.Data != "" {
			data = hardWrap(box.Data, dataColumns)
		}
		w := math.Max(boxMinWidth, math.Max(name.Width, widest(data, mono, text.StyleMono))+2*boxPadX)
		dataH := 0.0
		if len(data) > 0 {
			dataH = 6 + float64(len(data))*monoStep
		}
		h := 2*boxPadY + name.Height + dataH
		x := 0.0
		if prev != nil {
			stagger := prev.x + math.Max(prev.w/2, prev.w-staggerDist)
			if prev.box.Lane == box.Lane {
				x = band.right + boxGap
			} else {
				x = math.Max(stagger, band.right+boxGap)
			}
		}
		item := &placedBox{box: box, name: name, data: data, x: x, w: w, h: h}
		band.right = x + w
		if h > band.h {
			band.h = h
		}
		placed = append(placed, item)
		byBox[box] = item
		prev = item
	}

	contentRight := 0.0
	for _, item := range placed {
		if item.x+item.w > contentRight {
			contentRight = item.x + item.w
		}
	}
	laneWidth := labelColumn + contentRight + lanePad

	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, 4000, text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 12
	}
	left := pad
	top := pad + titleHeight

	y := top
	lanes := svg.NewLayer(rc)
	for _, band := range bandOrder {
		band.y = y
		band.h += 2 * lanePad
		lanes.Begin(` class="pele-cluster pele-em-lane" data-id="` + svg.EscText(band.lane.Label) + `"`)
		lanes.Rect(left, y, laneWidth, band.h, 0, ` fill="var(--_s)"`+svg.Rounded)
		lanes.Label(band.label, left+lanePad+band.label.Width/2, y+band.h/2, ` class="pele-cluster-label" font-size="`+svg.Num(small)+`" font-weight="var(--_hw)" fill="var(--_m)"`, rc.Icons)
		lanes.End()
		y += band.h + laneGap
	}
	bottom := top
	if len(bandOrder) > 0 {
		bottom = y - laneGap
	}

	nodes := svg.NewLayer(rc)
	for _, item := range placed {
		band := bands[item.box.Lane]
		item.x += left + labelColumn
		item.y = band.y + (band.h-item.h)/2
		frame := `x="` + svg.Num(item.x) + `" y="` + svg.Num(item.y) + `" width="` + svg.Num(item.w) + `" height="` + svg.Num(item.h) + `"`
		series, hasSeries := kindSeries[item.box.Kind]
		shape := `<rect ` + frame + ` fill="var(--_bg)" stroke="var(--_b)"` + svg.Rounded + `/>`
		if hasSeries {
			sc := svg.SeriesColor(series)
			shape = `<rect ` + frame + ` fill="var(--_bg)"` + svg.Rounded + `/><rect ` + frame + ` fill="` + sc + `" fill-opacity="0.22" stroke="` + sc + `"` + svg.Rounded + `/>`
		}
		nameY := item.y + boxPadY + item.name.Height/2
		txt := svg.LabelSVG(item.name, item.x+item.w/2, nameY, ` class="pele-label" font-size="`+svg.Num(nameSize)+`" font-weight="var(--_hw)"`, rc.Icons) +
			renderLines(item.data, item.x+boxPadX, item.y+boxPadY+item.name.Height+6+monoStep/2+mono*0.35, monoStep, ` class="pele-em-data" font-family="`+svg.FontMono+`" font-size="`+svg.Num(mono)+`"`)
		resetCls := ""
		if item.box.Reset {
			resetCls = " pele-em-reset"
		}
		nodes.Begin(` class="pele-node pele-em-` + item.box.Kind + resetCls + `" data-id="` + svg.EscText(item.box.ID) + `"`)
		nodes.Raw(shape)
		nodes.Raw(txt)
		nodes.End()
	}

	edges := svg.NewLayer(rc)
	trim := svg.MarkerTrim("arrow_point")
	for _, rel := range model.Relations {
		s := byBox[rel.Source]
		t := byBox[rel.Target]
		if s == nil || t == nil || s == t {
			continue
		}
		var d, head string
		if s.box.Lane == t.box.Lane {
			forward := t.x >= s.x
			sx := s.x
			tx := t.x + t.w
			if forward {
				sx = s.x + s.w
				tx = t.x
			}
			sy := s.y + s.h/2
			ty := t.y + t.h/2
			dir := 1.0
			if tx < sx {
				dir = -1
			}
			d = "M" + svg.Num(sx) + "," + svg.Num(sy) + "L" + svg.Num(tx-dir*trim) + "," + svg.Num(ty)
			head = svg.Marker("arrow_point", tx, ty, dir, 0, "var(--_l)", "")
		} else {
			down := t.y > s.y
			from := math.Max(s.x, t.x)
			to := math.Min(s.x+s.w, t.x+t.w)
			inset := func(w float64) float64 { return math.Min(24, w/4) }
			var sx, tx float64
			if to-from >= 16 {
				sx = (from + to) / 2
				tx = sx
			} else if t.x > s.x {
				sx = s.x + s.w - inset(s.w)
				tx = t.x + inset(t.w)
			} else {
				sx = s.x + inset(s.w)
				tx = t.x + t.w - inset(t.w)
			}
			sy := s.y
			ty := t.y + t.h
			dir := -1.0
			if down {
				sy = s.y + s.h
				ty = t.y
				dir = 1
			}
			end := ty - dir*trim
			mid := (sy + end) / 2
			if sx == tx {
				d = "M" + svg.Num(sx) + "," + svg.Num(sy) + "V" + svg.Num(end)
			} else {
				d = "M" + svg.Num(sx) + "," + svg.Num(sy) + "C" + svg.Num(sx) + "," + svg.Num(mid) + " " + svg.Num(tx) + "," + svg.Num(mid) + " " + svg.Num(tx) + "," + svg.Num(end)
			}
			head = svg.Marker("arrow_point", tx, ty, 0, dir, "var(--_l)", "")
		}
		edges.Begin(` class="pele-edge" data-id="` + svg.EscText(rel.Source.ID) + `-` + svg.EscText(rel.Target.ID) + `"`)
		edges.Path(d, ` fill="none" stroke="var(--_l)"`)
		edges.Raw(head)
		edges.End()
	}

	names := make(map[string]string, len(model.Boxes))
	for _, box := range model.Boxes {
		names[box.ID] = box.Name
	}
	cards := svg.NewLayer(rc)
	cardsRight := 0.0
	addCard := func(kind, heading, frame string, rows []string) {
		headText := heading + " · " + frame
		if nm, ok := names[frame]; ok {
			headText += " " + nm
		}
		head := text.LayoutLabel(headText, true, false, measurer, small, 4000, text.StyleBold, rc)
		w := math.Max(head.Width, widest(rows, small, 0)) + 2*boxPadX
		h := 2*boxPadY + head.Height + float64(len(rows))*smallStep
		cy := bottom
		if !(cards.Len() == 0 && len(bandOrder) == 0) {
			cy += cardGap
		}
		cards.Begin(` class="pele-em-` + kind + `" data-id="` + svg.EscText(frame) + `"`)
		cards.Rect(left, cy, w, h, 0, ` fill="var(--_bg)" stroke="var(--_b)"`+svg.Rounded)
		cards.Label(head, left+boxPadX+head.Width/2, cy+boxPadY+head.Height/2, ` font-size="`+svg.Num(small)+`" font-weight="var(--_hw)"`, rc.Icons)
		cards.Raw(renderLines(rows, left+boxPadX, cy+boxPadY+head.Height+smallStep/2+small*0.35, smallStep, ` font-size="`+svg.Num(small)+`"`))
		cards.End()
		bottom = cy + h
		if w > cardsRight {
			cardsRight = w
		}
	}
	for _, note := range model.Notes {
		addCard("note", "Note", note.Frame, hardWrap(note.Text, noteColumns))
	}
	for _, spec := range model.Specifications {
		rows := []string{"Given  " + strings.Join(spec.Given, ", ")}
		if len(spec.When) > 0 {
			rows = append(rows, "When  "+strings.Join(spec.When, ", "))
		}
		rows = append(rows, "Then  "+strings.Join(spec.Then, ", "))
		var wrapped []string
		for _, r := range rows {
			wrapped = append(wrapped, hardWrap(r, noteColumns)...)
		}
		addCard("specification", "Given / When / Then", spec.Frame, wrapped)
	}

	wBase := cardsRight
	if len(bandOrder) > 0 && laneWidth > wBase {
		wBase = laneWidth
	}
	width := math.Max(wBase, title.Width)
	totalWidth := int(math.Ceil(width + 2*pad))
	totalHeight := int(math.Ceil(bottom + pad))
	content := svg.NewLayer(rc)
	content.Label(title, float64(totalWidth)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, rc.Icons)
	content.Append(lanes)
	content.Append(edges)
	content.Append(nodes)
	content.Append(cards)
	return content.Document("eventmodeling", totalWidth, totalHeight, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil)
}

func verticalEventModel(model *Model, rc *types.RenderContext) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	mono := jsmath.Round(size * 0.75)
	pad := rc.Options.EffectivePadding()
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	maxW := 320.0
	if rc.Options.MaxWidth > 0 {
		maxW = rc.Options.MaxWidth
	}
	room := math.Max(160, maxW-2*pad)

	order := make(map[*EmBox]int, len(model.Boxes))
	for i, box := range model.Boxes {
		order[box] = i
	}
	type span struct{ from, to int }
	runs := make(map[*EmBox]*span)
	var runOrder []*EmBox
	passed := make(map[*EmBox]bool)
	for _, rel := range model.Relations {
		s, okS := order[rel.Source]
		t, okT := order[rel.Target]
		if !okS || !okT || s == t {
			continue
		}
		lo, hi := s, t
		if lo > hi {
			lo, hi = hi, lo
		}
		if hi-lo < 2 {
			passed[model.Boxes[hi]] = true
			continue
		}
		if r, ok := runs[rel.Target]; ok {
			if lo < r.from {
				r.from = lo
			}
			if hi > r.to {
				r.to = hi
			}
		} else {
			runs[rel.Target] = &span{from: lo, to: hi}
			runOrder = append(runOrder, rel.Target)
		}
	}
	sort.SliceStable(runOrder, func(i, j int) bool {
		return runs[runOrder[i]].from < runs[runOrder[j]].from
	})
	railOf := make(map[*EmBox]int, len(runOrder))
	var railEnds []int
	for _, target := range runOrder {
		sp := runs[target]
		rail := -1
		for idx, end := range railEnds {
			if end < sp.from {
				rail = idx
				break
			}
		}
		if rail < 0 {
			rail = len(railEnds)
			railEnds = append(railEnds, sp.to)
		} else {
			railEnds[rail] = sp.to
		}
		railOf[target] = rail
	}
	extraRails := len(railEnds) - 1
	if extraRails < 0 {
		extraRails = 0
	}
	gutter := 24 + railGap*float64(extraRails)
	cardWidth := math.Max(cardMin, room-gutter)
	textRoom := cardWidth - 2*boxPadX
	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, room, text.StyleBold, rc)
	y := pad
	if title.Height > 0 {
		y += title.Height + 12
	}
	bottom := pad + title.Height
	width := math.Max(title.Width, cardWidth+gutter)

	nodes, edges, cards := svg.NewLayer(rc), svg.NewLayer(rc), svg.NewLayer(rc)
	type vPlaced struct {
		y, h, w, lane float64
		index         int
	}
	placed := make(map[*EmBox]vPlaced, len(model.Boxes))
	labelLines := func(lbl text.Label) []string {
		out := make([]string, len(lbl.Lines))
		for i, line := range lbl.Lines {
			var b strings.Builder
			for _, sp := range line {
				b.WriteString(sp.Text)
			}
			out[i] = b.String()
		}
		return out
	}

	for index, box := range model.Boxes {
		laneRoom := textRoom
		if passed[box] {
			laneRoom = textRoom - arrowRoom
		}
		laneLbl := common.BreakLabel(text.LayoutLabel(box.Lane.Label, true, false, measurer, small, laneRoom, text.StyleBold, rc), measurer, laneRoom)
		name := text.LayoutLabel(box.Name, true, false, measurer, small, textRoom-36, text.StyleBold, rc)
		var dataLbl text.Label
		hasData := box.HasData && box.Data != ""
		if hasData {
			dataLbl = common.LiteralLabel(entity.DecodeEntities(box.Data), measurer, mono, textRoom, text.StyleMono)
		}
		w := math.Max(cardWidth, math.Max(laneLbl.Width+2*boxPadX, name.Width+2*boxPadX+36))
		if hasData && dataLbl.Width+2*boxPadX > w {
			w = dataLbl.Width + 2*boxPadX
		}
		headH := laneLbl.Height + 12
		dataH := 0.0
		if hasData {
			dataH = dataLbl.Height + 6
		}
		h := 2*boxPadY + name.Height + dataH
		cy := y + headH
		frame := `x="` + svg.Num(pad) + `" y="` + svg.Num(cy) + `" width="` + svg.Num(w) + `" height="` + svg.Num(h) + `"`
		series, hasSeries := kindSeries[box.Kind]
		overlay := ""
		if hasSeries {
			sc := svg.SeriesColor(series)
			overlay = `<rect ` + frame + ` fill="` + sc + `" fill-opacity="0.22" stroke="` + sc + `"` + svg.Rounded + `/>`
		}
		resetCls := ""
		if box.Reset {
			resetCls = " pele-em-reset"
		}
		dataSVG := ""
		if hasData {
			dataSVG = renderLines(labelLines(dataLbl), pad+boxPadX, cy+boxPadY+name.Height+6+dataLbl.LineHeight/2+mono*0.35, dataLbl.LineHeight, ` class="pele-em-data" font-family="`+svg.FontMono+`" font-size="`+svg.Num(mono)+`"`)
		}
		nodes.Begin(` class="pele-cluster pele-em-lane" data-id="` + svg.EscText(box.Lane.Label) + `"`)
		nodes.Raw(common.LeftLabelSVG(laneLbl, pad+boxPadX, y, ` class="pele-cluster-label" font-size="`+svg.Num(small)+`" font-weight="var(--_hw)" fill="var(--_m)"`, rc.Icons))
		nodes.Begin(` class="pele-node pele-em-` + box.Kind + resetCls + `" data-id="` + svg.EscText(box.ID) + `"`)
		nodes.Element("rect", ` `+frame+` fill="var(--_bg)" stroke="var(--_b)"`+svg.Rounded)
		nodes.Raw(overlay)
		nodes.Label(name, pad+boxPadX+name.Width/2, cy+boxPadY+name.Height/2, ` class="pele-label" font-size="`+svg.Num(small)+`" font-weight="var(--_hw)"`, rc.Icons)
		nodes.Text(` class="pele-em-frame" x="`+svg.Num(pad+w-boxPadX)+`" y="`+svg.Num(cy+boxPadY+small)+`" text-anchor="end" font-size="`+svg.Num(mono)+`" fill="var(--_m)"`, svg.Esc(box.ID))
		nodes.Raw(dataSVG)
		nodes.End()
		nodes.End()
		placed[box] = vPlaced{y: cy, h: h, w: w, index: index, lane: laneLbl.Width}
		if w+gutter > width {
			width = w + gutter
		}
		bottom = cy + h
		y = bottom + 28
	}

	trim := svg.MarkerTrim("arrow_point")
	for _, rel := range model.Relations {
		s, okS := placed[rel.Source]
		t, okT := placed[rel.Target]
		if !okS || !okT || s.index == t.index {
			continue
		}
		down := t.y > s.y
		dir := -1.0
		sy := s.y
		ty := t.y + t.h
		if down {
			dir = 1
			sy = s.y + s.h
			ty = t.y
		}
		var d, head string
		if s.index-t.index == 1 || t.index-s.index == 1 {
			lowerLane := s.lane
			if down {
				lowerLane = t.lane
			}
			cx := pad + math.Max(math.Min(s.w, t.w)/2, boxPadX+lowerLane+16)
			d = "M" + svg.Num(cx) + "," + svg.Num(sy) + "V" + svg.Num(ty-dir*trim)
			head = svg.Marker("arrow_point", cx, ty, 0, dir, "var(--_l)", "")
		} else {
			rail := pad + width - gutter + 12 + railGap*float64(railOf[rel.Target])
			from := s.y + s.h/2 - 5
			to := t.y + t.h/2 + 5
			d = "M" + svg.Num(pad+s.w) + "," + svg.Num(from) + "H" + svg.Num(rail) + "V" + svg.Num(to) + "H" + svg.Num(pad+t.w+trim)
			head = svg.Marker("arrow_point", pad+t.w, to, -1, 0, "var(--_l)", "")
		}
		edges.Begin(` class="pele-edge" data-id="` + svg.EscText(rel.Source.ID) + `-` + svg.EscText(rel.Target.ID) + `"`)
		edges.Path(d, ` fill="none" stroke="var(--_l)"`)
		edges.Raw(head)
		edges.End()
	}

	names := make(map[string]string, len(model.Boxes))
	for _, box := range model.Boxes {
		names[box.ID] = box.Name
	}
	addCard := func(kind, heading, frame, raw string) {
		headText := heading + " · " + frame
		if nm, ok := names[frame]; ok {
			headText += " " + nm
		}
		head := text.LayoutLabel(headText, true, false, measurer, small, textRoom, text.StyleBold, rc)
		body := common.LiteralLabel(entity.DecodeEntities(raw), measurer, small, textRoom, 0)
		w := math.Max(cardWidth, math.Max(head.Width+2*boxPadX, body.Width+2*boxPadX))
		h := 2*boxPadY + head.Height + body.Height
		cards.Begin(` class="pele-em-` + kind + `" data-id="` + svg.EscText(frame) + `"`)
		cards.Rect(pad, y, w, h, 0, ` fill="var(--_bg)" stroke="var(--_b)"`+svg.Rounded)
		cards.Label(head, pad+boxPadX+head.Width/2, y+boxPadY+head.Height/2, ` font-size="`+svg.Num(small)+`" font-weight="var(--_hw)"`, rc.Icons)
		cards.Raw(renderLines(labelLines(body), pad+boxPadX, y+boxPadY+head.Height+body.LineHeight/2+small*0.35, body.LineHeight, ` font-size="`+svg.Num(small)+`"`))
		cards.End()
		bottom = y + h
		y = bottom + cardGap
		if w > width {
			width = w
		}
	}
	for _, note := range model.Notes {
		addCard("note", "Note", note.Frame, note.Text)
	}
	for _, spec := range model.Specifications {
		rows := []string{"Given  " + strings.Join(spec.Given, ", ")}
		if len(spec.When) > 0 {
			rows = append(rows, "When  "+strings.Join(spec.When, ", "))
		}
		rows = append(rows, "Then  "+strings.Join(spec.Then, ", "))
		addCard("specification", "Given / When / Then", spec.Frame, strings.Join(rows, "\n"))
	}

	totalWidth := int(math.Ceil(width + 2*pad))
	totalHeight := int(math.Ceil(bottom + pad))
	content := svg.NewLayer(rc)
	content.Label(title, float64(totalWidth)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, rc.Icons)
	content.Append(edges)
	content.Append(nodes)
	content.Append(cards)
	return content.Document("eventmodeling", totalWidth, totalHeight, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil)
}
