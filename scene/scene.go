// Package scene defines the vector representation of a rendered diagram. A Scene
// is a tree of groups, shapes, paths and text, with the coordinates and paint of
// the SVG output, and an index for hit testing.
package scene

import "math"

// Rect is an axis-aligned rectangle in scene coordinates.
type Rect struct {
	X, Y, W, H float64
}

// Empty reports whether r has zero or negative area.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// Contains reports whether (x, y) lies inside r.
func (r Rect) Contains(x, y float64) bool {
	return x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
}

// Union returns the smallest Rect containing both r and o.
func (r Rect) Union(o Rect) Rect {
	if r.Empty() {
		return o
	}
	if o.Empty() {
		return r
	}
	x0 := math.Min(r.X, o.X)
	y0 := math.Min(r.Y, o.Y)
	x1 := math.Max(r.X+r.W, o.X+o.W)
	y1 := math.Max(r.Y+r.H, o.Y+o.H)
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// Affine is a 2D affine transform matrix:
//
//	x' = A*x + C*y + E
//	y' = B*x + D*y + F
type Affine struct {
	A, B, C, D, E, F float64
}

// Identity returns the identity Affine transform.
func Identity() Affine { return Affine{A: 1, D: 1} }

// IsIdentity reports whether m is the identity transform.
func (m Affine) IsIdentity() bool {
	return m.A == 1 && m.B == 0 && m.C == 0 && m.D == 1 && m.E == 0 && m.F == 0
}

// Apply transforms point (x, y).
func (m Affine) Apply(x, y float64) (float64, float64) {
	return m.A*x + m.C*y + m.E, m.B*x + m.D*y + m.F
}

// ApplyRect returns the bounding box of r transformed by m.
func (m Affine) ApplyRect(r Rect) Rect {
	if m.IsIdentity() {
		return r
	}
	x0, y0 := m.Apply(r.X, r.Y)
	x1, y1 := m.Apply(r.X+r.W, r.Y)
	x2, y2 := m.Apply(r.X, r.Y+r.H)
	x3, y3 := m.Apply(r.X+r.W, r.Y+r.H)
	minX := math.Min(math.Min(x0, x1), math.Min(x2, x3))
	maxX := math.Max(math.Max(x0, x1), math.Max(x2, x3))
	minY := math.Min(math.Min(y0, y1), math.Min(y2, y3))
	maxY := math.Max(math.Max(y0, y1), math.Max(y2, y3))
	return Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
}

// Mul composes m followed by o (i.e. m * o, applying o then m).
func (m Affine) Mul(o Affine) Affine {
	return Affine{
		A: m.A*o.A + m.C*o.B,
		B: m.B*o.A + m.D*o.B,
		C: m.A*o.C + m.C*o.D,
		D: m.B*o.C + m.D*o.D,
		E: m.A*o.E + m.C*o.F + m.E,
		F: m.B*o.E + m.D*o.F + m.F,
	}
}

// Translate returns a translation matrix.
func Translate(tx, ty float64) Affine { return Affine{A: 1, D: 1, E: tx, F: ty} }

// Scale returns a scale matrix.
func Scale(sx, sy float64) Affine { return Affine{A: sx, D: sy} }

// Rotate returns a clockwise rotation matrix in degrees around (cx, cy).
func Rotate(deg, cx, cy float64) Affine {
	rad := deg * math.Pi / 180
	s, c := math.Sin(rad), math.Cos(rad)
	r := Affine{A: c, B: s, C: -s, D: c}
	if cx == 0 && cy == 0 {
		return r
	}
	return Translate(cx, cy).Mul(r).Mul(Translate(-cx, -cy))
}

// NodeKind identifies the primitive type of a Scene Node.
type NodeKind uint8

// Node kinds.
const (
	KindGroup NodeKind = iota
	KindLink
	KindRect
	KindCircle
	KindEllipse
	KindLine
	KindPolygon
	KindPolyline
	KindPath
	KindText
	KindIcon
	KindImage
	KindMath
)

// PathOp is one command in a vector path.
type PathOp uint8

// Path commands.
const (
	PathMove PathOp = iota
	PathLine
	PathQuad
	PathCube
	PathClose
)

// PathCmd is a single absolute vector path command in local coordinates.
type PathCmd struct {
	Op             PathOp
	X1, Y1, X2, Y2 float64
	X, Y           float64
}

// Paint holds inheritable SVG/CSS styling properties for a Node.
type Paint struct {
	Fill            string
	FillOpacity     float64 // negative means unset (inherit / default 1)
	Stroke          string
	StrokeWidth     float64 // negative means unset (inherit / default 1)
	StrokeOpacity   float64 // negative means unset
	StrokeDasharray []float64
	StrokeDashoff   float64
	StrokeLinecap   string
	StrokeLinejoin  string
	Opacity         float64 // negative means unset (default 1)
	Color           string
	FontSize        float64 // <= 0 means inherit
	FontWeight      string
	FontStyle       string
	FontFamily      string
	TextAnchor      string
	TextDecoration  string
	DominantBase    string
	PointerEvents   string
	ThemeRadius     bool // true when style specifies rx:var(--_r)
	RxOverride      float64
	HasRxOverride   bool
}

// DefaultPaint returns a Paint with all numeric fields marked unset.
func DefaultPaint() Paint {
	return Paint{
		FillOpacity:   -1,
		StrokeWidth:   -1,
		StrokeOpacity: -1,
		Opacity:       -1,
	}
}

// TextSpan is a single run inside a KindText Node.
type TextSpan struct {
	Text          string
	X, Y          float64
	HasX, HasY    bool
	DX, DY        float64
	TextAnchor    string
	Fill          string
	FontWeight    string
	FontStyle     string
	FontFamily    string
	FontSize      float64
	Smaller       bool
	BaselineShift string // "sub", "super", ""
	Underline     bool
	Opacity       float64 // < 0 unset
}

// Node is an element of a Scene.
type Node struct {
	Kind      NodeKind
	Class     string
	DataID    string
	ID        string
	Tooltip   string
	Href      string
	Target    string
	ClipPath  string // clipPath id referenced by url(#id)
	Transform Affine
	Paint     Paint

	// Geometry fields by Kind:
	// Rect/Image/Icon/Math: X, Y, W, H, Rx, Ry
	// Circle: X=cx, Y=cy, R=r
	// Ellipse: X=cx, Y=cy, Rx=rx, Ry=ry
	// Line: X=x1, Y=y1, W=x2, H=y2
	X, Y, W, H float64
	R, Rx, Ry  float64

	// Points holds [x0, y0, x1, y1, ...] for Polygon/Polyline.
	Points []float64
	// PathD is the original SVG `d` string; PathCmds holds parsed absolute commands.
	PathD    string
	PathCmds []PathCmd
	// Spans holds text runs for KindText.
	Spans []TextSpan
	// IconName and InnerSVG for KindIcon / KindMath.
	IconName string
	InnerSVG string
	// PreserveAspectRatio for KindImage.
	PreserveAspect string

	Children []*Node
}

// NewNode creates a primitive with inherited paint and an identity transform.
func NewNode(kind NodeKind) *Node {
	return &Node{Kind: kind, Paint: DefaultPaint(), Transform: Identity()}
}

// HitKind classifies an interactive element in the Scene.
type HitKind uint8

// Hit item kinds.
const (
	HitNode HitKind = iota
	HitCluster
	HitEdge
	HitEdgeLabel
	HitLink
	HitItemOther
)

// HitItem describes an interactive diagram entity in world coordinates.
type HitItem struct {
	Kind     HitKind
	ID       string
	Class    string
	Href     string
	Internal bool
	Tooltip  string
	Bounds   Rect
	World    Affine
	Node     *Node
}

// LinkInfo describes a hyperlink present in the diagram.
type LinkInfo struct {
	ID       string
	Href     string
	Internal bool
}

// Meta carries metadata from the Pele render result into the Scene.
type Meta struct {
	Type        string
	MermaidType string
	Width       int
	Height      int
	Links       []LinkInfo
}

// Scene is the complete vector representation of a rendered Pele diagram.
type Scene struct {
	Type           string
	MermaidType    string
	Width          float64
	Height         float64
	Fill           string
	FontSize       float64
	FontFamily     string
	FontFamilyMono string
	AccTitle       string
	AccDescr       string
	Series         [8]string // optional --pele-series-1..8 CSS overrides
	Links          []LinkInfo
	Clips          map[string][]*Node
	Root           []*Node
	HitItems       []HitItem
	RawSVG         string
}

// SVG returns the SVG output that corresponds to the scene.
func (s *Scene) SVG() string {
	if s == nil {
		return ""
	}
	return s.RawSVG
}

// Bounds returns the diagram's viewBox rectangle.
func (s *Scene) Bounds() Rect {
	if s == nil {
		return Rect{}
	}
	return Rect{W: s.Width, H: s.Height}
}

// Lookup finds the first HitItem matching id (preferring non-cluster nodes over clusters).
func (s *Scene) Lookup(id string) *HitItem {
	if s == nil || id == "" {
		return nil
	}
	var fallback *HitItem
	for i := range s.HitItems {
		item := &s.HitItems[i]
		if item.ID == id {
			if item.Kind != HitCluster {
				return item
			}
			if fallback == nil {
				fallback = item
			}
		}
	}
	return fallback
}

// HitTest returns the top-most interactive HitItem at scene coordinates (x, y), or nil.
// Nodes, links, edge labels, and edges take precedence over background clusters.
func (s *Scene) HitTest(x, y float64) *HitItem {
	if s == nil {
		return nil
	}
	var clusterHit *HitItem
	var edgeHit *HitItem
	for i := len(s.HitItems) - 1; i >= 0; i-- {
		item := &s.HitItems[i]
		if !item.hitContains(x, y) {
			continue
		}
		switch item.Kind {
		case HitCluster:
			if clusterHit == nil {
				clusterHit = item
			}
		case HitEdge:
			if edgeHit == nil {
				edgeHit = item
			}
		default:
			return item
		}
	}
	if edgeHit != nil {
		return edgeHit
	}
	return clusterHit
}

// HitAll returns all interactive HitItems at scene coordinates (x, y), top-most first.
func (s *Scene) HitAll(x, y float64) []HitItem {
	if s == nil {
		return nil
	}
	var out []HitItem
	for i := len(s.HitItems) - 1; i >= 0; i-- {
		if s.HitItems[i].hitContains(x, y) {
			out = append(out, s.HitItems[i])
		}
	}
	return out
}

func (item *HitItem) hitContains(x, y float64) bool {
	const edgeTol = 6.0
	if item.Kind == HitEdge {
		expanded := Rect{
			X: item.Bounds.X - edgeTol,
			Y: item.Bounds.Y - edgeTol,
			W: item.Bounds.W + 2*edgeTol,
			H: item.Bounds.H + 2*edgeTol,
		}
		if !expanded.Contains(x, y) {
			return false
		}
		return nodeNearPoint(item.Node, item.World, x, y, edgeTol)
	}
	if !item.Bounds.Contains(x, y) {
		return false
	}
	return nodeContainsPoint(item.Node, item.World, x, y)
}

func nodeContainsPoint(n *Node, world Affine, wx, wy float64) bool {
	if n == nil {
		return false
	}
	m := world.Mul(n.Transform)
	switch n.Kind {
	case KindGroup, KindLink:
		for i := len(n.Children) - 1; i >= 0; i-- {
			if nodeContainsPoint(n.Children[i], m, wx, wy) {
				return true
			}
		}
		return false
	case KindRect, KindImage, KindIcon, KindMath:
		lx, ly, ok := invertPoint(m, wx, wy)
		if !ok {
			return false
		}
		return lx >= n.X && lx <= n.X+n.W && ly >= n.Y && ly <= n.Y+n.H
	case KindCircle:
		lx, ly, ok := invertPoint(m, wx, wy)
		if !ok {
			return false
		}
		dx, dy := lx-n.X, ly-n.Y
		return dx*dx+dy*dy <= n.R*n.R
	case KindEllipse:
		lx, ly, ok := invertPoint(m, wx, wy)
		if !ok || n.Rx <= 0 || n.Ry <= 0 {
			return false
		}
		dx := (lx - n.X) / n.Rx
		dy := (ly - n.Y) / n.Ry
		return dx*dx+dy*dy <= 1
	case KindPolygon:
		lx, ly, ok := invertPoint(m, wx, wy)
		if !ok {
			return false
		}
		return pointInPolygon(n.Points, lx, ly)
	case KindPath:
		lx, ly, ok := invertPoint(m, wx, wy)
		if !ok {
			return false
		}
		if len(n.PathCmds) > 0 {
			return pointInPath(n.PathCmds, lx, ly)
		}
		return false
	case KindText:
		return false
	default:
		return false
	}
}

func nodeNearPoint(n *Node, world Affine, wx, wy, tol float64) bool {
	if n == nil {
		return false
	}
	m := world.Mul(n.Transform)
	switch n.Kind {
	case KindGroup, KindLink:
		for _, ch := range n.Children {
			if nodeNearPoint(ch, m, wx, wy, tol) {
				return true
			}
		}
		return false
	case KindLine:
		x1, y1 := m.Apply(n.X, n.Y)
		x2, y2 := m.Apply(n.W, n.H)
		return distToSegment(wx, wy, x1, y1, x2, y2) <= tol
	case KindPolyline, KindPolygon:
		for i := 0; i+3 < len(n.Points); i += 2 {
			x1, y1 := m.Apply(n.Points[i], n.Points[i+1])
			x2, y2 := m.Apply(n.Points[i+2], n.Points[i+3])
			if distToSegment(wx, wy, x1, y1, x2, y2) <= tol {
				return true
			}
		}
		return false
	case KindPath:
		pts := flattenPath(n.PathCmds, m)
		for i := 0; i+3 < len(pts); i += 2 {
			if math.IsNaN(pts[i]) || math.IsNaN(pts[i+2]) {
				continue
			}
			if distToSegment(wx, wy, pts[i], pts[i+1], pts[i+2], pts[i+3]) <= tol {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func invertPoint(m Affine, wx, wy float64) (float64, float64, bool) {
	if m.IsIdentity() {
		return wx, wy, true
	}
	det := m.A*m.D - m.B*m.C
	if math.Abs(det) < 1e-12 {
		return 0, 0, false
	}
	dx := wx - m.E
	dy := wy - m.F
	return (m.D*dx - m.C*dy) / det, (-m.B*dx + m.A*dy) / det, true
}

func distToSegment(px, py, x1, y1, x2, y2 float64) float64 {
	dx, dy := x2-x1, y2-y1
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return math.Hypot(px-x1, py-y1)
	}
	t := math.Max(0, math.Min(1, ((px-x1)*dx+(py-y1)*dy)/l2))
	return math.Hypot(px-(x1+t*dx), py-(y1+t*dy))
}

func pointInPolygon(pts []float64, x, y float64) bool {
	n := len(pts) / 2
	if n < 3 {
		return false
	}
	inside := false
	j := n - 1
	for i := 0; i < n; i++ {
		xi, yi := pts[2*i], pts[2*i+1]
		xj, yj := pts[2*j], pts[2*j+1]
		if ((yi > y) != (yj > y)) && (x < (xj-xi)*(y-yi)/(yj-yi)+xi) {
			inside = !inside
		}
		j = i
	}
	return inside
}

func pointInPath(cmds []PathCmd, x, y float64) bool {
	pts := flattenPath(cmds, Identity())
	if len(pts) < 6 {
		return false
	}
	// Check each NaN-separated subpath.
	start := 0
	for start < len(pts) {
		end := start
		for end < len(pts) && !math.IsNaN(pts[end]) {
			end += 2
		}
		if end-start >= 6 && pointInPolygon(pts[start:end], x, y) {
			return true
		}
		start = end + 2
	}
	return false
}
