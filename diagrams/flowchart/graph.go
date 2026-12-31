package flowchart

import (
	"fmt"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

// graphNode is a resolved flowchart node or subgraph ready for layout and rendering.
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
	Icon              string
	Pos               string
	Img               string
	AssetWidth        float64
	AssetHeight       float64
	Constraint        string
	ColorIndex        int
	Metadata          core.Config
}

// graphEdge is a resolved flowchart edge ready for layout and rendering.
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
	Animate           bool
	Animation         string
	Curve             string
}

// flowGraph is the resolved graph for rendering.
type flowGraph struct {
	Nodes []*graphNode
	Edges []*graphEdge
}

func shapeOfVertex(v *FlowNode) string {
	if v.Img != "" {
		return "imageSquare"
	}
	if v.Icon != "" {
		switch v.Form {
		case "circle":
			return "iconCircle"
		case "square":
			return "iconSquare"
		case "rounded":
			return "iconRounded"
		default:
			return "icon"
		}
	}
	switch v.Type {
	case "square", "":
		return "squareRect"
	case "round":
		return "roundedRect"
	default:
		return v.Type
	}
}

func edgeArrows(typ string) (string, string) {
	switch typ {
	case "arrow_point", "arrow_circle", "arrow_cross":
		return "none", typ
	case "double_arrow_point", "double_arrow_circle", "double_arrow_cross":
		single := strings.TrimPrefix(typ, "double_")
		return single, single
	}
	return "none", "arrow_point"
}

func isCollapsedSubgraph(sg *FlowSubgraph) bool {
	if sg == nil || sg.Metadata == nil {
		return false
	}
	v, ok := sg.Metadata.Get("view")
	return ok && v == "collapsed"
}

const defaultEdgeClasses = "edge-thickness-normal edge-pattern-solid flowchart-link"

