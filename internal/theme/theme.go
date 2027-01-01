// Package theme applies themes to rendered SVG. It is not part of upstream Pele.
package theme

import (
	"fmt"
	"hash/fnv"
	"strings"

	"github.com/elvis972602/pele-go/core"
)

// Theme is a validated theme. The zero value leaves the SVG unchanged.
type Theme struct {
	light, dark string // declarations
	stylesheet  bool
	values      bool
}

// New returns the theme specified by opts.
func New(opts core.Options) (Theme, error) {
	var t Theme
	switch opts.Colors {
	case "", core.ColorVariables:
	case core.ColorValues:
		t.values = true
	default:
		return Theme{}, fmt.Errorf("pele: unknown color format %q", opts.Colors)
	}
	switch opts.ThemePlacement {
	case "", core.ThemeAttribute:
	case core.ThemeStylesheet:
		t.stylesheet = true
	default:
		return Theme{}, fmt.Errorf("pele: unknown theme placement %q", opts.ThemePlacement)
	}
	var err error
	if t.light, err = opts.Theme.CSS(); err != nil {
		return Theme{}, err
	}
	if t.dark, err = opts.DarkTheme.CSS(); err != nil {
		return Theme{}, err
	}
	if t.values {
		t.dark = ""
		if err := checkValues(t.light); err != nil {
			return Theme{}, err
		}
	}
	if t.dark != "" {
		if opts.ThemePlacement == core.ThemeAttribute {
			return Theme{}, fmt.Errorf("pele: Options.DarkTheme requires ThemeStylesheet")
		}
		t.stylesheet = true
	}
	return t, nil
}

// IsZero reports whether Apply returns the SVG unchanged.
func (t Theme) IsZero() bool { return t.light == "" && t.dark == "" && !t.values }

// Apply returns svg with the theme applied.
func (t Theme) Apply(svg string) string {
	if t.IsZero() {
		return svg
	}
	if t.values {
		return resolveValues(svg, t.light)
	}
	start, end := rootTag(svg)
	if start < 0 {
		return svg
	}
	root := svg[start:end]
	sheet := ""
	if t.stylesheet {
		h := fnv.New32a()
		h.Write([]byte(t.light + "|" + t.dark))
		class := fmt.Sprintf("pele-theme-%08x", h.Sum32())
		root = extendAttr(root, "class", "", " "+class)
		// The element name makes the selector more specific than .pele.
		rule := func(declarations string) string { return "svg." + class + "{" + declarations + "}" }
		if t.light != "" {
			sheet = rule(t.light)
		}
		if t.dark != "" {
			sheet += "@media (prefers-color-scheme:dark){" + rule(t.dark) + "}"
		}
		sheet = "<style>" + sheet + "</style>"
	} else {
		// Series colors set by the diagram follow and take precedence.
		root = extendAttr(root, "style", t.light+";", "")
	}
	return svg[:start] + root + sheet + svg[end:]
}

// extendAttr adds text before and after the value of an attribute of a start tag.
func extendAttr(tag, name, before, after string) string {
	attrs, _, ok := parseTag(tag)
	if !ok {
		return tag
	}
	for _, a := range attrs {
		if a.name == name {
			return tag[:a.from] + before + tag[a.from:a.to] + after + tag[a.to:]
		}
	}
	at := 1 + len(tagName(tag))
	return tag[:at] + " " + name + `="` + strings.TrimSpace(before+after) + `"` + tag[at:]
}

// rootTag returns the range of the start tag of the root element, or -1.
func rootTag(svg string) (start, end int) {
	start, end = -1, -1
	eachTag(svg, func(from, to int) bool {
		if tagName(svg[from:to]) == "svg" && svg[to-2] != '/' {
			start, end = from, to
		}
		return start < 0
	})
	return start, end
}

// eachTag calls f with the range of each start tag in svg until f returns false.
// It skips comments, CDATA sections, processing instructions and the content of
// style and script elements.
func eachTag(svg string, f func(from, to int) bool) {
	skip := func(at int, end string) int {
		if n := strings.Index(svg[at:], end); n >= 0 {
			return at + n + len(end)
		}
		return len(svg)
	}
	for at := 0; at < len(svg); {
		n := strings.IndexByte(svg[at:], '<')
		if n < 0 {
			return
		}
		at += n
		rest := svg[at:]
		switch {
		case strings.HasPrefix(rest, "<!--"):
			at = skip(at+4, "-->")
			continue
		case strings.HasPrefix(rest, "<![CDATA["):
			at = skip(at, "]]>")
			continue
		case strings.HasPrefix(rest, "<?"):
			at = skip(at, "?>")
			continue
		case strings.HasPrefix(rest, "<!"), strings.HasPrefix(rest, "</"):
			at = skip(at, ">")
			continue
		}
		end := tagEnd(svg, at)
		if end < 0 {
			return
		}
		name := tagName(svg[at:end])
		if name != "" && !f(at, end) {
			return
		}
		at = end
		if (name == "style" || name == "script") && svg[end-2] != '/' {
			at = skip(end, "</"+name)
		}
	}
}

// tagEnd returns the offset after the > that ends the tag at from, or -1.
func tagEnd(s string, from int) int {
	quote := byte(0)
	for i := from; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return i + 1
		}
	}
	return -1
}

// tagName returns the name of a start tag.
func tagName(tag string) string {
	name := tag[1:]
	if n := strings.IndexAny(name, " \t\r\n/>"); n >= 0 {
		name = name[:n]
	}
	return name
}

// attr is an attribute of a start tag. from and to delimit the value without
// quotes.
type attr struct {
	name     string
	from, to int
}

// parseTag returns the attributes of a start tag and the offset after the last
// one.
func parseTag(tag string) (attrs []attr, end int, ok bool) {
	at := 1 + len(tagName(tag))
	end = at
	for {
		for at < len(tag) && isSpace(tag[at]) {
			at++
		}
		if at >= len(tag) || tag[at] == '>' || tag[at] == '/' {
			return attrs, end, at < len(tag)
		}
		n := strings.IndexByte(tag[at:], '=')
		if n < 0 {
			return nil, 0, false
		}
		name := strings.TrimRight(tag[at:at+n], " \t\r\n")
		at += n + 1
		for at < len(tag) && isSpace(tag[at]) {
			at++
		}
		if at >= len(tag) || tag[at] != '"' && tag[at] != '\'' || strings.ContainsAny(name, " \t\r\n/>\"'") {
			return nil, 0, false
		}
		n = strings.IndexByte(tag[at+1:], tag[at])
		if n < 0 {
			return nil, 0, false
		}
		attrs = append(attrs, attr{name, at + 1, at + 1 + n})
		at += n + 2
		end = at
	}
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }
