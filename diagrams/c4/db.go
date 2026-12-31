package c4

import (
	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

func setElField(el *C4Element, key, val string) {
	switch key {
	case "label":
		el.Label = val
	case "type":
		el.Type = val
	case "descr":
		el.Descr = val
	case "techn":
		el.Techn = val
	case "sprite":
		el.Sprite = val
	case "tags":
		el.Tags = val
	case "link":
		el.Link = val
	case "bgColor":
		el.BgColor = val
	case "fontColor":
		el.FontColor = val
	case "borderColor":
		el.BorderColor = val
	case "shadowing":
		el.Shadowing = val
	case "shape":
		el.Shape = val
	case "legendText":
		el.LegendText = val
	case "legendSprite":
		el.LegendSprite = val
	default:
		if el.Extra == nil {
			el.Extra = make(map[string]string)
		}
		el.Extra[key] = val
	}
}

func setRelField(rel *C4Rel, key, val string) {
	switch key {
	case "label":
		rel.Label = val
	case "descr":
		rel.Descr = val
	case "techn":
		rel.Techn = val
	case "sprite":
		rel.Sprite = val
	case "tags":
		rel.Tags = val
	case "link":
		rel.Link = val
	case "textColor":
		rel.TextColor = val
	case "lineColor":
		rel.LineColor = val
	case "offsetX":
		rel.OffsetX, rel.HasOffX = jsstr.ParseInt(val)
	case "offsetY":
		rel.OffsetY, rel.HasOffY = jsstr.ParseInt(val)
	default:
		if rel.Extra == nil {
			rel.Extra = make(map[string]string)
		}
		rel.Extra[key] = val
	}
}

func attrAt(attrs []c4Attr, idx int) (c4Attr, bool) {
	if idx < 0 || idx >= len(attrs) {
		return c4Attr{}, false
	}
	return attrs[idx], true
}

func putEl(el *C4Element, field string, attrs []c4Attr, idx int) {
	a, ok := attrAt(attrs, idx)
	if !ok {
		return
	}
	if !a.IsNamed {
		setElField(el, field, a.Str)
	} else {
		setElField(el, a.Named.Key, a.Named.Value)
	}
}

func putRel(rel *C4Rel, field string, attrs []c4Attr, idx int) {
	a, ok := attrAt(attrs, idx)
	if !ok {
		return
	}
	if !a.IsNamed {
		setRelField(rel, field, a.Str)
	} else {
		setRelField(rel, a.Named.Key, a.Named.Value)
	}
}

func setElLabel(el *C4Element, attrs []c4Attr, idx int) {
	el.LabelAttr = nil
	a, ok := attrAt(attrs, idx)
	if !ok {
		el.Label = ""
		return
	}
	if a.IsNamed {
		el.Label = ""
		n := a.Named
		el.LabelAttr = &n
		setElField(el, n.Key, n.Value)
	} else {
		el.Label = a.Str
	}
}

func setRelLabel(rel *C4Rel, attrs []c4Attr, idx int) {
	rel.LabelAttr = nil
	a, ok := attrAt(attrs, idx)
	if !ok {
		rel.Label = ""
		return
	}
	if a.IsNamed {
		rel.Label = ""
		n := a.Named
		rel.LabelAttr = &n
		setRelField(rel, n.Key, n.Value)
	} else {
		rel.Label = a.Str
	}
}

// newModel returns an empty Model with the unnamed top-level global boundary.
func newModel() *Model {
	global := &C4Boundary{
		C4Element: C4Element{
			Alias: "global",
			Label: "global",
			Type:  "global",
		},
	}
	return &Model{
		Type:          "c4",
		Boundaries:    []*C4Boundary{global},
		ShapeInRow:    4,
		BoundaryInRow: 2,
		shapeIndex:    core.NewMap[string, *C4Shape](),
		boundaryIndex: core.NewMap[string, *C4Boundary](),
		relIndex:      make(map[string]map[string]*C4Rel),
		current:       global,
	}
}

func (db *Model) setC4Type(typ string) {
	db.C4Type = typ
}

func (db *Model) setTitle(title string) {
	db.Title = title
	db.HasTitle = title != ""
}

var reAccIndent = jsstr.Regexp(`\n\s+`)

func (db *Model) setAccDescription(descr string) {
	db.AccDescr = reAccIndent.ReplaceAllString(descr, "\n")
}

func (db *Model) ensureShape(alias c4Attr, titleIdx int, attrs []c4Attr) *C4Shape {
	var sh *C4Shape
	if !alias.IsNamed {
		sh, _ = db.shapeIndex.Get(alias.Str)
	}
	if sh == nil {
		sh = &C4Shape{}
		db.Shapes = append(db.Shapes, sh)
		if !alias.IsNamed {
			sh.Alias = alias.Str
			db.shapeIndex.Set(alias.Str, sh)
		} else {
			n := alias.Named
			sh.AliasAttr = &n
			setElField(&sh.C4Element, n.Key, n.Value)
		}
	}
	setElLabel(&sh.C4Element, attrs, titleIdx)
	return sh
}

func (db *Model) ensureBoundary(alias c4Attr, attrs []c4Attr) *C4Boundary {
	var b *C4Boundary
	if !alias.IsNamed {
		b, _ = db.boundaryIndex.Get(alias.Str)
	}
	if b == nil {
		b = &C4Boundary{}
		db.Boundaries = append(db.Boundaries, b)
		if !alias.IsNamed {
			b.Alias = alias.Str
			db.boundaryIndex.Set(alias.Str, b)
		} else {
			n := alias.Named
			b.AliasAttr = &n
			setElField(&b.C4Element, n.Key, n.Value)
		}
	}
	setElLabel(&b.C4Element, attrs, 1)
	return b
}

func (db *Model) addPersonOrSystem(kind string, attrs []c4Attr) {
	if len(attrs) == 0 {
		return
	}
	sh := db.ensureShape(attrs[0], 1, attrs)
	putEl(&sh.C4Element, "descr", attrs, 2)
	db.finishShape(sh, kind, attrs, 3)
}

func (db *Model) addContainer(kind string, attrs []c4Attr) {
	if len(attrs) == 0 {
		return
	}
	sh := db.ensureShape(attrs[0], 1, attrs)
	putEl(&sh.C4Element, "techn", attrs, 2)
	putEl(&sh.C4Element, "descr", attrs, 3)
	db.finishShape(sh, kind, attrs, 4)
}

func (db *Model) addComponent(kind string, attrs []c4Attr) {
	db.addContainer(kind, attrs)
}

func (db *Model) finishShape(sh *C4Shape, kind string, attrs []c4Attr, at int) {
	putEl(&sh.C4Element, "sprite", attrs, at)
	putEl(&sh.C4Element, "tags", attrs, at+1)
	putEl(&sh.C4Element, "link", attrs, at+2)
	sh.Kind = kind
	sh.Parent = db.current
}

func (db *Model) makeBoundary(attrs []c4Attr, fallback string) *C4Boundary {
	b := db.ensureBoundary(attrs[0], attrs)
	if _, ok := attrAt(attrs, 2); !ok {
		b.Type = fallback
	} else {
		putEl(&b.C4Element, "type", attrs, 2)
	}
	return b
}

func (db *Model) openBoundary(b *C4Boundary) {
	b.Parent = db.current
	db.stack = append(db.stack, db.current)
	db.current = b
}

func (db *Model) addPersonOrSystemBoundary(attrs []c4Attr, fallback string) {
	if len(attrs) == 0 {
		return
	}
	b := db.makeBoundary(attrs, fallback)
	putEl(&b.C4Element, "tags", attrs, 3)
	putEl(&b.C4Element, "link", attrs, 4)
	db.openBoundary(b)
}

func (db *Model) addContainerBoundary(attrs []c4Attr) {
	db.addPersonOrSystemBoundary(attrs, "container")
}

func (db *Model) addDeploymentNode(nodeType string, attrs []c4Attr) {
	if len(attrs) == 0 {
		return
	}
	b := db.makeBoundary(attrs, "node")
	putEl(&b.C4Element, "descr", attrs, 3)
	putEl(&b.C4Element, "sprite", attrs, 4)
	putEl(&b.C4Element, "tags", attrs, 5)
	putEl(&b.C4Element, "link", attrs, 6)
	b.NodeType = nodeType
	db.openBoundary(b)
}

func (db *Model) popBoundaryParseStack() {
	if len(db.stack) > 0 {
		db.current = db.stack[len(db.stack)-1]
		db.stack = db.stack[:len(db.stack)-1]
	} else {
		db.current = db.Boundaries[0]
	}
}

func (db *Model) addRel(typ string, attrs []c4Attr) {
	if len(attrs) < 3 {
		return
	}
	from, to := attrs[0], attrs[1]
	known := !from.IsNamed && !to.IsNamed
	var rel *C4Rel
	if known {
		if m, ok := db.relIndex[from.Str]; ok {
			rel = m[to.Str]
		}
	}
	if rel == nil {
		rel = &C4Rel{Type: typ}
		db.Rels = append(db.Rels, rel)
		if known {
			m := db.relIndex[from.Str]
			if m == nil {
				m = make(map[string]*C4Rel)
				db.relIndex[from.Str] = m
			}
			m[to.Str] = rel
		}
		if !from.IsNamed {
			rel.From = from.Str
		} else {
			n := from.Named
			rel.FromAttr = &n
		}
		if !to.IsNamed {
			rel.To = to.Str
		} else {
			n := to.Named
			rel.ToAttr = &n
		}
	}
	rel.Type = typ
	setRelLabel(rel, attrs, 2)
	putRel(rel, "techn", attrs, 3)
	putRel(rel, "descr", attrs, 4)
	putRel(rel, "sprite", attrs, 5)
	putRel(rel, "tags", attrs, 6)
	putRel(rel, "link", attrs, 7)
}

func (db *Model) getC4Element(alias string) (*C4Element, bool) {
	if sh, ok := db.shapeIndex.Get(alias); ok {
		return &sh.C4Element, true
	}
	if b, ok := db.boundaryIndex.Get(alias); ok {
		return &b.C4Element, true
	}
	return nil, false
}

func (db *Model) updateElStyle(attrs []c4Attr) {
	if len(attrs) == 0 || attrs[0].IsNamed {
		return
	}
	el, ok := db.getC4Element(attrs[0].Str)
	if !ok {
		return
	}
	putEl(el, "bgColor", attrs, 1)
	putEl(el, "fontColor", attrs, 2)
	putEl(el, "borderColor", attrs, 3)
	putEl(el, "shadowing", attrs, 4)
	putEl(el, "shape", attrs, 5)
	putEl(el, "sprite", attrs, 6)
	putEl(el, "techn", attrs, 7)
	putEl(el, "legendText", attrs, 8)
	putEl(el, "legendSprite", attrs, 9)
}

func (db *Model) updateRelStyle(attrs []c4Attr) {
	if len(attrs) < 2 || attrs[0].IsNamed || attrs[1].IsNamed {
		return
	}
	m, ok := db.relIndex[attrs[0].Str]
	if !ok {
		return
	}
	rel, ok := m[attrs[1].Str]
	if !ok {
		return
	}
	putRel(rel, "textColor", attrs, 2)
	putRel(rel, "lineColor", attrs, 3)
	if x, ok := attrAt(attrs, 4); ok {
		if !x.IsNamed {
			rel.OffsetX, rel.HasOffX = jsstr.ParseInt(x.Str)
		} else {
			setRelField(rel, x.Named.Key, x.Named.Value)
		}
	}
	if y, ok := attrAt(attrs, 5); ok {
		if !y.IsNamed {
			rel.OffsetY, rel.HasOffY = jsstr.ParseInt(y.Str)
		} else {
			setRelField(rel, y.Named.Key, y.Named.Value)
		}
	}
}

func (db *Model) updateLayoutConfig(attrs []c4Attr) {
	parseCount := func(idx int) int {
		a, ok := attrAt(attrs, idx)
		if !ok {
			return -1
		}
		s := a.Str
		if a.IsNamed {
			s = a.Named.Value
		}
		v, ok := jsstr.ParseInt(s)
		if !ok {
			return -1
		}
		return v
	}
	if shapes := parseCount(0); shapes >= 1 {
		db.ShapeInRow = shapes
	}
	if boundaries := parseCount(1); boundaries >= 1 {
		db.BoundaryInRow = boundaries
	}
}
