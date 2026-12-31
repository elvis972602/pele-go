package git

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

const (
	gitDot      = 7.0
	gitStep     = 44.0
	gitLane     = 44.0
	gitCurve    = 36.0
	gitGap      = 8.0
	gitLabelGap = 20.0
	gitTail     = 20.0
	gitNotch    = 7.0
	gitTagGap   = 6.0
)

var (
	gitHalf    = math.Sqrt2 / 2
	gitClasses = []string{"normal", "reverse", "highlight", "merge", "cherry-pick"}
)

type commitView struct {
	commit *GitCommit
	index  int
	lane   int
	m      float64
	label  *text.Label
	tags   []text.Label
}

func gitFlag(config core.Config, key string, fallback bool) bool {
	gitCfg := types.ConfigRecord(config, "gitGraph")
	if b, ok := types.ConfigBool(gitCfg, key); ok {
		return b
	}
	return fallback
}

func tagWidth(tag text.Label) float64 {
	return gitNotch + 4 + tag.Width + 6
}

func symbolSVG(typ int, x, y float64, color string) string {
	at := `cx="` + svg.Num(x) + `" cy="` + svg.Num(y) + `"`
	if typ == commitHighlight {
		return `<rect x="` + svg.Num(x-gitDot-1) + `" y="` + svg.Num(y-gitDot-1) + `" width="` + strconv.Itoa(int(2*gitDot+2)) + `" height="` + strconv.Itoa(int(2*gitDot+2)) + `" rx="2" fill="` + color + `"/>`
	}
	if typ == commitMerge {
		return `<circle ` + at + ` r="` + strconv.Itoa(int(gitDot-1)) + `" fill="var(--_bg)" stroke="` + color + `" stroke-width="2"/><circle ` + at + ` r="2.5" fill="` + color + `"/>`
	}
	dot := `<circle ` + at + ` r="` + strconv.Itoa(int(gitDot)) + `" fill="` + color + `"/>`
	if typ == commitReverse {
		return dot +
			`<path d="M` + svg.Num(x-3) + `,` + svg.Num(y-3) + `l6,6M` + svg.Num(x-3) + `,` + svg.Num(y+3) + `l6,-6" fill="none" stroke="var(--_bg)" stroke-width="1.5" stroke-linecap="round"/>`
	}
	if typ == commitCherryPick {
		return dot +
			`<path d="M` + svg.Num(x-2.6) + `,` + svg.Num(y+1) + `L` + svg.Num(x+0.8) + `,` + svg.Num(y-4.2) + `L` + svg.Num(x+2.6) + `,` + svg.Num(y+1) + `" fill="none" stroke="var(--_bg)" stroke-linejoin="round"/>` +
			`<circle cx="` + svg.Num(x-2.6) + `" cy="` + svg.Num(y+2.2) + `" r="1.8" fill="var(--_bg)"/>` +
			`<circle cx="` + svg.Num(x+2.6) + `" cy="` + svg.Num(y+2.2) + `" r="1.8" fill="var(--_bg)"/>`
	}
	return dot
}

func renderGit(model *Model, config core.Config, rc *types.RenderContext) core.Rendered {
	if model.Direction != dirLR {
		return drawGit(model, config, rc, model.Direction)
	}
	return common.TurnToFit(rc, func(down bool) core.Rendered {
		dir := dirLR
		if down {
			dir = dirTB
		}
		return drawGit(model, config, rc, dir)
	})
}

