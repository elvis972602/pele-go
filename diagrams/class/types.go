package class

import (
	"github.com/elvis972602/pele-go/core"
)

// ClassNode holds a parsed class node.
type ClassNode struct {
	ID           string
	Type         string
	Label        string
	CSSClasses   string
	Methods      []*ClassMember
	Members      []*ClassMember
	Annotations  []string
	Styles       []string
	Parent       string
	Link         string
	LinkTarget   string
	HaveCallback bool
	Tooltip      string
}

// RelationSpec holds the two end markers and line type of a relation.
// Type1/Type2 use -1 for "none", or 0..4 (aggregation, extension, composition, dependency, lollipop).
type RelationSpec struct {
	Type1    int
	Type2    int
	LineType int
}

// ClassRelation holds a parsed relation between two classes.
type ClassRelation struct {
	ID1            string
	ID2            string
	RelationTitle1 string
	RelationTitle2 string
	Title          string
	Relation       RelationSpec
}

// ClassNote holds a parsed note.
type ClassNote struct {
	ID     string
	Class  string
	Text   string
	Index  int
	Parent string
}

// ClassInterface holds a lollipop interface node.
type ClassInterface struct {
	ID      string
	Label   string
	ClassID string
}

// NamespaceNode holds a parsed namespace group.
type NamespaceNode struct {
	ID       string
	Label    string
	Classes  *core.Map[string, *ClassNode]
	Notes    *core.Map[string, *ClassNote]
	Children *core.Map[string, *NamespaceNode]
	Parent   string
	Explicit bool
}

// StyleClass holds a classDef definition.
type StyleClass struct {
	ID         string
	Styles     []string
	TextStyles []string
}
