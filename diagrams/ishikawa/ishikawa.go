// Package ishikawa implements ishikawa diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package ishikawa

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf16"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

// Node is a node in the ishikawa fishbone tree.
type Node struct {
	Text     string
	Children []*Node
}

// Model is a parsed ishikawa diagram.
//
// It corresponds to IshikawaModel and IshikawaDb in upstream Pele.
type Model struct {
	Title   string
	Root    *Node
	stack   []stackEntry
	base    int
	hasBase bool
}

type stackEntry struct {
	level int
	node  *Node
}

func (m *Model) addNode(rawLevel int, txt string) {
	node := &Node{Text: txt}
	if m.Root == nil {
		m.Root = node
		m.stack = []stackEntry{{level: 0, node: node}}
		return
	}
	if !m.hasBase {
		m.base = rawLevel
		m.hasBase = true
	}
	level := rawLevel - m.base + 1
	if level < 1 {
		level = 1
	}
	for len(m.stack) > 1 && m.stack[len(m.stack)-1].level >= level {
		m.stack = m.stack[:len(m.stack)-1]
	}
	parent := m.stack[len(m.stack)-1].node
	parent.Children = append(parent.Children, node)
	m.stack = append(m.stack, stackEntry{level: level, node: node})
}

const (
	tEnd = iota
	tEOF
	tSpaceLine
	tNL
	tIshikawa
	tSpaceList
	tText
)

var tokenNames = [...]string{"$end", "EOF", "SPACELINE", "NL", "ISHIKAWA", "SPACELIST", "TEXT"}

type tokens struct {
	types  []int
	starts []int
	ends   []int
}

func isSpaceAt(src string, i int) (bool, int) {
	if i >= len(src) {
		return false, 0
	}
	// Check UTF-8 JS whitespace: \u00a0, \u1680, \u2000-\u200a, \u2028, \u2029, \u202f, \u205f, \u3000, \ufeff
	r, sz := decodeRuneAt(src, i)
	return jsstr.IsSpace(r), sz
}

func decodeRuneAt(src string, i int) (rune, int) {
	b := src[i]
	if b < 0x80 {
		return rune(b), 1
	}
	s := src[i:]
	for _, r := range s {
		return r, len(string(r))
	}
	return 0, 1
}

func isWordByte(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_'
}

func isWordAt(src string, i int) bool {
	if i >= len(src) {
		return false
	}
	return isWordByte(src[i])
}

