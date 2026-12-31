package gantt

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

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
	defaultWidth = 800.0
	minPlot      = 240.0
	labelGap     = 8.0
)

var reBreakTag = jsstr.Regexp(`(?i)<br\s*/?>`)

func cfgNum(cfg core.Config, key string, minVal, maxVal float64) (float64, bool) {
	sec := types.ConfigRecord(cfg, "gantt")
	if v, ok := types.ConfigNumber(sec, key); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
		return math.Min(maxVal, math.Max(minVal, v)), true
	}
	return 0, false
}

func cfgStr(cfg core.Config, key string) (string, bool) {
	sec := types.ConfigRecord(cfg, "gantt")
	return types.ConfigString(sec, key)
}

func cfgFlag(cfg core.Config, key string) bool {
	sec := types.ConfigRecord(cfg, "gantt")
	b, ok := types.ConfigBool(sec, key)
	return ok && b
}

func oneLine(raw string, measurer core.TextMeasurer, size float64, rc *types.RenderContext) text.Label {
	cleaned := reBreakTag.ReplaceAllString(raw, " ")
	lbl := text.LayoutLabel(cleaned, true, false, measurer, size, 4000, 0, rc)
	if len(lbl.Lines) <= 1 {
		return lbl
	}
	return text.Label{
		Lines:      [][]text.Span{lbl.Lines[0]},
		Widths:     []float64{lbl.Widths[0]},
		Width:      lbl.Widths[0],
		Height:     lbl.LineHeight,
		Size:       lbl.Size,
		LineHeight: lbl.LineHeight,
	}
}

func scheduled(t *Task) bool {
	return t.HasStart && t.HasEnd
}

func packRows(tasks []*Task, offset int, rowOf map[*Task]int) int {
	var sorted []*Task
	for _, t := range tasks {
		if scheduled(t) {
			sorted = append(sorted, t)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		si, sj := sorted[i].StartTime.UnixMilli(), sorted[j].StartTime.UnixMilli()
		if si != sj {
			return si < sj
		}
		return sorted[i].Order < sorted[j].Order
	})
	var free []int64
	for _, t := range sorted {
		st := t.StartTime.UnixMilli()
		row := 0
		for row < len(free) && st < free[row] {
			row++
		}
		if row == len(free) {
			free = append(free, t.EndTime.UnixMilli())
		} else {
			free[row] = t.EndTime.UnixMilli()
		}
		rowOf[t] = offset + row
	}
	rows := len(free)
	for _, t := range tasks {
		if _, ok := rowOf[t]; !ok {
			rowOf[t] = offset + rows
			rows++
		}
	}
	if rows < 1 {
		return 1
	}
	return rows
}

type bar struct {
	task   *Task
	label  text.Label
	row    int
	x0     float64
	x1     float64
	labelX float64
	inside bool
}

