package theme

import (
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/internal/svg"
)

// maxValue limits the length of a resolved value. Nested references could
// otherwise expand to an exponential length.
const maxValue = 4096

// colorAttrs contains the attributes in which variables are resolved. Other
// attributes, such as data-id, can contain text from the diagram.
var colorAttrs = map[string]bool{
	"fill":           true,
	"stroke":         true,
	"color":          true,
	"stop-color":     true,
	"flood-color":    true,
	"lighting-color": true,
	"stroke-width":   true,
	"font-family":    true,
	"font-weight":    true,
}

// checkValues returns an error if declarations contain a color that parseColor
// does not support.
func checkValues(declarations string) error {
	for _, d := range splitTop(declarations, ';') {
		name, value, _ := strings.Cut(d, ":")
		if strings.HasSuffix(name, "-weight") || name == "--pele-radius" {
			continue
		}
		if _, ok := parseColor(value); !ok {
			return fmt.Errorf("pele: the color %q cannot be used with ColorValues", value)
		}
	}
	return nil
}

// resolveValues replaces references to CSS variables in the attributes of markup.
// declarations contains the variables of the theme.
func resolveValues(markup, declarations string) string {
	v := newVariables(declarations)
	var out strings.Builder
	out.Grow(len(markup))
	done, root := 0, true
	eachTag(markup, func(from, to int) bool {
		tag := markup[from:to]
		isRoot := root && tagName(tag) == "svg"
		if isRoot {
			root = false
		} else if !strings.Contains(tag, "var(") && !strings.Contains(tag, "color-mix(") {
			return true
		}
		out.WriteString(markup[done:from])
		out.WriteString(v.resolveTag(tag, isRoot))
		done = to
		return true
	})
	out.WriteString(markup[done:])
	return out.String()
}

func (v *variables) resolveTag(tag string, root bool) string {
	attrs, end, ok := parseTag(tag)
	if !ok {
		return tag
	}
	name := tagName(tag)
	if root {
		for _, a := range attrs {
			if a.name == "style" {
				v.declare(html.UnescapeString(tag[a.from:a.to]))
			}
		}
	}
	// The corner radius is written as an attribute because rx is not a CSS property
	// in SVG 1.1.
	radius := ""
	style := ""
	for _, a := range attrs {
		if a.name == "style" {
			style, radius = v.resolveStyle(html.UnescapeString(tag[a.from:a.to]), root, name == "rect")
		}
	}
	var out strings.Builder
	out.WriteString(tag[:1+len(name)])
	for _, a := range attrs {
		value := tag[a.from:a.to]
		switch {
		case a.name == "style":
			if style == "" {
				continue
			}
			value = svg.Esc(style)
		case a.name == "rx" && radius != "":
			continue
		case colorAttrs[a.name]:
			resolved, ok := v.resolve(html.UnescapeString(value))
			if !ok {
				// In CSS, a property with an invalid variable is inherited.
				continue
			}
			value = svg.Esc(resolved)
		}
		quote := tag[a.to : a.to+1]
		if quote == "'" {
			value = strings.ReplaceAll(value, "'", "&#39;")
		}
		out.WriteString(" " + a.name + "=" + quote + value + quote)
	}
	if radius != "" {
		out.WriteString(` rx="` + svg.Esc(radius) + `"`)
	}
	out.WriteString(tag[end:])
	return out.String()
}

// resolveStyle resolves the variables in the value of a style attribute. If rect is
// true, a corner radius in pixels is returned separately.
func (v *variables) resolveStyle(style string, root, rect bool) (css, radius string) {
	var out []string
	for _, d := range splitTop(style, ';') {
		name, value, ok := strings.Cut(d, ":")
		name = strings.TrimSpace(name)
		if !ok {
			continue
		}
		if strings.HasPrefix(name, "--") {
			if !root {
				out = append(out, d)
			}
			continue
		}
		value, ok = v.resolve(strings.TrimSpace(value))
		if !ok {
			value = "inherit"
			if name == "opacity" || name == "rx" || name == "ry" {
				value = "initial"
			}
		}
		if rect && name == "rx" {
			px, isPx := strings.CutSuffix(value, "px")
			if n, err := strconv.ParseFloat(px, 64); isPx && err == nil && n >= 0 {
				radius = px
				continue
			}
			radius = ""
		}
		out = append(out, name+":"+value)
	}
	return strings.Join(out, ";"), radius
}

// variables contains the custom properties of the root element.
type variables struct {
	declared map[string]string
	resolved map[string]result
}

type result struct {
	value string
	ok    bool
}

func newVariables(declarations string) *variables {
	v := &variables{declared: make(map[string]string), resolved: make(map[string]result)}
	v.declare(declarations)
	return v
}

// declare adds the custom properties in declarations to v.
func (v *variables) declare(declarations string) {
	for _, d := range splitTop(declarations, ';') {
		name, value, _ := strings.Cut(d, ":")
		if name = strings.TrimSpace(name); strings.HasPrefix(name, "--") {
			v.declared[name] = strings.TrimSpace(value)
		}
	}
}

// lookup returns the resolved value of a custom property. It returns false if the
// property is undeclared, cyclic or invalid.
func (v *variables) lookup(name string) (string, bool) {
	if r, ok := v.resolved[name]; ok {
		return r.value, r.ok
	}
	declared, ok := v.declared[name]
	if !ok {
		return "", false
	}
	v.resolved[name] = result{} // ends the recursion if there is a cycle
	value, ok := v.resolve(declared)
	v.resolved[name] = result{value, ok}
	return value, ok
}

