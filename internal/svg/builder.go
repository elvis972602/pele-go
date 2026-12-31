package svg

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/text"
)

var fractionTable [100]string

func init() {
	for i := 0; i < 100; i++ {
		if i == 0 {
			fractionTable[i] = ""
		} else if i%10 == 0 {
			fractionTable[i] = "." + strconv.Itoa(i/10)
		} else if i < 10 {
			fractionTable[i] = ".0" + strconv.Itoa(i)
		} else {
			fractionTable[i] = "." + strconv.Itoa(i)
		}
	}
}

// IsInvalidXML reports whether r is an invalid XML character or DEL.
func IsInvalidXML(r rune) bool {
	return (r >= 0x00 && r <= 0x08) ||
		r == 0x0b || r == 0x0c ||
		(r >= 0x0e && r <= 0x1f) ||
		r == 0x7f ||
		(r >= 0xd800 && r <= 0xdfff) ||
		r == 0xfffe || r == 0xffff
}

// HasInvalidXML reports whether s contains any invalid XML character.
func HasInvalidXML(s string) bool {
	for _, r := range s {
		if IsInvalidXML(r) {
			return true
		}
	}
	return false
}

// Esc makes s safe in XML text and attribute values. Characters that XML 1.0
// forbids are removed, and so is DEL.
func Esc(s string) string {
	needs := false
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			c := s[i]
			if c == '&' || c == '<' || c == '>' || c == '"' || c < 0x20 && c != '\t' && c != '\n' && c != '\r' || c == 0x7f {
				needs = true
				break
			}
			i++
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		if IsInvalidXML(r) {
			needs = true
			break
		}
		i += sz
	}
	if !needs {
		return s
	}
	var out strings.Builder
	out.Grow(len(s) + 8)
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			c := s[i]
			switch c {
			case '&':
				out.WriteString("&amp;")
			case '<':
				out.WriteString("&lt;")
			case '>':
				out.WriteString("&gt;")
			case '"':
				out.WriteString("&quot;")
			default:
				if !IsInvalidXML(rune(c)) {
					out.WriteByte(c)
				}
			}
			i++
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		if !IsInvalidXML(r) {
			out.WriteString(s[i : i+sz])
		}
		i += sz
	}
	return out.String()
}

// EscText decodes Mermaid/HTML entities and then XML-escapes the result.
func EscText(s string) string {
	return Esc(entity.DecodeEntities(s))
}

// Num formats a coordinate rounded to hundredths, matching upstream num().
func Num(value float64) string {
	n := jsmath.Round(value * 100)
	if n == 0 || math.IsNaN(n) {
		return "0"
	}
	if n > 0 && n < 1e11 {
		ni := int64(n)
		q := ni / 100
		return strconv.FormatInt(q, 10) + fractionTable[ni-q*100]
	}
	if n < 0 && n > -1e11 {
		mi := int64(-n)
		q := mi / 100
		return "-" + strconv.FormatInt(q, 10) + fractionTable[mi-q*100]
	}
	return jsstr.FormatNumber(n / 100)
}

const (
	attrBold      = ` font-weight="var(--_w)"`
	attrItalic    = ` font-style="italic"`
	attrUnderline = ` text-decoration="underline"`
	attrMono      = ` font-family="var(--_fm)"`
	attrSub       = ` baseline-shift="sub" font-size="smaller"`
	attrSup       = ` baseline-shift="super" font-size="smaller"`
)

// SpanStyle returns SVG attributes for a span's style bits.
func SpanStyle(style int) string {
	if style == 0 {
		return ""
	}
	var b strings.Builder
	if (style & text.StyleBold) != 0 {
		b.WriteString(attrBold)
	}
	if (style & text.StyleItalic) != 0 {
		b.WriteString(attrItalic)
	}
	if (style & text.StyleMono) != 0 {
		b.WriteString(attrMono)
	}
	if (style & text.StyleUnderline) != 0 {
		b.WriteString(attrUnderline)
	}
	if (style & text.StyleSub) != 0 {
		b.WriteString(attrSub)
	} else if (style & text.StyleSup) != 0 {
		b.WriteString(attrSup)
	}
	return b.String()
}

// SharedStyle returns the emphasis bits shared by every non-empty text span in label.
func SharedStyle(label text.Label) int {
	shared := text.StyleBold | text.StyleItalic | text.StyleMono
	anySpan := false
	for _, line := range label.Lines {
		for _, sp := range line {
			if sp.HasIcon || sp.Text == "" {
				continue
			}
			shared &= sp.Style
			anySpan = true
		}
	}
	if !anySpan {
		return 0
	}
	return shared
}

// TextStyle adds shared emphasis attributes to a <text> element's attribute string.
func TextStyle(attrs string, shared int) string {
	if shared == 0 {
		return attrs
	}
	var b strings.Builder
	b.WriteString(attrs)
	if (shared&text.StyleBold) != 0 && !strings.Contains(attrs, ` font-weight="`) {
		b.WriteString(attrBold)
	}
	if (shared&text.StyleItalic) != 0 && !strings.Contains(attrs, ` font-style="`) {
		b.WriteString(attrItalic)
	}
	if (shared&text.StyleMono) != 0 && !strings.Contains(attrs, ` font-family="`) {
		b.WriteString(attrMono)
	}
	return b.String()
}

