package text

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/types"
)

// Span is a styled run of text, an icon, or a math block inside a Label line.
type Span struct {
	Text    string
	Style   int
	Icon    string
	HasIcon bool
	Math    *core.MathMarkup
	Width   float64
}

// Label is a measured, possibly multi-line, rich label.
type Label struct {
	Lines      [][]Span
	Widths     []float64
	Width      float64
	Height     float64
	Size       float64
	LineHeight float64
	Heights    []float64 // nil unless math needs extra line height
}

const (
	LineHeight        = 1.5
	wrappedLineHeight = 1.3
)

var (
	reBreak  = jsstr.Regexp(`(?i)<br\s*/?>|\\n|\n`)
	reTag    = jsstr.Regexp(`^</?([a-zA-Z][\w-]*)(?:\s[^<>]*)?/?>`)
	reIcon   = jsstr.Regexp(`(fa[bklrs]?):fa-([\w-]+)`)
	reMarkup = jsstr.Regexp(`[<\\\n*_]|fa[bklrs]?:fa-`)
	reMath   = jsstr.Regexp(`\$\$(.+?)\$\$`)
)

const (
	cjkClass   = `\x{2e80}-\x{9fff}\x{f900}-\x{faff}\x{ff00}-\x{ff60}`
	closeClass = `、。，．：；！？）］｝」』】〕〉》〙〗ー…‥・ゝゞぁぃぅぇぉっゃゅょゎァィゥェォッャュョヮ,.:;!?\)\]\}`
	openClass  = `（［｛「『【〔〈《〘〖\(\[\{`
	hintClass  = `\x{200b}\x{00ad}`
)

var (
	reCJK   = jsstr.Regexp(`[` + cjkClass + `]`)
	reHint  = jsstr.Regexp(`[` + hintClass + `]`)
	rePiece = jsstr.Regexp(`\s*(?:[` + openClass + `]*[` + cjkClass + `][` + closeClass + `]*|[^\s` + cjkClass + hintClass + `]+[` + hintClass + `]*[` + closeClass + `]*|[` + hintClass + `]+)\s*|\s+`)
)

var tagStyles = map[string]int{
	"b":      StyleBold,
	"strong": StyleBold,
	"i":      StyleItalic,
	"em":     StyleItalic,
	"cite":   StyleItalic,
	"dfn":    StyleItalic,
	"var":    StyleItalic,
	"code":   StyleMono,
	"kbd":    StyleMono,
	"samp":   StyleMono,
	"tt":     StyleMono,
	"sub":    StyleSub,
	"sup":    StyleSup,
	"u":      StyleUnderline,
	"ins":    StyleUnderline,
}

const shiftBits = StyleSub | StyleSup

var htmlTags = map[string]bool{
	"a": true, "abbr": true, "address": true, "article": true, "aside": true, "audio": true,
	"b": true, "bdi": true, "bdo": true, "big": true, "blockquote": true, "body": true,
	"br": true, "button": true, "caption": true, "center": true, "cite": true, "code": true,
	"col": true, "colgroup": true, "data": true, "dd": true, "del": true, "details": true,
	"dfn": true, "dialog": true, "div": true, "dl": true, "dt": true, "em": true,
	"embed": true, "fieldset": true, "figcaption": true, "figure": true, "font": true,
	"footer": true, "form": true, "h1": true, "h2": true, "h3": true, "h4": true,
	"h5": true, "h6": true, "head": true, "header": true, "hr": true, "html": true,
	"i": true, "iframe": true, "img": true, "input": true, "ins": true, "kbd": true,
	"label": true, "legend": true, "li": true, "link": true, "main": true, "map": true,
	"mark": true, "meta": true, "meter": true, "nav": true, "noscript": true, "object": true,
	"ol": true, "optgroup": true, "option": true, "output": true, "p": true, "picture": true,
	"pre": true, "progress": true, "q": true, "rp": true, "rt": true, "ruby": true,
	"s": true, "samp": true, "script": true, "section": true, "select": true, "small": true,
	"source": true, "span": true, "strike": true, "strong": true, "style": true, "sub": true,
	"summary": true, "sup": true, "table": true, "tbody": true, "td": true, "template": true,
	"textarea": true, "tfoot": true, "th": true, "thead": true, "time": true, "title": true,
	"tr": true, "track": true, "tt": true, "u": true, "ul": true, "var": true,
	"video": true, "wbr": true,
}

