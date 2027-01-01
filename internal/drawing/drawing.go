// Package drawing builds scenes during rendering, without decoding the SVG.
package drawing

import (
	"encoding/xml"
	"html"
	"strings"

	"github.com/elvis972602/pele-go/internal/scenelink"
	"github.com/elvis972602/pele-go/scene"
)

var (
	rootAttrs   = scenelink.RootAttrs.(func(*scene.Scene, []xml.Attr))
	commonAttrs = scenelink.CommonAttrs.(func(*scene.Node, []xml.Attr))
	tspan       = scenelink.TSpan.(func([]xml.Attr) scene.TextSpan)
	iconNode    = scenelink.Icon.(func([]xml.Attr) *scene.Node)
	elementNode = scenelink.Element.(func(string, []xml.Attr) *scene.Node)
	hitIndex    = scenelink.HitIndex.(func(*scene.Scene))
)

// New starts a vector scene before the renderer has selected the final
// responsive layout. style is the unescaped CSS on the document root.
func New(style, title, description string) *scene.Scene {
	sc := &scene.Scene{FontSize: 16, Clips: make(map[string][]*scene.Node), AccTitle: title, AccDescr: description}
	rootAttrs(sc, []xml.Attr{
		{Name: xml.Name{Local: "fill"}, Value: "var(--_fg)"},
		{Name: xml.Name{Local: "style"}, Value: style},
	})
	return sc
}

// Finish attaches the chosen layout's metadata and indexes its interactive geometry.
func Finish(sc *scene.Scene, meta scene.Meta, svg string) {
	sc.Type, sc.MermaidType = meta.Type, meta.MermaidType
	sc.Width, sc.Height = float64(meta.Width), float64(meta.Height)
	sc.Links, sc.RawSVG = meta.Links, svg
	sc.HitItems = nil
	hitIndex(sc)
}

// Fragment is an adapter for existing renderer helpers that still emit
// individual SVG elements. It accepts only the canonical Pele subset. Use
// scene.BuildFromSVG for arbitrary XML, embedded markup and custom icon resolvers.
type Fragment struct {
	stack []*scene.Node
	attrs []xml.Attr
}

func unescape(s string) string {
	if strings.Contains(s, "&") {
		return html.UnescapeString(s)
	}
	return s
}

// Append adds a balanced fragment to dst. A false result requires the caller
// to discard the partial tree and use the general decoder.
func (f *Fragment) Append(dst *[]*scene.Node, src string) bool {
	f.stack = f.stack[:0]
	for src != "" {
		if src[0] != '<' {
			if len(f.stack) == 0 {
				return false
			}
			n := f.stack[len(f.stack)-1]
			i := strings.IndexByte(src, '<')
			if n.Kind != scene.KindText || i < 0 {
				return false
			}
			sp := scene.TextSpan{Text: unescape(src[:i]), Opacity: -1}
			if len(n.Spans) == 0 {
				sp.X, sp.Y, sp.HasX, sp.HasY = n.X, n.Y, true, true
			}
			n.Spans = append(n.Spans, sp)
			src = src[i:]
			continue
		}
		tag, rest, ok := strings.Cut(src[1:], ">")
		if !ok || tag == "" {
			return false
		}
		src = rest
		if tag[0] == '/' {
			if len(f.stack) == 0 {
				return false
			}
			n := f.stack[len(f.stack)-1]
			if !matchesClose(tag, n.Kind) {
				return false
			}
			f.stack = f.stack[:len(f.stack)-1]
			continue
		}
		empty := strings.HasSuffix(tag, "/")
		if empty {
			tag = tag[:len(tag)-1]
		}
		name, attrs, _ := strings.Cut(tag, " ")
		if !f.attributes(attrs) {
			return false
		}
		var parent *scene.Node
		if len(f.stack) > 0 {
			parent = f.stack[len(f.stack)-1]
		}
		switch name {
		case "title", "tspan":
			if parent == nil || empty {
				return false
			}
			txt, tail, ok := strings.Cut(src, "</"+name+">")
			if !ok || strings.Contains(txt, "<") {
				return false
			}
			src = tail
			if name == "title" {
				parent.Tooltip = unescape(txt)
			} else {
				if parent.Kind != scene.KindText {
					return false
				}
				sp := tspan(f.attrs)
				sp.Text = unescape(txt)
				parent.Spans = append(parent.Spans, sp)
			}
			continue
		case "svg":
			// Built-in icons have a flat body. Resolver-supplied SVG can
			// contain arbitrary XML and is handled by the general decoder.
			inner, tail, ok := strings.Cut(src, "</svg>")
			if !ok || empty || strings.Contains(inner, "<svg") {
				return false
			}
			icon := iconNode(f.attrs)
			icon.InnerSVG = inner
			if parent != nil {
				parent.Children = append(parent.Children, icon)
			} else {
				*dst = append(*dst, icon)
			}
			src = tail
			continue
		case "g", "a", "rect", "circle", "ellipse", "line", "polygon", "polyline", "path", "text", "image":
		default:
			return false
		}
		node := elementNode(name, f.attrs)
		if parent == nil {
			*dst = append(*dst, node)
		} else {
			parent.Children = append(parent.Children, node)
		}
		if !empty {
			f.stack = append(f.stack, node)
		}
	}
	return len(f.stack) == 0
}

func (f *Fragment) attributes(attrs string) bool {
	f.attrs = f.attrs[:0]
	for attrs != "" {
		attrs = strings.TrimLeft(attrs, " ")
		if attrs == "" {
			break
		}
		k, v, ok := strings.Cut(attrs, `="`)
		if !ok || k == "" || strings.ContainsAny(k, " <>\t\n") {
			return false
		}
		value, tail, ok := strings.Cut(v, `"`)
		if !ok || strings.Contains(value, "<") {
			return false
		}
		f.attrs = append(f.attrs, xml.Attr{Name: xml.Name{Local: k}, Value: unescape(value)})
		attrs = tail
	}
	return true
}

// Style applies Pele's presentation attributes to an existing primitive.
func (f *Fragment) Style(n *scene.Node, attrs string) bool {
	if attrs == "" {
		return true
	}
	if !f.attributes(attrs) {
		return false
	}
	if n.Kind == scene.KindLink {
		n.Href = f.value("href")
		n.Target = f.value("target")
	}
	commonAttrs(n, f.attrs)
	return true
}

// Element appends a single renderer primitive without tokenizing XML.
func (f *Fragment) Element(dst *[]*scene.Node, tag, attrs, value string) bool {
	if !f.attributes(attrs) || strings.ContainsAny(value, "<\r") {
		return false
	}
	n := elementNode(tag, f.attrs)
	if n == nil {
		return false
	}
	if tag == "text" && value != "" {
		n.Spans = []scene.TextSpan{{Text: unescape(value), X: n.X, Y: n.Y, HasX: true, HasY: true, Opacity: -1}}
	}
	*dst = append(*dst, n)
	return true
}

func matchesClose(tag string, k scene.NodeKind) bool {
	switch tag {
	case "/g":
		return k == scene.KindGroup
	case "/a":
		return k == scene.KindLink
	case "/text":
		return k == scene.KindText
	case "/path":
		return k == scene.KindPath
	case "/rect":
		return k == scene.KindRect
	case "/circle":
		return k == scene.KindCircle
	default:
		return false
	}
}

func (f *Fragment) value(name string) string {
	for _, a := range f.attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
