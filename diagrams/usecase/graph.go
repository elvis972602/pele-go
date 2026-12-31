package usecase

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

type jsonRow struct {
	key           string
	accessibleKey string
	value         string
}

type usecaseGraphNode struct {
	id                string
	label             string
	labelType         string
	shape             string
	isGroup           bool
	padding           float64
	cssClasses        string
	cssStyles         []string
	cssCompiledStyles []string
	actorType         string
	business          bool
	icon              string
	stereotype        string
	parentID          string
	noteTarget        string
	jsonRows          []jsonRow
	hasJSONRows       bool
	boundaryType      string
}

type usecaseGraphEdge struct {
	id                string
	start             string
	end               string
	relationshipType  string
	pattern           string
	arrowTypeStart    string
	arrowTypeEnd      string
	label             string
	hasLabel          bool
	labelType         string
	classes           string
	style             []string
	cssCompiledStyles []string
	animate           bool
	animation         string
	minlen            int
	explicitID        bool
	internal          bool
}

type usecaseGraph struct {
	nodes []usecaseGraphNode
	edges []usecaseGraphEdge
}

var actorShapes = map[string]string{
	"normal":  "usecaseActor",
	"hollow":  "usecaseActorHollow",
	"awesome": "usecaseActorAwesome",
	"icon":    "usecaseActorIcon",
}

var edgeMarkers = [][2]string{
	{"none", "arrow_point"},
	{"arrow_point", "none"},
	{"none", "none"},
	{"none", "arrow_circle"},
	{"none", "arrow_cross"},
	{"arrow_circle", "none"},
	{"arrow_cross", "none"},
}

func jsonScalar(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return "null"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return jsstr.FormatNumber(x)
	default:
		return fmt.Sprint(x)
	}
}

func flattenJSONRows(j *UsecaseJsonNode) []jsonRow {
	type frame struct {
		val     any
		path    string
		pointer string
	}
	var rows []jsonRow
	stack := []frame{{val: j.Value}}
	var children []frame
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		children = children[:0]
		switch x := cur.val.(type) {
		case []any:
			if len(x) == 0 {
				rows = append(rows, jsonRow{key: cur.path, accessibleKey: cur.path, value: "[]"})
			} else {
				allScalar := true
				for _, item := range x {
					switch item.(type) {
					case map[string]any, []any:
						allScalar = false
					}
				}
				if allScalar {
					for i, item := range x {
						k := ""
						if i == 0 {
							k = cur.path
						}
						rows = append(rows, jsonRow{key: k, accessibleKey: cur.path, value: jsonScalar(item)})
					}
				} else {
					for i, item := range x {
						idx := strconv.Itoa(i)
						children = append(children, frame{val: item, path: cur.path + "[" + idx + "]", pointer: cur.pointer + "/" + idx})
					}
				}
			}
		case map[string]any:
			keys, ok := j.PropertyOrder[cur.pointer]
			if !ok {
				for k := range x {
					keys = append(keys, k)
				}
			}
			if len(keys) == 0 {
				rows = append(rows, jsonRow{key: cur.path, accessibleKey: cur.path, value: "{}"})
			}
			for _, key := range keys {
				val := x[key]
				path := key
				if cur.path != "" {
					path = cur.path + "." + key
				}
				children = append(children, frame{val: val, path: path, pointer: cur.pointer + "/" + escapePointer(key)})
			}
		default:
			rows = append(rows, jsonRow{key: cur.path, accessibleKey: cur.path, value: jsonScalar(x)})
		}
		for i := len(children) - 1; i >= 0; i-- {
			stack = append(stack, children[i])
		}
	}
	return rows
}

func classList(names ...string) string {
	var out []string
	for _, n := range names {
		if n != "" {
			out = append(out, n)
		}
	}
	return strings.Join(out, " ")
}

func relMarkers(rel *Relationship) (string, string) {
	if rel.Type == "generalization" {
		return "none", "extension"
	}
	if rel.Type != "association" {
		return edgeMarkers[arrowSolidArrow][0], edgeMarkers[arrowSolidArrow][1]
	}
	if rel.ArrowType >= 0 && rel.ArrowType < len(edgeMarkers) {
		return edgeMarkers[rel.ArrowType][0], edgeMarkers[rel.ArrowType][1]
	}
	return edgeMarkers[arrowLineSolid][0], edgeMarkers[arrowLineSolid][1]
}