const (
	mathMarkBase = rune(0xe000)
	maxMathMarks = 0x1900
)

type mathMarks struct {
	tex  []string
	math []*core.MathMarkup
}

func containsMathMark(s string) bool {
	for _, r := range s {
		if r >= 0xe000 && r <= 0xf8ff {
			return true
		}
	}
	return false
}

func dedent(s string) string {
	lines := strings.Split(s, "\n")
	minIndent := math.MaxInt
	for _, line := range lines {
		if jsstr.Trim(line) == "" {
			continue
		}
		indent := len(line) - len(jsstr.TrimStart(line))
		if indent < minIndent {
			minIndent = indent
		}
	}
	if minIndent == math.MaxInt || minIndent == 0 {
		return s
	}
	for i, line := range lines {
		lead := len(line) - len(jsstr.TrimStart(line))
		cut := minIndent
		if lead < cut {
			cut = lead
		}
		lines[i] = line[cut:]
	}
	return strings.Join(lines, "\n")
}

func isPlainSpan(sp *Span) bool {
	return sp != nil && !sp.HasIcon && sp.Math == nil
}

func pushPlain(line *[]Span, s string, style int) {
	decoded := entity.DecodeEntities(s)
	if n := len(*line); n > 0 && isPlainSpan(&(*line)[n-1]) && (*line)[n-1].Style == style {
		(*line)[n-1].Text += decoded
	} else {
		*line = append(*line, Span{Text: decoded, Style: style})
	}
}

func pushText(line *[]Span, s string, style int, marks *mathMarks) {
	if s == "" {
		return
	}
	if marks != nil && containsMathMark(s) {
		start := 0
		for i := 0; i < len(s); {
			r, sz := utf8.DecodeRuneInString(s[i:])
			if r >= 0xe000 && r <= 0xf8ff {
				if i > start {
					pushPlain(line, s[start:i], style)
				}
				at := int(r - mathMarkBase)
				if at >= 0 && at < len(marks.math) && marks.math[at] != nil {
					m := marks.math[at]
					*line = append(*line, Span{Style: style, Math: m, Width: m.Width})
				} else if at >= 0 && at < len(marks.tex) {
					pushPlain(line, "$$"+marks.tex[at]+"$$", style)
				}
				i += sz
				start = i
				continue
			}
			i += sz
		}
		if start < len(s) {
			pushPlain(line, s[start:], style)
		}
		return
	}
	pushPlain(line, s, style)
}

func pushIcons(line *[]Span, s string, style int, rc *types.RenderContext, marks *mathMarks) {
	if !strings.Contains(s, ":fa-") {
		pushText(line, s, style, marks)
		return
	}
	last := 0
	matches := reIcon.FindAllStringSubmatchIndex(s, -1)
	for _, m := range matches {
		mStart, mEnd := m[0], m[1]
		icon := s[m[2]:m[3]] + ":fa-" + s[m[4]:m[5]]
		pushText(line, s[last:mStart], style, marks)
		last = mEnd
		if rc != nil && rc.IconMarkup(icon) != "" {
			*line = append(*line, Span{Style: style, Icon: icon, HasIcon: true})
		} else if last < len(s) && s[last] == ' ' {
			last++
		} else if last == len(s) {
			if n := len(*line); n > 0 && isPlainSpan(&(*line)[n-1]) {
				(*line)[n-1].Text = jsstr.TrimEnd((*line)[n-1].Text)
			}
		}
	}
	pushText(line, s[last:], style, marks)
}

type openState struct {
	style  int
	shifts []int
}

