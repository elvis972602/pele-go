package agentflow

import (
	"fmt"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

type graphNode struct {
	ID                string
	Label             string
	HasLabel          bool
	LabelType         LabelType
	Shape             string
	IsGroup           bool
	ParentID          string
	HasParent         bool
	CSSStyles         []string
	CSSCompiledStyles []string
	CSSClasses        string
	Dir               string
	Link              string
	LinkTarget        string
	Tooltip           string
	ColorIndex        int
	HasColorIdx       bool
	Kind              string
	Metadata          Metadata
}

type graphEdge struct {
	ID                string
	IsUserDefinedID   bool
	Start             string
	End               string
	Type              string
	Label             string
	LabelType         LabelType
	Thickness         string
	Pattern           string
	Minlen            int
	HasMinlen         bool
	ArrowTypeStart    string
	ArrowTypeEnd      string
	CSSCompiledStyles []string
	Style             []string
	Classes           string
	Animate           any
	Animation         any
	Curve             string
	Metadata          Metadata
}

type resolved struct {
	Nodes []*graphNode
	Edges []*graphEdge
}

func buildAgentGraph(db *Model, paletteLength int, defaultCurve string) *resolved {
	var nodes []*graphNode
	var edges []*graphEdge
	subgraphs := db.Subgraphs

	compiled := func(classNames []string) []string {
		var out []string
		for _, name := range classNames {
			if def, ok := db.Classes.Get(name); ok {
				for _, s := range def.Styles {
					out = append(out, jsstr.Trim(s))
				}
				for _, s := range def.TextStyles {
					out = append(out, jsstr.Trim(s))
				}
			}
		}
		return out
	}

	hidden := make(map[string]bool)
	owner := make(map[string]string)
	walked := make(map[string]bool)
	for _, sg := range subgraphs {
		if metaString(sg.Metadata, "view") != "collapsed" || hidden[sg.ID] {
			continue
		}
		pending := []string{sg.ID}
		for len(pending) > 0 {
			cur := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			csg, ok := db.subgraphLookup[cur]
			if !ok {
				continue
			}
			for _, childID := range csg.Nodes {
				if childID == sg.ID || hidden[childID] {
					continue
				}
				hidden[childID] = true
				owner[childID] = sg.ID
				if !walked[childID] {
					pending = append(pending, childID)
				}
			}
		}
		walked[sg.ID] = true
	}
	collapsedInto := make(map[string]string, len(hidden))
	for id := range hidden {
		path := []string{id}
		top := owner[id]
		for {
			if known, ok := collapsedInto[top]; ok {
				top = known
				break
			}
			up, ok := owner[top]
			if !ok {
				break
			}
			path = append(path, top)
			top = up
		}
		for _, p := range path {
			collapsedInto[p] = top
		}
	}

	position := make(map[string]int, len(subgraphs))
	for i, sg := range subgraphs {
		position[sg.ID] = i
	}
	parentOf := make(map[string]string)
	closesLoop := func(childID, parentID string, at int) bool {
		childAt, ok := position[childID]
		if !ok || childAt < at {
			return false
		}
		cur := parentID
		for hops := 0; cur != "" && hops <= len(subgraphs); hops++ {
			if cur == childID {
				return true
			}
			cur = parentOf[cur]
		}
		return false
	}
	for i := len(subgraphs) - 1; i >= 0; i-- {
		sg := subgraphs[i]
		if hidden[sg.ID] {
			continue
		}
		for _, id := range sg.Nodes {
			if closesLoop(id, sg.ID, i) {
				db.emitWarning(
					DiagContainmentViolation,
					fmt.Sprintf(`Container "%s" cannot contain "%s" because "%s" already contains it. The nesting that would close the loop is dropped.`, sg.ID, id, id),
					id, "",
				)
				continue
			}
			parentOf[id] = sg.ID
		}
	}

	byID := make(map[string]*graphNode)
	for i := len(subgraphs) - 1; i >= 0; i-- {
		sg := subgraphs[i]
		if hidden[sg.ID] {
			continue
		}
		collapsed := metaString(sg.Metadata, "view") == "collapsed"
		p, hasP := parentOf[sg.ID]
		meta := sg.Metadata
		if collapsed {
			cp := core.NewMap[string, any]()
			if meta != nil {
				for _, e := range meta.Entries() {
					cp.Set(e.Key, e.Value)
				}
			}
			cp.Set("containerType", sg.Type)
			meta = cp
		}
		shape := "flowGroup"
		if collapsed {
			shape = "collapsedGroup"
		}
		node := &graphNode{
			ID:                sg.ID,
			Label:             sg.Title,
			HasLabel:          sg.Title != "",
			LabelType:         sg.LabelType,
			ParentID:          p,
			HasParent:         hasP,
			CSSCompiledStyles: compiled(sg.Classes),
			CSSClasses:        strings.Join(sg.Classes, " "),
			Shape:             shape,
			Dir:               sg.Dir,
			IsGroup:           !collapsed,
			Metadata:          meta,
		}
		nodes = append(nodes, node)
		byID[sg.ID] = node
	}

	for _, e := range db.Nodes.Entries() {
		v := e.Value
		if hidden[v.ID] {
			continue
		}
		if existing, ok := byID[v.ID]; ok {
			existing.CSSStyles = v.Styles
			existing.CSSCompiledStyles = compiled(v.Classes)
			existing.CSSClasses = strings.Join(v.Classes, " ")
			continue
		}
		typ := resolveShapeAlias(v.Type)
		shape := typ
		if shape == "" || shape == "square" {
			shape = "squareRect"
		}
		p, hasP := parentOf[v.ID]
		classes := append([]string{"default", "node"}, v.Classes...)
		node := &graphNode{
			ID:                v.ID,
			Label:             v.Text,
			HasLabel:          v.HasText,
			LabelType:         v.LabelType,
			ParentID:          p,
			HasParent:         hasP,
			CSSStyles:         v.Styles,
			CSSCompiledStyles: compiled(classes),
			CSSClasses:        "default " + strings.Join(v.Classes, " "),
			Dir:               v.Dir,
			Link:              v.Link,
			LinkTarget:        v.LinkTarget,
			Tooltip:           db.Tooltips[v.ID],
			Metadata:          v.Metadata,
			Shape:             shape,
		}
		nodes = append(nodes, node)
		byID[v.ID] = node
	}

	for idx, raw := range db.Edges {
		start := raw.Start
		if c, ok := collapsedInto[start]; ok {
			start = c
		}
		end := raw.End
		if c, ok := collapsedInto[end]; ok {
			end = c
		}
		if start == end && raw.Start != raw.End {
			continue
		}
		styles := make([]string, 0, len(db.DefaultEdgeStyle)+len(raw.Style))
		styles = append(styles, db.DefaultEdgeStyle...)
		styles = append(styles, raw.Style...)
		arrow := "arrow_point"
		if raw.Type == "arrow_open" {
			arrow = "none"
		} else if raw.Type == "arrow_cross" || raw.Type == "arrow_point" {
			arrow = raw.Type
		}
		id := raw.ID
		if id == "" {
			id = fmt.Sprintf("L_%s_%s_%d", start, end, idx)
		}
		typ := raw.Type
		if typ == "" {
			typ = "normal"
		}
		curve := raw.Interpolate
		if curve == "" {
			curve = db.DefaultInterpolate
		}
		if curve == "" {
			curve = defaultCurve
		}
		edges = append(edges, &graphEdge{
			ID:                id,
			IsUserDefinedID:   raw.IsUserDefinedID,
			Start:             start,
			End:               end,
			Type:              typ,
			Label:             raw.Text,
			LabelType:         raw.LabelType,
			Thickness:         raw.Stroke,
			Pattern:           raw.Stroke,
			Minlen:            raw.Length,
			HasMinlen:         raw.HasLength,
			Classes:           "edge-thickness-normal edge-pattern-solid flowchart-link",
			ArrowTypeStart:    "none",
			ArrowTypeEnd:      arrow,
			CSSCompiledStyles: compiled(raw.Classes),
			Style:             styles,
			Animate:           raw.Animate,
			Animation:         raw.Animation,
			Curve:             curve,
			Metadata:          raw.Metadata,
		})
	}

	normaliseNodeShapes(nodes, db)

	children := make(map[string][]string)
	for _, sg := range subgraphs {
		if p, ok := parentOf[sg.ID]; ok {
			children[p] = append(children[p], sg.ID)
		}
	}
	order := make(map[string]int)
	for _, sg := range subgraphs {
		if _, ok := parentOf[sg.ID]; ok {
			continue
		}
		pending := []string{sg.ID}
		for len(pending) > 0 {
			id := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			if _, ok := order[id]; ok {
				continue
			}
			order[id] = len(order)
			kids := children[id]
			for i := len(kids) - 1; i >= 0; i-- {
				pending = append(pending, kids[i])
			}
		}
	}

	assignColorSlots(nodes, func(id string) string {
		if db.Connectors.Has(id) {
			return "connector"
		}
		if v, ok := db.Nodes.Get(id); ok {
			return db.vertexKind(v)
		}
		return ""
	}, order, paletteLength)

	return &resolved{Nodes: nodes, Edges: edges}
}