func buildUsecaseGraph(model *Model) usecaseGraph {
	var nodes []usecaseGraphNode
	var edges []usecaseGraphEdge

	compiled := func(classNames []string) []string {
		out := core.NewMap[string, string]()
		all := make([]string, 0, len(classNames)+1)
		all = append(all, "default")
		all = append(all, classNames...)
		for _, name := range all {
			def, ok := model.ClassDefs.Get(name)
			if !ok {
				continue
			}
			for _, raw := range def.Styles {
				st := jsstr.Trim(raw)
				prop := st
				if colon := strings.IndexByte(st, ':'); colon >= 0 {
					prop = jsstr.Trim(st[:colon])
				}
				if prop != "" {
					out.Set(prop, st)
				}
			}
		}
		res := make([]string, 0, out.Len())
		for _, e := range out.Entries() {
			res = append(res, e.Value)
		}
		return res
	}

	for _, e := range model.Actors.Entries() {
		actor := e.Value
		cls := []string{"default", "usecase-actor", "usecase-actor-" + actor.Type}
		if actor.Business {
			cls = append(cls, "usecase-business")
		}
		cls = append(cls, actor.Classes...)
		nodes = append(nodes, usecaseGraphNode{
			id:                actor.ID,
			label:             actor.Label,
			labelType:         actor.LabelType,
			shape:             actorShapes[actor.Type],
			padding:           10,
			cssClasses:        classList(cls...),
			cssStyles:         slices.Clone(actor.Styles),
			cssCompiledStyles: compiled(actor.Classes),
			actorType:         actor.Type,
			business:          actor.Business,
			icon:              actor.Icon,
			stereotype:        actor.Stereotype,
			parentID:          actor.ParentID,
		})
	}
	for _, e := range model.UseCases.Entries() {
		uc := e.Value
		ellipse := uc.Shape == "ellipse"
		shape := "rect"
		pad := 10.0
		if ellipse {
			pad = 20
			if uc.Business {
				shape = "usecaseBusiness"
			} else {
				shape = "usecaseEllipse"
			}
		}
		cls := []string{"default", "usecase-element", "usecase-" + uc.Shape}
		if uc.Business {
			cls = append(cls, "usecase-business")
		}
		cls = append(cls, uc.Classes...)
		nodes = append(nodes, usecaseGraphNode{
			id:                uc.ID,
			label:             uc.Label,
			labelType:         uc.LabelType,
			shape:             shape,
			padding:           pad,
			cssClasses:        classList(cls...),
			cssStyles:         slices.Clone(uc.Styles),
			cssCompiledStyles: compiled(uc.Classes),
			business:          uc.Business,
			stereotype:        uc.Stereotype,
			parentID:          uc.ParentID,
		})
	}
	for _, e := range model.Notes.Entries() {
		n := e.Value
		nodes = append(nodes, usecaseGraphNode{
			id:                n.ID,
			label:             n.Label,
			labelType:         n.LabelType,
			shape:             "note",
			padding:           10,
			cssClasses:        "default usecase-note",
			cssCompiledStyles: compiled(nil),
			noteTarget:        n.Target,
		})
	}
	for _, e := range model.JsonNodes.Entries() {
		j := e.Value
		cls := append([]string{"default", "usecase-json-table"}, j.Classes...)
		nodes = append(nodes, usecaseGraphNode{
			id:                j.ID,
			label:             j.ID,
			labelType:         "text",
			shape:             "usecaseJsonTable",
			padding:           10,
			cssClasses:        classList(cls...),
			cssStyles:         slices.Clone(j.Styles),
			cssCompiledStyles: compiled(j.Classes),
			jsonRows:          flattenJSONRows(j),
			hasJSONRows:       true,
		})
	}
	for _, e := range model.SystemBoundaries.Entries() {
		b := e.Value
		cls := append([]string{"default", "system-boundary", "system-boundary-" + b.Type}, b.Classes...)
		nodes = append(nodes, usecaseGraphNode{
			id:                b.ID,
			label:             b.Label,
			labelType:         b.LabelType,
			shape:             "usecaseSystemBoundary",
			isGroup:           true,
			padding:           20,
			cssClasses:        classList(cls...),
			cssStyles:         slices.Clone(b.Styles),
			cssCompiledStyles: compiled(b.Classes),
			boundaryType:      b.Type,
		})
	}

	for _, rel := range model.Relationships {
		semantic := rel.Type == "include" || rel.Type == "extend"
		startMark, endMark := relMarkers(rel)
		animated := rel.Animate || rel.Animation != ""
		cls := append([]string{"default", "relationship", "relationship-" + rel.Type}, rel.Classes...)
		if animated {
			anim := rel.Animation
			if anim == "" {
				anim = "fast"
			}
			cls = append(cls, "edge-animation-"+anim)
		}
		pattern := "solid"
		if semantic {
			pattern = "dotted"
		}
		edge := usecaseGraphEdge{
			id:                rel.ID,
			start:             rel.Source,
			end:               rel.Target,
			relationshipType:  rel.Type,
			pattern:           pattern,
			arrowTypeStart:    startMark,
			arrowTypeEnd:      endMark,
			classes:           classList(cls...),
			style:             slices.Clone(rel.Styles),
			cssCompiledStyles: compiled(rel.Classes),
			animate:           rel.Animate,
			animation:         rel.Animation,
			minlen:            rel.Minlen,
			explicitID:        rel.ExplicitID,
		}
		if semantic {
			edge.label = rel.Type
			edge.hasLabel = true
			edge.labelType = "text"
		} else if rel.Type == "association" && rel.HasLabel && rel.Label != "" {
			edge.label = rel.Label
			edge.hasLabel = true
			edge.labelType = rel.LabelType
		}
		edges = append(edges, edge)
	}
	for _, e := range model.Notes.Entries() {
		n := e.Value
		edges = append(edges, usecaseGraphEdge{
			id:                n.ID + "-edge",
			start:             n.ID,
			end:               n.Target,
			relationshipType:  "note",
			pattern:           "dotted",
			arrowTypeStart:    "none",
			arrowTypeEnd:      "none",
			classes:           "default relationship relationship-note",
			cssCompiledStyles: compiled(nil),
			minlen:            1,
			internal:          true,
		})
	}
	return usecaseGraph{nodes: nodes, edges: edges}
}
