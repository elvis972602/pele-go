package architecture

import (
	"fmt"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// Side is an edge attachment side on a service, junction, or group.
type Side string

// Edge attachment sides.
const (
	SideL Side = "L"
	SideR Side = "R"
	SideT Side = "T"
	SideB Side = "B"
)

// ArchNode represents either a service or a junction in an architecture diagram.
type ArchNode struct {
	ID       string
	Type     string // "service" or "junction"
	Icon     string
	IconText string
	Title    string
	In       string
	HasIn    bool
}

// ArchGroup represents a group container.
type ArchGroup struct {
	ID    string
	Icon  string
	Title string
	In    string
	HasIn bool
}

// ArchEdge represents a directed or undirected edge between two nodes.
type ArchEdge struct {
	LhsID    string
	LhsDir   Side
	LhsInto  bool
	LhsGroup bool
	RhsID    string
	RhsDir   Side
	RhsInto  bool
	RhsGroup bool
	Title    string
}

// ArchLayoutHint represents an align row/column directive.
type ArchLayoutHint struct {
	Direction string // "row" or "column"
	Members   []string
}

// Model is a parsed architecture diagram.
//
// It corresponds to ArchitectureModel and ArchitectureDb in upstream Pele.
type Model struct {
	Type        string
	Title       string
	HasTitle    bool
	AccTitle    string
	AccDescr    string
	Nodes       *core.Map[string, *ArchNode]
	Groups      *core.Map[string, *ArchGroup]
	Edges       []ArchEdge
	LayoutHints []ArchLayoutHint
	registered  map[string]string // "node" or "group"
	origin      *srcpos.Origin
}

// newModel returns an empty Model.
func newModel(origin *srcpos.Origin) *Model {
	return &Model{
		Type:       "architecture",
		Nodes:      core.NewMap[string, *ArchNode](),
		Groups:     core.NewMap[string, *ArchGroup](),
		registered: make(map[string]string),
		origin:     origin,
	}
}

func (db *Model) fail(msg string) {
	perr.Throw(perr.Of("architecture", perr.New(msg, core.ErrSemantic)))
}

func (db *Model) register(kind, id, parent string, hasParent bool) {
	if prev, ok := db.registered[id]; ok {
		db.fail(fmt.Sprintf("The %s id [%s] is already in use by another %s", kind, id, prev))
	}
	if hasParent {
		if id == parent {
			db.fail(fmt.Sprintf("The %s [%s] cannot be placed within itself", kind, id))
		}
		pkind, ok := db.registered[parent]
		if !ok {
			db.fail(fmt.Sprintf("The %s [%s]'s parent does not exist. Please make sure the parent is created before this %s", kind, id, kind))
		}
		if pkind == "node" {
			db.fail(fmt.Sprintf("The %s [%s]'s parent is not a group", kind, id))
		}
	}
	if kind == "group" {
		db.registered[id] = "group"
	} else {
		db.registered[id] = "node"
	}
}

func (db *Model) addService(s serviceAst) {
	db.register("service", s.ID, s.In, s.HasIn)
	db.Nodes.Set(s.ID, &ArchNode{
		ID:       s.ID,
		Type:     "service",
		Icon:     s.Icon,
		IconText: s.IconText,
		Title:    s.Title,
		In:       s.In,
		HasIn:    s.HasIn,
	})
}

func (db *Model) addJunction(j junctionAst) {
	db.register("junction", j.ID, j.In, j.HasIn)
	db.Nodes.Set(j.ID, &ArchNode{
		ID:    j.ID,
		Type:  "junction",
		In:    j.In,
		HasIn: j.HasIn,
	})
}

func (db *Model) addGroup(g groupAst) {
	db.register("group", g.ID, g.In, g.HasIn)
	db.Groups.Set(g.ID, &ArchGroup{
		ID:    g.ID,
		Icon:  g.Icon,
		Title: g.Title,
		In:    g.In,
		HasIn: g.HasIn,
	})
}

func (db *Model) addEdge(e edgeAst) {
	type endSpec struct {
		side    string
		id      string
		crosses bool
	}
	ends := [2]endSpec{
		{"left", e.LhsID, e.LhsGroup},
		{"right", e.RhsID, e.RhsGroup},
	}
	for _, end := range ends {
		if _, ok := db.registered[end.id]; !ok {
			db.fail(fmt.Sprintf("The %s-hand id [%s] does not yet exist. Please create the service/group before declaring an edge to it.", end.side, end.id))
		}
	}
	for _, end := range ends {
		if _, ok := db.Nodes.Get(end.id); !ok {
			db.fail(fmt.Sprintf("The %s-hand id [%s] is a group. Add {group} to a service inside it instead.", end.side, end.id))
		}
	}
	ln, _ := db.Nodes.Get(e.LhsID)
	rn, _ := db.Nodes.Get(e.RhsID)
	if ln.HasIn && rn.HasIn && ln.In == rn.In {
		for _, end := range ends {
			if end.crosses {
				db.fail(fmt.Sprintf("The %s-hand id [%s] is modified to traverse the group boundary, but the edge does not pass through two groups.", end.side, end.id))
			}
		}
	}
	db.Edges = append(db.Edges, ArchEdge{
		LhsID:    e.LhsID,
		LhsDir:   e.LhsDir,
		LhsInto:  e.LhsInto,
		LhsGroup: e.LhsGroup,
		RhsID:    e.RhsID,
		RhsDir:   e.RhsDir,
		RhsInto:  e.RhsInto,
		RhsGroup: e.RhsGroup,
		Title:    e.Title,
	})
}

func (db *Model) addLayoutHint(hint ArchLayoutHint) {
	if len(hint.Members) < 2 {
		db.fail(fmt.Sprintf("An align directive requires at least two members; got %d", len(hint.Members)))
	}
	seen := make(map[string]bool, len(hint.Members))
	for _, id := range hint.Members {
		if db.registered[id] != "node" {
			db.fail(fmt.Sprintf("align %s references [%s], which is not a service or junction", hint.Direction, id))
		}
		if seen[id] {
			db.fail(fmt.Sprintf("align %s lists [%s] more than once", hint.Direction, id))
		}
		seen[id] = true
	}
	db.LayoutHints = append(db.LayoutHints, hint)
}

var (
	reAccDescrIndent = jsstr.Regexp(`\n\s+`)
	reLeadSpaces     = jsstr.Regexp(`^\s+`)
)

// populate fills db from ast in Mermaid's order: groups, services, junctions, edges, alignments.
func populate(ast *architectureAst, db *Model) {
	if ast.AccDescr != "" {
		db.AccDescr = reAccDescrIndent.ReplaceAllString(ast.AccDescr, "\n")
	}
	if ast.AccTitle != "" {
		db.AccTitle = reLeadSpaces.ReplaceAllString(ast.AccTitle, "")
	}
	if ast.Title != "" {
		db.Title = ast.Title
		db.HasTitle = true
	}
	for _, g := range ast.Groups {
		db.addGroup(g)
	}
	for _, s := range ast.Services {
		db.addService(s)
	}
	for _, j := range ast.Junctions {
		db.addJunction(j)
	}
	for _, e := range ast.Edges {
		db.addEdge(e)
	}
	for _, a := range ast.Alignments {
		members := make([]string, len(a.Members))
		copy(members, a.Members)
		db.addLayoutHint(ArchLayoutHint{Direction: a.Direction, Members: members})
	}
}
