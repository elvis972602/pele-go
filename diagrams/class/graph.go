package class

import "strconv"

type graphNode struct {
	id         string
	label      string
	isGroup    bool
	shape      string // "rect" | "classBox" | "note" | "interface"
	parentID   string
	parent     int
	classNode  *ClassNode
	colorIndex int
}

type graphEdge struct {
	id              string
	start           string
	end             string
	source          int
	target          int
	label           string
	arrowTypeStart  string
	arrowTypeEnd    string
	startLabelRight string
	endLabelLeft    string
	pattern         string // "solid" | "dashed" | "dotted"
	classes         string
}

type classGraph struct {
	nodes []graphNode
	edges []graphEdge
}

var endMarkers = [...]string{"aggregation", "extension", "composition", "dependency", "lollipop"}

func markerName(typ int) string {
	if typ >= 0 && typ < len(endMarkers) {
		return endMarkers[typ]
	}
	return "none"
}

func buildClassGraph(db *Model, hierarchical bool) classGraph {
	var nodes []graphNode
	var edges []graphEdge
	namespaceAt := make(map[string]int)
	classAt := make(map[string]int)
	interfaceAt := make(map[string]int)
	declared := make(map[string]string)

	declaredAncestor := func(id string) string {
		if !hierarchical || id == "" {
			return id
		}
		var chain []string
		current := id
		found := ""
		for current != "" {
			if cached, ok := declared[current]; ok {
				found = cached
				break
			}
			ns, ok := db.Namespaces.Get(current)
			if !ok {
				break
			}
			if ns.Explicit {
				found = current
				break
			}
			chain = append(chain, current)
			current = ns.Parent
		}
		for _, v := range chain {
			declared[v] = found
		}
		return found
	}
	group := func(id string) int {
		if id == "" {
			return -1
		}
		if idx, ok := namespaceAt[id]; ok {
			return idx
		}
		return -1
	}

	for _, e := range db.Namespaces.Entries() {
		ns := e.Value
		if !hierarchical && !ns.Explicit {
			continue
		}
		namespaceAt[ns.ID] = len(nodes)
		lbl := ns.ID
		pid := ""
		if hierarchical {
			lbl = ns.Label
			pid = ns.Parent
		}
		nodes = append(nodes, graphNode{
			id:       ns.ID,
			label:    lbl,
			isGroup:  true,
			shape:    "rect",
			parentID: pid,
			parent:   -1,
		})
	}
	for i := range nodes {
		nodes[i].parent = group(nodes[i].parentID)
	}

	colorIndex := 0
	for _, e := range db.Classes.Entries() {
		cn := e.Value
		pid := declaredAncestor(cn.Parent)
		classAt[cn.ID] = len(nodes)
		nodes = append(nodes, graphNode{
			id:         cn.ID,
			label:      cn.Label,
			shape:      "classBox",
			parentID:   pid,
			parent:     group(pid),
			classNode:  cn,
			colorIndex: colorIndex,
		})
		colorIndex++
	}

	for _, e := range db.Notes.Entries() {
		note := e.Value
		pid := declaredAncestor(note.Parent)
		if note.Class != "" {
			if target, ok := classAt[note.Class]; ok {
				edges = append(edges, graphEdge{
					id:             "edgeNote" + strconv.Itoa(note.Index),
					start:          note.ID,
					end:            nodes[target].id,
					source:         len(nodes),
					target:         target,
					arrowTypeStart: "none",
					arrowTypeEnd:   "none",
					pattern:        "dotted",
					classes:        "relation",
				})
			}
		}
		nodes = append(nodes, graphNode{
			id:       note.ID,
			label:    note.Text,
			shape:    "note",
			parentID: pid,
			parent:   group(pid),
		})
	}

	for _, item := range db.Interfaces {
		par := -1
		if owner, ok := classAt[item.ClassID]; ok {
			par = nodes[owner].parent
		}
		interfaceAt[item.ID] = len(nodes)
		nodes = append(nodes, graphNode{
			id:     item.ID,
			label:  item.Label,
			shape:  "interface",
			parent: par,
		})
	}

	for idx, rel := range db.Relations {
		t1, t2 := rel.Relation.Type1, rel.Relation.Type2
		startMap := classAt
		if t1 == relLollipop && t2 == relNone {
			startMap = interfaceAt
		}
		endMap := classAt
		if t2 == relLollipop && t1 == relNone && startMap != nil {
			endMap = interfaceAt
		}
		src := -1
		if v, ok := startMap[rel.ID1]; ok {
			src = v
		}
		dst := -1
		if v, ok := endMap[rel.ID2]; ok {
			dst = v
		}
		slr := ""
		if rel.RelationTitle1 != "none" {
			slr = rel.RelationTitle1
		}
		ell := ""
		if rel.RelationTitle2 != "none" {
			ell = rel.RelationTitle2
		}
		pat := "solid"
		if rel.Relation.LineType == lineTypeDotted {
			pat = "dashed"
		}
		edges = append(edges, graphEdge{
			id:              "id_" + rel.ID1 + "_" + rel.ID2 + "_" + strconv.Itoa(idx+1),
			start:           rel.ID1,
			end:             rel.ID2,
			source:          src,
			target:          dst,
			label:           rel.Title,
			arrowTypeStart:  markerName(t1),
			arrowTypeEnd:    markerName(t2),
			startLabelRight: slr,
			endLabelLeft:    ell,
			pattern:         pat,
			classes:         "relation",
		})
	}

	return classGraph{nodes: nodes, edges: edges}
}