func renderGantt(parsed *Model, cfg core.Config, rc *types.RenderContext) (core.Rendered, error) {
	model := parsed.toSchedule()
	size := rc.Options.EffectiveFontSize()
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	now := rc.Options.EffectiveNow()
	loc := rc.Options.Location
	if loc == nil {
		loc = time.Local
	}

	labelSize := jsmath.Round(size * 0.8125)
	if v, ok := cfgNum(cfg, "fontSize", 4, 72); ok {
		labelSize = v
	}
	sectionSize := labelSize
	if v, ok := cfgNum(cfg, "sectionFontSize", 4, 72); ok {
		sectionSize = v
	}
	tickSize := jsmath.Round(size * 0.75)
	barHeight := jsmath.Round(labelSize * 1.85)
	if v, ok := cfgNum(cfg, "barHeight", 4, 400); ok {
		barHeight = v
	}
	barGap := jsmath.Round(barHeight / 4)
	if v, ok := cfgNum(cfg, "barGap", 0, 400); ok {
		barGap = v
	}
	rowHeight := barHeight + barGap
	sectionStylesF := 4.0
	if v, ok := cfgNum(cfg, "numberSectionStyles", 1, 1000); ok {
		sectionStylesF = v
	}
	sectionStyles := int(jsmath.Round(sectionStylesF))
	compact := model.DisplayMode == "compact"
	topAxis := model.TopAxis || cfgFlag(cfg, "topAxis")

	tasks, err := model.getTasks(now, loc)
	if err != nil {
		return core.Rendered{}, err
	}
	var rowTasks, verts []*Task
	for _, t := range tasks {
		if t.Vert {
			if scheduled(t) {
				verts = append(verts, t)
			}
		} else {
			rowTasks = append(rowTasks, t)
		}
	}

	categories := make(map[string]int)
	var catOrder []string
	for _, t := range rowTasks {
		if _, ok := categories[t.Section]; !ok {
			categories[t.Section] = len(categories)
			catOrder = append(catOrder, t.Section)
		}
	}

	rowOf := make(map[*Task]int, len(rowTasks))
	var rowSection []string
	if compact {
		groups := make(map[string][]*Task)
		var groupOrder []string
		for _, t := range rowTasks {
			if _, ok := groups[t.Section]; !ok {
				groupOrder = append(groupOrder, t.Section)
			}
			groups[t.Section] = append(groups[t.Section], t)
		}
		for _, sec := range groupOrder {
			rows := packRows(groups[sec], len(rowSection), rowOf)
			for i := 0; i < rows; i++ {
				rowSection = append(rowSection, sec)
			}
		}
	} else {
		for _, t := range rowTasks {
			rowOf[t] = len(rowSection)
			rowSection = append(rowSection, t.Section)
		}
	}
	rowCount := len(rowSection)

	startMS := int64(math.MaxInt64)
	stopMS := int64(math.MinInt64)
	hasPlot := false
	for _, t := range tasks {
		if !scheduled(t) {
			continue
		}
		st := t.StartTime.UnixMilli()
		et := t.EndTime.UnixMilli()
		if !hasPlot {
			startMS = st
			stopMS = et
			hasPlot = true
		} else {
			if st < startMS {
				startMS = st
			}
			if et > stopMS {
				stopMS = et
			}
		}
	}
	if hasPlot && startMS > stopMS {
		hasPlot = false
	}

	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, 4000, text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 16
	}

	if !hasPlot {
		width := int(math.Ceil(math.Max(title.Width, 1) + 2*pad))
		height := int(math.Ceil(math.Max(title.Height, 1) + 2*pad))
		content := svg.NewLayer(rc)
		content.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, rc.Icons)
		return content.Document("gantt", width, height, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil), nil
	}

	sectionLabels := make(map[string]text.Label, len(catOrder))
	sectionWidth := 0.0
	for _, sec := range catOrder {
		lbl := text.LayoutLabel(sec, true, false, measurer, sectionSize, 180, 0, rc)
		sectionLabels[sec] = lbl
		if lbl.Width > sectionWidth {
			sectionWidth = lbl.Width
		}
	}

	axisFormat := model.AxisFormat
	if axisFormat == "" {
		if model.DateFormat == "D" {
			axisFormat = "%d"
		} else if af, ok := cfgStr(cfg, "axisFormat"); ok {
			axisFormat = af
		} else {
			axisFormat = "%Y-%m-%d"
		}
	}
	tickLabel := func(ms int64) string {
		return timeFormat(axisFormat, time.UnixMilli(ms).In(loc))
	}
	sampleWidth := math.Max(measurer.Width(tickLabel(startMS), tickSize, 0), measurer.Width(tickLabel(stopMS), tickSize, 0))

	leftPad := sampleWidth / 2
	if sectionWidth > 0 {
		leftPad = math.Max(sectionWidth+24, sampleWidth/2)
	}
	if v, ok := cfgNum(cfg, "leftPadding", 0, 2000); ok {
		leftPad = v
	}
	left := pad + leftPad
	rightPadding := math.Max(16, sampleWidth/2)
	if v, ok := cfgNum(cfg, "rightPadding", 0, 2000); ok {
		rightPadding = v
	}
	useWidth := defaultWidth
	if v, ok := cfgNum(cfg, "useWidth", 100, 20000); ok {
		useWidth = v
	}
	target := common.CapWidth(rc, useWidth, 280, 0)
	plotWidth := math.Max(minPlot, target-left-rightPadding-pad)
	right := left + plotWidth
	scale := 0.0
	if stopMS > startMS {
		scale = plotWidth / float64(stopMS-startMS)
	}
	xOf := func(ms int64) float64 {
		if scale == 0 {
			return left + plotWidth/2
		}
		// The outer conversion prevents a fused multiply-add. Its rounding would
		// often change the width of the diagram on arm64.
		return left + float64(float64(ms-startMS)*scale)
	}

	tickHeight := jsmath.Round(tickSize * 1.75)
	topPadding, hasTopPad := cfgNum(cfg, "topPadding", 0, 2000)
	gridStart, hasGridStart := cfgNum(cfg, "gridLineStartPadding", 0, 2000)
	headHeight := pad + titleHeight
	if topAxis {
		headHeight += tickHeight
	}
	plotTop := headHeight
	if hasTopPad && topPadding > plotTop {
		plotTop = topPadding
	}
	gridLead := 0.0
	if hasTopPad && hasGridStart {
		gridLead = math.Max(0, math.Min(topPadding-gridStart, plotTop-headHeight))
	}
	rowsForH := rowCount
	if rowsForH < 1 {
		rowsForH = 1
	}
	plotHeight := float64(rowsForH) * rowHeight
	plotBottom := plotTop + plotHeight

	bars := make([]bar, 0, len(rowTasks))
	extent := right + rightPadding
	for _, t := range rowTasks {
		lbl := oneLine(t.Task, measurer, labelSize, rc)
		row := rowOf[t]
		if !scheduled(t) {
			labelX := left + labelGap + lbl.Width/2
			if labelX+lbl.Width/2 > extent {
				extent = labelX + lbl.Width/2
			}
			bars = append(bars, bar{task: t, label: lbl, row: row, x0: math.NaN(), x1: math.NaN(), labelX: labelX, inside: false})
			continue
		}
		x0 := xOf(t.StartTime.UnixMilli())
		endMS := t.EndTime.UnixMilli()
		if t.HasRenderEnd {
			endMS = t.RenderEndTime.UnixMilli()
		}
		minW := 2.0
		if t.Milestone {
			minW = 0
		}
		x1 := math.Max(xOf(endMS), x0+minW)
		if t.Milestone {
			mid := x0 + (xOf(t.EndTime.UnixMilli())-x0)/2
			x0 = mid - barHeight/2
			x1 = mid + barHeight/2
		}
		inside := !t.Milestone && lbl.Width+2*labelGap <= x1-x0
		labelX := (x0 + x1) / 2
		if !inside {
			fitsRight := x1+labelGap+lbl.Width <= right+rightPadding
			fitsLeft := x0-labelGap-lbl.Width >= left
			if fitsRight || !fitsLeft {
				labelX = x1 + labelGap + lbl.Width/2
			} else {
				labelX = x0 - labelGap - lbl.Width/2
			}
			if labelX+lbl.Width/2 > extent {
				extent = labelX + lbl.Width/2
			}
		}
		bars = append(bars, bar{task: t, label: lbl, row: row, x0: x0, x1: x1, labelX: labelX, inside: inside})
	}

	interval := model.TickInterval
	if interval == "" {
		if iv, ok := cfgStr(cfg, "tickInterval"); ok {
			interval = iv
		}
	}
	weekday := model.Weekday
	if weekday == "" {
		if wd, ok := cfgStr(cfg, "weekday"); ok {
			weekday = wd
		} else {
			weekday = "sunday"
		}
	}
	count := int(math.Max(2, math.Min(10, math.Floor(plotWidth/(sampleWidth+24)))))
	ticks := intervalTicks(interval, weekday, startMS, stopMS, int(math.Ceil(plotWidth/3)), loc)
	if ticks == nil {
		ticks = autoTicks(startMS, stopMS, count, loc)
	}

	var grid strings.Builder
	axisBottom, axisTop := svg.NewLayer(rc), svg.NewLayer(rc)
	lastRight := math.Inf(-1)
	lastLabel := ""
	bottomY := plotBottom + tickHeight/2 + 2
	topY := plotTop - gridLead - tickHeight/2 - 2
	for _, ms := range ticks {
		tx := xOf(ms)
		grid.WriteString("M" + svg.Num(tx) + "," + svg.Num(plotTop-gridLead) + "V" + svg.Num(plotBottom))
		lbl := tickLabel(ms)
		w := measurer.Width(lbl, tickSize, 0)
		if tx-w/2 < lastRight+8 || lbl == lastLabel {
			continue
		}
		lastRight = tx + w/2
		lastLabel = lbl
		if lastRight > extent {
			extent = lastRight
		}
		tail := `text-anchor="middle">` + svg.Esc(lbl) + `</text>`
		axisBottom.Raw(`<text x="` + svg.Num(tx) + `" y="` + svg.Num(bottomY+tickSize*0.35) + `" ` + tail)
		if topAxis {
			axisTop.Raw(`<text x="` + svg.Num(tx) + `" y="` + svg.Num(topY+tickSize*0.35) + `" ` + tail)
		}
	}

	sort.SliceStable(verts, func(i, j int) bool {
		return verts[i].StartTime.UnixMilli() < verts[j].StartTime.UnixMilli()
	})
	vertLines, vertLabels := svg.NewLayer(rc), svg.NewLayer(rc)
	var vertEnds []float64
	vertTop := plotBottom + tickHeight + 4
	vertLine := jsmath.Round(labelSize * 1.5)
	for _, t := range verts {
		vx := xOf(t.StartTime.UnixMilli())
		lbl := oneLine(t.Task, measurer, labelSize, rc)
		cx := math.Max(pad+lbl.Width/2, vx)
		line := 0
		for line < len(vertEnds) && cx-lbl.Width/2 < vertEnds[line]+8 {
			line++
		}
		if line == len(vertEnds) {
			vertEnds = append(vertEnds, cx+lbl.Width/2)
		} else {
			vertEnds[line] = cx + lbl.Width/2
		}
		if vertEnds[line] > extent {
			extent = vertEnds[line]
		}
		vertLines.Element("path", ` class="pele-vert" data-id="`+svg.EscText(t.ID)+`" d="M`+svg.Num(vx)+`,`+svg.Num(plotTop-gridLead)+`V`+svg.Num(plotBottom)+`"`)
		vertLabels.Label(lbl, cx, vertTop+float64(line)*vertLine+vertLine/2, ` class="pele-vert-label" data-id="`+svg.EscText(t.ID)+`"`, rc.Icons)
	}

	width := int(math.Ceil(math.Max(extent, pad+title.Width) + pad))
	extraVert := 0.0
	if len(vertEnds) > 0 {
		extraVert = 4 + float64(len(vertEnds))*vertLine
	}
	height := int(math.Ceil(plotBottom + tickHeight + extraVert + pad))

	bands, sectionOut := svg.NewLayer(rc), svg.NewLayer(rc)
	for row := 0; row < rowCount; {
		sec := rowSection[row]
		end := row + 1
		for end < rowCount && rowSection[end] == sec {
			end++
		}
		idx := categories[sec] % sectionStyles
		y := plotTop + float64(row)*rowHeight
		h := float64(end-row) * rowHeight
		if len(categories) > 1 || sec != "" {
			fill := "none"
			if idx%2 == 0 {
				fill = "var(--_s)"
			}
			bands.Element("rect", ` class="pele-section pele-section-`+strconv.Itoa(idx)+`" x="0" y="`+svg.Num(y)+`" width="`+strconv.Itoa(width)+`" height="`+svg.Num(h)+`" fill="`+fill+`"`)
		}
		lbl := sectionLabels[sec]
		sectionOut.Label(lbl, pad+8+lbl.Width/2, y+h/2, ` class="pele-section-label" data-id="`+svg.EscText(sec)+`"`, rc.Icons)
		row = end
	}

	excluded := svg.NewLayer(rc)
	limit, ok := addDuration(time.UnixMilli(startMS).In(loc), 6, "y")
	if (len(model.Excludes) > 0 || len(model.Includes) > 0) && ok && limit.UnixMilli() > stopMS {
		var from, to time.Time
		hasRange := false
		flush := func() {
			if !hasRange {
				return
			}
			dayStart := startOfDay(from)
			dayEnd := time.Date(to.Year(), to.Month(), to.Day(), 23, 59, 59, 999000000, loc)
			ex0 := math.Max(left, xOf(dayStart.UnixMilli()))
			ex1 := math.Min(right, xOf(dayEnd.UnixMilli()))
			if ex1 > ex0 {
				excluded.Rect(ex0, plotTop, ex1-ex0, plotHeight, 0, "")
			}
			hasRange = false
		}
		for day := time.UnixMilli(startMS).In(loc); day.UnixMilli() <= stopMS; day = addDays(day, 1) {
			inv, err := model.isInvalidDate(day)
			if err != nil {
				return core.Rendered{}, err
			}
			if inv {
				if !hasRange {
					from = day
					hasRange = true
				}
				to = day
			} else {
				flush()
			}
		}
		flush()
	}

	var links []core.LinkInfo
	tasksOut := svg.NewLayer(rc)
	for _, b := range bars {
		t := b.task
		cy := plotTop + float64(b.row)*rowHeight + rowHeight/2
		state := ""
		if t.Active {
			state = "active"
		} else if t.Done {
			state = "done"
		}
		classes := "pele-task"
		if state != "" {
			classes += " pele-" + state
		}
		if t.Crit {
			classes += " pele-crit"
		}
		if t.Milestone {
			classes += " pele-milestone"
		}
		for _, c := range t.Classes {
			if c == "clickable" {
				classes += " pele-clickable"
				break
			}
		}

		shape := ""
		textFill := ""
		if math.IsNaN(b.x0) {
			classes += " pele-unscheduled"
			textFill = ` fill="var(--_m)"`
		} else {
			color := "var(--_c)"
			if t.Crit {
				color = svg.Critical
			}
			paint := `fill="` + color + `"`
			if state == "done" {
				paint = `fill="var(--_a)"`
			} else if state == "active" {
				paint = `fill="` + color + `" fill-opacity="0.25"`
			}
			strokeColor := color
			if state == "done" && !t.Crit {
				strokeColor = "var(--_b)"
			}
			stroke := `stroke="` + strokeColor + `"`
			if t.Milestone {
				cx := (b.x0 + b.x1) / 2
				r := barHeight / 2
				shape = `<path d="M` + svg.Num(cx) + `,` + svg.Num(cy-r) + `L` + svg.Num(cx+r) + `,` + svg.Num(cy) + `L` + svg.Num(cx) + `,` + svg.Num(cy+r) + `L` + svg.Num(cx-r) + `,` + svg.Num(cy) + `Z" ` + paint + ` ` + stroke + ` stroke-linejoin="round"/>`
			} else {
				shape = `<rect x="` + svg.Num(b.x0) + `" y="` + svg.Num(cy-barHeight/2) + `" width="` + svg.Num(b.x1-b.x0) + `" height="` + svg.Num(barHeight) + `" ` + paint + ` ` + stroke + svg.Rounded + `/>`
			}
			if b.inside {
				if state == "" {
					textFill = ` fill="var(--_bg)"`
				}
			} else if state == "done" {
				textFill = ` fill="var(--_m)"`
			}
		}
		body := shape + svg.LabelSVG(b.label, b.labelX, cy, ` class="pele-label"`+textFill, rc.Icons)
		if url, ok := model.Links[t.ID]; ok {
			body = util.Linked(body, url, t.ID, &links, &rc.Options, "")
		}
		tasksOut.Begin(` class="` + classes + `" data-id="` + svg.EscText(t.ID) + `"`)
		tasksOut.Raw(body)
		tasksOut.End()
	}

	todaySVG := ""
	nowMS := now.UnixMilli()
	if model.TodayMarker != "off" && nowMS >= startMS && nowMS <= stopMS && stopMS > startMS {
		tx := xOf(nowMS)
		top := plotTop - gridLead
		style := ""
		if model.TodayMarker != "" {
			style = svg.ResolveStyle(strings.Split(model.TodayMarker, ",")).Line
		}
		markerHead := ""
		if style == "" {
			markerHead = `<path d="M` + svg.Num(tx-4) + `,` + svg.Num(top-5) + `H` + svg.Num(tx+4) + `L` + svg.Num(tx) + `,` + svg.Num(top+1) + `Z" fill="var(--_c)"/>`
		}
		todaySVG = `<g class="pele-today"><path d="M` + svg.Num(tx) + `,` + svg.Num(top) + `V` + svg.Num(plotBottom) + `" fill="none" stroke="var(--_c)" stroke-width="2"` + style + `/>` + markerHead + `</g>`
	}

	axisLine := "M" + svg.Num(left) + "," + svg.Num(plotBottom) + "H" + svg.Num(right)
	if topAxis {
		axisLine += "M" + svg.Num(left) + "," + svg.Num(plotTop-gridLead) + "H" + svg.Num(right)
	}

	content := svg.NewLayer(rc)
	content.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, rc.Icons)
	if bands.Len() > 0 {
		content.Group(` class="pele-sections"`, bands)
	}
	if excluded.Len() > 0 {
		content.Group(` class="pele-excluded" fill="var(--_a)"`, excluded)
	}
	content.Begin(` class="pele-grid" fill="none"`)
	content.Path(grid.String(), ` stroke="var(--_b)" stroke-dasharray="1 3"`)
	content.Path(axisLine, ` stroke="var(--_b)"`)
	content.End()
	if vertLines.Len() > 0 {
		content.Group(` class="pele-verts" fill="none" stroke="var(--_l)" stroke-width="1.5" stroke-dasharray="4 3"`, vertLines)
	}
	content.Raw(todaySVG)
	content.Group(` class="pele-tasks" font-size="`+svg.Num(labelSize)+`"`, tasksOut)
	content.Group(` class="pele-section-labels" font-size="`+svg.Num(sectionSize)+`"`, sectionOut)
	content.Begin(` class="pele-axis" font-size="` + svg.Num(tickSize) + `" fill="var(--_m)"`)
	content.Append(axisBottom)
	content.Append(axisTop)
	content.End()
	if vertLabels.Len() > 0 {
		content.Group(` class="pele-vert-labels" font-size="`+svg.Num(labelSize)+`"`, vertLabels)
	}

	return content.Document("gantt", width, height, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, links), nil
}