func inlineSpans(line *[]Span, source string, markdown bool, base int, open *openState, rc *types.RenderContext, marks *mathMarks) {
	style := open.style
	marked := 0
	var buf strings.Builder
	flush := func() {
		if buf.Len() == 0 {
			return
		}
		sh := 0
		if len(open.shifts) > 0 {
			sh = open.shifts[len(open.shifts)-1]
		}
		pushIcons(line, buf.String(), style|sh, rc, marks)
		buf.Reset()
	}
	n := len(source)
	for i := 0; i < n; {
		ch := source[i]
		if ch == '<' {
			if m := reTag.FindStringSubmatchIndex(source[i:]); m != nil && m[0] == 0 {
				tag := strings.ToLower(source[i+m[2] : i+m[3]])
				closing := i+1 < n && source[i+1] == '/'
				bit := tagStyles[tag]
				if (bit & shiftBits) != 0 {
					flush()
					at := -1
					for k := len(open.shifts) - 1; k >= 0; k-- {
						if open.shifts[k] == bit {
							at = k
							break
						}
					}
					if !closing {
						open.shifts = append(open.shifts, bit)
					} else if at != -1 {
						open.shifts = append(open.shifts[:at], open.shifts[at+1:]...)
					}
				} else if bit != 0 {
					flush()
					if closing {
						open.style = (open.style &^ bit) | (base & bit)
						style = (style &^ bit) | (base & bit)
					} else {
						open.style |= bit
						style |= bit
					}
				}
				if bit != 0 || htmlTags[tag] {
					i += m[1]
					continue
				}
			}
		} else if markdown && (ch == '*' || ch == '_') {
			dbl := i+1 < n && source[i+1] == ch
			bit := StyleItalic
			l := 1
			if dbl {
				bit = StyleBold
				l = 2
			}
			isOpen := (marked & bit) == 0
			prev := rune(' ')
			if i > 0 {
				prev, _ = utf8.DecodeLastRuneInString(source[:i])
			}
			next := rune(' ')
			if i+l < n {
				next, _ = utf8.DecodeRuneInString(source[i+l:])
			}
			delim := string(ch)
			if dbl {
				delim = string([]byte{ch, ch})
			}
			canOpen := isOpen && !jsstr.IsSpace(next) && strings.Contains(source[i+l:], delim)
			canClose := !isOpen && !jsstr.IsSpace(prev)
			wordy := ch == '_' && jsstr.IsWord(prev) && jsstr.IsWord(next)
			if (canOpen || canClose) && !wordy {
				flush()
				if canOpen {
					marked |= bit
					style |= bit
				} else {
					marked &^= bit
					style = (style &^ bit) | (base & bit)
				}
				i += l
				continue
			}
		}
		buf.WriteByte(ch)
		i++
	}
	flush()
}

func measureSpans(line []Span, measurer core.TextMeasurer, size float64) float64 {
	total := 0.0
	for i := range line {
		sp := &line[i]
		if sp.HasIcon {
			sp.Width = size * 1.25
		} else if sp.Math != nil {
			sp.Width = sp.Math.Width
		} else {
			sp.Width = measurer.Width(sp.Text, size, sp.Style)
		}
		total += sp.Width
	}
	return total
}

