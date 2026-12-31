package requirement

import (
	"strconv"
	"strings"
)

type graphNode struct {
	id          string
	requirement *Requirement
	element     *RequirementElement
	cssStyles   []string
	cssClasses  string
}

type graphEdge struct {
	id       string
	start    string
	hasStart bool
	end      string
	hasEnd   bool
	typ      string
	contains bool
}

type requirementGraph struct {
	nodes     []graphNode
	edges     []graphEdge
	direction string
}

func buildRequirementGraph(db *Model) requirementGraph {
	nodes := make([]graphNode, 0, db.Requirements.Len()+db.Elements.Len())
	for _, e := range db.Requirements.Entries() {
		req := e.Value
		nodes = append(nodes, graphNode{
			id:          req.Name,
			requirement: req,
			cssStyles:   req.CSSStyles,
			cssClasses:  strings.Join(req.Classes, " "),
		})
	}
	for _, e := range db.Elements.Entries() {
		el := e.Value
		nodes = append(nodes, graphNode{
			id:         el.Name,
			element:    el,
			cssStyles:  el.CSSStyles,
			cssClasses: strings.Join(el.Classes, " "),
		})
	}
	has := func(id string) bool {
		return db.Requirements.Has(id) || db.Elements.Has(id)
	}
	edges := make([]graphEdge, len(db.Relations))
	for i, rel := range db.Relations {
		edges[i] = graphEdge{
			id:       rel.Src + "-" + rel.Dst + "-" + strconv.Itoa(i),
			start:    rel.Src,
			hasStart: has(rel.Src),
			end:      rel.Dst,
			hasEnd:   has(rel.Dst),
			typ:      rel.Type,
			contains: rel.Type == relContains,
		}
	}
	return requirementGraph{nodes: nodes, edges: edges, direction: db.Direction}
}
