package er

import (
	"fmt"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

// erGraphNode is a resolved node or group ready for layout and rendering.
type erGraphNode struct {
	ID                string
	Label             string
	Alias             string
	Attributes        []ErAttribute
	IsGroup           bool
	ParentID          string
	HasParent         bool
	CSSStyles         []string
	CSSCompiledStyles []string
	CSSClasses        string
	Dir               string
	LabelType         string
}

// erGraphEdge is a resolved ER relationship edge.
type erGraphEdge struct {
	ID             string
	Start          string
	End            string
	Label          string
	ArrowTypeStart string
	ArrowTypeEnd   string
	Pattern        string // "solid" | "dashed"
}

// erGraph is the resolved ER graph.
type erGraph struct {
	Nodes []erGraphNode
	Edges []erGraphEdge
}

// buildErGraph resolves a parsed Model into graph nodes and edges.
func buildErGraph(model *Model) erGraph {
	var nodes []erGraphNode
	var edges []erGraphEdge
	subgraphs := model.Subgraphs

	compiled := func(classNames []string) []string {
		var out []string
		for _, name := range classNames {
			def, ok := model.Classes.Get(name)
			if !ok {
				continue
			}
			for _, s := range def.Styles {
				out = append(out, jsstr.Trim(s))
			}
			for _, s := range def.TextStyles {
				out = append(out, jsstr.Trim(s))
			}
		}
		return out
	}

	parentOf := make(map[string]string)
	subgraphIDs := make(map[string]bool)
	for i := len(subgraphs) - 1; i >= 0; i-- {
		sub := subgraphs[i]
		subgraphIDs[sub.ID] = true
		for _, id := range sub.Nodes {
			parentOf[id] = sub.ID
		}
	}

	for i := len(subgraphs) - 1; i >= 0; i-- {
		sub := subgraphs[i]
		parentID, hasParent := parentOf[sub.ID]
		nodes = append(nodes, erGraphNode{
			ID:                sub.ID,
			Label:             sub.Title,
			IsGroup:           true,
			ParentID:          parentID,
			HasParent:         hasParent,
			CSSStyles:         sub.CSSStyles,
			CSSCompiledStyles: compiled(sub.Classes),
			CSSClasses:        strings.Join(sub.Classes, " "),
			Dir:               sub.Dir,
			LabelType:         sub.LabelType,
		})
	}

	moved := core.NewMap[string, string]()
	for _, entry := range model.Entities.Entries() {
		name := entry.Key
		entity := entry.Value
		if subgraphIDs[name] {
			moved.Set(entity.ID, name)
			continue
		}
		parentID, hasParent := parentOf[name]
		nodes = append(nodes, erGraphNode{
			ID:                entity.ID,
			Label:             entity.Label,
			Alias:             entity.Alias,
			Attributes:        entity.Attributes,
			IsGroup:           false,
			ParentID:          parentID,
			HasParent:         hasParent,
			CSSStyles:         entity.CSSStyles,
			CSSCompiledStyles: compiled(strings.Split(entity.CSSClasses, " ")),
			CSSClasses:        entity.CSSClasses,
			LabelType:         "markdown",
		})
	}

	for idx, rel := range model.Relationships {
		start := rel.EntityA
		if m, ok := moved.Get(rel.EntityA); ok {
			start = m
		}
		end := rel.EntityB
		if m, ok := moved.Get(rel.EntityB); ok {
			end = m
		}
		pattern := "dashed"
		if rel.RelSpec.RelType == IdentIdentifying {
			pattern = "solid"
		}
		edges = append(edges, erGraphEdge{
			ID:             fmt.Sprintf("id_%s_%s_%d", rel.EntityA, rel.EntityB, idx),
			Start:          start,
			End:            end,
			Label:          rel.RoleA,
			ArrowTypeStart: strings.ToLower(string(rel.RelSpec.CardB)),
			ArrowTypeEnd:   strings.ToLower(string(rel.RelSpec.CardA)),
			Pattern:        pattern,
		})
	}

	return erGraph{Nodes: nodes, Edges: edges}
}