var (
	reAttrFill     = jsstr.Regexp(` fill="([^"]*)"`)
	reAttrStroke   = jsstr.Regexp(` stroke="([^"]*)"`)
	reAttrStyle    = jsstr.Regexp(` style="([^"]*)"`)
	reStyleFill    = jsstr.Regexp(`(?:^|;)\s*fill:([^;]*)`)
	reStyleOpacity = jsstr.Regexp(`(?:^|;)\s*opacity:([^;]*)`)
)

type mathLookInfo struct {
	attrs   string
	halo    string
	hasHalo bool
}

func mathLook(attrs string) mathLookInfo {
	var style string
	if m := reAttrStyle.FindStringSubmatch(attrs); m != nil {
		style = m[1]
	}
	var fill string
	if m := reStyleFill.FindStringSubmatch(style); m != nil {
		fill = jsstr.Trim(m[1])
	} else if m := reAttrFill.FindStringSubmatch(attrs); m != nil {
		fill = jsstr.Trim(m[1])
	}
	if fill == "none" {
		halo := "none"
		if m := reAttrStroke.FindStringSubmatch(attrs); m != nil {
			halo = m[1]
		}
		return mathLookInfo{halo: halo, hasHalo: true}
	}
	var opacity string
	if m := reStyleOpacity.FindStringSubmatch(style); m != nil {
		opacity = jsstr.Trim(m[1])
	}
	var out string
	if fill != "" {
		out += ` color="` + fill + `"`
	}
	if opacity != "" {
		out += ` opacity="` + opacity + `"`
	}
	return mathLookInfo{attrs: out}
}

func mathSVG(math *core.MathMarkup, box string, size float64, attrs string) string {
	if !math.IsHTML {
		return `<svg class="pele-math" ` + box + ` overflow="visible"` + attrs + `>` + math.SVG + `</svg>`
	}
	return `<foreignObject class="pele-math" ` + box + ` overflow="visible"` + attrs + `>` +
		`<div xmlns="http://www.w3.org/1999/xhtml" style="display:flex;align-items:center;justify-content:center;width:100%;height:100%;font-size:` + Num(size) + `px;line-height:normal;white-space:nowrap">` + math.HTML + `</div>` +
		`</foreignObject>`
}

// LabelSVG renders a laid-out label as a <text> element whose center is (cx, cy).
func LabelSVG(label text.Label, cx, cy float64, attrs string, icons core.IconResolver) string {
	lines := label.Lines
	if len(lines) == 0 {
		return ""
	}
	lh := label.LineHeight
	heights := label.Heights
	shift := label.Size * 0.35
	top := cy - label.Height/2

	if len(lines) == 1 && len(lines[0]) == 1 {
		only := lines[0][0]
		if !only.HasIcon && only.Math == nil && only.Style == 0 {
			return `<text` + attrs + ` x="` + Num(cx) + `" y="` + Num(top+lh/2+shift) + `" text-anchor="middle">` + Esc(only.Text) + `</text>`
		}
	}

	shared := SharedStyle(label)
	given := attrs
	var ml *mathLookInfo
	attrs = TextStyle(attrs, shared)
	var body, extra strings.Builder
	for i, line := range lines {
		h := lh
		if heights != nil {
			h = heights[i]
		}
		mid := top + h/2
		y := mid + shift
		placed := false
		for _, sp := range line {
			if sp.HasIcon || sp.Math != nil {
				placed = true
				break
			}
		}
		if placed {
			x := cx - label.Widths[i]/2
			for _, sp := range line {
				if sp.Math != nil {
					box := `x="` + Num(x) + `" y="` + Num(mid-sp.Math.Height/2) + `" width="` + Num(sp.Math.Width) + `" height="` + Num(sp.Math.Height) + `"`
					if ml == nil {
						v := mathLook(given)
						ml = &v
					}
					if !ml.hasHalo {
						extra.WriteString(mathSVG(sp.Math, box, label.Size, ml.attrs))
					} else {
						extra.WriteString(`<rect ` + box + ` rx="2" fill="` + ml.halo + `"/>`)
					}
				} else if sp.HasIcon {
					side := label.Size * 1.1
					inner := ""
					if icons != nil {
						inner = icons(sp.Icon)
					}
					extra.WriteString(`<svg class="pele-icon" data-icon="` + EscText(sp.Icon) + `" x="` + Num(x) + `" y="` + Num(mid-side/2) +
						`" width="` + Num(side) + `" height="` + Num(side) +
						`" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`)
				} else if sp.Text != "" {
					body.WriteString(`<tspan x="` + Num(x) + `" y="` + Num(y) + `" text-anchor="start"` + SpanStyle(sp.Style&^shared) + `>` + Esc(sp.Text) + `</tspan>`)
				}
				x += sp.Width
			}
		} else {
			for j, sp := range line {
				pos := ""
				if j == 0 {
					pos = ` x="` + Num(cx) + `" y="` + Num(y) + `"`
				}
				body.WriteString(`<tspan` + pos + SpanStyle(sp.Style&^shared) + `>` + Esc(sp.Text) + `</tspan>`)
			}
			if len(line) == 0 {
				body.WriteString(`<tspan x="` + Num(cx) + `" y="` + Num(y) + `"> </tspan>`)
			}
		}
		top += h
	}
	return `<text` + attrs + ` text-anchor="middle" xml:space="preserve">` + body.String() + `</text>` + extra.String()
}
