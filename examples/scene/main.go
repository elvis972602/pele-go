// Command scene draws a Mermaid diagram on an HTML canvas. It shows how to
// implement a renderer for scenes.
//
//	go run ./examples/scene [file.mmd] > diagram.html
//
// It reads standard input if no file is given. See README.md for limitations.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	pele "github.com/elvis972602/pele-go"
	_ "github.com/elvis972602/pele-go/all"
	"github.com/elvis972602/pele-go/scene"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	in := os.Stdin
	if len(os.Args) > 1 {
		f, err := os.Open(os.Args[1])
		if err != nil {
			return err
		}
		defer f.Close()
		in = f
	}
	src, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	sc, err := pele.RenderScene(string(src))
	if err != nil {
		return err
	}
	c := &canvas{scene: sc}
	c.nodes(sc.Root, style{
		fill:        "var(--_fg)",
		stroke:      "none",
		strokeWidth: 1,
		alpha:       1,
		fontSize:    sc.FontSize,
		fontFamily:  sc.FontFamily,
		anchor:      "start",
	})
	_, err = fmt.Printf(page, sc.Width, sc.Height, sc.Width, sc.Height, resolve("var(--_bg)"), c.js.String())
	return err
}

// theme contains the values of the CSS variables used in scenes. For other
// variables, resolve uses the fallback, as in "var(--pele-series-1,#4c78a8)".
var theme = map[string]string{
	"--_bg": "#ffffff", // --pele-bg
	"--_fg": "#1f1f1f", // --pele-fg
	"--_m":  "#6e6e6e", // --pele-muted
	"--_l":  "#1f1f1f", // --pele-line
	"--_s":  "#f3f3f3", // --pele-surface
	"--_a":  "#e6e6e6", // --pele-surface-alt
	"--_b":  "#8a8a8a", // --pele-border
	"--_c":  "#5b7bd5", // --pele-accent
	"--_tw": "bold",    // --pele-title-weight
	"--_hw": "bold",    // --pele-heading-weight
	"--_w":  "bold",    // --pele-bold-weight
	"--_fm": "monospace",
}

// themeRadius is the corner radius of shapes that follow --pele-radius.
const themeRadius = 4

// resolve returns the value of a CSS variable reference.
func resolve(v string) string {
	for strings.HasPrefix(v, "var(") && strings.HasSuffix(v, ")") {
		name, fallback, _ := strings.Cut(v[len("var("):len(v)-1], ",")
		if value, ok := theme[strings.TrimSpace(name)]; ok {
			v = value
		} else {
			v = strings.TrimSpace(fallback)
		}
	}
	return v
}

// style contains the inherited paint properties.
type style struct {
	fill, stroke           string
	strokeWidth, alpha     float64
	fillAlpha, strokeAlpha float64 // zero means opaque
	dash                   []float64
	fontSize               float64
	fontFamily, fontWeight string
	fontStyle, anchor      string
}

func (s style) with(p scene.Paint) style {
	set := func(dst *string, v string) {
		if v != "" {
			*dst = v
		}
	}
	set(&s.fill, p.Fill)
	set(&s.stroke, p.Stroke)
	set(&s.fontFamily, p.FontFamily)
	set(&s.fontWeight, p.FontWeight)
	set(&s.fontStyle, p.FontStyle)
	set(&s.anchor, p.TextAnchor)
	if p.StrokeWidth >= 0 {
		s.strokeWidth = p.StrokeWidth
	}
	if p.FontSize > 0 {
		s.fontSize = p.FontSize
	}
	if p.StrokeDasharray != nil {
		s.dash = p.StrokeDasharray
	}
	if p.FillOpacity >= 0 {
		s.fillAlpha = p.FillOpacity
	}
	if p.StrokeOpacity >= 0 {
		s.strokeAlpha = p.StrokeOpacity
	}
	if p.Opacity >= 0 {
		s.alpha *= p.Opacity
	}
	return s
}

type canvas struct {
	scene *scene.Scene
	js    strings.Builder
}

// call writes a method call on the canvas context.
func (c *canvas) call(method string, args ...any) {
	c.js.WriteString("c." + method + "(")
	for i, a := range args {
		if i > 0 {
			c.js.WriteByte(',')
		}
		c.js.WriteString(literal(a))
	}
	c.js.WriteString(");\n")
}

func (c *canvas) set(property string, value any) {
	c.js.WriteString("c." + property + "=" + literal(value) + ";\n")
}

