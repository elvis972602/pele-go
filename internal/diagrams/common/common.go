package common

import (
	"math"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
	"github.com/elvis972602/pele-go/internal/util"
)

// CurveName returns the interpolation that the curve property v of an edge
// selects, or "" for the default. Upstream compares v with the curve names, so
// a list or number overrides the default without selecting a named curve. It is
// returned as JSON, which is never a curve name.
func CurveName(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if !types.Truthy(v) {
		return ""
	}
	return util.YamlJSON(v)
}

// WordAt reports whether lowercase word matches src at byte offset at (ASCII case-insensitive).
func WordAt(src string, at int, word string) bool {
	if at+len(word) > len(src) {
		return false
	}
	for k := 0; k < len(word); k++ {
		c := src[at+k]
		w := word[k]
		if c != w && !(w >= 'a' && w <= 'z' && c == w-32) {
			return false
		}
	}
	return true
}

// IconSVG returns a square named icon SVG element matching upstream common/icon.ts.
func IconSVG(name string, x, y, side float64, icons core.IconResolver) string {
	inner := ""
	if icons != nil {
		inner = icons(name)
	}
	return `<svg class="pele-icon" data-icon="` + svg.EscText(name) + `" x="` + svg.Num(x) + `" y="` + svg.Num(y) +
		`" width="` + svg.Num(side) + `" height="` + svg.Num(side) +
		`" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`
}

const directionBreakpoint = 640.0

// FitWidth iteratively shrinks plot width so the rendered diagram fits options.MaxWidth.
func FitWidth(rc *types.RenderContext, natural, least float64, draw func(plot float64, narrow bool) core.Rendered) core.Rendered {
	result := draw(natural, false)
	available := rc.Options.MaxWidth
	if !(available > 0) || float64(result.Width) <= available {
		return result
	}
	floor := math.Min(least, natural)
	plot := natural
	result = draw(plot, true)
	for round := 0; round < 3 && float64(result.Width) > available && plot > floor; round++ {
		plot = math.Max(floor, plot-(float64(result.Width)-available))
		result = draw(plot, true)
	}
	return result
}

// TitleRoom returns the max width a diagram title may take before wrapping.
func TitleRoom(rc *types.RenderContext) float64 {
	available := rc.Options.MaxWidth
	if available > 0 {
		return math.Max(80, available-2*rc.Options.EffectivePadding())
	}
	return 4000
}

// CapWidth caps a fixed-width chart to the available host width.
func CapWidth(rc *types.RenderContext, natural, least, around float64) float64 {
	available := rc.Options.MaxWidth
	if !(available > 0) {
		return natural
	}
	return math.Max(math.Min(least, natural), math.Min(natural, available-around))
}

// TurnToFit turns a horizontal diagram vertical when under the breakpoint and narrower vertically.
func TurnToFit(rc *types.RenderContext, draw func(down bool) core.Rendered) core.Rendered {
	across := draw(false)
	available := rc.Options.MaxWidth
	if !rc.Options.EffectiveAutoDirection() || !(available > 0) || float64(across.Width) <= available {
		return across
	}
	bp := directionBreakpoint
	if rc.Options.DirectionBreakpoint > 0 {
		bp = rc.Options.DirectionBreakpoint
	}
	if available >= bp {
		return across
	}
	down := draw(true)
	if down.Width < across.Width {
		return down
	}
	return across
}

// RunsAcross reports whether direction is LR or RL.
func RunsAcross(direction string) bool {
	return direction == "LR" || direction == "RL"
}

// Tighten re-draws tightly when loose exceeds MaxWidth and tight is narrower.
func Tighten(rc *types.RenderContext, draw func(tight bool) core.Rendered) core.Rendered {
	loose := draw(false)
	available := rc.Options.MaxWidth
	if !(available > 0) || float64(loose.Width) <= available {
		return loose
	}
	tight := draw(true)
	if tight.Width < loose.Width {
		return tight
	}
	return loose
}

var (
	reBrTag = jsstr.Regexp(`(?i)^<br\s*/?>`)
	reUnit  = jsstr.Regexp(`(?i)<br\s*/?>|ﬂ°°?\w+¶ß|&#?\w+;|[\s\S]`)
)