// resolve evaluates var() and color-mix() in value. It returns false if a variable
// is undefined and has no fallback.
func (v *variables) resolve(value string) (string, bool) {
	value, ok := v.replace(value)
	if ok && strings.Contains(value, "color-mix(") {
		value = mixColors(value)
	}
	return value, ok
}

func (v *variables) replace(value string) (string, bool) {
	var out strings.Builder
	for {
		at := indexFunc(value, "var(")
		if at < 0 {
			out.WriteString(value)
			return out.String(), out.Len() <= maxValue
		}
		end := closing(value, at+len("var("))
		if end < 0 {
			return "", false
		}
		name, fallback, hasFallback := strings.Cut(value[at+len("var("):end], ",")
		replacement, ok := v.lookup(strings.TrimSpace(name))
		if !ok && hasFallback {
			replacement, ok = v.replace(strings.TrimSpace(fallback))
		}
		if !ok {
			return "", false
		}
		out.WriteString(value[:at])
		out.WriteString(replacement)
		if out.Len() > maxValue {
			return "", false
		}
		value = value[end+1:]
	}
}

// indexFunc returns the offset of a function call, such as "var(", outside
// strings, or -1.
func indexFunc(s, name string) int {
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case strings.HasPrefix(s[i:], name) && (i == 0 || !isNameByte(s[i-1])):
			return i
		}
	}
	return -1
}

func isNameByte(c byte) bool {
	return c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// closing returns the offset of the parenthesis that closes the one before from,
// or -1.
func closing(s string, from int) int {
	depth, quote := 0, byte(0)
	for i := from; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return -1
}

// splitTop splits s at each sep that is not in a string or in parentheses. Empty
// parts are omitted.
func splitTop(s string, sep byte) []string {
	var parts []string
	depth, quote, start := 0, byte(0), 0
	add := func(end int) {
		if part := s[start:end]; strings.TrimSpace(part) != "" {
			parts = append(parts, part)
		}
		start = end + 1
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth = max(0, depth-1)
		case c == sep && depth == 0:
			add(i)
		}
	}
	add(len(s))
	return parts
}

// color contains components from 0 to 1.
type color struct{ r, g, b, alpha float64 }

func parseColor(s string) (color, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "transparent" {
		return color{}, true
	}
	if rgb, ok := namedColors[s]; ok {
		return color{float64(rgb>>16) / 255, float64(rgb>>8&0xff) / 255, float64(rgb&0xff) / 255, 1}, true
	}
	r, g, b, alpha, ok := svg.ParseColor(s)
	return color{r, g, b, alpha}, ok
}

func (c color) String() string {
	part := func(v float64) int { return int(math.Round(v * 255)) }
	if c.alpha >= 1 {
		return fmt.Sprintf("#%02x%02x%02x", part(c.r), part(c.g), part(c.b))
	}
	return fmt.Sprintf("rgba(%d,%d,%d,%s)", part(c.r), part(c.g), part(c.b), svg.Num(c.alpha))
}

// mixColors evaluates color-mix() in the sRGB color space. Functions with
// unsupported arguments are left unchanged.
func mixColors(value string) string {
	at := strings.LastIndex(value, "color-mix(")
	for at >= 0 {
		from := at + len("color-mix(")
		if end := closing(value, from); end >= 0 {
			if c, ok := mix(splitTop(value[from:end], ',')); ok {
				value = value[:at] + c.String() + value[end+1:]
			}
		}
		at = strings.LastIndex(value[:at], "color-mix(")
	}
	return value
}

func mix(args []string) (color, bool) {
	if len(args) != 3 || strings.Join(strings.Fields(args[0]), " ") != "in srgb" {
		return color{}, false
	}
	a, p, hasP, okA := mixPart(args[1])
	b, q, hasQ, okB := mixPart(args[2])
	if !okA || !okB {
		return color{}, false
	}
	switch {
	case !hasP && !hasQ:
		p, q = 0.5, 0.5
	case !hasQ:
		q = 1 - p
	case !hasP:
		p = 1 - q
	}
	sum := p + q
	if sum <= 0 {
		return color{}, false
	}
	p, q = p/sum, q/sum
	alpha := p*a.alpha + q*b.alpha
	if alpha == 0 {
		return color{}, true
	}
	// Colors are mixed with premultiplied alpha.
	part := func(x, y float64) float64 { return (p*a.alpha*x + q*b.alpha*y) / alpha }
	return color{part(a.r, b.r), part(a.g, b.g), part(a.b, b.b), alpha * min(1, sum)}, true
}

// mixPart parses a color with an optional percentage, such as "#fff 20%".
func mixPart(s string) (c color, share float64, hasShare, ok bool) {
	s = strings.TrimSpace(s)
	if at := strings.LastIndexByte(s, ' '); at >= 0 && strings.HasSuffix(s, "%") {
		p, err := strconv.ParseFloat(s[at+1:len(s)-1], 64)
		if err != nil || !(p >= 0 && p <= 100) {
			return color{}, 0, false, false
		}
		s, share, hasShare = s[:at], p/100, true
	}
	c, ok = parseColor(s)
	return c, share, hasShare, ok
}