// buildFlowGraph resolves subgraphs, collapsed groups, styles, and edge defaults.
func buildFlowGraph(model *Model, defaultCurve string) flowGraph {
	nodes := make([]*graphNode, 0, model.Nodes.Len()+len(model.Subgraphs))
	edges := make([]*graphEdge, 0, len(model.Edges))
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

	subgraphParent := make(map[string]string)
	for _, sg := range subgraphs {
		for _, childID := range sg.Nodes {
			if model.subgraph(childID) != nil {
				subgraphParent[childID] = sg.ID
			}
		}
	}

	declarationIndex := make(map[string]int)
	childrenOf := make(map[string][]string)
	for _, sg := range subgraphs {
		if parent, ok := subgraphParent[sg.ID]; ok {
			childrenOf[parent] = append(childrenOf[parent], sg.ID)
		}
	}
	nextIndex := 0
	for _, sg := range subgraphs {
		if _, hasParent := subgraphParent[sg.ID]; hasParent {
			continue
		}
		pending := []string{sg.ID}
		for len(pending) > 0 {
			id := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			if _, seen := declarationIndex[id]; seen {
				continue
			}
			declarationIndex[id] = nextIndex
			nextIndex++
			kids := childrenOf[id]
			for i := len(kids) - 1; i >= 0; i-- {
				pending = append(pending, kids[i])
			}
		}
	}

	anyCollapsed := false
	for _, sg := range subgraphs {
		if isCollapsedSubgraph(sg) {
			anyCollapsed = true
			break
		}
	}
	outermost := make(map[string]string)
	outermostSeen := make(map[string]bool)
	outermostCollapsed := func(id string) string {
		var chain []string
		seen := make(map[string]bool)
		current := id
		hasCur := true
		for hasCur && !outermostSeen[current] && !seen[current] {
			seen[current] = true
			chain = append(chain, current)
			current, hasCur = subgraphParent[current]
		}
		result := ""
		if hasCur {
			result = outermost[current]
		}
		for i := len(chain) - 1; i >= 0; i-- {
			if result == "" && isCollapsedSubgraph(model.subgraph(chain[i])) {
				result = chain[i]
			}
			outermost[chain[i]] = result
			outermostSeen[chain[i]] = true
		}
		return result
	}

	hidden := make(map[string]bool)
	collapsedInto := make(map[string]string)
	if anyCollapsed {
		for _, sg := range subgraphs {
			ancestor := outermostCollapsed(sg.ID)
			if ancestor == "" {
				continue
			}
			if sg.ID != ancestor {
				hidden[sg.ID] = true
				collapsedInto[sg.ID] = ancestor
			}
			for _, childID := range sg.Nodes {
				if childID == ancestor {
					continue
				}
				hidden[childID] = true
				collapsedInto[childID] = ancestor
			}
		}
	}

	parentOf := make(map[string]string)
	groups := make(map[string]bool)
	for i := len(subgraphs) - 1; i >= 0; i-- {
		sg := subgraphs[i]
		if hidden[sg.ID] {
			continue
		}
		if len(sg.Nodes) > 0 {
			groups[sg.ID] = true
		}
		for _, id := range sg.Nodes {
			parentOf[id] = sg.ID
		}
	}

	byID := make(map[string]*graphNode)
	for i := len(subgraphs) - 1; i >= 0; i-- {
		sg := subgraphs[i]
		if hidden[sg.ID] {
			continue
		}
		collapsed := isCollapsedSubgraph(sg)
		parent, hasParent := parentOf[sg.ID]
		shape := "rect"
		if collapsed {
			shape = "collapsedGroup"
		}
		node := &graphNode{
			ID:                sg.ID,
			Label:             sg.Title,
			HasLabel:          true,
			LabelType:         sg.LabelType,
			ParentID:          parent,
			HasParent:         hasParent,
			CSSCompiledStyles: compiled(sg.Classes),
			CSSClasses:        strings.Join(sg.Classes, " "),
			Shape:             shape,
			Dir:               sg.Dir,
			IsGroup:           !collapsed,
			ColorIndex:        declarationIndex[sg.ID],
		}
		if !collapsed {
			node.Metadata = sg.Metadata
		}
		nodes = append(nodes, node)
		byID[sg.ID] = node
	}

	for _, entry := range model.Nodes.Entries() {
		vertex := entry.Value
		if hidden[vertex.ID] {
			continue
		}
		if existing, ok := byID[vertex.ID]; ok {
			existing.CSSStyles = vertex.Styles
			existing.CSSCompiledStyles = compiled(vertex.Classes)
			existing.CSSClasses = strings.Join(vertex.Classes, " ")
			continue
		}
		isGroup := groups[vertex.ID]
		parent, hasParent := parentOf[vertex.ID]
		var styles []string
		if model.Classes.Len() != 0 {
			allClasses := make([]string, 0, 2+len(vertex.Classes))
			allClasses = append(allClasses, "default", "node")
			allClasses = append(allClasses, vertex.Classes...)
			styles = compiled(allClasses)
		}
		shape := "rect"
		if !isGroup {
			shape = shapeOfVertex(vertex)
		}
		tooltip, _ := model.Tooltips.Get(vertex.ID)
		node := &graphNode{
			ID:                vertex.ID,
			Label:             vertex.Text,
			HasLabel:          vertex.HasText,
			LabelType:         vertex.LabelType,
			ParentID:          parent,
			HasParent:         hasParent,
			CSSStyles:         vertex.Styles,
			CSSCompiledStyles: styles,
			CSSClasses:        "default " + strings.Join(vertex.Classes, " "),
			Dir:               vertex.Dir,
			Link:              vertex.Link,
			LinkTarget:        vertex.LinkTarget,
			Tooltip:           tooltip,
			Icon:              vertex.Icon,
			Pos:               vertex.Pos,
			Img:               vertex.Img,
			AssetWidth:        vertex.AssetWidth,
			AssetHeight:       vertex.AssetHeight,
			Constraint:        vertex.Constraint,
			IsGroup:           isGroup,
			Shape:             shape,
		}
		nodes = append(nodes, node)
	}

	for index, raw := range model.Edges {
		start, startCollapsed := collapsedInto[raw.Start]
		if !startCollapsed {
			start = raw.Start
		}
		end, endCollapsed := collapsedInto[raw.End]
		if !endCollapsed {
			end = raw.End
		}
		if start == end && (startCollapsed || endCollapsed) {
			continue
		}
		arrowStart, arrowEnd := edgeArrows(raw.Type)
		styles := make([]string, 0, len(model.DefaultEdgeStyle)+len(raw.Style))
		styles = append(styles, model.DefaultEdgeStyle...)
		styles = append(styles, raw.Style...)
		plain := raw.Stroke == "invisible" || raw.Type == "arrow_open"
		id := raw.ID
		if id == "" {
			id = fmt.Sprintf("L_%s_%s_%d", start, end, index)
		}
		typ := raw.Type
		if typ == "" {
			typ = "normal"
		}
		classes := defaultEdgeClasses
		if raw.Stroke == "invisible" {
			classes = ""
		}
		if plain {
			arrowStart = "none"
			arrowEnd = "none"
		}
		curve := raw.Interpolate
		if curve == "" {
			curve = model.DefaultInterpolate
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
			Classes:           classes,
			ArrowTypeStart:    arrowStart,
			ArrowTypeEnd:      arrowEnd,
			CSSCompiledStyles: compiled(raw.Classes),
			Style:             styles,
			Animate:           raw.Animate,
			Animation:         raw.Animation,
			Curve:             curve,
		})
	}

	return flowGraph{Nodes: nodes, Edges: edges}
}