// PlainLabel lays out text where only <br> is treated as markup.
func PlainLabel(raw string, hasRaw bool, measurer core.TextMeasurer, size, maxW float64, base int, rc *types.RenderContext) text.Label {
	if !hasRaw {
		return text.Label{}
	}
	s := raw
	if strings.ContainsRune(s, '<') {
		var b strings.Builder
		for i := 0; i < len(s); {
			if s[i] == '<' && !reBrTag.MatchString(s[i:]) {
				b.WriteString("&lt;")
				i++
				continue
			}
			b.WriteByte(s[i])
			i++
		}
		s = b.String()
	}
	if strings.Contains(s, ":fa-") {
		s = strings.ReplaceAll(s, ":fa-", "&colon;fa-")
	}
	return text.LayoutLabel(s, true, false, measurer, size, maxW, base, rc)
}

// FitLabel wraps at spaces and also breaks overly long words for fixed-width boxes.
func FitLabel(raw string, hasRaw bool, measurer core.TextMeasurer, size, maxW float64, base int, rc *types.RenderContext) text.Label {
	label := PlainLabel(raw, hasRaw, measurer, size, maxW, base, rc)
	if !hasRaw || label.Width <= maxW {
		return label
	}
	var out strings.Builder
	width := 0.0
	for _, unit := range reUnit.FindAllString(raw, -1) {
		if jsstr.Trim(unit) == "" || (len(unit) > 2 && unit[0] == '<') {
			width = 0
		} else {
			sample := unit
			if len(unit) > 2 {
				sample = "x"
			}
			w := measurer.Width(sample, size, base)
			if width > 0 && width+w > maxW {
				out.WriteByte('\n')
				width = 0
			}
			width += w
		}
		out.WriteString(unit)
	}
	return PlainLabel(out.String(), true, measurer, size, maxW, base, rc)
}

// Fitted is the result of FitText.
type Fitted struct {
	Text  string
	Size  float64
	Width float64
}

// FitText shrinks font size down to minSize, then ellipsizes to fit within maxW.
func FitText(s string, maxW, size, minSize float64, measurer core.TextMeasurer, style int) (Fitted, bool) {
	if s == "" || maxW <= 0 {
		return Fitted{}, false
	}
	width := measurer.Width(s, size, style)
	if width <= maxW {
		return Fitted{Text: s, Size: size, Width: width}, true
	}
	fitted := math.Max(minSize, math.Floor((size*maxW)/width))
	for fitted >= minSize {
		width = measurer.Width(s, fitted, style)
		if width <= maxW {
			return Fitted{Text: s, Size: fitted, Width: width}, true
		}
		fitted--
	}
	chars := []rune(s)
	low, high := 0, len(chars)-1
	for low < high {
		mid := (low + high + 1) >> 1
		cand := jsstr.TrimEnd(string(chars[:mid])) + "…"
		if measurer.Width(cand, minSize, style) <= maxW {
			low = mid
		} else {
			high = mid - 1
		}
	}
	if low == 0 {
		return Fitted{}, false
	}
	cut := jsstr.TrimEnd(string(chars[:low])) + "…"
	width = measurer.Width(cut, minSize, style)
	if width <= maxW {
		return Fitted{Text: cut, Size: minSize, Width: width}, true
	}
	return Fitted{}, false
}

// ParseGenericTypes converts `List~int~` into `List<int>` matching Mermaid's quirks.
func ParseGenericTypes(input string) string {
	if !strings.ContainsRune(input, '~') {
		return input
	}
	pairTildes := func(s string) string {
		cnt := strings.Count(s, "~")
		if cnt <= 1 {
			return s
		}
		lead := cnt%2 != 0 && strings.HasPrefix(s, "~")
		chars := []byte(s)
		var at []int
		start := 0
		if lead {
			start = 1
		}
		for i := start; i < len(chars); i++ {
			if chars[i] == '~' {
				at = append(at, i)
			}
		}
		for lo, hi := 0, len(at)-1; lo < hi; lo, hi = lo+1, hi-1 {
			chars[at[lo]] = '<'
			chars[at[hi]] = '>'
		}
		return string(chars)
	}
	var sets []string
	last := 0
	for i := 0; i < len(input); i++ {
		if input[i] == ',' {
			sets = append(sets, input[last:i], ",")
			last = i + 1
		}
	}
	sets = append(sets, input[last:])
	var output []string
	for i := 0; i < len(sets); i++ {
		set := sets[i]
		if set == "," && i > 0 && i+1 < len(sets) && strings.Count(sets[i-1], "~") == 1 && strings.Count(sets[i+1], "~") == 1 {
			set = sets[i-1] + "," + sets[i+1]
			i++
			output = output[:len(output)-1]
		}
		output = append(output, pairTildes(set))
	}
	return strings.Join(output, "")
}