func wrapLine(line []Span, measurer core.TextMeasurer, size, maxW float64, out *[][]Span, widths *[]float64) {
	var current []Span
	width := 0.0
	commit := func(hyphen bool) {
		if n := len(current); n > 0 && isPlainSpan(&current[n-1]) {
			last := &current[n-1]
			trimmed := jsstr.TrimEnd(last.Text)
			if hyphen && strings.HasSuffix(last.Text, "\u00ad") {
				trimmed = strings.TrimSuffix(trimmed, "\u00ad") + "-"
			}
			if trimmed != last.Text {
				last.Text = trimmed
				w := measurer.Width(trimmed, size, last.Style)
				width += w - last.Width
				last.Width = w
			}
		}
		*out = append(*out, current)
		*widths = append(*widths, width)
		current = nil
		width = 0
	}
	for si, sp := range line {
		if sp.HasIcon || sp.Math != nil {
			w := size * 1.25
			if sp.Math != nil {
				w = sp.Math.Width
			}
			if width > 0 && width+w > maxW {
				commit(false)
			}
			cp := sp
			cp.Width = w
			current = append(current, cp)
			width += w
			continue
		}
		pieces := rePiece.FindAllString(sp.Text, -1)
		soft := strings.ContainsRune(sp.Text, '\u00ad')
		var own, rest []float64
		if soft {
			pn := len(pieces)
			own = make([]float64, pn)
			rest = make([]float64, pn+1)
			for q := pn - 1; q >= 0; q-- {
				shy := strings.HasSuffix(pieces[q], "\u00ad")
				end := jsstr.TrimEnd(pieces[q])
				if shy {
					end = strings.TrimSuffix(end, "\u00ad")
				}
				own[q] = measurer.Width(end, size, sp.Style)
				if !shy {
					rest[q] = own[q]
				} else if q == pn-1 {
					if si == len(line)-1 {
						rest[q] = own[q]
					} else {
						rest[q] = math.Inf(1)
					}
				} else {
					rest[q] = own[q] + rest[q+1]
				}
			}
		}
		for p, part := range pieces {
			var partWidth float64
			if soft {
				partWidth = own[p]
			} else {
				partWidth = measurer.Width(jsstr.TrimEnd(part), size, sp.Style)
			}
			var fits bool
			if !soft || !strings.HasSuffix(part, "\u00ad") {
				fits = width+partWidth <= maxW
			} else {
				withDash := strings.TrimSuffix(part, "\u00ad") + "-"
				fits = width+measurer.Width(withDash, size, sp.Style) <= maxW || width+rest[p] <= maxW
			}
			if width > 0 && !fits {
				commit(jsstr.TrimStart(part) == part)
				part = jsstr.TrimStart(part)
			}
			if n := len(current); n > 0 && isPlainSpan(&current[n-1]) && current[n-1].Style == sp.Style {
				last := &current[n-1]
				last.Text += part
				if partWidth > 0 || jsstr.TrimEnd(part) != part {
					before := last.Width
					last.Width = measurer.Width(last.Text, size, last.Style)
					width += last.Width - before
				}
			} else {
				w := measurer.Width(part, size, sp.Style)
				current = append(current, Span{Text: part, Style: sp.Style, Width: w})
				width += w
			}
		}
	}
	if len(current) > 0 || len(*out) == 0 {
		commit(false)
	}
}

// LayoutLabel parses, measures, and wraps a raw Mermaid label matching upstream layoutLabel().
func LayoutLabel(raw string, hasRaw bool, markdown bool, measurer core.TextMeasurer, size, maxWidth float64, base int, rc *types.RenderContext) Label {
	if !hasRaw || raw == "" {
		return Label{}
	}
	lineHeight := jsmath.Round(size * LineHeight)

	if rc != nil && rc.MathActive() && strings.Contains(raw, "$$") && !containsMathMark(raw) {
		found := &mathMarks{}
		marked := reMath.ReplaceAllStringFunc(raw, func(match string) string {
			if len(found.tex) == maxMathMarks {
				return match
			}
			tex := match[2 : len(match)-2]
			found.tex = append(found.tex, tex)
			return string(mathMarkBase + rune(len(found.tex)-1))
		})
		if len(found.tex) > 0 {
			found.math = make([]*core.MathMarkup, len(found.tex))
			for i, tex := range found.tex {
				found.math[i] = rc.TypesetMath(entity.DecodeEntities(tex), size)
			}
			lbl := layoutLines(marked, markdown, measurer, size, maxWidth, base, lineHeight, rc, found)
			return WithHeights(lbl)
		}
	}

	if !reMarkup.MatchString(raw) && !strings.ContainsRune(raw, '&') && !strings.Contains(raw, "ﬂ") {
		txt := jsstr.Trim(raw)
		width := measurer.Width(txt, size, base)
		if width <= maxWidth || !(strings.ContainsRune(txt, ' ') || reCJK.MatchString(txt) || reHint.MatchString(txt)) {
			return Label{
				Lines:      [][]Span{{{Text: txt, Style: base, Width: width}}},
				Widths:     []float64{width},
				Width:      width,
				Height:     lineHeight,
				Size:       size,
				LineHeight: lineHeight,
			}
		}
		var lines [][]Span
		var widths []float64
		wrapLine([]Span{{Text: txt, Style: base, Width: width}}, measurer, size, maxWidth, &lines, &widths)
		widest := 0.0
		for _, w := range widths {
			if w > widest {
				widest = w
			}
		}
		snug := lineHeight
		if len(lines) > 1 {
			snug = jsmath.Round(size * wrappedLineHeight)
		}
		return Label{Lines: lines, Widths: widths, Width: widest, Height: float64(len(lines)) * snug, Size: size, LineHeight: snug}
	}

	return layoutLines(raw, markdown, measurer, size, maxWidth, base, lineHeight, rc, nil)
}

