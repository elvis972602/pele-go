package journey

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
)

const (
	padX      = 10.0
	padY      = 8.0
	minText   = 124.0
	maxText   = 200.0
	gap       = 12.0
	bandPad   = 6.0
	gutter    = 24.0
	levelH    = 26.0
	faceR     = 11.0
	dotR      = 5.0
	dotStep   = 13.0
	legendGap = 20.0
)

const eyesSVG = `<circle cx="-3.6" cy="-2.8" r="1.3"/><circle cx="3.6" cy="-2.8" r="1.3"/>`

func mouthPath(mood string) string {
	switch mood {
	case "happy":
		return "M-5,2A6,6 0 0 0 5,2"
	case "sad":
		return "M-5,6.5A6,6 0 0 1 5,6.5"
	default:
		return "M-4.5,4.5H4.5"
	}
}

func faceSVG(x, y float64, mood string) string {
	return `<g class="pele-face pele-face-` + mood + `" transform="translate(` + svg.Num(x) + `,` + svg.Num(y) + `)">` +
		`<circle r="` + svg.Num(faceR) + `" fill="var(--_bg)" stroke="var(--_l)"/>` +
		`<g fill="var(--_l)">` + eyesSVG + `</g>` +
		`<path d="` + mouthPath(mood) + `" fill="none" stroke="var(--_l)" stroke-linecap="round"/>` +
		`</g>`
}

func moodFor(score float64) string {
	if score > 3 {
		return "happy"
	}
	if score < 3 {
		return "sad"
	}
	return "neutral"
}

func renderJourney(model *Model, _ core.Config, rc *types.RenderContext) (core.Rendered, error) {
	return common.TurnToFit(rc, func(down bool) core.Rendered {
		return drawJourney(model, rc, down)
	}), nil
}