func drawGit(model *Model, config core.Config, rc *types.RenderContext, direction GitDirection) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.75)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()

	showBranches := gitFlag(config, "showBranches", true)
	showCommitLabel := gitFlag(config, "showCommitLabel", true)
	rotate := gitFlag(config, "rotateCommitLabel", true)
	parallel := gitFlag(config, "parallelCommits", false)
	vertical := direction != dirLR
	flip := direction == dirBT

	laneOf := make(map[string]int, len(model.Lanes))
	for i, name := range model.Lanes {
		laneOf[name] = i
	}
	laneCount := len(model.Lanes)
	medium := jsmath.Round(size * 0.875)
	names := make([]text.Label, laneCount)
	for i, name := range model.Lanes {
		raw := ""
		if showBranches {
			raw = name
		}
		names[i] = common.PlainLabel(raw, raw != "", measurer, medium, 4000, 0, rc)
	}

	sortedCommits := make([]*GitCommit, 0, model.Commits.Len())
	for _, e := range model.Commits.Entries() {
		sortedCommits = append(sortedCommits, e.Value)
	}
	sort.Slice(sortedCommits, func(i, j int) bool {
		return sortedCommits[i].Seq < sortedCommits[j].Seq
	})

	views := make([]*commitView, 0, len(sortedCommits))
	byID := make(map[string]*commitView, len(sortedCommits))
	for _, commit := range sortedCommits {
		labelled := showCommitLabel &&
			commit.Type != commitCherryPick &&
			(commit.Type != commitMerge || commit.CustomID)
		var tags []text.Label
		for _, tag := range commit.Tags {
			lbl := common.PlainLabel(tag, true, measurer, small, 4000, 0, rc)
			if len(lbl.Lines) > 0 {
				tags = append(tags, lbl)
			}
		}
		var lblPtr *text.Label
		if labelled {
			lbl := common.PlainLabel(commit.ID, true, measurer, small, 4000, 0, rc)
			lblPtr = &lbl
		}
		v := &commitView{
			commit: commit,
			index:  len(views),
			lane:   laneOf[commit.Branch],
			label:  lblPtr,
			tags:   tags,
		}
		views = append(views, v)
		byID[commit.ID] = v
	}

	half := make([]float64, len(views))
	tagHalf := make([]float64, len(views))
	lo := make([]float64, laneCount)
	hi := make([]float64, laneCount)
	for i := 0; i < laneCount; i++ {
		lo[i] = gitDot
		hi[i] = gitDot
	}
	for k, v := range views {
		tagsMain := 0.0
		tagsCross := 0.0
		for _, tag := range v.tags {
			w := tagWidth(tag)
			if vertical {
				tagsMain = math.Max(tagsMain, tag.Height)
				tagsCross += w + 4
			} else {
				tagsMain = math.Max(tagsMain, w)
				tagsCross += tag.Height + 3
			}
		}
		labelMain := 0.0
		labelCross := 0.0
		if v.label != nil && len(v.label.Lines) > 0 {
			if rotate {
				labelCross = 3 + gitHalf*(v.label.Width+v.label.Height)
			} else {
				if vertical {
					labelMain = v.label.Height
					labelCross = 6 + v.label.Width
				} else {
					labelMain = v.label.Width
					labelCross = 6 + v.label.Height
				}
			}
		}
		half[k] = math.Max(gitDot, math.Max(tagsMain/2, labelMain/2))
		tagHalf[k] = tagsMain / 2
		tagSide := gitDot
		if len(v.tags) > 0 {
			tagSide += gitTagGap + tagsCross
		}
		labelSide := gitDot + labelCross
		lane := v.lane
		if vertical {
			lo[lane] = math.Max(lo[lane], labelSide)
			hi[lane] = math.Max(hi[lane], tagSide)
		} else {
			lo[lane] = math.Max(lo[lane], tagSide)
			hi[lane] = math.Max(hi[lane], labelSide)
		}
	}

	lead := make([]float64, len(views))
	if !vertical {
		for k, v := range views {
			if tagHalf[k] == 0 {
				continue
			}
			for _, id := range v.commit.Parents {
				parent, ok := byID[id]
				if ok && parent.lane < v.lane {
					lead[k] = tagHalf[k] + 4
				}
			}
		}
	}
	space := func(p, k int) float64 {
		s := math.Max(gitStep, half[p]+half[k]+gitGap)
		if lead[k] > 0 {
			s = math.Max(s, half[p]+gitCurve+lead[k])
		}
		return s
	}

	for k, v := range views {
		if !parallel {
			if k == 0 {
				v.m = 0
			} else {
				v.m = views[k-1].m + space(k-1, k)
			}
			continue
		}
		m := 0.0
		for _, id := range v.commit.Parents {
			parent, ok := byID[id]
			if !ok || parent.index >= k {
				continue
			}
			m = math.Max(m, parent.m+space(parent.index, k))
		}
		v.m = m
	}
	end := 0.0
	for _, v := range views {
		if v.m > end {
			end = v.m
		}
	}

	cross := make([]float64, laneCount)
	for i := 0; i < laneCount; i++ {
		name := names[i]
		reach := 0.0
		if len(name.Lines) > 0 {
			if vertical {
				reach = name.Width/2 + 8
			} else {
				reach = name.Height/2 + 2
			}
		}
		lo[i] = math.Max(lo[i], reach)
		hi[i] = math.Max(hi[i], reach)
		if i > 0 {
			cross[i] = cross[i-1] + math.Max(gitLane, hi[i-1]+lo[i]+gitGap)
		}
	}

	px := func(m, c float64) float64 {
		if vertical {
			return c
		}
		return m
	}
	py := func(m, c float64) float64 {
		if vertical {
			if flip {
				return -m
			}
			return m
		}
		return c
	}
	point := func(m, c float64) string {
		return svg.Num(px(m, c)) + "," + svg.Num(py(m, c))
	}

	minX := math.Inf(1)
	minY := math.Inf(1)
	maxX := math.Inf(-1)
	maxY := math.Inf(-1)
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

	branches := svg.NewLayer(rc)
	if showBranches {
		for i := 0; i < laneCount; i++ {
			name := names[i]
			color := svg.SeriesColor(i)
			c := cross[i]
			w := name.Width + 16
			h := name.Height + 4
			from := -gitLabelGap
			if len(name.Lines) > 0 {
				if vertical {
					from = -gitLabelGap - h
				} else {
					from = -gitLabelGap - w
				}
			}
			mid := h / 2
			if !vertical {
				mid = w / 2
			}
			cx := px(from+mid, c)
			cy := py(from+mid, c)
			grow(px(-gitLabelGap, c), py(-gitLabelGap, c), px(-gitLabelGap, c), py(-gitLabelGap, c))
			grow(px(end+gitTail, c), py(end+gitTail, c), px(end+gitTail, c), py(end+gitTail, c))
			branches.Begin(` class="pele-branch" data-id="` + svg.EscText(model.Lanes[i]) + `"`)
			branches.Element("path", ` class="pele-lane" d="M`+point(-gitLabelGap, c)+`L`+point(end+gitTail, c)+`" stroke="`+color+`" stroke-dasharray="2 4"`)
			if len(name.Lines) > 0 {
				grow(cx-w/2, cy-h/2, cx+w/2, cy+h/2)
				ink := svg.SeriesInkFill(rc, i)
				if ink == "" {
					ink = ` fill="var(--_bg)"`
				}
				branches.Rect(cx-w/2, cy-h/2, w, h, 0, ` fill="`+color+`"`+svg.Rounded)
				branches.Label(name, cx, cy, ` class="pele-label"`+ink, rc.Icons)
			}
			branches.End()
		}
	}

	taken := make([][]float64, laneCount)
	for _, v := range views {
		taken[v.lane] = append(taken[v.lane], v.m)
	}
	if parallel {
		for _, list := range taken {
			sort.Float64s(list)
		}
	}
	busy := func(lane int, from, to float64) bool {
		list := taken[lane]
		low, high := 0, len(list)
		for low < high {
			mid := (low + high) >> 1
			if list[mid] <= from {
				low = mid + 1
			} else {
				high = mid
			}
		}
		return low < len(list) && list[low] < to
	}

	curves, lines := svg.NewLayer(rc), svg.NewLayer(rc)
	for _, v := range views {
		commit := v.commit
		c2 := cross[v.lane]
		m2 := v.m
		for j, pid := range commit.Parents {
			parent, ok := byID[pid]
			if !ok || parent == v {
				continue
			}
			c1 := cross[parent.lane]
			m1 := parent.m
			if parent.lane == v.lane {
				lines.Element("path", ` class="pele-edge" d="M`+point(m1, c1)+`L`+point(m2, c2)+`" stroke="`+svg.SeriesColor(v.lane)+`"`)
				continue
			}
			merged := j > 0 && commit.Type == commitMerge
			picked := j > 0 && !merged
			d := `M` + point(m1, c1)
			if m2 <= m1 {
				mid := (m1 + m2) / 2
				d += `C` + point(mid, c1) + ` ` + point(mid, c2) + ` ` + point(m2, c2)
			} else if !merged && !busy(v.lane, m1, m2) {
				s := math.Min(gitCurve, m2-m1)
				d += `C` + point(m1+s/2, c1) + ` ` + point(m1+s/2, c2) + ` ` + point(m1+s, c2) + `L` + point(m2, c2)
			} else {
				to := m2
				if parent.lane < v.lane && m2-lead[v.index] > m1 {
					to = m2 - lead[v.index]
				}
				s := math.Min(gitCurve, to-m1)
				along := c1
				if !merged || busy(parent.lane, m1, m2) {
					if c1 > c2 {
						along = c2 + hi[v.lane] + gitGap/2
					} else {
						along = c2 - lo[v.lane] - gitGap/2
					}
					s = math.Min(gitCurve, (to-m1)/2)
					d += `C` + point(m1+s/2, c1) + ` ` + point(m1+s/2, along) + ` ` + point(m1+s, along)
				}
				d += `L` + point(to-s, along) + `C` + point(to-s/2, along) + ` ` + point(to-s/2, c2) + ` ` + point(to, c2)
				if to < m2 {
					d += `L` + point(m2, c2)
				}
			}
			edgeClass := "pele-edge"
			if merged {
				edgeClass += " pele-edge-merge"
			} else if picked {
				edgeClass += " pele-edge-cherry-pick"
			}
			strokeLane := v.lane
			if merged {
				strokeLane = parent.lane
			}
			dash := ""
			if picked {
				dash = ` stroke-dasharray="4 3"`
			}
			curves.Element("path", ` class="`+edgeClass+`" d="`+d+`" stroke="`+svg.SeriesColor(strokeLane)+`"`+dash)
		}
	}

	commits := svg.NewLayer(rc)
	for _, v := range views {
		commit := v.commit
		x := px(v.m, cross[v.lane])
		y := py(v.m, cross[v.lane])
		typ := commit.Type
		if commit.HasCustom {
			typ = commit.CustomType
		}
		grow(x-gitDot-1, y-gitDot-1, x+gitDot+1, y+gitDot+1)
		var body strings.Builder
		if commit.Type < commitMerge && commit.Message != "" {
			body.WriteString(`<title>` + svg.EscText(commit.Message) + `</title>`)
		}
		body.WriteString(symbolSVG(typ, x, y, svg.SeriesColor(v.lane)))

		if v.label != nil && len(v.label.Lines) > 0 {
			lbl := *v.label
			w := lbl.Width
			h := lbl.Height
			back := func(cx, cy float64) string {
				return `<rect x="` + svg.Num(cx-w/2-2) + `" y="` + svg.Num(cy-h/2+2) + `" width="` + svg.Num(w+4) + `" height="` + svg.Num(h-4) + `" rx="3" fill="var(--_bg)"/>`
			}
			if rotate {
				k := (gitHalf * h) / 2
				ax := x + 3
				ay := y + gitDot + 3 + k
				if vertical {
					ax = x - gitDot - 3 - k
					ay = y
				}
				reach := gitHalf*w + k
				if flip {
					grow(ax-reach, ay-reach, ax+k, ay+k)
				} else {
					grow(ax-reach, ay-k, ax+k, ay+reach)
				}
				angle := "-45"
				if flip {
					angle = "45"
				}
				body.WriteString(`<g class="pele-commit-label" transform="rotate(` + angle + ` ` + svg.Num(ax) + ` ` + svg.Num(ay) + `)">`)
				body.WriteString(back(ax-w/2, ay))
				body.WriteString(svg.LabelSVG(lbl, ax-w/2, ay, "", rc.Icons))
				body.WriteString(`</g>`)
			} else {
				cx := x
				cy := y + gitDot + 6 + h/2
				if vertical {
					cx = x - gitDot - 6 - w/2
					cy = y
				}
				grow(cx-w/2, cy-h/2, cx+w/2, cy+h/2)
				body.WriteString(`<g class="pele-commit-label">` + back(cx, cy) + svg.LabelSVG(lbl, cx, cy, "", rc.Icons) + `</g>`)
			}
		}

		offset := gitDot + gitTagGap
		startT := len(v.tags) - 1
		stepT := -1
		if vertical {
			startT = 0
			stepT = 1
		}
		for t := startT; t >= 0 && t < len(v.tags); t += stepT {
			tag := v.tags[t]
			w := tagWidth(tag)
			h := tag.Height
			left := x - w/2
			cy := y - offset - h/2
			if vertical {
				left = x + offset
				cy = y
				offset += w + 4
			} else {
				offset += h + 3
			}
			grow(left, cy-h/2, left+w, cy+h/2)
			body.WriteString(`<g class="pele-tag">`)
			body.WriteString(`<path d="M` + svg.Num(left) + `,` + svg.Num(cy) + `L` + svg.Num(left+gitNotch) + `,` + svg.Num(cy-h/2) + `H` + svg.Num(left+w) + `V` + svg.Num(cy+h/2) + `H` + svg.Num(left+gitNotch) + `Z" fill="var(--_s)" stroke="var(--_b)" stroke-linejoin="round"/>`)
			body.WriteString(`<circle cx="` + svg.Num(left+gitNotch) + `" cy="` + svg.Num(cy) + `" r="1.5" fill="var(--_b)"/>`)
			body.WriteString(svg.LabelSVG(tag, left+gitNotch+4+tag.Width/2, cy, ` fill="var(--_fg)"`, rc.Icons))
			body.WriteString(`</g>`)
		}

		cls := gitClasses[0]
		if typ >= 0 && typ < len(gitClasses) {
			cls = gitClasses[typ]
		}
		mergeCls := ""
		if commit.Type == commitMerge && typ != commitMerge {
			mergeCls = " pele-commit-merge"
		}
		commits.Begin(` class="pele-commit pele-commit-` + cls + mergeCls + `" data-id="` + svg.EscText(commit.ID) + `"`)
		commits.Raw(body.String())
		commits.End()
	}

	if minX > maxX {
		grow(0, 0, 0, 0)
	}
	title := text.LayoutLabel(model.Title, model.HasTitle, false, measurer, size, 4000, text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 16
	}
	inner := math.Max(maxX-minX, title.Width)
	width := int(math.Ceil(inner + 2*pad))
	height := int(math.Ceil(maxY - minY + titleHeight + 2*pad))
	dx := pad - minX + (inner-(maxX-minX))/2
	dy := pad + titleHeight - minY

	content := svg.NewLayer(rc)
	content.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, rc.Icons)
	content.Begin(` transform="translate(` + svg.Num(dx) + `,` + svg.Num(dy) + `)"`)
	if branches.Len() > 0 {
		content.Group(` class="pele-branches" fill="none" font-size="`+svg.Num(medium)+`"`, branches)
	}
	if curves.Len() > 0 || lines.Len() > 0 {
		content.Begin(` class="pele-edges" fill="none" stroke-width="2" stroke-linecap="round"`)
		content.Append(curves)
		content.Append(lines)
		content.End()
	}
	if commits.Len() > 0 {
		content.Group(` class="pele-commits" font-size="`+svg.Num(small)+`" fill="var(--_m)"`, commits)
	}
	content.End()

	acc := svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}
	return content.Document(string(core.TypeGitGraph), width, height, size, rc, acc, nil)
}
