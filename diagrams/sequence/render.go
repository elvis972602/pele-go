package sequence

import (
	"math"
	"sort"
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
	headNone = iota
	headArrow
	headCross
	headOpen
	headHalfSolid
	headHalfStick
)

type lineStyle struct {
	dotted  bool
	head    int
	atStart bool
	atEnd   bool
	bottom  bool
}

var lineStyles [lineStickArrowBottomRevDotted + 1]*lineStyle

func init() {
	set := func(typ int, dotted bool, head, ends int, bottom bool) {
		lineStyles[typ] = &lineStyle{
			dotted:  dotted,
			head:    head,
			atStart: ends != 1,
			atEnd:   ends != 0,
			bottom:  bottom,
		}
	}
	set(lineSolid, false, headArrow, 1, false)
	set(lineDotted, true, headArrow, 1, false)
	set(lineSolidCross, false, headCross, 1, false)
	set(lineDottedCross, true, headCross, 1, false)
	set(lineSolidOpen, false, headNone, 1, false)
	set(lineDottedOpen, true, headNone, 1, false)
	set(lineSolidPoint, false, headOpen, 1, false)
	set(lineDottedPoint, true, headOpen, 1, false)
	set(lineBidirectionalSolid, false, headArrow, 2, false)
	set(lineBidirectionalDotted, true, headArrow, 2, false)
	for _, dotted := range []bool{false, true} {
		d := 0
		if dotted {
			d = 10
		}
		set(lineSolidTop+d, dotted, headHalfSolid, 1, false)
		set(lineSolidBottom+d, dotted, headHalfSolid, 1, true)
		set(lineStickTop+d, dotted, headHalfStick, 1, false)
		set(lineStickBottom+d, dotted, headHalfStick, 1, true)
		set(lineSolidArrowTopReverse+d, dotted, headHalfSolid, 0, false)
		set(lineSolidArrowBottomReverse+d, dotted, headHalfSolid, 0, true)
		set(lineStickArrowTopReverse+d, dotted, headHalfStick, 0, false)
		set(lineStickArrowBottomReverse+d, dotted, headHalfStick, 0, true)
	}
}

var frameKinds = map[int]string{
	lineLoopStart:     "loop",
	lineAltStart:      "alt",
	lineOptStart:      "opt",
	lineParStart:      "par",
	lineParOverStart:  "par",
	lineCriticalStart: "critical",
	lineBreakStart:    "break",
	lineRectStart:     "rect",
}

const (
	msgPadConst    = 12.0
	selfW          = 28.0
	selfH          = 22.0
	actW           = 10.0
	actStep        = 4.0
	actMin         = 14.0
	noteGap        = 10.0
	noteOverConst  = 16.0
	framePadConst  = 20.0
	frameNestConst = 10.0
	tabH           = 20.0
	frameTextMax   = 240.0
	badgeH         = 16.0
	centralR       = 4.0
	dashAttr       = ` stroke-dasharray="4 4"`
)

type numbering struct {
	index   []float64
	shown   []bool
	visible bool
}

func isLineMessage(typ int, hasType bool) bool {
	return hasType && typ >= 0 && typ < len(lineStyles) && lineStyles[typ] != nil
}

func numberMessages(messages []*SeqMessage, always bool) numbering {
	index := make([]float64, len(messages))
	shown := make([]bool, len(messages))
	current := 1.0
	step := 1.0
	visible := false
	for i, m := range messages {
		index[i] = math.NaN()
		shown[i] = false
		if m.HasType && m.Type == lineAutonumber && m.Numbering != nil {
			spec := m.Numbering
			if spec.HasStart && spec.Start != 0 {
				current = spec.Start
			}
			if spec.HasStep && spec.Step != 0 {
				step = spec.Step
			}
			visible = spec.Visible
		} else if isLineMessage(m.Type, m.HasType) {
			index[i] = current
			shown[i] = visible || always
			current = jsmath.Round((current+step)*100) / 100
		}
	}
	return numbering{index: index, shown: shown, visible: visible}
}

type column struct {
	id          string
	actor       *SeqActor
	kind        string
	label       text.Label
	size        actorSize
	x           float64
	createAt    int
	destroyAt   int
	top         float64
	lifeStart   float64
	lifeEnd     float64
	activations []float64
}

const (
	viewLine = iota
	viewSelf
	viewNote
)

type msgView struct {
	kind  int
	a     int
	b     int
	label text.Label
	x     float64
	w     float64
}

type seqFrame struct {
	kind          string
	x0            float64
	x1            float64
	top           float64
	title         text.Label
	tabW          float64
	fill          string
	dividers      []int
	dividerY      []float64
	dividerLabels []text.Label
}

type boxRun struct {
	box   *SeqBox
	first int
	last  int
	title text.Label
	grow  float64
}

type monoMeasurer struct {
	base core.TextMeasurer
}

func (m monoMeasurer) Width(t string, s float64, style int) float64 {
	return m.base.Width(t, s, style|text.StyleMono)
}

func seqOption(conf core.Config, key string, fallback float64) float64 {
	if v, ok := types.ConfigNumber(conf, key); ok && v >= 0 && v <= 2000 {
		return v
	}
	return fallback
}

func drawHalfHead(x, y, dir, up float64, stick bool, color string) string {
	bx := svg.Num(x - dir*svg.Arrow)
	if stick {
		return `<path class="pele-marker" d="M` + svg.Num(x) + `,` + svg.Num(y) + `L` + bx + `,` + svg.Num(y+up*5) + `"/>`
	}
	return `<path class="pele-marker" d="M` + svg.Num(x) + `,` + svg.Num(y) + `L` + bx + `,` + svg.Num(y+up*4.5) + `V` + svg.Num(y) + `Z" fill="` + color + `" stroke="none"/>`
}

func drawHead(typ int, x, y, dir, up float64, color string) string {
	switch typ {
	case headArrow:
		return svg.Marker("arrow_point", x, y, dir, 0, color, "")
	case headCross:
		return svg.Marker("arrow_cross", x, y, dir, 0, color, "")
	case headOpen:
		return `<path class="pele-marker" d="M` + svg.Num(x-dir*svg.Arrow) + `,` + svg.Num(y-4.5) + `L` + svg.Num(x) + `,` + svg.Num(y) + `L` + svg.Num(x-dir*svg.Arrow) + `,` + svg.Num(y+4.5) + `" stroke-linejoin="round"/>`
	case headHalfSolid:
		return drawHalfHead(x, y, dir, up, false, color)
	case headHalfStick:
		return drawHalfHead(x, y, dir, up, true, color)
	default:
		return ""
	}
}

