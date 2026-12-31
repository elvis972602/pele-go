package state

import (
	"fmt"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
)

// StateNode is a resolved state or composite ready for layout and rendering.
type StateNode struct {
	ID                string
	Shape             string
	Label             string
	HasLabel          bool
	Description       []string
	CSSClasses        string
	CSSCompiledStyles []string
	CSSStyles         []string
	Type              string
	IsGroup           bool
	ParentID          string
	HasParent         bool
	Dir               string
	Position          string
	NoteFor           string
	HasNoteFor        bool
	ColorIndex        int
	HasColorIndex     bool
}

// StateEdge is a resolved transition or note edge.
type StateEdge struct {
	ID      string
	Start   string
	End     string
	Label   string
	Classes string
	Pattern string // "" or "dashed"
}

// StateGraph is the resolved graph for rendering.
type StateGraph struct {
	Nodes []*StateNode
	Edges []StateEdge
}

type draft struct {
	shape         string
	descIsList    bool
	descStr       string
	descList      []string
	cssClasses    string
	cssStyles     []string
	typ           string
	dir           string
	colorIndex    int
	hasColorIndex bool
}

type frame struct {
	item *StateStmt
	doc  []Stmt
	at   int
	alt  bool
}

func docDirection(doc []Stmt) string {
	dir := "TB"
	for _, item := range doc {
		if d, ok := item.(*DirectionStmt); ok {
			dir = d.Value
		}
	}
	return dir
}