func keyword(src string, at int) int {
	const word = "ishikawa-beta"
	k := 0
	for k < 13 && at+k < len(src) {
		c := src[at+k]
		w := word[k]
		if c != w && (c+32 != w || c < 'A' || c > 'Z') {
			break
		}
		k++
	}
	if k == 13 && !isWordAt(src, at+13) {
		return 13
	}
	if k >= 8 && !isWordAt(src, at+8) {
		return 8
	}
	return 0
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if utf16.RuneLen(r) == 2 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func tokenize(src string) tokens {
	var out tokens
	n := len(src)
	i := 0
	for i < n {
		j := i
		lastBreak := -1
		for j < n {
			sp, sz := isSpaceAt(src, j)
			if !sp {
				break
			}
			if src[j] == '\n' {
				lastBreak = j
			}
			j += sz
		}
		var typ, end int
		if j+1 < n && src[j] == '%' && src[j+1] == '%' {
			typ = tSpaceLine
			end = j + 2
			for end < n {
				r, sz := decodeRuneAt(src, end)
				if r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029 {
					break
				}
				end += sz
			}
		} else if j == i {
			length := keyword(src, i)
			if length > 0 {
				typ = tIshikawa
				end = i + length
			} else {
				typ = tText
				idx := strings.IndexByte(src[i:], '\n')
				if idx == -1 {
					end = n
				} else {
					end = i + idx
				}
			}
		} else if lastBreak > i {
			typ = tSpaceLine
			end = lastBreak + 1
		} else if lastBreak == i {
			typ = tNL
			end = i + 1
		} else {
			typ = tSpaceList
			end = j
		}
		out.types = append(out.types, typ)
		out.starts = append(out.starts, i)
		out.ends = append(out.ends, end)
		i = end
	}
	out.types = append(out.types, tEOF, tEnd)
	out.starts = append(out.starts, n, n)
	out.ends = append(out.ends, n, n)
	return out
}

func parseIshikawa(src string, m *Model, origin *srcpos.Origin) error {
	toks := tokenize(src)
	i := 0
	fail := func(expected string) error {
		return perr.SyntaxError(origin, "ishikawa", src, toks.starts[i], fmt.Sprintf("Expecting %s, got '%s'", expected, tokenNames[toks.types[i]]), false)
	}
	if toks.types[i] == tSpaceLine {
		i++
		for toks.types[i] == tSpaceLine || toks.types[i] == tNL {
			i++
		}
		if toks.types[i] != tIshikawa {
			return fail("'SPACELINE', 'NL', 'ISHIKAWA'")
		}
	} else if toks.types[i] != tIshikawa {
		return fail("'SPACELINE', 'ISHIKAWA'")
	}
	i++
	if toks.types[i] == tNL {
		i++
	}
	const stop = "'SPACELINE', 'NL', 'EOF'"
	for {
		typ := toks.types[i]
		if typ == tText || (typ == tSpaceList && toks.types[i+1] == tText) {
			textIdx := i
			if typ == tSpaceList {
				textIdx = i + 1
			}
			i = textIdx + 1
			if toks.types[i] != tSpaceLine && toks.types[i] != tNL && toks.types[i] != tEOF {
				return fail(stop)
			}
			rawLevel := 0
			if typ == tSpaceList {
				rawLevel = utf16Len(src[toks.starts[textIdx-1]:toks.ends[textIdx-1]])
			}
			m.addNode(rawLevel, jsstr.Trim(src[toks.starts[textIdx]:toks.ends[textIdx]]))
		} else if typ == tSpaceLine || typ == tSpaceList {
			i++
			if toks.types[i] != tSpaceLine && toks.types[i] != tNL && toks.types[i] != tEOF {
				if typ == tSpaceList {
					return fail(stop + ", 'TEXT'")
				}
				return fail(stop)
			}
		} else {
			return fail("'SPACELINE', 'SPACELIST', 'TEXT'")
		}
		i++
		for toks.types[i] == tNL || toks.types[i] == tEOF {
			i++
		}
		if toks.types[i] == tEnd {
			return nil
		}
	}
}

const (
	slant    = 0.5
	firstRow = 14.0
	rowGap   = 6.0
	boneEnd  = 8.0
	twigStep = 22.0
	stub     = 18.0
	textGap  = 5.0
	pairGap  = 26.0
	headGap  = 34.0
	tailLen  = 28.0
	boxPadX  = 10.0
	boxPadY  = 5.0
)

var boneLength = math.Hypot(slant, 1)

type bone struct {
	label   text.Label
	depth   int
	parent  int
	slot    int
	kids    int
	rise    float64
	at      float64
	textEnd float64
}

type category struct {
	node  *Node
	label text.Label
	boxW  float64
	boxH  float64
	bones []bone
	rise  float64
	reach float64
}

type frame struct {
	node   *Node
	depth  int
	parent int
	slot   int
	bone   int
}

func arrange(node *Node, up bool, measurer core.TextMeasurer, size, small float64, rc *types.RenderContext) category {
	label := text.LayoutLabel(node.Text, true, false, measurer, size, 180, 0, rc)
	lineHeight := jsmath.Round(small * 1.5)
	var bones []bone
	var rows []int
	var stack []frame
	push := func(children []*Node, depth, parent int) {
		n := len(children)
		for slot := n - 1; slot >= 0; slot-- {
			idx := slot
			if up {
				idx = n - 1 - slot
			}
			stack = append(stack, frame{node: children[idx], depth: depth, parent: parent, slot: slot, bone: -1})
		}
	}
	push(node.Children, 2, -1)
	for len(stack) > 0 {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if fr.bone != -1 {
			rows = append(rows, fr.bone)
			continue
		}
		index := len(bones)
		bones = append(bones, bone{
			label:  text.LayoutLabel(fr.node.Text, true, false, measurer, small, 200, 0, rc),
			depth:  fr.depth,
			parent: fr.parent,
			slot:   fr.slot,
			kids:   len(fr.node.Children),
		})
		if fr.depth%2 == 0 {
			rows = append(rows, index)
		} else {
			fr.bone = index
			stack = append(stack, fr)
		}
		push(fr.node.Children, fr.depth+1, index)
	}
	rise := firstRow
	for _, index := range rows {
		height := math.Max(bones[index].label.Height, lineHeight) + rowGap
		bones[index].rise = rise + height/2
		rise += height
	}
	boxW := label.Width + 2*boxPadX
	reach := boxW / 2
	for i := range bones {
		b := &bones[i]
		var parent *bone
		if b.parent != -1 {
			parent = &bones[b.parent]
		}
		if b.depth%2 == 0 {
			if parent != nil {
				b.at = parent.at
			} else {
				b.at = 0
			}
			span := stub
			if b.kids > 0 {
				span = float64(b.kids+1) * twigStep
			}
			b.textEnd = b.at - span - textGap
		} else {
			b.at = parent.at - float64(parent.kids-b.slot)*twigStep
			b.textEnd = b.at - textGap
		}
		reach = math.Max(reach, b.label.Width-b.textEnd)
	}
	return category{
		node:  node,
		label: label,
		boxW:  boxW,
		boxH:  label.Height + 2*boxPadY,
		bones: bones,
		rise:  rise + boneEnd,
		reach: reach,
	}
}

func renderIshikawa(model *Model, _ core.Config, rc *types.RenderContext) (core.Rendered, error) {
	return common.TurnToFit(rc, func(down bool) core.Rendered {
		return draw(model, rc, down)
	}), nil
}

func draw(model *Model, rc *types.RenderContext, down bool) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	if down {
		return verticalCauses(model, rc)
	}
	root := model.Root
	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, 4000, text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height + 12
	}

	body := ""
	minX, maxX, minY, maxY := 0.0, 0.0, 0.0, 0.0
	if root != nil {
		head := text.LayoutLabel(root.Text, true, false, measurer, size, 200, text.StyleBold, rc)
		headH := math.Max(head.Height+24, 48)
		headW := head.Width + 24 + headH/2
		categories := make([]category, len(root.Children))
		for i, node := range root.Children {
			categories[i] = arrange(node, i%2 == 0, measurer, size, small, rc)
			categories[i].rise = math.Max(categories[i].rise, headH/2+14)
		}

		var xs []float64
		x := -headGap
		for i := 0; i < len(categories); i += 2 {
			if i > 0 {
				room := 0.0
				for side := 0; side < 2; side++ {
					var before, next *category
					if i-2+side < len(categories) {
						before = &categories[i-2+side]
					}
					if i+side < len(categories) {
						next = &categories[i+side]
					}
					if before != nil {
						nextHalf := 0.0
						if next != nil {
							nextHalf = next.boxW / 2
						}
						room = math.Max(room, before.reach+nextHalf)
					}
				}
				x -= room + pairGap
			}
			xs = append(xs, x, x)
		}
		tail := -headGap
		if len(categories) > 0 {
			tail = x - tailLen
		}

		maxX = headW
		minX = tail
		minY = -headH / 2
		maxY = headH / 2
		var groups strings.Builder
		smallStr := svg.Num(small)
		for i := range categories {
			cat := &categories[i]
			sign := 1.0
			if i%2 == 0 {
				sign = -1
			}
			ax := xs[i]
			px := func(at, rise float64) float64 {
				return ax + at - rise*slant
			}
			endX := px(0, cat.rise)
			endY := sign * cat.rise
			trim := svg.Arrow - 1
			var d strings.Builder
			d.WriteString("M" + svg.Num(ax-(slant/boneLength)*trim) + "," + svg.Num((sign*trim)/boneLength) + "L" + svg.Num(endX) + "," + svg.Num(endY))
			var texts strings.Builder
			for _, b := range cat.bones {
				y := sign * b.rise
				if b.depth%2 == 0 {
					d.WriteString("M" + svg.Num(px(b.at, b.rise)) + "," + svg.Num(y) + "H" + svg.Num(px(b.textEnd+textGap, b.rise)))
				} else {
					from := cat.bones[b.parent].rise
					d.WriteString("M" + svg.Num(px(b.at, from)) + "," + svg.Num(sign*from) + "L" + svg.Num(px(b.at, b.rise)) + "," + svg.Num(y))
				}
				right := px(b.textEnd, b.rise)
				attrs := ""
				if b.depth > 2 {
					attrs = ` fill="var(--_m)"`
				}
				texts.WriteString(svg.LabelSVG(b.label, right-b.label.Width/2, y, attrs, rc.Icons))
				minX = math.Min(minX, right-b.label.Width)
			}
			boxY := endY + sign*(cat.boxH/2)
			minX = math.Min(minX, endX-cat.boxW/2)
			maxX = math.Max(maxX, endX+cat.boxW/2)
			minY = math.Min(minY, boxY-cat.boxH/2)
			maxY = math.Max(maxY, boxY+cat.boxH/2)
			groups.WriteString(`<g class="pele-ishikawa-category" data-id="` + svg.EscText(cat.node.Text) + `">` +
				`<path class="pele-ishikawa-bones" d="` + d.String() + `" fill="none" stroke="var(--_l)"/>` +
				svg.Marker("arrow_point", ax, 0, slant/boneLength, -sign/boneLength, "var(--_l)", "") +
				`<rect x="` + svg.Num(endX-cat.boxW/2) + `" y="` + svg.Num(boxY-cat.boxH/2) + `" width="` + svg.Num(cat.boxW) + `" height="` + svg.Num(cat.boxH) +
				`" fill="var(--_s)" stroke="var(--_b)"` + svg.Rounded + `/>` +
				svg.LabelSVG(cat.label, endX, boxY, ` class="pele-label"`, rc.Icons))
			if texts.Len() > 0 {
				groups.WriteString(`<g class="pele-ishikawa-causes" font-size="` + smallStr + `">` + texts.String() + `</g>`)
			}
			groups.WriteString(`</g>`)
		}

		r := headH / 2
		body = `<path class="pele-ishikawa-spine" d="M` + svg.Num(tail) + `,0H` + svg.Num(-(svg.Arrow - 1)) + `" fill="none" stroke="var(--_l)"/>` +
			svg.Marker("arrow_point", 0, 0, 1, 0, "var(--_l)", "") +
			groups.String() +
			`<g class="pele-ishikawa-head" data-id="` + svg.EscText(root.Text) + `">` +
			`<path d="M0,` + svg.Num(-r) + `H` + svg.Num(headW-r) + `A` + svg.Num(r) + `,` + svg.Num(r) + ` 0 0 1 ` + svg.Num(headW-r) + `,` + svg.Num(r) + `H0Z" fill="var(--_s)" stroke="var(--_b)" stroke-linejoin="round"/>` +
			svg.LabelSVG(head, 12+head.Width/2, 0, ` class="pele-label" font-weight="var(--_hw)"`, rc.Icons) +
			`</g>`
	}

	inner := math.Max(maxX-minX, title.Width)
	width := int(math.Ceil(inner + 2*pad))
	height := int(math.Ceil(maxY - minY + titleHeight + 2*pad))
	ox := pad + (inner-(maxX-minX))/2 - minX
	oy := pad + titleHeight - minY
	content := svg.NewLayer(rc)
	content.Label(title, float64(width)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, rc.Icons)
	if body != "" {
		content.Begin(` transform="translate(` + svg.Num(ox) + `,` + svg.Num(oy) + `)"`)
		content.Raw(body)
		content.End()
	}
	return content.Document("ishikawa", width, height, size, rc, svg.Accessible{}, nil)
}

