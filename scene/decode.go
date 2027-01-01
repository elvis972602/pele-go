package scene

import (
	"encoding/xml"
	"io"
	"math"
	"strconv"
	"strings"
)

// BuildFromSVG decodes an SVG into a Scene. It supports the elements and
// attributes that Pele produces. Other elements can be ignored.
func BuildFromSVG(rawSVG string, meta Meta) (*Scene, error) {
	sc := &Scene{
		Type:        meta.Type,
		MermaidType: meta.MermaidType,
		Width:       float64(meta.Width),
		Height:      float64(meta.Height),
		FontSize:    16,
		Links:       meta.Links,
		Clips:       make(map[string][]*Node),
		RawSVG:      rawSVG,
	}
	if rawSVG == "" {
		return sc, nil
	}

	dec := xml.NewDecoder(strings.NewReader(rawSVG))
	var stack []*frame
	rootSeen := false
	inDefs := false
	var currentClipID string
	var currentClipNodes []*Node

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			tag := t.Name.Local
			if !rootSeen && tag == "svg" {
				rootSeen = true
				parseRootAttrs(sc, t.Attr)
				continue
			}
			if tag == "defs" {
				inDefs = true
				continue
			}
			if inDefs && tag == "clipPath" {
				currentClipID = attrVal(t.Attr, "id")
				currentClipNodes = nil
				continue
			}
			if tag == "title" {
				var txt string
				if err := dec.DecodeElement(&txt, &t); err != nil {
					return nil, err
				}
				if len(stack) == 0 {
					sc.AccTitle = txt
				} else {
					stack[len(stack)-1].node.Tooltip = txt
				}
				continue
			}
			if tag == "desc" {
				var txt string
				if err := dec.DecodeElement(&txt, &t); err != nil {
					return nil, err
				}
				if len(stack) == 0 {
					sc.AccDescr = txt
				}
				continue
			}
			if tag == "svg" {
				// Nested icon or math SVG.
				node := buildNestedSVGNode(dec, t)
				appendChild(sc, stack, currentClipID != "", &currentClipNodes, node)
				continue
			}
			if tag == "foreignObject" {
				// Math HTML block.
				node := buildForeignObjectNode(dec, t)
				appendChild(sc, stack, currentClipID != "", &currentClipNodes, node)
				continue
			}
			if tag == "tspan" {
				if len(stack) > 0 && stack[len(stack)-1].node.Kind == KindText {
					sp := parseTSpanAttrs(t.Attr)
					var txt string
					if err := dec.DecodeElement(&txt, &t); err != nil {
						return nil, err
					}
					sp.Text = txt
					stack[len(stack)-1].node.Spans = append(stack[len(stack)-1].node.Spans, sp)
					continue
				}
			}

			node := buildElementNode(tag, t.Attr)
			if node == nil {
				// Skip unknown element cleanly.
				if err := dec.Skip(); err != nil {
					return nil, err
				}
				continue
			}
			appendChild(sc, stack, currentClipID != "", &currentClipNodes, node)
			stack = append(stack, &frame{tag: tag, node: node})

		case xml.CharData:
			if len(stack) > 0 && stack[len(stack)-1].node.Kind == KindText {
				s := string(t)
				if s != "" {
					n := stack[len(stack)-1].node
					sp := TextSpan{Text: s, Opacity: -1}
					if len(n.Spans) == 0 {
						sp.X = n.X
						sp.Y = n.Y
						sp.HasX = true
						sp.HasY = true
					}
					n.Spans = append(n.Spans, sp)
				}
			}

		case xml.EndElement:
			tag := t.Name.Local
			if tag == "defs" {
				inDefs = false
				continue
			}
			if inDefs && tag == "clipPath" {
				if currentClipID != "" {
					sc.Clips[currentClipID] = currentClipNodes
				}
				currentClipID = ""
				currentClipNodes = nil
				continue
			}
			if len(stack) > 0 && stack[len(stack)-1].tag == tag {
				stack = stack[:len(stack)-1]
			}
		}
	}

	sc.buildHitIndex()
	return sc, nil
}

type frame struct {
	tag  string
	node *Node
}

func appendChild(sc *Scene, stack []*frame, inClip bool, clipNodes *[]*Node, node *Node) {
	if len(stack) > 0 {
		parent := stack[len(stack)-1].node
		parent.Children = append(parent.Children, node)
	} else if inClip {
		*clipNodes = append(*clipNodes, node)
	} else {
		sc.Root = append(sc.Root, node)
	}
}