// LiteralLabel wraps literal text (filenames, protocol fields) breaking long words at runes.
func LiteralLabel(s string, measurer core.TextMeasurer, size, room float64, style int) text.Label {
	var lines []string
	for _, raw := range strings.Split(s, "\n") {
		chars := []rune(raw)
		if len(chars) == 0 {
			lines = append(lines, "")
		}
		from := 0
		for from < len(chars) {
			fits := func(length int) bool {
				return measurer.Width(string(chars[from:from+length]), size, style) <= room
			}
			hi := 1
			for hi < len(chars)-from && fits(hi) {
				hi = min(len(chars)-from, hi*2)
			}
			lo := 1
			for lo < hi {
				mid := (lo + hi + 1) / 2
				if fits(mid) {
					lo = mid
				} else {
					hi = mid - 1
				}
			}
			take := lo
			wraps := from+take < len(chars)
			if wraps && !jsstr.IsSpace(chars[from+take]) {
				for i := take - 1; i > 0; i-- {
					if jsstr.IsSpace(chars[from+i]) {
						take = i + 1
						break
					}
				}
			}
			line := string(chars[from : from+take])
			if wraps {
				trimmed := jsstr.TrimEnd(line)
				if trimmed != "" {
					line = trimmed
				}
			}
			lines = append(lines, line)
			from += take
			for wraps && from < len(chars) && jsstr.IsSpace(chars[from]) {
				from++
			}
		}
	}
	if s == "" {
		lines = nil
	}
	widths := make([]float64, len(lines))
	spanLines := make([][]text.Span, len(lines))
	width := 0.0
	for i, line := range lines {
		w := measurer.Width(line, size, style)
		widths[i] = w
		if w > width {
			width = w
		}
		spanLines[i] = []text.Span{{Text: line, Style: style, Width: w}}
	}
	lh := jsmath.Round(size * 1.5)
	return text.Label{Lines: spanLines, Widths: widths, Width: width, Height: float64(len(lines)) * lh, Size: size, LineHeight: lh}
}

// BreakLabel breaks any line in label wider than room at character boundaries.
func BreakLabel(label text.Label, measurer core.TextMeasurer, room float64) text.Label {
	if label.Width <= room {
		return label
	}
	var lines [][]text.Span
	var widths []float64
	for i := range label.Lines {
		if label.Widths[i] <= room {
			lines = append(lines, label.Lines[i])
			widths = append(widths, label.Widths[i])
			continue
		}
		var current []text.Span
		width := 0.0
		commit := func() {
			lines = append(lines, current)
			widths = append(widths, width)
			current = nil
			width = 0
		}
		for _, sp := range label.Lines[i] {
			if sp.HasIcon || sp.Math != nil {
				if len(current) > 0 && width+sp.Width > room {
					commit()
				}
				current = append(current, sp)
				width += sp.Width
				continue
			}
			for _, ch := range sp.Text {
				cs := string(ch)
				var last *text.Span
				if len(current) > 0 {
					last = &current[len(current)-1]
				}
				joined := last != nil && !last.HasIcon && last.Math == nil && last.Style == sp.Style
				cand := cs
				prevW := 0.0
				if joined {
					cand = last.Text + cs
					prevW = last.Width
				}
				added := measurer.Width(cand, label.Size, sp.Style) - prevW
				if len(current) > 0 && width+added > room {
					commit()
					last = nil
					added = measurer.Width(cs, label.Size, sp.Style)
				}
				if last != nil && !last.HasIcon && last.Math == nil && last.Style == sp.Style {
					last.Text += cs
					last.Width += added
				} else {
					current = append(current, text.Span{Text: cs, Style: sp.Style, Width: added})
				}
				width += added
			}
		}
		if len(current) > 0 || len(label.Lines[i]) == 0 {
			commit()
		}
	}
	width := 0.0
	for _, w := range widths {
		if w > width {
			width = w
		}
	}
	broken := label
	broken.Lines = lines
	broken.Widths = widths
	broken.Width = width
	broken.Height = float64(len(lines)) * label.LineHeight
	if label.Heights != nil {
		return text.WithHeights(broken)
	}
	return broken
}