// buildStateGraph resolves a parsed state document into nodes and edges.
func buildStateGraph(rootDoc []Stmt, states *core.Map[string, *StateStmt], classes *core.Map[string, *StateClassDef]) StateGraph {
	var nodes []*StateNode
	var edges []StateEdge
	byID := make(map[string]*StateNode)
	drafts := make(map[string]*draft)
	slots := make(map[string]struct {
		val int
		has bool
	})
	counter := 0
	nextSlot := 0

	insert := func(node *StateNode) {
		if node.ID == "" || node.ID == "</join></fork>" || node.ID == "</choice>" {
			return
		}
		if node.CSSClasses != "" {
			var compiled []string
			for _, name := range strings.Split(node.CSSClasses, " ") {
				def, ok := classes.Get(name)
				if !ok {
					continue
				}
				if compiled == nil {
					compiled = append([]string(nil), node.CSSCompiledStyles...)
				}
				compiled = append(compiled, def.Styles...)
			}
			if compiled != nil {
				node.CSSCompiledStyles = compiled
			}
		}
		if existing, ok := byID[node.ID]; ok {
			parentID := node.ParentID
			hasParent := node.HasParent
			if !hasParent {
				parentID = existing.ParentID
				hasParent = existing.HasParent
			}
			*existing = *node
			existing.ParentID = parentID
			existing.HasParent = hasParent
		} else {
			byID[node.ID] = node
			nodes = append(nodes, node)
		}
	}

	visit := func(parent *StateStmt, item *StateStmt, alt bool) {
		id := item.ID
		if id == "root" {
			return
		}
		known, hasKnown := states.Get(id)
		classStr := ""
		var styles []string
		if hasKnown {
			if len(known.Classes) > 0 {
				classStr = strings.Join(known.Classes, " ")
			}
			styles = known.Styles
		}

		dr, ok := drafts[id]
		if !ok {
			shape := "rect"
			if item.HasStart {
				if item.Start {
					shape = "stateStart"
				} else {
					shape = "stateEnd"
				}
			}
			if item.Type != "" && item.Type != "default" {
				shape = item.Type
			}
			dr = &draft{
				shape:      shape,
				descStr:    id,
				cssClasses: classStr + " statediagram-state",
				cssStyles:  styles,
			}
			drafts[id] = dr
		}

		if item.hasTruthyDesc() {
			if dr.descIsList {
				dr.shape = "rectWithTitle"
				if item.DescIsList {
					dr.descList = append(dr.descList, item.DescList...)
				} else {
					dr.descList = append(dr.descList, item.DescStr)
				}
			} else if len(dr.descStr) > 0 {
				dr.shape = "rectWithTitle"
				dr.descIsList = true
				if dr.descStr == id {
					if item.DescIsList {
						dr.descList = append([]string(nil), item.DescList...)
					} else {
						dr.descList = []string{item.DescStr}
					}
				} else {
					dr.descList = []string{dr.descStr}
					if item.DescIsList {
						dr.descList = append(dr.descList, item.DescList...)
					} else {
						dr.descList = append(dr.descList, item.DescStr)
					}
				}
			} else {
				dr.shape = "rect"
				if item.DescIsList {
					dr.descIsList = true
					dr.descList = append([]string(nil), item.DescList...)
				} else {
					dr.descIsList = false
					dr.descStr = item.DescStr
				}
			}
		}
		descLen := len(dr.descStr)
		if dr.descIsList {
			descLen = len(dr.descList)
		}
		if descLen == 1 && dr.shape == "rectWithTitle" {
			if dr.typ == "group" {
				dr.shape = "roundedWithTitle"
			} else {
				dr.shape = "rect"
			}
		}

		if dr.typ == "" && item.Doc != nil {
			dr.typ = "group"
			dr.dir = docDirection(item.Doc)
			if item.Type == "divider" {
				dr.shape = "divider"
			} else {
				dr.shape = "roundedWithTitle"
			}
			if dr.shape == "divider" && parent != nil {
				if slot, exists := slots[parent.ID]; exists {
					dr.colorIndex = slot.val
					dr.hasColorIndex = slot.has
				} else {
					slotVal := nextSlot
					nextSlot++
					if jsstr.Trim(classStr) == "" && len(styles) == 0 {
						dr.colorIndex = slotVal
						dr.hasColorIndex = true
					}
				}
			} else {
				slotVal := nextSlot
				nextSlot++
				if jsstr.Trim(classStr) == "" && len(styles) == 0 {
					dr.colorIndex = slotVal
					dr.hasColorIndex = true
				}
			}
			slots[id] = struct {
				val int
				has bool
			}{val: dr.colorIndex, has: dr.hasColorIndex}
			altCls := ""
			if alt {
				altCls = "statediagram-cluster-alt"
			}
			dr.cssClasses = dr.cssClasses + " statediagram-cluster " + altCls
		}

		var label string
		hasLabel := true
		var description []string
		if dr.descIsList {
			if len(dr.descList) > 0 {
				label = dr.descList[0]
				if len(dr.descList) > 1 {
					description = append([]string(nil), dr.descList[1:]...)
				}
			} else {
				hasLabel = false
			}
		} else {
			label = dr.descStr
		}

		node := &StateNode{
			ID:            id,
			Shape:         dr.shape,
			Label:         label,
			HasLabel:      hasLabel,
			Description:   description,
			CSSClasses:    dr.cssClasses,
			CSSStyles:     dr.cssStyles,
			Type:          dr.typ,
			IsGroup:       dr.typ == "group",
			Dir:           dr.dir,
			ColorIndex:    dr.colorIndex,
			HasColorIndex: dr.hasColorIndex,
		}
		if node.Shape == "divider" {
			node.Label = ""
			node.HasLabel = true
		}
		if parent != nil && parent.ID != "root" {
			node.ParentID = parent.ID
			node.HasParent = true
		}

		if item.Note == nil {
			insert(node)
			return
		}
		note := item.Note
		aside := func(asideID, shape, cssClasses string, isGroup bool) *StateNode {
			typ := "node"
			if isGroup {
				typ = "group"
			}
			return &StateNode{
				ID:         asideID,
				Shape:      shape,
				Label:      note.Text,
				HasLabel:   true,
				CSSClasses: cssClasses,
				Type:       typ,
				IsGroup:    isGroup,
				Position:   note.Position,
			}
		}
		noteNode := aside(fmt.Sprintf("%s----note-%d", id, counter), "note", "statediagram-note", false)
		counter++
		noteNode.ParentID = id + "----parent"
		noteNode.HasParent = true
		noteNode.NoteFor = id
		noteNode.HasNoteFor = true
		insert(aside(noteNode.ParentID, "noteGroup", dr.cssClasses, true))
		insert(noteNode)
		insert(node)
		from, to := id, noteNode.ID
		if note.Position == "left of" {
			from, to = noteNode.ID, id
		}
		edges = append(edges, StateEdge{
			ID:      from + "-" + to,
			Start:   from,
			End:     to,
			Label:   "",
			Classes: "transition note-edge",
			Pattern: "dashed",
		})
	}

	stack := []frame{{item: nil, doc: rootDoc, at: 0, alt: true}}
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		if top.at >= len(top.doc) {
			stack = stack[:len(stack)-1]
			continue
		}
		item := top.doc[top.at]
		top.at++
		switch st := item.(type) {
		case *StateStmt:
			visit(top.item, st, top.alt)
			if st.Doc != nil {
				stack = append(stack, frame{item: st, doc: st.Doc, at: 0, alt: !top.alt})
			}
		case *RelationStmt:
			visit(top.item, st.State1, top.alt)
			visit(top.item, st.State2, top.alt)
			edges = append(edges, StateEdge{
				ID:      fmt.Sprintf("edge%d", counter),
				Start:   st.State1.ID,
				End:     st.State2.ID,
				Label:   st.Description,
				Classes: "transition",
			})
			counter++
		}
	}

	for _, node := range nodes {
		if node.IsGroup && len(node.Description) > 0 {
			perr.Throw(&core.Error{
				Message: "Group nodes can only have label. Remove the additional description for node [" + node.ID + "]",
				Code:    core.ErrSemantic,
				Type:    "state",
			})
		}
	}
	return StateGraph{Nodes: nodes, Edges: edges}
}