func attrVal(attrs []xml.Attr, name string) string {
	for _, a := range attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func parseRootAttrs(sc *Scene, attrs []xml.Attr) {
	for _, a := range attrs {
		switch a.Name.Local {
		case "fill":
			sc.Fill = a.Value
		case "width":
			if v, err := strconv.ParseFloat(a.Value, 64); err == nil && sc.Width == 0 {
				sc.Width = v
			}
		case "height":
			if v, err := strconv.ParseFloat(a.Value, 64); err == nil && sc.Height == 0 {
				sc.Height = v
			}
		case "style":
			for _, decl := range strings.Split(a.Value, ";") {
				at := strings.IndexByte(decl, ':')
				if at <= 0 {
					continue
				}
				k := strings.TrimSpace(decl[:at])
				v := strings.TrimSpace(decl[at+1:])
				if strings.HasPrefix(k, "--pele-series-") {
					if idx, err := strconv.Atoi(strings.TrimPrefix(k, "--pele-series-")); err == nil && idx >= 1 && idx <= 8 {
						sc.Series[idx-1] = v
					}
				} else if k == "font" {
					if px := strings.Index(v, "px"); px > 0 {
						if fs, err := strconv.ParseFloat(strings.TrimSpace(v[:px]), 64); err == nil && fs > 0 {
							sc.FontSize = fs
						}
					}
				} else if k == "font-family" {
					sc.FontFamily = v
				} else if k == "--_fm" {
					sc.FontFamilyMono = v
				}
			}
		}
	}
}

func buildNestedSVGNode(dec *xml.Decoder, start xml.StartElement) *Node {
	n := newIconNode(start.Attr)
	var inner struct {
		Raw string `xml:",innerxml"`
	}
	_ = dec.DecodeElement(&inner, &start)
	n.InnerSVG = inner.Raw
	return n
}

func newIconNode(attrs []xml.Attr) *Node {
	cls := attrVal(attrs, "class")
	kind := KindIcon
	if strings.Contains(cls, "pele-math") {
		kind = KindMath
	}
	n := &Node{
		Kind:      kind,
		Class:     cls,
		DataID:    attrVal(attrs, "data-id"),
		IconName:  attrVal(attrs, "data-icon"),
		Transform: Identity(),
		Paint:     DefaultPaint(),
	}
	applyCommonAttrs(n, attrs)
	n.X = parseFloatAttr(attrs, "x")
	n.Y = parseFloatAttr(attrs, "y")
	n.W = parseFloatAttr(attrs, "width")
	n.H = parseFloatAttr(attrs, "height")
	return n
}

func buildForeignObjectNode(dec *xml.Decoder, start xml.StartElement) *Node {
	n := &Node{
		Kind:      KindMath,
		Class:     attrVal(start.Attr, "class"),
		Transform: Identity(),
		Paint:     DefaultPaint(),
	}
	applyCommonAttrs(n, start.Attr)
	n.X = parseFloatAttr(start.Attr, "x")
	n.Y = parseFloatAttr(start.Attr, "y")
	n.W = parseFloatAttr(start.Attr, "width")
	n.H = parseFloatAttr(start.Attr, "height")
	var inner struct {
		Raw string `xml:",innerxml"`
	}
	_ = dec.DecodeElement(&inner, &start)
	n.InnerSVG = inner.Raw
	return n
}

func buildElementNode(tag string, attrs []xml.Attr) *Node {
	n := &Node{Transform: Identity(), Paint: DefaultPaint()}
	switch tag {
	case "g":
		n.Kind = KindGroup
	case "a":
		n.Kind = KindLink
		n.Href = attrVal(attrs, "href")
		n.Target = attrVal(attrs, "target")
	case "rect":
		n.Kind = KindRect
		n.X = parseFloatAttr(attrs, "x")
		n.Y = parseFloatAttr(attrs, "y")
		n.W = parseFloatAttr(attrs, "width")
		n.H = parseFloatAttr(attrs, "height")
		n.Rx = parseFloatAttr(attrs, "rx")
		n.Ry = parseFloatAttr(attrs, "ry")
	case "circle":
		n.Kind = KindCircle
		n.X = parseFloatAttr(attrs, "cx")
		n.Y = parseFloatAttr(attrs, "cy")
		n.R = parseFloatAttr(attrs, "r")
	case "ellipse":
		n.Kind = KindEllipse
		n.X = parseFloatAttr(attrs, "cx")
		n.Y = parseFloatAttr(attrs, "cy")
		n.Rx = parseFloatAttr(attrs, "rx")
		n.Ry = parseFloatAttr(attrs, "ry")
	case "line":
		n.Kind = KindLine
		n.X = parseFloatAttr(attrs, "x1")
		n.Y = parseFloatAttr(attrs, "y1")
		n.W = parseFloatAttr(attrs, "x2")
		n.H = parseFloatAttr(attrs, "y2")
	case "polygon":
		n.Kind = KindPolygon
		n.Points = parsePoints(attrVal(attrs, "points"))
	case "polyline":
		n.Kind = KindPolyline
		n.Points = parsePoints(attrVal(attrs, "points"))
	case "path":
		n.Kind = KindPath
		n.PathD = attrVal(attrs, "d")
		n.PathCmds = ParsePath(n.PathD)
	case "text":
		n.Kind = KindText
		n.X = parseFloatAttr(attrs, "x")
		n.Y = parseFloatAttr(attrs, "y")
	case "image":
		n.Kind = KindImage
		n.X = parseFloatAttr(attrs, "x")
		n.Y = parseFloatAttr(attrs, "y")
		n.W = parseFloatAttr(attrs, "width")
		n.H = parseFloatAttr(attrs, "height")
		n.Href = attrVal(attrs, "href")
		n.PreserveAspect = attrVal(attrs, "preserveAspectRatio")
	default:
		return nil
	}
	applyCommonAttrs(n, attrs)
	return n
}

func applyCommonAttrs(n *Node, attrs []xml.Attr) {
	for _, a := range attrs {
		switch a.Name.Local {
		case "class":
			n.Class = a.Value
		case "data-id":
			n.DataID = a.Value
		case "id":
			n.ID = a.Value
		case "transform":
			n.Transform = parseTransform(a.Value)
		case "clip-path":
			if strings.HasPrefix(a.Value, "url(#") && strings.HasSuffix(a.Value, ")") {
				n.ClipPath = a.Value[5 : len(a.Value)-1]
			}
		case "fill":
			n.Paint.Fill = a.Value
		case "fill-opacity":
			if v, err := strconv.ParseFloat(a.Value, 64); err == nil {
				n.Paint.FillOpacity = v
			}
		case "stroke":
			n.Paint.Stroke = a.Value
		case "stroke-width":
			if v, ok := parsePxFloat(a.Value); ok {
				n.Paint.StrokeWidth = v
			}
		case "stroke-opacity":
			if v, err := strconv.ParseFloat(a.Value, 64); err == nil {
				n.Paint.StrokeOpacity = v
			}
		case "stroke-dasharray":
			n.Paint.StrokeDasharray = parseNumberList(a.Value)
		case "stroke-dashoffset":
			if v, ok := parsePxFloat(a.Value); ok {
				n.Paint.StrokeDashoff = v
			}
		case "stroke-linecap":
			n.Paint.StrokeLinecap = a.Value
		case "stroke-linejoin":
			n.Paint.StrokeLinejoin = a.Value
		case "opacity":
			if v, err := strconv.ParseFloat(a.Value, 64); err == nil {
				n.Paint.Opacity = v
			}
		case "color":
			n.Paint.Color = a.Value
		case "font-size":
			if v, ok := parsePxFloat(a.Value); ok {
				n.Paint.FontSize = v
			}
		case "font-weight":
			n.Paint.FontWeight = a.Value
		case "font-style":
			n.Paint.FontStyle = a.Value
		case "font-family":
			n.Paint.FontFamily = a.Value
		case "text-anchor":
			n.Paint.TextAnchor = a.Value
		case "text-decoration":
			n.Paint.TextDecoration = a.Value
		case "dominant-baseline":
			n.Paint.DominantBase = a.Value
		case "pointer-events":
			n.Paint.PointerEvents = a.Value
		case "style":
			applyInlineStyle(&n.Paint, a.Value)
		}
	}
}

func applyInlineStyle(p *Paint, raw string) {
	for _, decl := range strings.Split(raw, ";") {
		at := strings.IndexByte(decl, ':')
		if at <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(decl[:at]))
		v := strings.TrimSpace(decl[at+1:])
		if v == "" {
			continue
		}
		switch k {
		case "fill":
			p.Fill = v
		case "fill-opacity":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				p.FillOpacity = f
			}
		case "stroke":
			p.Stroke = v
		case "stroke-width":
			if f, ok := parsePxFloat(v); ok {
				p.StrokeWidth = f
			}
		case "stroke-opacity":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				p.StrokeOpacity = f
			}
		case "stroke-dasharray":
			p.StrokeDasharray = parseNumberList(v)
		case "stroke-dashoffset":
			if f, ok := parsePxFloat(v); ok {
				p.StrokeDashoff = f
			}
		case "stroke-linecap":
			p.StrokeLinecap = v
		case "stroke-linejoin":
			p.StrokeLinejoin = v
		case "opacity":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				p.Opacity = f
			}
		case "color":
			p.Color = v
		case "font-size":
			if f, ok := parsePxFloat(v); ok {
				p.FontSize = f
			}
		case "font-weight":
			p.FontWeight = v
		case "font-style":
			p.FontStyle = v
		case "font-family":
			p.FontFamily = v
		case "text-decoration":
			p.TextDecoration = v
		case "rx":
			if strings.Contains(v, "var(--_r)") || strings.Contains(v, "var(--pele-radius") {
				p.ThemeRadius = true
			} else if f, ok := parsePxFloat(v); ok {
				p.ThemeRadius = false
				p.RxOverride = f
				p.HasRxOverride = true
			}
		}
	}
}