// LeftLabelSVG renders a label anchored at x (start-aligned) for each line.
func LeftLabelSVG(label text.Label, x, top float64, attrs string, icons core.IconResolver) string {
	shared := svg.SharedStyle(label)
	open := "<text" + svg.TextStyle(attrs, shared)
	var body strings.Builder
	for i, spans := range label.Lines {
		cy := top + (float64(i)+0.5)*label.LineHeight
		hasIcon := false
		for _, sp := range spans {
			if sp.HasIcon {
				hasIcon = true
				break
			}
		}
		if hasIcon {
			w := label.Widths[i]
			sub := text.Label{Lines: [][]text.Span{spans}, Widths: []float64{w}, Width: w, Height: label.LineHeight, Size: label.Size, LineHeight: label.LineHeight}
			body.WriteString(svg.LabelSVG(sub, x+w/2, cy, attrs, icons))
			continue
		}
		var txt strings.Builder
		for _, sp := range spans {
			own := svg.SpanStyle(sp.Style &^ shared)
			if own != "" {
				txt.WriteString(`<tspan` + own + `>` + svg.Esc(sp.Text) + `</tspan>`)
			} else {
				txt.WriteString(svg.Esc(sp.Text))
			}
		}
		if txt.Len() > 0 {
			body.WriteString(open + ` x="` + svg.Num(x) + `" y="` + svg.Num(cy+label.Size*0.35) + `" text-anchor="start" xml:space="preserve">` + txt.String() + `</text>`)
		}
	}
	return body.String()
}

// ScanTokens holds token triples for Jison-style scanners (journey, timeline).
type ScanTokens struct {
	Types  []int
	Texts  []string
	Starts []int
}

// LineEnd returns the index of the next '\n' at or after from, or len(src).
func LineEnd(src string, from int) int {
	if from >= len(src) {
		return len(src)
	}
	at := strings.IndexByte(src[from:], '\n')
	if at == -1 {
		return len(src)
	}
	return from + at
}

// KeywordAt reports whether lowercase word matches src at p (case-insensitive ASCII).
func KeywordAt(src string, p int, word string) bool {
	if p+len(word) > len(src) {
		return false
	}
	for i := 0; i < len(word); i++ {
		if (src[p+i] | 32) != word[i] {
			return false
		}
	}
	return true
}

// SkipTrivia skips comments (% and #) and whitespace, stopping at '\n'.
func SkipTrivia(src string, from int) int {
	n := len(src)
	p := from
	for p < n {
		c := src[p]
		if c == '%' && (p+1 >= n || src[p+1] != '{') {
			p = LineEnd(src, p)
		} else if c == '\n' {
			return p
		} else if jsstr.SpaceAt(src, p) > 0 {
			p = jsstr.SkipSpace(src, p)
		} else if c == '#' {
			p = LineEnd(src, p)
		} else {
			return p
		}
	}
	return p
}

// ScanAccessibility lexes accTitle/accDescr for journey/timeline scanners.
func ScanAccessibility(src string, p int, out *ScanTokens, first int) int {
	descr := KeywordAt(src, p, "accdescr")
	if !descr && !KeywordAt(src, p, "acctitle") {
		return p
	}
	n := len(src)
	q := p + 8
	q = jsstr.SkipSpace(src, q)
	if q >= n {
		return p
	}
	emit := func(typ, s, e int) {
		out.Types = append(out.Types, typ)
		out.Texts = append(out.Texts, src[s:e])
		out.Starts = append(out.Starts, s)
	}
	if src[q] == ':' {
		q++
		q = jsstr.SkipSpace(src, q)
		end := LineEnd(src, q)
		if descr {
			emit(first+2, p, q)
			emit(first+3, q, end)
		} else {
			emit(first, p, q)
			emit(first+1, q, end)
		}
		return end
	}
	if !descr || src[q] != '{' {
		return p
	}
	q++
	q = jsstr.SkipSpace(src, q)
	for q == n || src[q] != '}' {
		end := strings.IndexByte(src[q:], '}')
		if end == -1 {
			end = n
		} else {
			end += q
		}
		emit(first+4, q, end)
		if q == n {
			// Without a closing brace the value matches once more, on nothing.
			return n
		}
		q = end
	}
	return q + 1
}
