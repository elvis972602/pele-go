package c4

import (
	"github.com/elvis972602/pele-go/core"
)

// C4Named represents a `$key="value"` argument.
type C4Named struct {
	Key   string
	Value string
}

// c4Attr represents either a positional string argument or a named argument.
type c4Attr struct {
	IsNamed bool
	Str     string
	Named   C4Named
}

// C4Element holds common fields for C4 shapes and boundaries.
type C4Element struct {
	Alias        string
	Label        string
	AliasAttr    *C4Named
	LabelAttr    *C4Named
	Parent       *C4Boundary
	Type         string
	Descr        string
	Techn        string
	Sprite       string
	Tags         string
	Link         string
	BgColor      string
	FontColor    string
	BorderColor  string
	Shadowing    string
	Shape        string
	LegendText   string
	LegendSprite string
	Extra        map[string]string
}

// C4Shape represents a C4 person, system, container, or component.
type C4Shape struct {
	C4Element
	Kind string
}

// C4Boundary represents a C4 boundary or deployment node.
type C4Boundary struct {
	C4Element
	NodeType string
}

// C4Rel represents a relationship between two C4 shapes or boundaries.
type C4Rel struct {
	Type      string
	From      string
	To        string
	Label     string
	FromAttr  *C4Named
	ToAttr    *C4Named
	LabelAttr *C4Named
	Techn     string
	Descr     string
	Sprite    string
	Tags      string
	Link      string
	TextColor string
	LineColor string
	OffsetX   int
	HasOffX   bool
	OffsetY   int
	HasOffY   bool
	Extra     map[string]string
}

// Model is a parsed C4 diagram.
//
// It corresponds to C4Model and C4Db in upstream Pele.
type Model struct {
	Type          string
	C4Type        string
	Title         string
	HasTitle      bool
	AccTitle      string
	AccDescr      string
	Shapes        []*C4Shape
	Boundaries    []*C4Boundary
	Rels          []*C4Rel
	ShapeInRow    int
	BoundaryInRow int

	shapeIndex    *core.Map[string, *C4Shape]
	boundaryIndex *core.Map[string, *C4Boundary]
	relIndex      map[string]map[string]*C4Rel
	current       *C4Boundary
	stack         []*C4Boundary
}