func parseTSpanAttrs(attrs []xml.Attr) TextSpan {
	sp := TextSpan{Opacity: -1}
	for _, a := range attrs {
		switch a.Name.Local {
		case "x":
			if v, err := strconv.ParseFloat(a.Value, 64); err == nil {
				sp.X = v
				sp.HasX = true
			}
		case "y":
			if v, err := strconv.ParseFloat(a.Value, 64); err == nil {
				sp.Y = v
				sp.HasY = true
			}
		case "dx":
			if v, ok := parsePxFloat(a.Value); ok {
				sp.DX = v
			}
		case "dy":
			if v, ok := parsePxFloat(a.Value); ok {
				sp.DY = v
			}
		case "text-anchor":
			sp.TextAnchor = a.Value
		case "fill":
			sp.Fill = a.Value
		case "font-weight":
			sp.FontWeight = a.Value
		case "font-style":
			sp.FontStyle = a.Value
		case "font-family":
			sp.FontFamily = a.Value
		case "font-size":
			if a.Value == "smaller" {
				sp.Smaller = true
			} else if v, ok := parsePxFloat(a.Value); ok {
				sp.FontSize = v
			}
		case "baseline-shift":
			sp.BaselineShift = a.Value
		case "text-decoration":
			sp.Underline = strings.Contains(a.Value, "underline")
		case "opacity":
			if v, err := strconv.ParseFloat(a.Value, 64); err == nil {
				sp.Opacity = v
			}
		}
	}
	return sp
}

