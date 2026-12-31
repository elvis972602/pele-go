package svg

import (
	"html"
	"math"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/drawing"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
	"github.com/elvis972602/pele-go/scene"
)

// Layer emits the canonical export and, on demand, vector primitives in
// paint order. Keep each layout candidate independent until fit selection.
type Layer struct {
	out      strings.Builder
	nodes    []*scene.Node
	parents  [][]*scene.Node
	native   bool
	fragment drawing.Fragment
}

func NewLayer(rc *types.RenderContext) *Layer {
	return &Layer{native: rc.WantScene && rc.Icons == nil && rc.Math == nil}
}
func (l *Layer) Len() int   { return l.out.Len() }
func (l *Layer) Grow(n int) { l.out.Grow(n) }

// Raw bridges helpers that still return a balanced fragment of markup.
// Unsupported XML (e.g. a custom math resolver) uses the general decoder.
func (l *Layer) Raw(s string) {
	l.out.WriteString(s)
	if l.native {
		l.native = l.fragment.Append(&l.nodes, s)
	}
}

func (l *Layer) add(n *scene.Node, attrs string) {
	if l.fragment.Style(n, attrs) {
		l.nodes = append(l.nodes, n)
	} else {
		l.native = false
	}
}

// Group inserts an already drawn layer without decoding its serialized children.
func (l *Layer) Group(attrs string, body *Layer) {
	l.out.WriteString(`<g` + attrs + `>`)
	l.out.WriteString(body.out.String())
	l.out.WriteString(`</g>`)
	if l.native {
		l.native = body.native
		n := scene.NewNode(scene.KindGroup)
		n.Children = body.nodes
		l.add(n, attrs)
	}
}

// Label keeps simple text at the same rounded baseline used by LabelSVG.
func (l *Layer) Label(label text.Label, x, y float64, attrs string, icons core.IconResolver) {
	markup := LabelSVG(label, x, y, attrs, icons)
	if markup == "" {
		return
	}
	if l.native && len(label.Lines) == 1 && len(label.Lines[0]) == 1 {
		sp := label.Lines[0][0]
		if !sp.HasIcon && sp.Math == nil && sp.Style == 0 && !HasInvalidXML(sp.Text) && !strings.ContainsRune(sp.Text, '\r') {
			n := scene.NewNode(scene.KindText)
			n.X, n.Y = writtenVal(x), writtenVal(y-label.Height/2+label.LineHeight/2+label.Size*0.35)
			n.Paint.TextAnchor = "middle"
			if sp.Text != "" {
				n.Spans = []scene.TextSpan{{Text: sp.Text, X: n.X, Y: n.Y, HasX: true, HasY: true, Opacity: -1}}
			}
			l.add(n, attrs)
			l.out.WriteString(markup)
			return
		}
	}
	l.Raw(markup)
}

func (l *Layer) Rect(x, y, w, h, rx float64, attrs string) {
	corner := ""
	if rx > 0 {
		corner = ` rx="` + Num(rx) + `"`
	}
	l.out.WriteString(`<rect x="` + Num(x) + `" y="` + Num(y) + `" width="` + Num(w) + `" height="` + Num(h) + `"` + corner + attrs + `/>`)
	if l.native {
		n := scene.NewNode(scene.KindRect)
		n.X, n.Y, n.W, n.H, n.Rx = writtenVal(x), writtenVal(y), writtenVal(w), writtenVal(h), writtenVal(rx)
		l.add(n, attrs)
	}
}

func (l *Layer) Path(d string, attrs string) {
	l.out.WriteString(`<path d="` + d + `"` + attrs + `/>`)
	if l.native {
		n := scene.NewNode(scene.KindPath)
		n.PathD = d
		n.PathCmds = scene.ParsePath(d)
		l.add(n, attrs)
	}
}

// RoutedPath reuses RoutePath's already rounded geometry. Loop paths and
// arbitrary SVG path data don't have the route token representation.
func (l *Layer) RoutedPath(path EdgePath, attrs string) {
	if !l.native || len(path.Tokens) == 0 {
		l.Path(path.D, attrs)
		return
	}
	l.out.WriteString(`<path d="` + path.D + `"` + attrs + `/>`)
	n := scene.NewNode(scene.KindPath)
	n.PathD = path.D
	n.PathCmds = make([]scene.PathCmd, 0, len(path.Tokens)/4)
	for t := path.Tokens; len(t) > 0; t = t[2+int(t[1]):] {
		var c scene.PathCmd
		switch byte(t[0]) {
		case 'M':
			c.Op, c.X, c.Y = scene.PathMove, t[2], t[3]
		case 'L':
			c.Op, c.X, c.Y = scene.PathLine, t[2], t[3]
		case 'Q':
			c.Op, c.X1, c.Y1, c.X, c.Y = scene.PathQuad, t[2], t[3], t[4], t[5]
		case 'C':
			c.Op, c.X1, c.Y1, c.X2, c.Y2, c.X, c.Y = scene.PathCube, t[2], t[3], t[4], t[5], t[6], t[7]
		default:
			l.native = false
			return
		}
		n.PathCmds = append(n.PathCmds, c)
	}
	l.add(n, attrs)
}