func drawJourney(model *Model, rc *types.RenderContext, down bool) core.Rendered {
	if down {
		return verticalJourney(model, rc)
	}
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	tiny := jsmath.Round(size * 0.75)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	tasks := model.Tasks
	n := len(tasks)

	var names []string
	for _, name := range journeyActors(tasks) {
		if name != "" {
			names = append(names, name)
		}
	}
	actor := make(map[string]int, len(names))
	for i, name := range names {
		actor[name] = i
	}

	textW := minText
	labels := make([]text.Label, n)
	widest := 0.0
	for i, task := range tasks {
		lbl := common.PlainLabel(task.Task, true, measurer, small, textW, 0, rc)
		labels[i] = lbl
		if lbl.Width > widest {
			widest = lbl.Width
		}
	}
	if widest > textW {
		textW = math.Min(math.Ceil(widest), maxText)
		for i, task := range tasks {
			labels[i] = common.FitLabel(task.Task, true, measurer, small, textW, 0, rc)
		}
	}

	cardW := textW + 2*padX
	pitch := cardW + gap
	plotW := 0.0
	if n > 0 {
		plotW = float64(n)*pitch - gap
	}

	lineH := jsmath.Round(small * 1.5)
	limit := math.Max(plotW, 240)
	type legendItem struct {
		name  string
		label text.Label
		x     float64
		y     float64
		h     float64
	}
	var legend []legendItem
	legendW := 0.0
	legendH := 0.0
	lx := 0.0
	for _, name := range names {
		lbl := common.FitLabel(name, true, measurer, small, limit-2*dotR-6, 0, rc)
		w := 2*dotR + 6 + lbl.Width
		if lx > 0 && lx+w > limit {
			lx = 0
			legendH += 4
		}
		y := legendH
		if lx > 0 {
			y = legend[len(legend)-1].y
		}
		h := math.Max(lbl.Height, lineH)
		legend = append(legend, legendItem{name: name, label: lbl, x: lx, y: y, h: h})
		lx += w
		if lx > legendW {
			legendW = lx
		}
		if y+h > legendH {
			legendH = y + h
		}
		lx += legendGap
	}

	bodyW := 0.0
	if n > 0 {
		bodyW = gutter + plotW
	}
	title := common.FitLabel(model.Title, model.Title != "", measurer, size, math.Max(bodyW, 320), text.StyleBold, rc)
	titleH := 0.0
	if title.Height > 0 {
		titleH = title.Height + 16
	}
	width := math.Max(bodyW, title.Width)
	if n > 0 {
		width = math.Max(width, gutter+legendW)
	}
	left := pad + (width-bodyW)/2 + gutter
	top := pad + titleH

	type sectionRun struct {
		start int
		count int
		label text.Label
		has   bool
	}
	var runs []sectionRun
	bandH := 0.0
	for i := 0; i < n; {
		end := i + 1
		for end < n && tasks[end].Section == tasks[i].Section {
			end++
		}
		var lbl text.Label
		has := false
		if tasks[i].Section != "" {
			lbl = common.FitLabel(tasks[i].Section, true, measurer, small, float64(end-i)*pitch-gap-2*padX, text.StyleBold, rc)
			has = true
			bh := math.Max(lbl.Height, lineH) + 2*bandPad
			if bh > bandH {
				bandH = bh
			}
		}
		runs = append(runs, sectionRun{start: i, count: end - i, label: lbl, has: has})
		i = end
	}

	textH := lineH
	for _, lbl := range labels {
		if lbl.Height > textH {
			textH = lbl.Height
		}
	}
	dotsH := 0.0
	if len(names) > 0 {
		dotsH = 2*dotR + 6
	}
	cardH := textH + dotsH + 2*padY
	cardsY := top
	if bandH > 0 {
		cardsY += bandH + bandPad
	}
	chartTop := cardsY + cardH + faceR + 16
	chartBottom := chartTop + 4*levelH
	right := left + plotW

	body := svg.NewLayer(rc)
	bottom := top
	if n > 0 {
		var grid, scale strings.Builder
		for score := 5; score >= 1; score-- {
			y := chartTop + float64(5-score)*levelH
			grid.WriteString("M" + svg.Num(left-6) + "," + svg.Num(y) + "H" + svg.Num(right))
			scale.WriteString(`<text x="` + svg.Num(left-12) + `" y="` + svg.Num(y+tiny*0.35) + `">` + strconv.Itoa(score) + `</text>`)
		}
		body.Element("path", ` class="pele-grid" d="`+grid.String()+`" fill="none" stroke="var(--_a)"`)
		body.Begin(` class="pele-scale" font-size="` + svg.Num(tiny) + `" text-anchor="end" fill="var(--_m)"`)
		body.Raw(scale.String())
		body.End()

		var line, stems, faces strings.Builder
		cards := make([]string, n)
		for i, task := range tasks {
			x := left + float64(i)*pitch
			cx := x + cardW/2
			score := task.Score
			level := 3.0
			if !math.IsNaN(score) {
				level = math.Min(5, math.Max(1, score))
			}
			y := chartTop + (5-level)*levelH
			if i == 0 {
				line.WriteString("M" + svg.Num(cx) + "," + svg.Num(y))
			} else {
				line.WriteString("L" + svg.Num(cx) + "," + svg.Num(y))
			}
			stems.WriteString("M" + svg.Num(cx) + "," + svg.Num(cardsY+cardH) + "V" + svg.Num(y-faceR))
			faces.WriteString(faceSVG(cx, y, moodFor(score)))

			var people []string
			for _, name := range task.People {
				if name != "" {
					people = append(people, name)
				}
			}
			denom := math.Max(float64(len(people)-1), 1)
			step := math.Min(dotStep, (cardW-2*padX-2*dotR)/denom)
			var dots strings.Builder
			for k, name := range people {
				dx := cx + (float64(k)-float64(len(people)-1)/2)*step
				dots.WriteString(`<circle class="pele-actor" cx="` + svg.Num(dx) + `" cy="` + svg.Num(cardsY+cardH-padY-dotR) +
					`" r="` + svg.Num(dotR) + `" fill="` + svg.SeriesColor(actor[name]) + `" stroke="var(--_s)"><title>` + svg.EscText(name) + `</title></circle>`)
			}
			cards[i] = `<g class="pele-node pele-task" data-id="` + svg.EscText(jsstr.Trim(task.Task)) + `">` +
				`<rect x="` + svg.Num(x) + `" y="` + svg.Num(cardsY) + `" width="` + svg.Num(cardW) + `" height="` + svg.Num(cardH) + `" fill="var(--_s)" stroke="var(--_b)"` + svg.Rounded + `/>` +
				svg.LabelSVG(labels[i], cx, cardsY+padY+textH/2, ` font-size="`+svg.Num(small)+`"`, rc.Icons) +
				dots.String() + `</g>`
		}
		body.Element("path", ` class="pele-stems" d="`+stems.String()+`" fill="none" stroke="var(--_b)" stroke-dasharray="2 3"`)
		if n > 1 {
			body.Element("path", ` class="pele-edge" d="`+line.String()+`" fill="none" stroke="var(--_l)" stroke-linejoin="round"`)
		}
		body.Raw(faces.String())

		for _, run := range runs {
			members := strings.Join(cards[run.start:run.start+run.count], "")
			if !run.has {
				body.Raw(members)
				continue
			}
			x := left + float64(run.start)*pitch
			w := float64(run.count)*pitch - gap
			body.Begin(` class="pele-cluster pele-section" data-id="` + svg.EscText(jsstr.Trim(tasks[run.start].Section)) + `"`)
			body.Rect(x, top, w, bandH, 0, ` fill="var(--_a)"`+svg.Rounded)
			body.Label(run.label, x+w/2, top+bandH/2, ` font-size="`+svg.Num(small)+`" font-weight="var(--_hw)"`, rc.Icons)
			body.Raw(members)
			body.End()
		}
		bottom = chartBottom + faceR

		if len(legend) > 0 {
			x0 := left + (plotW-legendW)/2
			y0 := bottom + 16
			var items strings.Builder
			for _, item := range legend {
				cy := y0 + item.y + item.h/2
				items.WriteString(`<g class="pele-legend-item" data-id="` + svg.EscText(item.name) + `">` +
					`<circle cx="` + svg.Num(x0+item.x+dotR) + `" cy="` + svg.Num(cy) + `" r="` + svg.Num(dotR) + `" fill="` + svg.SeriesColor(actor[item.name]) + `"/>` +
					svg.LabelSVG(item.label, x0+item.x+2*dotR+6+item.label.Width/2, cy, "", rc.Icons) +
					`</g>`)
			}
			body.Begin(` class="pele-legend" font-size="` + svg.Num(small) + `"`)
			body.Raw(items.String())
			body.End()
			bottom = y0 + legendH
		}
	}

	totalWidth := int(math.Ceil(width + 2*pad))
	totalHeight := int(math.Ceil(math.Max(bottom, pad) + pad))
	content := svg.NewLayer(rc)
	content.Label(title, pad+width/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, rc.Icons)
	content.Append(body)
	return content.Document("journey", totalWidth, totalHeight, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil)
}