func parseFloatAttr(attrs []xml.Attr, name string) float64 {
	s := attrVal(attrs, name)
	if s == "" {
		return 0
	}
	v, _ := strconv.ParseFloat(strings.TrimSuffix(s, "px"), 64)
	return v
}

// parsePxFloat parses a length in pixels. NaN, which upstream writes for some
// invalid widths, is not a length.
func parsePxFloat(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "px")
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && !math.IsNaN(v)
}

func parsePoints(s string) []float64 {
	return parseNumberList(s)
}

func parseNumberList(s string) []float64 {
	if s == "" || s == "none" {
		return nil
	}
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t' || r == '\n' || r == '\r'
	})
	out := make([]float64, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSuffix(f, "px")
		if v, err := strconv.ParseFloat(f, 64); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func parseTransform(raw string) Affine {
	m := Identity()
	s := raw
	for len(s) > 0 {
		open := strings.IndexByte(s, '(')
		if open < 0 {
			break
		}
		closeIdx := strings.IndexByte(s[open+1:], ')')
		if closeIdx < 0 {
			break
		}
		fn := strings.TrimSpace(s[:open])
		args := parseNumberList(s[open+1 : open+1+closeIdx])
		switch fn {
		case "translate":
			tx, ty := 0.0, 0.0
			if len(args) >= 1 {
				tx = args[0]
			}
			if len(args) >= 2 {
				ty = args[1]
			}
			m = m.Mul(Translate(tx, ty))
		case "scale":
			sx, sy := 1.0, 1.0
			if len(args) >= 1 {
				sx = args[0]
				sy = sx
			}
			if len(args) >= 2 {
				sy = args[1]
			}
			m = m.Mul(Scale(sx, sy))
		case "rotate":
			if len(args) >= 3 {
				m = m.Mul(Rotate(args[0], args[1], args[2]))
			} else if len(args) >= 1 {
				m = m.Mul(Rotate(args[0], 0, 0))
			}
		case "matrix":
			if len(args) >= 6 {
				m = m.Mul(Affine{A: args[0], B: args[1], C: args[2], D: args[3], E: args[4], F: args[5]})
			}
		}
		s = s[open+1+closeIdx+1:]
	}
	return m
}

func (sc *Scene) buildHitIndex() {
	internalByHref := make(map[string]bool, len(sc.Links))
	for _, l := range sc.Links {
		if l.Internal {
			internalByHref[l.Href] = true
		}
	}
	var walk func(nodes []*Node, world Affine, inheritedHref string)
	walk = func(nodes []*Node, world Affine, inheritedHref string) {
		for _, n := range nodes {
			if n.Paint.PointerEvents == "none" || strings.Contains(n.Class, "pele-casings") {
				continue
			}
			href := inheritedHref
			if n.Kind == KindLink && n.Href != "" {
				href = n.Href
			}
			kind, interactive := classifyHitNode(n, href)
			if interactive {
				bounds := computeNodeBounds(n, world)
				if !bounds.Empty() {
					sc.HitItems = append(sc.HitItems, HitItem{
						Kind:     kind,
						ID:       n.DataID,
						Class:    n.Class,
						Href:     href,
						Internal: internalByHref[href],
						Tooltip:  n.Tooltip,
						Bounds:   bounds,
						World:    world,
						Node:     n,
					})
				}
			}
			nextWorld := world.Mul(n.Transform)
			if len(n.Children) > 0 {
				walk(n.Children, nextWorld, href)
			}
		}
	}
	walk(sc.Root, Identity(), "")
}

func classifyHitNode(n *Node, href string) (HitKind, bool) {
	cls := n.Class
	if n.DataID != "" {
		switch {
		case strings.Contains(cls, "pele-cluster-title"):
			return HitItemOther, false
		case strings.Contains(cls, "pele-cluster") || strings.Contains(cls, "pele-boundary") || strings.Contains(cls, "pele-lane") || strings.Contains(cls, "pele-group"):
			return HitCluster, true
		case strings.Contains(cls, "pele-edge-label"):
			return HitEdgeLabel, true
		case strings.Contains(cls, "pele-edge") || strings.Contains(cls, "pele-relation") || strings.Contains(cls, "pele-message") || strings.Contains(cls, "pele-transition"):
			return HitEdge, true
		default:
			return HitNode, true
		}
	}
	if n.Kind == KindLink && href != "" {
		return HitLink, true
	}
	return HitItemOther, false
}

func computeNodeBounds(n *Node, world Affine) Rect {
	m := world.Mul(n.Transform)
	switch n.Kind {
	case KindGroup, KindLink:
		var r Rect
		for _, ch := range n.Children {
			r = r.Union(computeNodeBounds(ch, m))
		}
		return r
	case KindRect, KindImage, KindIcon, KindMath:
		return m.ApplyRect(Rect{X: n.X, Y: n.Y, W: n.W, H: n.H})
	case KindCircle:
		return m.ApplyRect(Rect{X: n.X - n.R, Y: n.Y - n.R, W: 2 * n.R, H: 2 * n.R})
	case KindEllipse:
		return m.ApplyRect(Rect{X: n.X - n.Rx, Y: n.Y - n.Ry, W: 2 * n.Rx, H: 2 * n.Ry})
	case KindLine:
		x1, y1 := m.Apply(n.X, n.Y)
		x2, y2 := m.Apply(n.W, n.H)
		return Rect{X: math.Min(x1, x2), Y: math.Min(y1, y2), W: math.Abs(x2 - x1), H: math.Abs(y2 - y1)}
	case KindPolygon, KindPolyline:
		if len(n.Points) < 2 {
			return Rect{}
		}
		minX, minY := math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		for i := 0; i+1 < len(n.Points); i += 2 {
			x, y := m.Apply(n.Points[i], n.Points[i+1])
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
		return Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
	case KindPath:
		return pathBounds(n.PathCmds, m)
	default:
		return Rect{}
	}
}
