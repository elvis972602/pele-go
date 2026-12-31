package state

import (
	"fmt"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

var reNewlineSpace = jsstr.Regexp(`\n[\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)

// Model is a parsed state diagram.
//
// It corresponds to StateModel and StateDb in upstream Pele.
type Model struct {
	RootDoc      []Stmt
	States       *core.Map[string, *StateStmt]
	Relations    []StateRelation
	Classes      *core.Map[string, *StateClassDef]
	Links        *core.Map[string, StateLink]
	Graph        StateGraph
	Title        string
	AccTitle     string
	AccDescr     string
	dividerCount int
}

// newModel creates an empty Model.
func newModel() *Model {
	return &Model{
		States:  core.NewMap[string, *StateStmt](),
		Classes: core.NewMap[string, *StateClassDef](),
		Links:   core.NewMap[string, StateLink](),
	}
}

// direction returns the last `direction` statement in the root document, or "TB".
func (db *Model) direction() string {
	dir := "TB"
	for _, item := range db.RootDoc {
		if d, ok := item.(*DirectionStmt); ok {
			dir = d.Value
		}
	}
	return dir
}

// setRootDoc stores doc, translates [*] and dividers, and extracts states/relations/graph.
func (db *Model) setRootDoc(doc []Stmt) {
	db.RootDoc = doc
	db.translate()
	db.extract(db.RootDoc)
}

func (db *Model) extract(doc []Stmt) {
	db.States = core.NewMap[string, *StateStmt]()
	db.Relations = nil
	db.Classes = core.NewMap[string, *StateClassDef]()
	for _, item := range doc {
		switch st := item.(type) {
		case *StateStmt:
			db.addState(jsstr.Trim(st.ID), st.Type, st.Doc, st.HasDesc, st.DescIsList, st.DescStr, st.DescList, st.Note, nil)
		case *RelationStmt:
			db.addRelation(st.State1, st.State2, st.Description)
		case *ClassDefStmt:
			db.addStyleClass(jsstr.Trim(st.ID), st.Classes)
		case *StyleStmt:
			parts := strings.Split(st.StyleClass, ",")
			styles := make([]string, len(parts))
			for i, s := range parts {
				styles[i] = jsstr.Trim(strings.ReplaceAll(s, ";", ""))
			}
			for _, state := range db.named(jsstr.Trim(st.ID)) {
				cp := make([]string, len(styles))
				copy(cp, styles)
				state.Styles = cp
			}
		case *ApplyClassStmt:
			db.setCSSClass(jsstr.Trim(st.ID), st.StyleClass)
		case *ClickStmt:
			id := st.IDStr
			if st.ID != nil {
				id = st.ID.ID
			}
			db.addLink(id, st.URL, st.Tooltip)
		}
	}
	db.Graph = buildStateGraph(doc, db.States, db.Classes)
}

type translateTask struct {
	parentID string
	node     any // *StateStmt, *RelationStmt, or rootHolder
	first    bool
}

type rootHolder struct {
	id  string
	doc *[]Stmt
}

func (db *Model) translate() {
	pending := []translateTask{{parentID: "root", node: rootHolder{id: "root", doc: &db.RootDoc}, first: true}}
	for len(pending) > 0 {
		task := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		switch node := task.node.(type) {
		case *RelationStmt:
			pending = append(pending,
				translateTask{parentID: task.parentID, node: node.State2, first: false},
				translateTask{parentID: task.parentID, node: node.State1, first: true},
			)
			continue
		case *StateStmt:
			if node.ID == "[*]" {
				if task.first {
					node.ID = task.parentID + "_start"
				} else {
					node.ID = task.parentID + "_end"
				}
				node.HasStart = true
				node.Start = task.first
			} else {
				node.ID = jsstr.Trim(node.ID)
			}
			if node.Doc == nil {
				continue
			}
			db.splitRegions(node.ID, &node.Doc, &pending)
		case rootHolder:
			if *node.doc == nil {
				continue
			}
			db.splitRegions(node.id, node.doc, &pending)
		}
	}
}

func (db *Model) splitRegions(id string, docPtr *[]Stmt, pending *[]translateTask) {
	doc := *docPtr
	var regions []Stmt
	var current []Stmt
	for _, item := range doc {
		if st, ok := item.(*StateStmt); ok && st.Type == "divider" && st.Doc == nil {
			cp := *st
			if current == nil {
				cp.Doc = []Stmt{}
			} else {
				cp.Doc = current
			}
			regions = append(regions, &cp)
			current = nil
		} else {
			current = append(current, item)
		}
	}
	if len(regions) > 0 {
		if len(current) > 0 {
			regions = append(regions, &StateStmt{ID: db.getDividerID(), Type: "divider", Doc: current})
		}
		*docPtr = regions
		doc = regions
	}
	for i := len(doc) - 1; i >= 0; i-- {
		*pending = append(*pending, translateTask{parentID: id, node: doc[i], first: true})
	}
}

func (db *Model) addState(id, typ string, doc []Stmt, hasDesc, descIsList bool, descStr string, descList []string, note *StateNote, classes []string) {
	if typ == "" {
		typ = "default"
	}
	trimmedID := jsstr.Trim(id)
	st, ok := db.States.Get(trimmedID)
	if !ok {
		st = &StateStmt{
			ID:           trimmedID,
			Type:         typ,
			Doc:          doc,
			Note:         note,
			Descriptions: []string{},
			Classes:      []string{},
			Styles:       []string{},
			TextStyles:   []string{},
		}
		db.States.Set(trimmedID, st)
	} else {
		if st.Doc == nil {
			st.Doc = doc
		}
		if st.Type == "" {
			st.Type = typ
		}
	}
	if hasDesc {
		if descIsList {
			for _, text := range descList {
				db.addDescription(trimmedID, jsstr.Trim(text))
			}
		} else if descStr != "" {
			db.addDescription(trimmedID, jsstr.Trim(descStr))
		}
	}
	if note != nil {
		st.Note = note
	}
	for _, name := range classes {
		db.setCSSClass(trimmedID, jsstr.Trim(name))
	}
}

func (db *Model) addLink(stateID, urlStr, tooltip string) {
	db.Links.Set(stateID, StateLink{URL: urlStr, Tooltip: tooltip})
}

func (db *Model) addRelation(item1, item2 *StateStmt, title string) {
	for _, item := range [2]*StateStmt{item1, item2} {
		db.addState(item.ID, item.Type, item.Doc, item.HasDesc, item.DescIsList, item.DescStr, item.DescList, item.Note, item.Classes)
	}
	db.Relations = append(db.Relations, StateRelation{
		ID1:           jsstr.Trim(item1.ID),
		ID2:           jsstr.Trim(item2.ID),
		RelationTitle: title,
	})
}

func (db *Model) addDescription(id, descr string) {
	st, ok := db.States.Get(id)
	if !ok {
		return
	}
	if strings.HasPrefix(descr, ":") {
		descr = jsstr.Trim(strings.Replace(descr, ":", "", 1))
	}
	st.Descriptions = append(st.Descriptions, descr)
}

// getDividerID returns the next sequential divider id.
func (db *Model) getDividerID() string {
	db.dividerCount++
	return fmt.Sprintf("divider-id-%d", db.dividerCount)
}

func (db *Model) addStyleClass(id, styleAttributes string) {
	found, ok := db.Classes.Get(id)
	if !ok {
		found = &StateClassDef{ID: id}
		db.Classes.Set(id, found)
	}
	if styleAttributes == "" {
		return
	}
	for _, attrib := range strings.Split(styleAttributes, ",") {
		fixed := jsstr.Trim(strings.Replace(attrib, ";", "", 1))
		if strings.Contains(attrib, "color") {
			ts := strings.Replace(fixed, "fill", "bgFill", 1)
			ts = strings.Replace(ts, "color", "fill", 1)
			found.TextStyles = append(found.TextStyles, ts)
		}
		found.Styles = append(found.Styles, fixed)
	}
}

func (db *Model) setCSSClass(itemIDs, cssClassName string) {
	for _, st := range db.named(itemIDs) {
		st.Classes = append(st.Classes, cssClassName)
	}
}

// setDirection updates or prepends a direction statement on RootDoc.
func (db *Model) setDirection(dir string) {
	for _, item := range db.RootDoc {
		if d, ok := item.(*DirectionStmt); ok {
			d.Value = dir
			return
		}
	}
	db.RootDoc = append([]Stmt{&DirectionStmt{Value: dir}}, db.RootDoc...)
}

// trimColon strips a leading colon and trims whitespace.
func (db *Model) trimColon(text string) string {
	if strings.HasPrefix(text, ":") {
		return jsstr.Trim(text[1:])
	}
	return jsstr.Trim(text)
}

// setAccTitle sets the accessibility title.
func (db *Model) setAccTitle(text string) {
	db.AccTitle = jsstr.TrimStart(text)
}

// setAccDescription sets the accessibility description.
func (db *Model) setAccDescription(text string) {
	db.AccDescr = reNewlineSpace.ReplaceAllString(text, "\n")
}

func (db *Model) named(ids string) []*StateStmt {
	var out []*StateStmt
	for _, id := range strings.Split(ids, ",") {
		st, ok := db.States.Get(id)
		if !ok {
			db.addState(id, "default", nil, false, false, "", nil, nil, nil)
			st, ok = db.States.Get(jsstr.Trim(id))
		}
		if ok {
			out = append(out, st)
		}
	}
	return out
}