// Begin and End wrap primitives emitted directly into this layer.
func (l *Layer) Begin(attrs string) {
	l.begin("g", scene.KindGroup, attrs)
}
func (l *Layer) BeginLink(attrs string) { l.begin("a", scene.KindLink, attrs) }
func (l *Layer) begin(tag string, kind scene.NodeKind, attrs string) {
	l.out.WriteString("<" + tag + attrs + ">")
	if l.native {
		n := scene.NewNode(kind)
		l.add(n, attrs)
		l.parents = append(l.parents, l.nodes)
		l.nodes = nil
	}
}
func (l *Layer) End()     { l.end("</g>") }
func (l *Layer) EndLink() { l.end("</a>") }
func (l *Layer) end(close string) {
	l.out.WriteString(close)
	if l.native {
		i := len(l.parents) - 1
		siblings := l.parents[i]
		siblings[len(siblings)-1].Children = l.nodes
		l.nodes = siblings
		l.parents = l.parents[:i]
	}
}

func (l *Layer) EdgeLabel(id string, label text.Label, x, y float64, attrs string, icons core.IconResolver) {
	w, h := label.Width+8, label.Height
	l.Begin(` class="pele-edge-label" data-id="` + EscText(id) + `"`)
	l.Rect(x-w/2, y-h/2, w, h, 3, ` fill="var(--_bg)"`)
	l.Label(label, x, y, attrs, icons)
	l.End()
}

func (l *Layer) Title(title string) { l.EscapedTitle(EscText(title)) }
func (l *Layer) EscapedTitle(value string) {
	l.out.WriteString("<title>" + value + "</title>")
	if l.native {
		siblings := l.parents[len(l.parents)-1]
		siblings[len(siblings)-1].Tooltip = html.UnescapeString(value)
	}
}

func (l *Layer) Shape(shape string, w, h float64, attrs, line string) {
	switch shape {
	case "rect":
		l.Rect(-w/2, -h/2, w, h, 0, ApplyRounded(attrs))
	case "rounded":
		l.Rect(-w/2, -h/2, w, h, math.Min(12, h/2), attrs)
	case "stadium":
		l.Rect(-w/2, -h/2, w, h, h/2, attrs)
	case "circle":
		l.out.WriteString(DrawShape(shape, w, h, attrs, line))
		if l.native {
			n := scene.NewNode(scene.KindCircle)
			n.R = writtenVal(w / 2)
			l.add(n, attrs)
		}
	case "diam":
		l.out.WriteString(DrawShape(shape, w, h, attrs, line))
		if l.native {
			n := scene.NewNode(scene.KindPolygon)
			n.Points = []float64{0, writtenVal(-h / 2), writtenVal(w / 2), 0, 0, writtenVal(h / 2), writtenVal(-w / 2), 0}
			l.add(n, attrs)
		}
	default:
		l.Raw(DrawShape(shape, w, h, attrs, line))
	}
}

func (l *Layer) Marker(typ string, x, y, dx, dy float64, color, stroke string) {
	if typ == "" || typ == "none" {
		return
	}
	if typ != "arrow_point" || !l.native {
		l.Raw(Marker(typ, x, y, dx, dy, color, stroke))
		return
	}
	if stroke == "" {
		stroke = "none"
	}
	pts := markerPoint(x, y, dx, dy)
	d := pts.path()
	l.out.WriteString(`<path class="pele-marker" d="` + d + `" fill="` + color + `" stroke="` + stroke + `"/>`)
	n := scene.NewNode(scene.KindPath)
	n.Class = "pele-marker"
	n.PathD = d
	n.PathCmds = []scene.PathCmd{
		{Op: scene.PathMove, X: writtenVal(pts[0]), Y: writtenVal(pts[1])},
		{Op: scene.PathLine, X: writtenVal(pts[2]), Y: writtenVal(pts[3])},
		{Op: scene.PathLine, X: writtenVal(pts[4]), Y: writtenVal(pts[5])},
		{Op: scene.PathClose},
	}
	n.Paint.Fill, n.Paint.Stroke = html.UnescapeString(color), html.UnescapeString(stroke)
	l.nodes = append(l.nodes, n)
}

func (l *Layer) Append(body *Layer) {
	l.out.WriteString(body.out.String())
	if l.native {
		l.native = body.native
		l.nodes = append(l.nodes, body.nodes...)
	}
}

// Element emits a primitive whose presentation attributes are supplied by
// the diagram. The vector backend receives the tag directly.
func (l *Layer) Element(tag, attrs string) {
	l.out.WriteString("<" + tag + attrs + "/>")
	if l.native {
		l.native = l.fragment.Element(&l.nodes, tag, attrs, "")
	}
}

// Text emits a single run. The text argument is already XML escaped.
func (l *Layer) Text(attrs, value string) {
	if strings.Contains(value, "<") {
		l.Raw("<text" + attrs + ">" + value + "</text>")
		return
	}
	l.out.WriteString("<text" + attrs + ">" + value + "</text>")
	if l.native {
		l.native = l.fragment.Element(&l.nodes, "text", attrs, value)
	}
}