func headTrimLen(typ int) float64 {
	if typ == headArrow {
		return svg.Arrow - 1
	}
	if typ == headCross {
		return 4
	}
	return 0
}

func renderSequence(db *Model, config core.Config, rc *types.RenderContext) core.Rendered {
	return common.Tighten(rc, func(tight bool) core.Rendered {
		return drawSequence(db, config, rc, tight, 0, true)
	})
}

func drawSequence(db *Model, config core.Config, rc *types.RenderContext, tight bool, hold float64, byNeed bool) core.Rendered {
	conf := types.ConfigRecord(config, "sequence")
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	tiny := jsmath.Round(size * 0.75)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	monospaced := rc.Options.HasMonospace(core.MonospaceMessages)
	messageMeasurer := measurer
	if monospaced {
		messageMeasurer = monoMeasurer{base: measurer}
	}
	icons := rc.Icons
	pad := rc.Options.EffectivePadding()

	mirror := true
	if b, ok := types.ConfigBool(conf, "mirrorActors"); ok {
		mirror = b
	}
	rightAngles := false
	if b, ok := types.ConfigBool(conf, "rightAngles"); ok {
		rightAngles = b
	}
	actorMargin := seqOption(conf, "actorMargin", 40)
	if tight && actorMargin > 8 {
		actorMargin = 8
	}
	minW := seqOption(conf, "width", 64)
	if tight && minW > 48 {
		minW = 48
	}
	minH := seqOption(conf, "height", jsmath.Round(size*1.5)+20)
	wrapW := seqOption(conf, "width", 160)
	if tight {
		mw := rc.Options.MaxWidth
		if mw <= 0 {
			mw = 320
		}
		actorCount := math.Max(1, float64(db.Actors.Len()))
		tw := math.Max(32, (mw-2*pad)/actorCount-actorMargin-24)
		if tw < wrapW {
			wrapW = tw
		}
	}
	msgGap := math.Max(4, 14+seqOption(conf, "messageMargin", 35)-35)
	notePad := seqOption(conf, "noteMargin", 10)
	if tight && notePad > 6 {
		notePad = 6
	}
	boxPad := seqOption(conf, "boxMargin", 10)
	if tight && boxPad > 6 {
		boxPad = 6
	}
	align := 0
	if ma, ok := types.ConfigString(conf, "messageAlign"); ok {
		if ma == "left" {
			align = -1
		} else if ma == "right" {
			align = 1
		}
	}
	showSeqNums := false
	if b, ok := types.ConfigBool(conf, "showSequenceNumbers"); ok {
		showSeqNums = b
	}
	hideUnused := false
	if b, ok := types.ConfigBool(conf, "hideUnusedParticipants"); ok {
		hideUnused = b
	}

	msgPad := msgPadConst
	noteOver := noteOverConst
	framePad := framePadConst
	frameNest := frameNestConst
	if tight {
		msgPad = 6
		noteOver = 8
		framePad = 12
		frameNest = 6
	}

	messages := db.Messages
	count := len(messages)
	nums := numberMessages(messages, showSeqNums)

	layoutText := func(raw string, hasRaw bool, fontSize float64, wrap bool, width float64, by core.TextMeasurer) text.Label {
		w := math.Inf(1)
		if tight || wrap {
			w = width
		}
		lbl := text.LayoutLabel(raw, hasRaw, false, by, fontSize, w, 0, rc)
		if tight {
			return common.BreakLabel(lbl, by, math.Max(120, width))
		}
		return lbl
	}
	messageText := func(raw string, wrap bool, width float64) text.Label {
		return layoutText(raw, true, small, wrap, width, messageMeasurer)
	}

	var used map[string]bool
	if hideUnused {
		used = make(map[string]bool)
		for _, m := range messages {
			if m.HasFrom {
				used[m.From] = true
			}
			if m.HasTo {
				used[m.To] = true
			}
		}
	}

	nextLine := make([]int, count+1)
	nextLine[count] = -1
	for i := count - 1; i >= 0; i-- {
		if isLineMessage(messages[i].Type, messages[i].HasType) {
			nextLine[i] = i
		} else {
			nextLine[i] = nextLine[i+1]
		}
	}

	var cols []*column
	colOf := make(map[string]int)
	for _, entry := range db.Actors.Entries() {
		id := entry.Key
		actor := entry.Value
		if used != nil && !used[id] {
			continue
		}
		kind := actorKind(actor.Type)
		label := layoutText(actor.Description, true, size, actor.Wrap, wrapW, measurer)
		createAt := -1
		if created, ok := db.CreatedActors.Get(id); ok {
			idx := created
			if idx > count {
				idx = count
			}
			createAt = nextLine[idx]
			if createAt >= 0 && messages[createAt].To != id {
				createAt = -1
			}
		}
		destroyAt := -1
		if destroyed, ok := db.DestroyedActors.Get(id); ok {
			idx := destroyed
			if idx > count {
				idx = count
			}
			destroyAt = nextLine[idx]
			if destroyAt >= 0 && messages[destroyAt].To != id && messages[destroyAt].From != id {
				destroyAt = -1
			}
		}
		padX := actorPadX
		if tight {
			padX = 8
		}
		colOf[id] = len(cols)
		cols = append(cols, &column{
			id:        id,
			actor:     actor,
			kind:      kind,
			label:     label,
			size:      calcActorSize(kind, label, minW, minH, padX),
			createAt:  createAt,
			destroyAt: destroyAt,
			lifeEnd:   -1,
		})
	}
	last := len(cols) - 1

	needs := make(map[int]float64)
	need := func(lo, hi int, width float64) {
		if lo < 0 || hi > last {
			return
		}
		key := lo*len(cols) + hi
		if needs[key] < width {
			needs[key] = width
		}
	}
	badgeWidth := func(i int) float64 {
		if !nums.shown[i] {
			return 0
		}
		return math.Max(badgeH, measurer.Width(jsstr.FormatNumber(nums.index[i]), tiny, 0)+8)
	}

	views := make([]*msgView, count)
	sized := make([]map[float64]text.Label, count)
	sizedText := func(i int, room float64) text.Label {
		known := sized[i]
		if known == nil {
			if room == wrapW {
				return views[i].label
			}
			known = map[float64]text.Label{wrapW: views[i].label}
			sized[i] = known
		}
		if lbl, ok := known[room]; ok {
			return lbl
		}
		lbl := messageText(messages[i].Message, true, room)
		known[room] = lbl
		return lbl
	}

	for i, m := range messages {
		if !m.HasFrom || !m.HasTo || m.Numbering != nil {
			continue
		}
		a, okA := colOf[m.From]
		b, okB := colOf[m.To]
		if !okA || !okB {
			continue
		}
		if m.HasType && m.Type == lineNote {
			label := layoutText(m.Message, true, small, m.Wrap, wrapW, measurer)
			w := label.Width + 2*notePad
			if m.Placement == placeLeftOf {
				need(a-1, a, w+2*noteGap+actW)
			} else if m.Placement == placeRightOf {
				need(a, a+1, w+2*noteGap+actW)
			} else if a == b {
				need(a-1, a, w/2+noteGap)
				need(a, a+1, w/2+noteGap)
			} else {
				lo, hi := a, b
				if lo > hi {
					lo, hi = hi, lo
				}
				need(lo, hi, w-2*noteOver)
			}
			views[i] = &msgView{kind: viewNote, a: a, b: b, label: label, w: w}
		} else if isLineMessage(m.Type, m.HasType) {
			label := messageText(m.Message, m.Wrap, wrapW)
			badge := badgeWidth(i)
			if a == b {
				need(a, a+1, selfW+8+label.Width+16+actW+badge)
				views[i] = &msgView{kind: viewSelf, a: a, b: b, label: label}
			} else {
				created := 0.0
				if cols[b].createAt == i {
					created = cols[b].size.w / 2
				}
				central := 0.0
				if m.CentralConnection != 0 {
					central = 4 * centralR
				}
				lw := label.Width
				if tight {
					lw = math.Min(label.Width, math.Max(16, wrapW-16))
				}
				lo, hi := a, b
				if lo > hi {
					lo, hi = hi, lo
				}
				need(lo, hi, lw+2*msgPad+actW+badge+created+central)
				views[i] = &msgView{kind: viewLine, a: a, b: b, label: label}
			}
		}
	}

	var runs []*boxRun
	for i := 0; i <= last; i++ {
		box := cols[i].actor.Box
		var run *boxRun
		if len(runs) > 0 {
			run = runs[len(runs)-1]
		}
		if box != nil && run != nil && run.box == box && run.last == i-1 {
			run.last = i
		} else if box != nil {
			runs = append(runs, &boxRun{
				box:   box,
				first: i,
				last:  i,
				title: layoutText(box.Name, box.HasName, small, box.Wrap, wrapW, measurer),
			})
		}
	}

	gapCount := last
	if gapCount < 0 {
		gapCount = 0
	}
	gaps := make([]float64, gapCount)
	for i := 0; i < last; i++ {
		left := cols[i]
		right := cols[i+1]
		boxed := 0.0
		if left.actor.Box != right.actor.Box {
			if left.actor.Box != nil {
				boxed += boxPad
			}
			if right.actor.Box != nil {
				boxed += boxPad
			}
		}
		base := left.size.w/2 + right.size.w/2 + actorMargin + boxed
		if req := needs[i*len(cols)+i+1]; req > base {
			base = req
		}
		gaps[i] = base
	}
	type span struct {
		lo, hi int
		width  float64
	}
	var spans []span
	for key, width := range needs {
		lo := key / len(cols)
		hi := key % len(cols)
		if hi-lo > 1 {
			spans = append(spans, span{lo: lo, hi: hi, width: width})
		}
	}
	sort.Slice(spans, func(i, j int) bool {
		di := spans[i].hi - spans[i].lo
		dj := spans[j].hi - spans[j].lo
		if di != dj {
			return di < dj
		}
		return spans[i].lo < spans[j].lo
	})
	for _, sp := range spans {
		total := 0.0
		for i := sp.lo; i < sp.hi; i++ {
			total += gaps[i]
		}
		if total >= sp.width {
			continue
		}
		share := (sp.width - total) / float64(sp.hi-sp.lo)
		for i := sp.lo; i < sp.hi; i++ {
			gaps[i] += share
		}
	}
	place := func() {
		for i := 1; i <= last; i++ {
			cols[i].x = cols[i-1].x + gaps[i-1]
		}
	}
	place()
	for _, run := range runs {
		inner := cols[run.last].x + cols[run.last].size.w/2 - (cols[run.first].x - cols[run.first].size.w/2)
		run.grow = math.Max(0, (run.title.Width-inner)/2)
		if run.grow == 0 {
			continue
		}
		if run.first > 0 {
			gaps[run.first-1] += run.grow
		}
		if run.last < last {
			gaps[run.last] += run.grow
		}
	}

	minX := math.Inf(1)
	maxX := math.Inf(-1)
	extend := func(x0, x1 float64) {
		if x0 < minX {
			minX = x0
		}
		if x1 > maxX {
			maxX = x1
		}
	}
	boxEdges := func(run *boxRun) (float64, float64) {
		return cols[run.first].x - cols[run.first].size.w/2 - boxPad - run.grow,
			cols[run.last].x + cols[run.last].size.w/2 + boxPad + run.grow
	}

	frames := make([]*seqFrame, count)
	layout := func() {
		place()
		minX = math.Inf(1)
		maxX = math.Inf(-1)
		for _, col := range cols {
			extend(col.x-col.size.w/2, col.x+col.size.w/2)
		}
		for _, run := range runs {
			x0, x1 := boxEdges(run)
			extend(x0, x1)
		}
		var open []*seqFrame
		spanAll := func() (float64, float64) {
			if last < 0 {
				return 0, 120
			}
			return cols[0].x - framePad, cols[last].x + framePad
		}
		for i, m := range messages {
			fk, hasFK := "", false
			if m.HasType {
				fk, hasFK = frameKinds[m.Type]
			}
			view := views[i]
			if hasFK {
				fill := ""
				if fk == "rect" && m.Numbering == nil {
					fill = m.Message
				}
				f := &seqFrame{
					kind:     fk,
					x0:       math.Inf(1),
					x1:       math.Inf(-1),
					fill:     fill,
					dividers: []int{i},
				}
				frames[i] = f
				open = append(open, f)
			} else if m.HasType && (m.Type == lineAltElse || m.Type == lineParAnd || m.Type == lineCriticalOption) {
				if len(open) > 0 {
					cur := open[len(open)-1]
					cur.dividers = append(cur.dividers, i)
				}
			} else if m.HasType && (m.Type == lineLoopEnd || m.Type == lineAltEnd || m.Type == lineOptEnd ||
				m.Type == lineParEnd || m.Type == lineCriticalEnd || m.Type == lineBreakEnd || m.Type == lineRectEnd) {
				if len(open) == 0 {
					continue
				}
				f := open[len(open)-1]
				open = open[:len(open)-1]
				frames[i] = f
				if f.x0 > f.x1 {
					f.x0, f.x1 = spanAll()
				}
				if f.kind != "rect" {
					f.tabW = measurer.Width(f.kind, tiny, text.StyleBold) + 14
					for k, divIdx := range f.dividers {
						raw := messages[divIdx].Message
						tab := 0.0
						if k == 0 {
							tab = f.tabW + 8
						}
						room := f.x1 - f.x0 - 16 - tab
						var lbl text.Label
						if raw != "" {
							maxW := frameTextMax
							if tight && wrapW < maxW {
								maxW = wrapW
							}
							lbl = layoutText("["+raw+"]", true, small, true, math.Max(room, maxW), measurer)
						}
						if lbl.Width > room {
							f.x1 += lbl.Width - room
						}
						if k == 0 {
							f.title = lbl
						} else {
							f.dividerLabels = append(f.dividerLabels, lbl)
						}
					}
				}
				extend(f.x0, f.x1)
				if len(open) > 0 {
					parent := open[len(open)-1]
					parent.x0 = math.Min(parent.x0, f.x0-frameNest)
					parent.x1 = math.Max(parent.x1, f.x1+frameNest)
				}
			} else if view != nil {
				a := cols[view.a]
				b := cols[view.b]
				var x0, x1 float64
				if view.kind == viewNote {
					if m.Placement == placeLeftOf {
						view.x = a.x - noteGap - view.w
					} else if m.Placement == placeRightOf {
						view.x = a.x + noteGap
					} else if view.a == view.b {
						view.x = a.x - view.w/2
					} else {
						lo := math.Min(a.x, b.x) - noteOver
						hi := math.Max(a.x, b.x) + noteOver
						if tight || m.Wrap {
							view.label = layoutText(m.Message, true, small, true, math.Max(wrapW, hi-lo-2*notePad), measurer)
						}
						view.w = math.Max(hi-lo, view.label.Width+2*notePad)
						view.x = (lo + hi - view.w) / 2
					}
					x0 = view.x
					x1 = view.x + view.w
				} else if view.kind == viewSelf {
					x0 = a.x
					x1 = a.x + actW + selfW + 8 + view.label.Width + badgeWidth(i)
				} else {
					x0 = math.Min(a.x, b.x)
					x1 = math.Max(a.x, b.x)
					if tight || m.Wrap {
						view.label = sizedText(i, math.Max(wrapW, x1-x0-2*msgPad-actW))
					}
					if b.createAt == i {
						if b.x > a.x {
							x1 += b.size.w / 2
						} else {
							x0 -= b.size.w / 2
						}
					}
				}
				extend(x0, x1)
				if len(open) > 0 {
					f := open[len(open)-1]
					f.x0 = math.Min(f.x0, x0-framePad)
					f.x1 = math.Max(f.x1, x1+framePad)
				}
			}
		}
	}
	layout()

	grown := false
	uneven := false
	if tight && rc.Options.MaxWidth > 0 {
		spare := math.Floor(rc.Options.MaxWidth) - math.Ceil(maxX-minX+2*pad) - hold
		stretch := make([]int, len(cols))
		want := make([]float64, len(gaps))
		var wrapped []int
		lines := 0
		for i := 0; spare > 0 && i < len(views); i++ {
			v := views[i]
			if v == nil || v.kind != viewLine {
				continue
			}
			natural := messageText(messages[i].Message, false, math.Inf(1))
			if len(v.label.Lines) <= len(natural.Lines) {
				continue
			}
			wrapped = append(wrapped, i)
			lines += len(v.label.Lines)
			lo, hi := v.a, v.b
			if lo > hi {
				lo, hi = hi, lo
			}
			stretch[lo]++
			stretch[hi]--
			short := (natural.Width - (cols[hi].x - cols[lo].x - 2*msgPad - actW)) / float64(hi-lo)
			for g := lo; g < hi; g++ {
				if short > want[g] {
					want[g] = short
				}
			}
		}
		active := 0
		crossed := 0
		for i := 0; i < len(gaps); i++ {
			active += stretch[i]
			if active > 0 {
				stretch[i] = 1
			} else {
				stretch[i] = 0
			}
			crossed += stretch[i]
		}
		if crossed > 0 {
			before := make([]float64, len(gaps))
			copy(before, gaps)
			spread := func(share func(g int) float64) []int {
				for g := 0; g < len(gaps); g++ {
					gaps[g] = before[g] + share(g)
				}
				layout()
				res := make([]int, len(wrapped))
				for k, wi := range wrapped {
					res[k] = len(views[wi].label.Lines)
				}
				return res
			}
			sumInts := func(cs []int) int {
				s := 0
				for _, c := range cs {
					s += c
				}
				return s
			}
			even := func(g int) float64 {
				return (float64(stretch[g]) * spare) / float64(crossed)
			}
			counts := spread(even)
			missing := 0.0
			for _, w := range want {
				missing += w
			}
			needsFn := func(g int) float64 {
				return (want[g] * (spare - 0.01)) / missing
			}
			anyWider := false
			if missing > 0 {
				for g := range gaps {
					if needsFn(g) > even(g) {
						anyWider = true
						break
					}
				}
			}
			if byNeed && crossed > 1 && missing > 0 && anyWider {
				first := counts
				counts = spread(needsFn)
				allLE := true
				for k, n := range counts {
					if n > first[k] {
						allLE = false
						break
					}
				}
				uneven = sumInts(counts) < sumInts(first) && allLE
				if !uneven {
					counts = spread(even)
				}
			}
			grown = sumInts(counts) < lines
			if !grown {
				copy(gaps, before)
				layout()
			}
		}
	}

	// Vertical placement, top to bottom.
	boxTitleH := 0.0
	for _, run := range runs {
		if run.title.Height > boxTitleH {
			boxTitleH = run.title.Height
		}
	}
	boxTop := 0.0
	if len(runs) > 0 {
		boxTop = boxPad
		if boxTitleH > 0 {
			boxTop += boxTitleH + 4
		}
	}
	rowH := 0.0
	for _, col := range cols {
		if col.createAt < 0 && col.size.h > rowH {
			rowH = col.size.h
		}
	}
	headBottom := boxTop + rowH
	for _, col := range cols {
		col.top = headBottom - col.size.h
		col.lifeStart = headBottom
	}

	xs := make([]float64, len(cols))
	for i, col := range cols {
		xs[i] = col.x
	}
	crosses := func(x0, x1 float64) bool {
		lo, hi := 0, len(xs)
		for lo < hi {
			mid := (lo + hi) >> 1
			if xs[mid] <= x0 {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		return lo < len(xs) && xs[lo] < x1
	}

	var stack []*seqFrame
	inks := make(map[string]string)
	inkKnown := make(map[string]bool)
	inkOf := func(fill string) string {
		if fill == "" {
			return ""
		}
		if inkKnown[fill] {
			return inks[fill]
		}
		c := svg.Ink(svg.ResolveStyle([]string{"fill:" + fill}).Shape, "")
		inks[fill] = c
		inkKnown[fill] = true
		return c
	}
	inkOn := func(fill string) string {
		c := inkOf(fill)
		if c == "" {
			return ""
		}
		return ` fill="` + c + `"`
	}
	fillUnder := func(l, r float64) string {
		for k := len(stack) - 1; k >= 0; k-- {
			if stack[k].kind == "rect" {
				return stack[k].fill
			}
		}
		for _, run := range runs {
			x0, x1 := boxEdges(run)
			if l >= x0 && r <= x1 {
				return run.box.Fill
			}
		}
		return ""
	}
	under := func(l, r float64) string {
		return inkOn(fillUnder(l, r))
	}
	backed := func(label text.Label, cx, cy float64, frame bool) string {
		if label.Width == 0 {
			return ""
		}
		l := cx - label.Width/2
		plate := crosses(l, l+label.Width)
		back := ""
		if plate {
			back = `<rect x="` + svg.Num(l-3) + `" y="` + svg.Num(cy-label.Height/2+2) + `" width="` + svg.Num(label.Width+6) + `" height="` + svg.Num(label.Height-4) + `" rx="3" fill="var(--_bg)" stroke="none"/>`
		}
		fill := ""
		if !plate {
			fill = under(l, l+label.Width)
		}
		attrs := fill
		if frame {
			if fill == "" {
				fill = ` fill="var(--_m)"`
			}
			attrs = ` class="pele-frame-label"` + fill + ` stroke="none"`
		}
		return back + svg.LabelSVG(label, cx, cy, attrs, icons)
	}
	leftEdge := func(col *column, extra int) float64 {
		if len(col.activations)+extra > 0 {
			return col.x - actW/2
		}
		return col.x
	}
	rightEdge := func(col *column, extra int) float64 {
		depth := len(col.activations) + extra
		if depth > 0 {
			return col.x + actW/2 + float64(depth-1)*actStep
		}
		return col.x
	}

	var rectsOut []string
	var activationsOut []string
	framesOut, edgesOut, labelsOut, notesOut, actorsOut, crossesOut := svg.NewLayer(rc), svg.NewLayer(rc), svg.NewLayer(rc), svg.NewLayer(rc), svg.NewLayer(rc), svg.NewLayer(rc)

	endActivation := func(col *column, end float64) float64 {
		lastIdx := len(col.activations) - 1
		start := col.activations[lastIdx]
		col.activations = col.activations[:lastIdx]
		bottom := math.Max(end, start+actMin)
		x := col.x - actW/2 + float64(len(col.activations))*actStep
		extend(x, x+actW)
		activationsOut = append(activationsOut,
			`<rect class="pele-activation" data-id="`+svg.EscText(col.id)+`" x="`+svg.Num(x)+`" y="`+svg.Num(start)+`" width="`+strconv.Itoa(int(actW))+`" height="`+svg.Num(bottom-start)+`" rx="2"/>`)
		return bottom
	}
	destroy := func(col *column, lineY float64) float64 {
		cx := col.x
		cy := lineY + 16
		col.lifeEnd = cy
		crossesOut.Element("path", ` class="pele-destroy" data-id="`+svg.EscText(col.id)+`" d="M`+svg.Num(cx-6)+`,`+svg.Num(cy-6)+`L`+svg.Num(cx+6)+`,`+svg.Num(cy+6)+`M`+svg.Num(cx+6)+`,`+svg.Num(cy-6)+`L`+svg.Num(cx-6)+`,`+svg.Num(cy+6)+`"`)
		return cy + 6
	}
	actorSVG := func(col *column, top float64, footer bool) string {
		cls := ""
		if v, ok := col.actor.Properties.Get("class"); ok {
			if s, ok := v.(string); ok {
				cls = svg.ClassNames(s)
			}
		}
		footCls := ""
		if footer {
			footCls = " pele-actor-footer"
		}
		ink := ""
		if isFigure(col.kind) && col.actor.Box != nil {
			ink = inkOn(col.actor.Box.Fill)
		}
		return `<g class="pele-node pele-actor pele-actor-` + col.kind + footCls + cls + `" data-id="` + svg.EscText(col.id) + `">` +
			drawActor(col.kind, col.x, top, col.size, col.label, icons, ink) + `</g>`
	}
	badge := func(i int, cx, cy, w float64) string {
		return `<g class="pele-sequence-number"><rect x="` + svg.Num(cx-w/2) + `" y="` + svg.Num(cy-badgeH/2) + `" width="` + svg.Num(w) + `" height="` + strconv.Itoa(int(badgeH)) + `" rx="` + svg.Num(badgeH/2) + `" fill="var(--_l)" stroke="none"/><text x="` + svg.Num(cx) + `" y="` + svg.Num(cy+tiny*0.35) + `" text-anchor="middle" font-size="` + svg.Num(tiny) + `" fill="var(--_bg)" stroke="none">` + svg.Esc(jsstr.FormatNumber(nums.index[i])) + `</text></g>`
	}

	y := headBottom + 6
	for i, m := range messages {
		typ := m.Type
		view := views[i]
		frame := frames[i]

		if m.HasType && typ == lineActiveStart {
			if m.HasFrom {
				if colIdx, ok := colOf[m.From]; ok {
					cols[colIdx].activations = append(cols[colIdx].activations, y)
				}
			}
		} else if m.HasType && typ == lineActiveEnd {
			if m.HasFrom {
				if colIdx, ok := colOf[m.From]; ok && len(cols[colIdx].activations) > 0 {
					y = math.Max(y, endActivation(cols[colIdx], y))
				}
			}
		} else if frame != nil && frame.dividers[0] == i {
			stack = append(stack, frame)
			if frame.kind == "rect" {
				frame.top = y + 8
				y = frame.top
			} else {
				frame.top = y + 12
				y = frame.top + math.Max(tabH, frame.title.Height+2)
			}
		} else if frame != nil {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			bottom := y + 12
			x := svg.Num(frame.x0)
			w := svg.Num(frame.x1 - frame.x0)
			if frame.kind == "rect" {
				fill := ""
				if frame.fill != "" {
					fill = svg.ResolveStyle([]string{"fill:" + frame.fill}).Shape
				}
				attrs := fill
				if fill == "" {
					attrs = ` fill-opacity="0.5"`
				}
				rectsOut = append(rectsOut, `<rect class="pele-rect" x="`+x+`" y="`+svg.Num(frame.top)+`" width="`+w+`" height="`+svg.Num(bottom-frame.top)+`"`+svg.ApplyRounded(attrs)+`/>`)
			} else {
				var inner strings.Builder
				inner.WriteString(`<rect x="` + x + `" y="` + svg.Num(frame.top) + `" width="` + w + `" height="` + svg.Num(bottom-frame.top) + `" fill="none"` + svg.Rounded + `/>`)
				for k, dy := range frame.dividerY {
					lbl := frame.dividerLabels[k]
					inner.WriteString(`<path d="M` + x + `,` + svg.Num(dy) + `H` + svg.Num(frame.x1) + `"` + dashAttr + `/>`)
					inner.WriteString(backed(lbl, frame.x0+8+lbl.Width/2, dy+2+lbl.Height/2, true))
				}
				inner.WriteString(`<rect x="` + x + `" y="` + svg.Num(frame.top) + `" width="` + svg.Num(frame.tabW) + `" height="` + strconv.Itoa(int(tabH)) + `" fill="var(--_s)"` + svg.Rounded + `/>`)
				inner.WriteString(`<text class="pele-frame-kind" x="` + svg.Num(frame.x0+frame.tabW/2) + `" y="` + svg.Num(frame.top+tabH/2+tiny*0.35) + `" text-anchor="middle" font-size="` + svg.Num(tiny) + `" font-weight="var(--_hw)" fill="var(--_m)" stroke="none">` + frame.kind + `</text>`)
				inner.WriteString(backed(frame.title, frame.x0+frame.tabW+8+frame.title.Width/2, frame.top+math.Max(tabH, frame.title.Height)/2, true))
				framesOut.Begin(` class="pele-frame pele-frame-` + frame.kind + `"`)
				framesOut.Raw(inner.String())
				framesOut.End()
			}
			y = bottom
		} else if m.HasType && (typ == lineAltElse || typ == lineParAnd || typ == lineCriticalOption) {
			if len(stack) > 0 {
				cur := stack[len(stack)-1]
				lbl := cur.dividerLabels[len(cur.dividerY)]
				cur.dividerY = append(cur.dividerY, y+12)
				y += 12 + lbl.Height
			}
		} else if view != nil && view.kind == viewNote {
			a := cols[view.a]
			h := view.label.Height + 2*math.Max(4, notePad-4)
			top := y + 10
			x := view.x
			if m.Placement == placeRightOf {
				x += rightEdge(a, 0) - a.x
			} else if m.Placement == placeLeftOf {
				x += leftEdge(a, 0) - a.x
			}
			extend(x, x+view.w)
			notesOut.Begin(` class="pele-note" data-id="i` + svg.EscText(m.ID) + `"`)
			notesOut.Rect(x, top, view.w, h, 0, svg.Rounded)
			notesOut.Label(view.label, x+view.w/2, top+h/2, ` class="pele-label" stroke="none" fill="var(--_fg)"`, icons)
			notesOut.End()
			y = top + h
		} else if view != nil {
			st := lineStyles[typ]
			a := cols[view.a]
			b := cols[view.b]
			label := view.label
			bw := badgeWidth(i)
			starting := 0
			for k := i + 1; k < count; k++ {
				t := messages[k].Type
				if messages[k].HasType && t == lineActiveStart {
					if messages[k].To == "" && messages[k].From == m.To {
						starting++
					} else if messages[k].From == m.To {
						starting++
					}
				} else if !messages[k].HasType || (t != lineActiveEnd && t != lineCentralConnection && t != lineCentralConnectionReverse) {
					break
				}
			}
			up := -1.0
			if st.bottom {
				up = 1.0
			}
			attrs := ""
			if st.dotted {
				attrs = dashAttr
			}
			cc := m.CentralConnection
			circleTo := cc == lineCentralConnection || cc == lineCentralConnectionDual
			circleFrom := cc == lineCentralConnectionReverse || cc == lineCentralConnectionDual
			lineInk := ""
			color := "var(--_l)"
			circle := func(cx, cy float64) string {
				return `<circle class="pele-central" cx="` + svg.Num(cx) + `" cy="` + svg.Num(cy) + `" r="` + strconv.Itoa(int(centralR)) + `" fill="` + color + `" stroke="none"/>`
			}
			tailAtEnd := st.atStart && !st.atEnd
			headTrim := headTrimLen(st.head)
			var inner strings.Builder
			var lineY float64

			if view.kind == viewSelf {
				top := y + msgGap + math.Max(0, (label.Height-selfH)/2)
				bottom := top + selfH
				x0 := rightEdge(a, 0)
				if circleFrom {
					x0 = a.x + centralR
				}
				x1 := rightEdge(a, starting)
				if circleTo {
					x1 = a.x + centralR
				}
				out := math.Max(x0, x1) + selfW + bw/2
				lineInk = inkOf(fillUnder(a.x, out))
				if lineInk != "" {
					color = lineInk
				}
				if circleFrom {
					inner.WriteString(circle(a.x, top))
				}
				if circleTo {
					inner.WriteString(circle(a.x, bottom))
				}
				if bw > 0 {
					if tailAtEnd {
						inner.WriteString(badge(i, x1, bottom, bw))
						x1 += bw / 2
					} else {
						inner.WriteString(badge(i, x0, top, bw))
						x0 += bw / 2
					}
				}
				heads := ""
				if st.atStart {
					heads += drawHead(st.head, x0, top, -1, up, color)
				}
				if st.atEnd {
					heads += drawHead(st.head, x1, bottom, -1, -up, color)
				}
				fromX := x0
				if st.atStart {
					fromX += headTrim
				}
				toX := x1
				if st.atEnd {
					toX += headTrim
				}
				fromStr := svg.Num(fromX)
				toStr := svg.Num(toX)
				var d string
				if rightAngles {
					d = `M` + fromStr + `,` + svg.Num(top) + `H` + svg.Num(out) + `V` + svg.Num(bottom) + `H` + toStr
				} else {
					d = `M` + fromStr + `,` + svg.Num(top) + `H` + svg.Num(out-6) + `A6,6 0 0 1 ` + svg.Num(out) + `,` + svg.Num(top+6) + `V` + svg.Num(bottom-6) + `A6,6 0 0 1 ` + svg.Num(out-6) + `,` + svg.Num(bottom) + `H` + toStr
				}
				rest := inner.String()
				inner.Reset()
				inner.WriteString(`<path d="` + d + `"` + attrs + `/>` + heads + rest)
				extend(a.x, out+8+label.Width)
				if label.Width > 0 {
					labelsOut.Begin(` class="pele-edge-label" data-id="i` + svg.EscText(m.ID) + `"`)
					labelsOut.Label(label, out+8+label.Width/2, (top+bottom)/2, under(out+8, out+8+label.Width), icons)
					labelsOut.End()
				}
				lineY = math.Max(bottom, (top+bottom)/2+label.Height/2)
			} else {
				dir := -1.0
				if b.x > a.x {
					dir = 1.0
				}
				creating := b.createAt == i
				lineInk = inkOf(fillUnder(math.Min(a.x, b.x), math.Max(a.x, b.x)))
				if lineInk != "" {
					color = lineInk
				}
				lblNeed := 6.0
				if label.Height > 0 {
					lblNeed = label.Height + 2
				}
				createNeed := 0.0
				if creating {
					createNeed = b.size.h/2 - msgGap + 6
				}
				lineY = y + msgGap + math.Max(lblNeed, createNeed)
				x0 := leftEdge(a, 0)
				if dir > 0 {
					x0 = rightEdge(a, 0)
				}
				x1 := rightEdge(b, starting)
				if dir > 0 {
					x1 = leftEdge(b, starting)
				}
				if creating {
					b.top = lineY - b.size.h/2
					b.lifeStart = b.top + b.size.h
					off := b.size.w/2 + 1
					if isFigure(b.kind) {
						off = 18
					}
					x1 = b.x - dir*off
				}
				if circleFrom {
					inner.WriteString(circle(a.x, lineY))
					x0 = a.x + dir*centralR
				}
				if circleTo {
					inner.WriteString(circle(b.x, lineY))
					x1 = b.x - dir*centralR
				}
				if bw > 0 {
					if tailAtEnd {
						cx := x1
						if circleTo {
							cx = x1 - dir*(bw/2+2)
						}
						inner.WriteString(badge(i, cx, lineY, bw))
						x1 = cx - (dir*bw)/2
					} else {
						cx := x0
						if circleFrom {
							cx = x0 + dir*(bw/2+2)
						}
						inner.WriteString(badge(i, cx, lineY, bw))
						x0 = cx + (dir*bw)/2
					}
				}
				heads := ""
				if st.atStart {
					heads += drawHead(st.head, x0, lineY, -dir, up*dir, color)
				}
				if st.atEnd {
					heads += drawHead(st.head, x1, lineY, dir, up*dir, color)
				}
				fromX := x0
				if st.atStart {
					fromX += dir * headTrim
				}
				toX := x1
				if st.atEnd {
					toX -= dir * headTrim
				}
				rest := inner.String()
				inner.Reset()
				inner.WriteString(`<path d="M` + svg.Num(fromX) + `,` + svg.Num(lineY) + `H` + svg.Num(toX) + `"` + attrs + `/>` + heads + rest)
				if label.Width > 0 {
					l := math.Min(x0, x1)
					r := math.Max(x0, x1)
					cx := (l + r) / 2
					if align < 0 {
						cx = l + msgPad + label.Width/2
					} else if align > 0 {
						cx = r - msgPad - label.Width/2
					}
					extend(cx-label.Width/2, cx+label.Width/2)
					labelsOut.Begin(` class="pele-edge-label" data-id="i` + svg.EscText(m.ID) + `"`)
					labelsOut.Raw(backed(label, cx, lineY-4-label.Height/2, false))
					labelsOut.End()
				}
				if creating {
					y = lineY + b.size.h/2 - 6
				}
			}
			strokeAttr := ""
			if lineInk != "" {
				strokeAttr = ` stroke="` + lineInk + `"`
			}
			edgesOut.Begin(` class="pele-edge pele-message" data-id="i` + svg.EscText(m.ID) + `"` + strokeAttr)
			edgesOut.Raw(inner.String())
			edgesOut.End()
			y = math.Max(y, lineY)
			if a.destroyAt == i {
				y = math.Max(y, destroy(a, lineY))
			}
			if b.destroyAt == i && b != a {
				y = math.Max(y, destroy(b, lineY))
			}
		}
	}

	y += 20
	for _, col := range cols {
		for len(col.activations) > 0 {
			endActivation(col, y)
		}
	}
	bottom := y
	if mirror {
		footH := 0.0
		for _, col := range cols {
			if col.lifeEnd >= 0 {
				continue
			}
			if col.size.h > footH {
				footH = col.size.h
			}
			actorsOut.Raw(actorSVG(col, y, true))
		}
		bottom = y + footH
	}
	lifelines := svg.NewLayer(rc)
	for _, col := range cols {
		actorsOut.Raw(actorSVG(col, col.top, false))
		end := y
		if col.lifeEnd >= 0 {
			end = col.lifeEnd
		}
		if end > col.lifeStart {
			lifelines.Element("path", ` class="pele-lifeline" data-id="`+svg.EscText(col.id)+`" d="M`+svg.Num(col.x)+`,`+svg.Num(col.lifeStart)+`V`+svg.Num(end)+`"`)
		}
	}

	boxesOut := svg.NewLayer(rc)
	for _, run := range runs {
		x0, x1 := boxEdges(run)
		fill := ""
		if run.box.Fill != "transparent" {
			fill = svg.ResolveStyle([]string{"fill:" + run.box.Fill}).Shape
		}
		attrs := fill
		if fill == "" {
			attrs = ` fill-opacity="0.5"`
		}
		dataID := ""
		if run.box.HasName {
			dataID = ` data-id="` + svg.EscText(run.box.Name) + `"`
		}
		lblFill := inkOn(run.box.Fill)
		if lblFill == "" {
			lblFill = ` fill="var(--_m)"`
		}
		boxesOut.Begin(` class="pele-cluster pele-box"` + dataID)
		boxesOut.Element("rect", ` x="`+svg.Num(x0)+`" y="0" width="`+svg.Num(x1-x0)+`" height="`+svg.Num(bottom+boxPad)+`" fill="var(--_a)" stroke="var(--_b)"`+svg.ApplyRounded(attrs))
		boxesOut.Label(run.title, (x0+x1)/2, boxPad/2+2+run.title.Height/2, ` class="pele-cluster-label"`+lblFill, icons)
		boxesOut.End()
	}
	if len(runs) > 0 {
		bottom += boxPad
	}

	minY := 0.0
	titleOut := ""
	room := common.TitleRoom(rc)
	tMaxW := math.Inf(1)
	if tight {
		tMaxW = room
	}
	plainTitle := svg.TitleLabel(db.Title, db.HasTitle, measurer, size, tMaxW, rc)
	title := plainTitle
	if tight {
		title = common.BreakLabel(plainTitle, measurer, math.Max(120, room))
	}
	if minX > maxX {
		extend(0, math.Max(title.Width, 40))
	}
	if title.Width > 0 {
		cx := (minX + maxX) / 2
		extend(cx-title.Width/2, cx+title.Width/2)
		minY = -title.Height - 12
		titleOut = svg.LabelSVG(title, cx, minY+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, icons)
	}

	width := int(math.Ceil(maxX - minX + 2*pad))
	if grown && float64(width) > rc.Options.MaxWidth {
		nextHold := float64(width) - math.Floor(rc.Options.MaxWidth)
		if uneven {
			nextHold = hold
		} else if hold > 0 {
			nextHold = math.Inf(1)
		}
		return drawSequence(db, config, rc, tight, nextHold, false)
	}
	height := int(math.Ceil(bottom - minY + 2*pad))

	content := svg.NewLayer(rc)
	content.Begin(` transform="translate(` + svg.Num(pad-minX) + `,` + svg.Num(pad-minY) + `)"`)
	content.Raw(titleOut)
	if boxesOut.Len() > 0 {
		content.Group(` class="pele-boxes" font-size="`+svg.Num(small)+`"`, boxesOut)
	}
	if len(rectsOut) > 0 {
		content.Begin(` class="pele-rects" fill="var(--_a)"`)
		for i := len(rectsOut) - 1; i >= 0; i-- {
			content.Raw(rectsOut[i])
		}
		content.End()
	}
	if lifelines.Len() > 0 {
		content.Group(` class="pele-lifelines" fill="none" stroke="var(--_b)"`, lifelines)
	}
	if len(activationsOut) > 0 {
		content.Begin(` class="pele-activations" fill="var(--_s)" stroke="var(--_b)"`)
		for i := len(activationsOut) - 1; i >= 0; i-- {
			content.Raw(activationsOut[i])
		}
		content.End()
	}
	if framesOut.Len() > 0 {
		content.Group(` class="pele-frames" font-size="`+svg.Num(small)+`" stroke="var(--_b)"`, framesOut)
	}
	if edgesOut.Len() > 0 {
		content.Group(` class="pele-edges" fill="none" stroke="var(--_l)" stroke-linecap="round"`, edgesOut)
	}
	if crossesOut.Len() > 0 {
		content.Group(` class="pele-destroys" fill="none" stroke="var(--_l)" stroke-width="1.5" stroke-linecap="round"`, crossesOut)
	}
	if labelsOut.Len() > 0 {
		monoAttr := ""
		if monospaced {
			monoAttr = ` font-family="` + svg.FontMono + `"`
		}
		content.Group(` class="pele-edge-labels" font-size="`+svg.Num(small)+`"`+monoAttr, labelsOut)
	}
	if notesOut.Len() > 0 {
		content.Group(` class="pele-notes" font-size="`+svg.Num(small)+`" fill="var(--_a)" stroke="var(--_b)"`, notesOut)
	}
	if actorsOut.Len() > 0 {
		content.Group(` class="pele-nodes"`, actorsOut)
	}
	content.End()

	acc := svg.Accessible{AccTitle: db.AccTitle, AccDescr: db.AccDescr}
	return content.Document(string(core.TypeSequence), width, height, size, rc, acc, nil)
}