// literal returns v as JavaScript. Marshal escapes "<", so that text cannot
// close the script element.
func literal(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func (c *canvas) nodes(list []*scene.Node, inherited style) {
	for _, n := range list {
		c.node(n, inherited.with(n.Paint))
	}
}

func (c *canvas) node(n *scene.Node, s style) {
	c.call("save")
	defer c.call("restore")
	if !n.Transform.IsIdentity() {
		t := n.Transform
		c.call("transform", t.A, t.B, t.C, t.D, t.E, t.F)
	}
	if clip := c.scene.Clips[n.ClipPath]; len(clip) > 0 {
		c.call("beginPath")
		for _, shape := range clip {
			c.outline(shape)
		}
		c.call("clip")
	}
	switch n.Kind {
	case scene.KindGroup, scene.KindLink:
		c.nodes(n.Children, s)
	case scene.KindText:
		c.text(n, s)
	case scene.KindIcon, scene.KindImage, scene.KindMath:
	default:
		c.call("beginPath")
		c.outline(n)
		c.paint(s)
	}
}

func (c *canvas) paint(s style) {
	opacity := func(v float64) float64 {
		if v == 0 {
			return s.alpha
		}
		return s.alpha * v
	}
	if fill := resolve(s.fill); fill != "none" {
		c.set("globalAlpha", opacity(s.fillAlpha))
		c.set("fillStyle", fill)
		c.call("fill")
	}
	if stroke := resolve(s.stroke); stroke != "none" && s.strokeWidth > 0 {
		c.set("globalAlpha", opacity(s.strokeAlpha))
		c.set("strokeStyle", stroke)
		c.set("lineWidth", s.strokeWidth)
		if len(s.dash) > 0 {
			c.call("setLineDash", s.dash)
		}
		c.call("stroke")
	}
}

// outline adds the shape of n to the current path.
func (c *canvas) outline(n *scene.Node) {
	switch n.Kind {
	case scene.KindRect:
		rx, ry := n.Rx, n.Ry
		if n.Paint.ThemeRadius {
			rx = themeRadius
		}
		if ry == 0 {
			ry = rx
		}
		rx, ry = min(rx, n.W/2), min(ry, n.H/2)
		c.call("roundRect", n.X, n.Y, n.W, n.H, map[string]float64{"x": rx, "y": ry})
	case scene.KindCircle:
		c.call("ellipse", n.X, n.Y, n.R, n.R, 0, 0, 7)
	case scene.KindEllipse:
		c.call("ellipse", n.X, n.Y, n.Rx, n.Ry, 0, 0, 7)
	case scene.KindLine:
		c.call("moveTo", n.X, n.Y)
		c.call("lineTo", n.W, n.H)
	case scene.KindPolygon, scene.KindPolyline:
		for i := 0; i+1 < len(n.Points); i += 2 {
			method := "lineTo"
			if i == 0 {
				method = "moveTo"
			}
			c.call(method, n.Points[i], n.Points[i+1])
		}
		if n.Kind == scene.KindPolygon {
			c.call("closePath")
		}
	case scene.KindPath:
		for _, p := range n.PathCmds {
			switch p.Op {
			case scene.PathMove:
				c.call("moveTo", p.X, p.Y)
			case scene.PathLine:
				c.call("lineTo", p.X, p.Y)
			case scene.PathQuad:
				c.call("quadraticCurveTo", p.X1, p.Y1, p.X, p.Y)
			case scene.PathCube:
				c.call("bezierCurveTo", p.X1, p.Y1, p.X2, p.Y2, p.X, p.Y)
			case scene.PathClose:
				c.call("closePath")
			}
		}
	}
}

// textRun is a run of text in a single style. A line consists of one or more
// runs and is anchored as a whole.
type textRun struct {
	Text string `json:"text"`
	Font string `json:"font"`
	Fill string `json:"fill"`
}

func (c *canvas) text(n *scene.Node, s style) {
	var line []textRun
	x, y, anchor := n.X, n.Y, s.anchor
	flush := func() {
		if len(line) > 0 {
			c.js.WriteString("text(" + literal(line) + "," + literal(x) + "," + literal(y) + "," + literal(anchor) + ");\n")
		}
		line = nil
	}
	c.set("globalAlpha", s.alpha)
	for _, span := range n.Spans {
		if span.HasX || span.HasY {
			flush()
			if span.HasX {
				x = span.X
			}
			if span.HasY {
				y = span.Y
			}
		}
		own := s.with(scene.Paint{
			Fill: span.Fill, FontWeight: span.FontWeight, FontStyle: span.FontStyle, FontFamily: span.FontFamily,
			FontSize: span.FontSize, TextAnchor: span.TextAnchor, StrokeWidth: -1, FillOpacity: -1, StrokeOpacity: -1, Opacity: -1,
		})
		if span.Smaller {
			own.fontSize /= 1.2
		}
		anchor = own.anchor
		font := fmt.Sprintf("%s %s %gpx %s", own.fontStyle, resolve(own.fontWeight), own.fontSize, resolve(own.fontFamily))
		line = append(line, textRun{Text: span.Text, Font: strings.TrimSpace(font), Fill: resolve(own.fill)})
	}
	flush()
}

const page = `<!DOCTYPE html>
<meta charset="utf-8">
<title>Diagram</title>
<canvas style="width:%gpx;height:%gpx"></canvas>
<script>
const width = %g, height = %g, background = "%s";
const canvas = document.querySelector("canvas");
const c = canvas.getContext("2d");
canvas.width = width * devicePixelRatio;
canvas.height = height * devicePixelRatio;
c.scale(devicePixelRatio, devicePixelRatio);
c.fillStyle = background;
c.fillRect(0, 0, width, height);

function text(runs, x, y, anchor) {
  let total = 0;
  for (const run of runs) {
    c.font = run.font;
    total += c.measureText(run.text).width;
  }
  if (anchor === "middle") x -= total / 2;
  if (anchor === "end") x -= total;
  for (const run of runs) {
    c.font = run.font;
    c.fillStyle = run.fill;
    c.fillText(run.text, x, y);
    x += c.measureText(run.text).width;
  }
}

%s</script>
`