func verticalJourney(model *Model, rc *types.RenderContext) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	maxW := 320.0
	if rc.Options.MaxWidth > 0 {
		maxW = rc.Options.MaxWidth
	}
	room := math.Max(140, maxW-2*pad)
	title := common.FitLabel(model.Title, model.Title != "", measurer, size, room, text.StyleBold, rc)

	var names []string
	for _, name := range journeyActors(model.Tasks) {
		if name != "" {
			names = append(names, name)
		}
	}
	actors := make(map[string]int, len(names))
	for i, name := range names {
		actors[name] = i
	}

	y := pad
	if title.Height > 0 {
		y += title.Height + 16
	}
	hasSection := false
	section := ""
	body := svg.NewLayer(rc)
	width := title.Width
	for index, task := range model.Tasks {
		if !hasSection || task.Section != section {
			hasSection = true
			section = task.Section
			head := common.FitLabel(section, section != "", measurer, size, room-16, text.StyleBold, rc)
			if head.Height > 0 {
				body.Label(head, pad+8+head.Width/2, y+head.Height/2, ` class="pele-cluster-label" font-weight="var(--_hw)"`, rc.Icons)
				width = math.Max(width, head.Width+16)
				y += head.Height + 8
			}
		}
		lbl := common.FitLabel(task.Task, true, measurer, small, room-72, 0, rc)
		type personLabel struct {
			name  string
			label text.Label
		}
		var people []personLabel
		for _, name := range task.People {
			if name != "" {
				people = append(people, personLabel{name: name, label: common.FitLabel(name, true, measurer, small, room-44, 0, rc)})
			}
		}
		textH := math.Max(lbl.Height, 42)
		h := 2*padY + textH
		for _, p := range people {
			h += math.Max(16, p.label.Height) + 4
		}
		w := math.Max(room, lbl.Width+72)
		body.Begin(` class="pele-node pele-journey-step" data-id="` + strconv.Itoa(index) + `"`)
		body.Rect(pad, y, w, h, 0, ` fill="var(--_s)" stroke="var(--_b)"`+svg.Rounded)
		body.Label(lbl, pad+padX+lbl.Width/2, y+padY+lbl.Height/2, ` class="pele-label"`, rc.Icons)
		cx := pad + w - 28
		body.Raw(faceSVG(cx, y+padY+faceR, moodFor(task.Score)))
		if !math.IsNaN(task.Score) {
			clamped := math.Min(5, math.Max(1, task.Score))
			body.Text(` class="pele-journey-score" x="`+svg.Num(cx)+`" y="`+svg.Num(y+padY+2*faceR+small)+`" font-size="`+svg.Num(small)+`" text-anchor="middle"`, svg.Num(clamped))
		}
		py := y + padY + textH + 4
		for _, p := range people {
			ph := math.Max(16, p.label.Height)
			body.Element("circle", ` class="pele-actor" cx="`+svg.Num(pad+16)+`" cy="`+svg.Num(py+ph/2)+`" r="`+svg.Num(dotR)+`" fill="`+svg.SeriesColor(actors[p.name])+`"`)
			body.Label(p.label, pad+28+p.label.Width/2, py+ph/2, ` class="pele-journey-actor" font-size="`+svg.Num(small)+`"`, rc.Icons)
			py += ph + 4
		}
		body.End()
		y += h
		if index+1 < len(model.Tasks) {
			body.Element("path", ` class="pele-edge" d="M`+svg.Num(pad+w/2)+`,`+svg.Num(y)+`v16" fill="none" stroke="var(--_l)"`)
		}
		y += 16
		width = math.Max(width, w)
	}
	totalWidth := int(math.Ceil(width + 2*pad))
	tail := 0.0
	if len(model.Tasks) > 0 {
		tail = 16
	}
	height := int(math.Ceil(math.Max(pad+title.Height, y-tail) + pad))
	content := svg.NewLayer(rc)
	content.Label(title, float64(totalWidth)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, rc.Icons)
	content.Append(body)
	return content.Document("journey", totalWidth, height, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil)
}