func verticalCauses(model *Model, rc *types.RenderContext) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	small := jsmath.Round(size * 0.875)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()
	maxW := rc.Options.MaxWidth
	if !(maxW > 0) {
		maxW = 320
	}
	room := math.Max(140, maxW-2*pad)
	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, common.TitleRoom(rc), text.StyleBold, rc)
	type orderEntry struct {
		node   *Node
		depth  int
		parent int
		x, y   float64
		w, h   float64
		label  text.Label
	}
	var order []orderEntry
	type pendingItem struct {
		node   *Node
		depth  int
		parent int
	}
	var pending []pendingItem
	if model.Root != nil {
		pending = append(pending, pendingItem{node: model.Root, depth: 0, parent: -1})
	}
	depth := 0
	for len(pending) > 0 {
		entry := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		index := len(order)
		order = append(order, orderEntry{node: entry.node, depth: entry.depth, parent: entry.parent})
		if entry.depth > depth {
			depth = entry.depth
		}
		for i := len(entry.node.Children) - 1; i >= 0; i-- {
			pending = append(pending, pendingItem{node: entry.node.Children[i], depth: entry.depth + 1, parent: index})
		}
	}
	denom := depth
	if denom < 1 {
		denom = 1
	}
	indent := math.Min(20, math.Max(2, (room-120)/float64(denom)))
	y := pad
	if title.Height > 0 {
		y += title.Height + 12
	}
	width := title.Width
	nodes, edges := svg.NewLayer(rc), svg.NewLayer(rc)
	smallStr := svg.Num(small)
	for i := range order {
		entry := &order[i]
		entry.x = pad + float64(entry.depth)*indent
		labelRoom := math.Max(60, room-float64(entry.depth)*indent-20)
		fs := small
		baseStyle := 0
		if entry.depth < 2 {
			fs = size
			baseStyle = text.StyleBold
		}
		entry.label = common.BreakLabel(text.LayoutLabel(entry.node.Text, true, false, measurer, fs, labelRoom, baseStyle, rc), measurer, labelRoom)
		entry.w = entry.label.Width + 20
		entry.h = entry.label.Height + 12
		entry.y = y
		y += entry.h + 12
		width = math.Max(width, entry.x-pad+entry.w)
		framed := entry.depth < 2
		cls := "pele-ishikawa-cause"
		if entry.depth == 0 {
			cls = "pele-ishikawa-head"
		} else if entry.depth == 1 {
			cls = "pele-ishikawa-category"
		}
		nodes.Begin(` class="pele-node ` + cls + `" data-id="` + svg.EscText(entry.node.Text) + `"`)
		if framed {
			rx := "4"
			if entry.depth == 0 {
				rx = "12"
			}
			nodes.Element("rect", ` x="`+svg.Num(entry.x)+`" y="`+svg.Num(entry.y)+`" width="`+svg.Num(entry.w)+`" height="`+svg.Num(entry.h)+`" rx="`+rx+`" fill="var(--_s)" stroke="var(--_b)"`)
		}
		attrs := ` class="pele-label"`
		if entry.depth < 2 {
			attrs += ` font-weight="var(--_hw)"`
		}
		if entry.depth > 1 {
			attrs += ` font-size="` + smallStr + `"`
		}
		nodes.Label(entry.label, entry.x+entry.w/2, entry.y+entry.h/2, attrs, rc.Icons)
		nodes.End()
		if entry.parent >= 0 {
			parent := &order[entry.parent]
			gx := parent.x + indent/2
			edges.Element("path", ` class="pele-edge" d="M`+svg.Num(gx)+`,`+svg.Num(parent.y+parent.h)+`V`+svg.Num(entry.y+entry.h/2)+`H`+svg.Num(entry.x)+`" fill="none" stroke="var(--_b)"`)
		}
	}
	totalWidth := int(math.Ceil(width + 2*pad))
	height := int(math.Ceil(math.Max(pad+title.Height, y-12) + pad))
	content := svg.NewLayer(rc)
	content.Label(title, float64(totalWidth)/2, pad+title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, rc.Icons)
	content.Append(edges)
	content.Append(nodes)
	return content.Document("ishikawa", totalWidth, height, size, rc, svg.Accessible{}, nil)
}

// Diagram is the ishikawa fishbone diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeIshikawa,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		m := &Model{Title: in.Title}
		if err := parseIshikawa(in.Source, m, origin); err != nil {
			return nil, err
		}
		return m, nil
	},
	Render: renderIshikawa,
}
