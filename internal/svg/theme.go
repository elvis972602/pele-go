package svg

import (
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

const (
	RootStyle = "--_bg:var(--pele-bg,#fff);--_fg:var(--pele-fg,#1f1f1f);--_m:var(--pele-muted,#6e6e6e);" +
		"--_l:var(--pele-line,#1f1f1f);--_s:var(--pele-surface,#f3f3f3);--_a:var(--pele-surface-alt,#e6e6e6);" +
		"--_b:var(--pele-border,#8a8a8a);--_c:var(--pele-accent,#5b7bd5);color:var(--_fg)"

	FontMono = "var(--_fm)"
	Radius   = "var(--pele-radius,4px)"
	Rounded  = ` style="rx:var(--_r)"`
	Critical = "var(--pele-critical,#e45756)"
)

var (
	reSetsFill  = jsstr.Regexp(`[";]fill:`)
	reFamilies  = jsstr.Regexp(`^\s*(?:"[^"'\\\n<>{}();:@]*"|'[^"'\\\n<>{}();:@]*'|[\p{L}\p{N}_-][\p{L}\p{N}_ .-]*)(?:\s*,\s*(?:"[^"'\\\n<>{}();:@]*"|'[^"'\\\n<>{}();:@]*'|[\p{L}\p{N}_-][\p{L}\p{N}_ .-]*))*\s*$`)
	reUnsafeCSS = jsstr.Regexp(`(?i)url\s*\(|expression\s*\(|javascript:|[<>{};\\]|@import|image-set|/\*`)
	reImportant = jsstr.Regexp(`(?i)!important`)
	rePx        = jsstr.Regexp(`^[\d.]+(?:px)?$`)
	reClass     = jsstr.Regexp(`[^\w-]+`)
)

// SetsFill reports whether a resolved shape style sets a CSS fill.
func SetsFill(shape string) bool { return reSetsFill.MatchString(shape) }

// ApplyRounded inserts `rx:var(--_r)` at the start of attrs's style attribute.
func ApplyRounded(attrs string) string {
	at := strings.Index(attrs, ` style="`)
	if at < 0 {
		return attrs + Rounded
	}
	return attrs[:at+8] + "rx:var(--_r);" + attrs[at+8:]
}

func fontFamilies(list, generic string) string {
	if list != "" && reFamilies.MatchString(list) {
		return list
	}
	return generic
}

// FontStyle builds the font declarations appended to the root <svg> style.
func FontStyle(size float64, family, mono string) string {
	return ";--_fm:var(--pele-font-mono," + fontFamilies(mono, "monospace") + ");font:" + Num(size) + "px sans-serif;" +
		"letter-spacing:normal;word-spacing:normal;text-transform:none;direction:ltr;" +
		"font-family:var(--pele-font," + fontFamilies(family, "sans-serif") + ")"
}

var shapeProps = map[string]bool{
	"fill":              true,
	"fill-opacity":      true,
	"stroke":            true,
	"stroke-width":      true,
	"stroke-dasharray":  true,
	"stroke-dashoffset": true,
	"stroke-linecap":    true,
	"stroke-linejoin":   true,
	"stroke-opacity":    true,
	"opacity":           true,
	"rx":                true,
	"ry":                true,
}

var textProps = map[string]bool{
	"color":           true,
	"font-size":       true,
	"font-family":     true,
	"font-weight":     true,
	"font-style":      true,
	"text-decoration": true,
	"letter-spacing":  true,
	"word-spacing":    true,
	"opacity":         true,
}

// ResolvedStyle is the split shape/line/text CSS output from Mermaid style declarations.
type ResolvedStyle struct {
	Shape       string
	Line        string
	Text        string
	Stroke      string
	HasStroke   bool
	Bold        bool
	Italic      bool
	FontSize    float64
	HasFontSize bool
}

// ResolveStyle splits Mermaid style/classDef declarations into safe shape, line, and text SVG attributes.
func ResolveStyle(declarations []string) ResolvedStyle {
	if len(declarations) == 0 {
		return ResolvedStyle{}
	}
	shape := core.NewMap[string, string]()
	text := core.NewMap[string, string]()
	for _, decl := range declarations {
		at := strings.IndexByte(decl, ':')
		if at <= 0 {
			continue
		}
		prop := strings.ToLower(jsstr.Trim(decl[:at]))
		value := jsstr.Trim(reImportant.ReplaceAllString(decl[at+1:], ""))
		if value == "" || reUnsafeCSS.MatchString(value) || HasInvalidXML(value) {
			continue
		}
		if shapeProps[prop] {
			shape.Set(prop, value)
		}
		if textProps[prop] {
			if prop == "color" {
				text.Set("fill", value)
			} else {
				text.Set(prop, value)
			}
		}
	}
	if shape.Len() == 0 && text.Len() == 0 {
		return ResolvedStyle{}
	}
	var shapeCSS, lineCSS strings.Builder
	for _, e := range shape.Entries() {
		shapeCSS.WriteString(e.Key)
		shapeCSS.WriteByte(':')
		shapeCSS.WriteString(e.Value)
		shapeCSS.WriteByte(';')
		if e.Key != "fill" && e.Key != "fill-opacity" {
			lineCSS.WriteString(e.Key)
			lineCSS.WriteByte(':')
			lineCSS.WriteString(e.Value)
			lineCSS.WriteByte(';')
		}
	}
	var textCSS strings.Builder
	for _, e := range text.Entries() {
		textCSS.WriteString(e.Key)
		textCSS.WriteByte(':')
		textCSS.WriteString(e.Value)
		textCSS.WriteByte(';')
	}
	weight, _ := text.Get("font-weight")
	wn, werr := strconv.ParseFloat(weight, 64)
	bold := weight == "bold" || weight == "bolder" || (werr == nil && wn >= 600)
	fstyle, _ := text.Get("font-style")
	italic := fstyle == "italic"
	var fontSize float64
	hasFontSize := false
	if sizeStr, ok := text.Get("font-size"); ok && rePx.MatchString(sizeStr) {
		numPart := strings.TrimSuffix(sizeStr, "px")
		if px, err := strconv.ParseFloat(numPart, 64); err == nil && px > 0 && px <= 200 {
			fontSize = px
			hasFontSize = true
		}
	}
	stroke, hasStroke := shape.Get("stroke")
	out := ResolvedStyle{
		Stroke:      stroke,
		HasStroke:   hasStroke,
		Bold:        bold,
		Italic:      italic,
		FontSize:    fontSize,
		HasFontSize: hasFontSize,
	}
	if shapeCSS.Len() > 0 {
		out.Shape = ` style="` + Esc(shapeCSS.String()) + `"`
	}
	if lineCSS.Len() > 0 {
		out.Line = ` style="` + Esc(lineCSS.String()) + `"`
	}
	if textCSS.Len() > 0 {
		out.Text = ` style="` + Esc(textCSS.String()) + `"`
	}
	return out
}

// ClassNames sanitizes CSS class names and prefixes a leading space if non-empty.
func ClassNames(raw string) string {
	if raw == "" {
		return ""
	}
	cleaned := jsstr.Trim(reClass.ReplaceAllString(raw, " "))
	if cleaned == "" {
		return ""
	}
	return " " + cleaned
}

var seriesDefaults = [8]string{
	"#4c78a8", "#f58518", "#54a24b", "#e45756",
	"#72b7b2", "#eeca3b", "#b279a2", "#9d755d",
}

// SeriesColor returns the CSS custom property expression for series index (0..7 cyclic).
func SeriesColor(index int) string {
	k := ((index % 8) + 8) % 8
	return "var(--pele-series-" + strconv.Itoa(k+1) + "," + seriesDefaults[k] + ")"
}