func layoutLines(raw string, markdown bool, measurer core.TextMeasurer, size, maxWidth float64, base int, lineHeight float64, rc *types.RenderContext, marks *mathMarks) Label {
	source := raw
	if markdown {
		source = strings.ReplaceAll(source, "\r\n", "\n")
		source = strings.ReplaceAll(source, "\r", "\n")
		source = jsstr.Trim(dedent(source))
	} else {
		source = jsstr.Trim(source)
	}
	var lines [][]Span
	var widths []float64
	open := &openState{style: base}
	parts := reBreak.Split(source, -1)
	for _, part := range parts {
		var line []Span
		inlineSpans(&line, jsstr.Trim(part), markdown, base, open, rc, marks)
		w := measureSpans(line, measurer, size)
		if w > maxWidth {
			wrapLine(line, measurer, size, maxWidth, &lines, &widths)
		} else {
			lines = append(lines, line)
			widths = append(widths, w)
		}
	}
	width := 0.0
	for _, w := range widths {
		if w > width {
			width = w
		}
	}
	snug := lineHeight
	if len(lines) > 1 {
		snug = jsmath.Round(size * wrappedLineHeight)
	}
	return Label{Lines: lines, Widths: widths, Width: width, Height: float64(len(lines)) * snug, Size: size, LineHeight: snug}
}

// WithHeights computes per-line heights when math spans require extra vertical room.
func WithHeights(label Label) Label {
	var heights []float64
	for i, line := range label.Lines {
		h := label.LineHeight
		for _, sp := range line {
			if sp.Math != nil {
				cand := math.Ceil(sp.Math.Height + label.Size/4)
				if cand > h {
					h = cand
				}
			}
		}
		if h != label.LineHeight && heights == nil {
			heights = make([]float64, len(label.Lines))
			for k := range heights {
				heights[k] = label.LineHeight
			}
		}
		if heights != nil {
			heights[i] = h
		}
	}
	if heights == nil {
		if label.Heights == nil {
			return label
		}
		label.Heights = nil
		label.Height = float64(len(label.Lines)) * label.LineHeight
		return label
	}
	total := 0.0
	for _, h := range heights {
		total += h
	}
	label.Heights = heights
	label.Height = total
	return label
}

// HasMath reports whether any span in line contains math.
func HasMath(line []Span) bool {
	for _, sp := range line {
		if sp.Math != nil {
			return true
		}
	}
	return false
}

// LineMiddle returns the vertical center of line i relative to the top of label.
func LineMiddle(label Label, i int) float64 {
	if label.Heights == nil {
		return (float64(i) + 0.5) * label.LineHeight
	}
	top := 0.0
	for k := 0; k < i; k++ {
		top += label.Heights[k]
	}
	return top + label.Heights[i]/2
}

// LabelLine returns a single-line Label for line i.
func LabelLine(label Label, i int) Label {
	w := label.Widths[i]
	h := label.LineHeight
	if label.Heights != nil {
		h = label.Heights[i]
	}
	out := Label{
		Lines:      [][]Span{label.Lines[i]},
		Widths:     []float64{w},
		Width:      w,
		Height:     h,
		Size:       label.Size,
		LineHeight: label.LineHeight,
	}
	if h != label.LineHeight {
		out.Heights = []float64{h}
	}
	return out
}
