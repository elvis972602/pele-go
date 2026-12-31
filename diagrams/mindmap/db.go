package mindmap

import (
	"fmt"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/perr"
)

// MindmapNode is a node in the mindmap tree.
type MindmapNode struct {
	ID         int
	NodeID     string
	Level      int
	Descr      string
	Type       int
	Children   []*MindmapNode
	IsRoot     bool
	Section    int
	HasSection bool
	Class      string
	HasClass   bool
	Icon       string
	HasIcon    bool
}

const mindmapSections = 11

// Model is a parsed mindmap.
//
// It corresponds to MindmapModel and MindmapDb in upstream Pele.
type Model struct {
	Title     string
	Nodes     []*MindmapNode
	baseLevel int
	open      []*MindmapNode
}

// newModel creates an empty Model.
func newModel() *Model {
	return &Model{}
}

// outline fills a Model from the outline parser.
type outline struct{ *Model }

// GetType maps opening/closing delimiters to node type.
func (db outline) GetType(start, end string) int {
	return common.OutlineGetType(start, end)
}

// AddNode inserts a node into the mindmap hierarchy.
func (db outline) AddNode(level int, id, descr string, typ int, _ string, _ bool) {
	isRoot := len(db.Nodes) == 0
	if isRoot {
		db.baseLevel = level
	}
	level -= db.baseLevel

	depth := len(db.open)
	for depth > 0 && db.open[depth-1].Level >= level {
		depth--
	}
	var parent *MindmapNode
	if depth > 0 {
		parent = db.open[depth-1]
	}
	if parent == nil && !isRoot {
		perr.Throw(perr.Of("mindmap", perr.New(
			fmt.Sprintf(`There can be only one root. No parent could be found for ("%s")`, descr),
			core.ErrSemantic,
		)))
	}
	node := &MindmapNode{
		ID:     len(db.Nodes),
		NodeID: id,
		Level:  level,
		Descr:  descr,
		Type:   typ,
		IsRoot: isRoot,
	}
	if parent != nil {
		if parent.IsRoot {
			node.Section = len(parent.Children) % mindmapSections
			node.HasSection = true
		} else {
			node.Section = parent.Section
			node.HasSection = parent.HasSection
		}
		parent.Children = append(parent.Children, node)
	}
	db.open = append(db.open[:depth], node)
	db.Nodes = append(db.Nodes, node)
}

// DecorateNode attaches an icon or class to the most recently added node.
func (db outline) DecorateNode(icon string, hasIcon bool, class string, hasClass bool) {
	if len(db.Nodes) == 0 {
		return
	}
	node := db.Nodes[len(db.Nodes)-1]
	if hasIcon && icon != "" {
		node.Icon = icon
		node.HasIcon = true
	}
	if hasClass && class != "" {
		node.Class = class
		node.HasClass = true
	}
}
