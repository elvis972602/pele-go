package flowchart

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/types"
	"github.com/elvis972602/pele-go/internal/util"
)

// newModel constructs an empty Model.
func newModel(opts modelOptions) *Model {
	return &Model{
		Nodes:          core.NewMap[string, *FlowNode](),
		Classes:        core.NewMap[string, *FlowClassDef](),
		Tooltips:       core.NewMap[string, string](),
		subgraphLookup: make(map[string]*FlowSubgraph),
		members:        make(map[string]bool),
		edgeByID:       make(map[string]*FlowEdge),
		pairCount:      make(map[string]int),
		options:        opts,
	}
}

func normLabelType(t LabelType) LabelType {
	if t == LabelMarkdown || t == LabelString || t == LabelText {
		return t
	}
	return LabelMarkdown
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

func destructStartLink(raw string) flowLinkInfo {
	s := jsstr.Trim(raw)
	typ := "arrow_open"
	if len(s) > 0 {
		switch s[0] {
		case '<':
			typ = "arrow_point"
			s = s[1:]
		case 'x':
			typ = "arrow_cross"
			s = s[1:]
		case 'o':
			typ = "arrow_circle"
			s = s[1:]
		}
	}
	stroke := "normal"
	if strings.ContainsRune(s, '=') {
		stroke = "thick"
	}
	if strings.ContainsRune(s, '.') {
		stroke = "dotted"
	}
	return flowLinkInfo{Type: typ, Stroke: stroke}
}

func destructEndLink(raw string) flowLinkInfo {
	s := jsstr.Trim(raw)
	line := s
	if len(s) > 0 {
		line = s[:len(s)-1]
	}
	typ := "arrow_open"
	if len(s) > 0 {
		switch s[len(s)-1] {
		case 'x':
			typ = "arrow_cross"
			if strings.HasPrefix(s, "x") {
				typ = "double_" + typ
				line = line[1:]
			}
		case '>':
			typ = "arrow_point"
			if strings.HasPrefix(s, "<") {
				typ = "double_" + typ
				line = line[1:]
			}
		case 'o':
			typ = "arrow_circle"
			if strings.HasPrefix(s, "o") {
				typ = "double_" + typ
				line = line[1:]
			}
		}
	}
	stroke := "normal"
	length := len(line) - 1
	if strings.HasPrefix(line, "=") {
		stroke = "thick"
	}
	if strings.HasPrefix(line, "~") {
		stroke = "invisible"
	}
	if dots := strings.Count(line, "."); dots > 0 {
		stroke = "dotted"
		length = dots
	}
	return flowLinkInfo{Type: typ, Stroke: stroke, Length: length, HasLength: true}
}

func (db *Model) addVertex(id string, textObj *flowText, typ string, style []string, classes []string, dir string, props map[string]string, metadata string, hasMetadata bool) {
	if jsstr.Trim(id) == "" {
		return
	}
	var doc core.Config
	if hasMetadata {
		yamlSrc := "{\n" + metadata + "\n}"
		if strings.ContainsRune(metadata, '\n') {
			yamlSrc = metadata + "\n"
		}
		parsed, err := util.ParseYaml(yamlSrc)
		if err != nil {
			perr.Throw(perr.Of("flowchart", perr.New(fmt.Sprintf("Metadata of \"%s\" is not valid YAML. %s", id, err.Error()), core.ErrSyntax)))
		}
		if m, ok := parsed.(core.Config); ok {
			doc = m
		}
	}

	if sg, ok := db.subgraphLookup[id]; ok && doc != nil {
		if sg.Metadata == nil {
			sg.Metadata = core.NewMap[string, any]()
		}
		for _, e := range doc.Entries() {
			sg.Metadata.Set(e.Key, e.Value)
		}
		return
	}

	if edge, ok := db.edgeByID[id]; ok {
		if doc != nil {
			if v, ok := doc.Get("animate"); ok {
				if b, ok := v.(bool); ok {
					edge.Animate = b
				}
			}
			if v, ok := doc.Get("animation"); ok {
				if s, ok := v.(string); ok {
					edge.Animation = s
				}
			}
			if v, ok := doc.Get("curve"); ok {
				if s, ok := v.(string); ok {
					edge.Interpolate = s
				}
			}
		}
		return
	}

	vertex, exists := db.Nodes.Get(id)
	if !exists {
		vertex = &FlowNode{ID: id, LabelType: LabelText}
		db.Nodes.Set(id, vertex)
	}

	if textObj != nil {
		vertex.LabelType = textObj.Type
		vertex.Text = unquote(jsstr.Trim(textObj.Text))
		vertex.HasText = true
	} else if !vertex.HasText {
		vertex.Text = id
		vertex.HasText = true
	}
	if typ != "" {
		vertex.Type = typ
	}
	if len(style) > 0 {
		vertex.Styles = append(vertex.Styles, style...)
	}
	if len(classes) > 0 {
		vertex.Classes = append(vertex.Classes, classes...)
	}
	if dir != "" {
		vertex.Dir = dir
	}
	if vertex.Props == nil {
		vertex.Props = make(map[string]string)
	}
	for k, v := range props {
		vertex.Props[k] = v
	}

	if doc == nil {
		return
	}

	if v, ok := doc.Get("shape"); ok && types.Truthy(v) {
		shape := util.YamlString(v)
		if shape != strings.ToLower(shape) || strings.ContainsRune(shape, '_') {
			perr.Throw(perr.Of("flowchart", perr.New(fmt.Sprintf("No such shape: %s. Shape names should be lowercase.", shape), core.ErrSemantic)))
		}
		if !common.IsValidShape(shape) {
			perr.Throw(perr.Of("flowchart", perr.New(fmt.Sprintf("No such shape: %s.", shape), core.ErrSemantic)))
		}
		vertex.Type = shape
	}
	labelStr, isLabelStr := "", false
	if v, ok := doc.Get("label"); ok {
		if s, ok := v.(string); ok {
			labelStr = s
			isLabelStr = true
		}
		if types.Truthy(v) {
			vertex.Text = util.YamlString(v)
			vertex.HasText = true
			lt := LabelType("")
			if ltv, ok := doc.Get("labelType"); ok {
				if s, ok := ltv.(string); ok {
					lt = LabelType(s)
				}
			}
			vertex.LabelType = normLabelType(lt)
		}
	}
	if v, ok := doc.Get("icon"); ok && types.Truthy(v) {
		vertex.Icon = util.YamlString(v)
		if (!isLabelStr || jsstr.Trim(labelStr) == "") && vertex.Text == id {
			vertex.Text = ""
		}
	}
	if v, ok := doc.Get("form"); ok && types.Truthy(v) {
		vertex.Form = util.YamlString(v)
	}
	if v, ok := doc.Get("pos"); ok && types.Truthy(v) {
		vertex.Pos = util.YamlString(v)
	}
	if v, ok := doc.Get("img"); ok && types.Truthy(v) {
		vertex.Img = util.YamlString(v)
		if (!isLabelStr || jsstr.Trim(labelStr) == "") && vertex.Text == id {
			vertex.Text = ""
		}
	}
	if v, ok := doc.Get("constraint"); ok && types.Truthy(v) {
		vertex.Constraint = util.YamlString(v)
	}
	if v, ok := doc.Get("w"); ok && types.Truthy(v) {
		vertex.AssetWidth = toNumber(v)
	}
	if v, ok := doc.Get("h"); ok && types.Truthy(v) {
		vertex.AssetHeight = toNumber(v)
	}
}

func toNumber(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case string:
		return jsstr.ToNumber(x)
	default:
		return 0
	}
}

func (db *Model) addSingleLink(start, end string, info *flowLinkInfo, id string) {
	edge := &FlowEdge{
		Start:       start,
		End:         end,
		LabelType:   LabelText,
		Interpolate: db.DefaultInterpolate,
	}
	if info != nil {
		if info.Text != nil {
			edge.Text = unquote(jsstr.Trim(info.Text.Text))
			edge.LabelType = normLabelType(info.Text.Type)
		}
		edge.Type = info.Type
		edge.Stroke = info.Stroke
		if info.HasLength {
			l := info.Length
			if l > 10 {
				l = 10
			}
			edge.Length = l
			edge.HasLength = true
		}
	}
	pair := start + "\x00" + end
	count := db.pairCount[pair]
	if id != "" {
		if _, exists := db.edgeByID[id]; !exists {
			edge.ID = id
			edge.IsUserDefinedID = true
		}
	}
	if edge.ID == "" {
		suffix := 0
		if count > 0 {
			suffix = count + 1
		}
		edge.ID = fmt.Sprintf("L_%s_%s_%d", start, end, suffix)
	}

	if db.options.MaxEdges > 0 && len(db.Edges) >= db.options.MaxEdges {
		perr.Throw(perr.Of("flowchart", perr.New(fmt.Sprintf("Edge limit exceeded. The limit is %d.", db.options.MaxEdges), core.ErrLimit)))
	}
	db.Edges = append(db.Edges, edge)
	db.pairCount[pair] = count + 1
	if _, exists := db.edgeByID[edge.ID]; !exists {
		db.edgeByID[edge.ID] = edge
	}
}

func (db *Model) addLink(starts, ends []string, info *flowLinkInfo) {
	id := ""
	if info != nil && info.ID != "" {
		id = strings.Replace(info.ID, "@", "", 1)
	}
	lastStart := starts[len(starts)-1]
	firstEnd := ends[0]
	for _, s := range starts {
		for _, e := range ends {
			eid := ""
			if s == lastStart && e == firstEnd {
				eid = id
			}
			db.addSingleLink(s, e, info, eid)
		}
	}
}

func (db *Model) edgeAt(pos string) *FlowEdge {
	idx, err := strconv.Atoi(pos)
	if err != nil || idx < 0 || idx >= len(db.Edges) {
		perr.Throw(perr.Of("flowchart", perr.New(
			fmt.Sprintf("The index %s for linkStyle is out of bounds. Valid indices for linkStyle are between 0 and %d. (Help: Ensure that the index is within the range of existing edges.)", pos, len(db.Edges)-1),
			core.ErrSemantic,
		)))
	}
	return db.Edges[idx]
}

func (db *Model) updateLinkInterpolate(positions []string, interpolate string) {
	for _, pos := range positions {
		if pos == "default" {
			db.DefaultInterpolate = interpolate
		} else {
			db.edgeAt(pos).Interpolate = interpolate
		}
	}
}

func (db *Model) updateLink(positions []string, styles []string) {
	for _, pos := range positions {
		if pos == "default" {
			db.DefaultEdgeStyle = styles
			continue
		}
		edge := db.edgeAt(pos)
		st := styles
		hasFill := false
		for _, s := range st {
			if strings.HasPrefix(s, "fill") {
				hasFill = true
				break
			}
		}
		if len(st) > 0 && !hasFill {
			st = append(st, "fill:none")
		}
		edge.Style = st
	}
}

func (db *Model) addClass(ids string, styles []string) {
	joined := strings.Join(styles, ",")
	joined = strings.ReplaceAll(joined, `\,`, "§§§")
	joined = strings.ReplaceAll(joined, ",", ";")
	joined = strings.ReplaceAll(joined, "§§§", ",")
	parts := strings.Split(joined, ";")
	for _, id := range strings.Split(ids, ",") {
		cn, ok := db.Classes.Get(id)
		if !ok {
			cn = &FlowClassDef{ID: id}
			db.Classes.Set(id, cn)
		}
		for _, s := range parts {
			if strings.Contains(s, "color") {
				cn.TextStyles = append(cn.TextStyles, strings.Replace(s, "fill", "bgFill", 1))
			}
			cn.Styles = append(cn.Styles, s)
		}
	}
}

func (db *Model) setDirection(dir string) {
	d := jsstr.Trim(dir)
	if strings.ContainsRune(d, '<') {
		d = "RL"
	}
	if strings.ContainsRune(d, '^') {
		d = "BT"
	}
	if strings.ContainsRune(d, '>') {
		d = "LR"
	}
	if strings.ContainsRune(d, 'v') {
		d = "TB"
	}
	if d == "TD" {
		d = "TB"
	}
	db.Direction = d
}

func (db *Model) setClass(ids, className string) {
	for _, id := range strings.Split(ids, ",") {
		if n, ok := db.Nodes.Get(id); ok {
			n.Classes = append(n.Classes, className)
		}
		if e, ok := db.edgeByID[id]; ok {
			e.Classes = append(e.Classes, className)
		}
		if sg, ok := db.subgraphLookup[id]; ok {
			sg.Classes = append(sg.Classes, className)
		}
	}
}

func (db *Model) setTooltip(ids, tooltip string) {
	for _, id := range strings.Split(ids, ",") {
		db.Tooltips.Set(id, tooltip)
	}
}

func (db *Model) setLink(ids, link, target string) {
	u := jsstr.Trim(link)
	for _, id := range strings.Split(ids, ",") {
		if v, ok := db.Nodes.Get(id); ok {
			if u != "" {
				v.Link = util.SafeURL(u)
			} else {
				v.Link = ""
			}
			v.LinkTarget = target
		}
	}
	db.setClass(ids, "clickable")
}

func (db *Model) setClickEvent(ids string) {
	db.setClass(ids, "clickable")
}

var (
	reAccLeadWS = jsstr.Regexp(`^\s+`)
	reAccLineWS = jsstr.Regexp(`\n\s+`)
)

func (db *Model) setAccTitle(s string) {
	db.AccTitle = reAccLeadWS.ReplaceAllString(s, "")
}

func (db *Model) setAccDescription(s string) {
	db.AccDescr = reAccLineWS.ReplaceAllString(s, "\n")
}

func (db *Model) addSubGraph(idText *flowText, list []docItem, titleText *flowText) string {
	id := ""
	hasID := false
	if idText != nil {
		id = jsstr.Trim(idText.Text)
		hasID = true
	}
	title := ""
	if titleText != nil {
		title = titleText.Text
	}
	if idText != nil && idText == titleText {
		for _, r := range title {
			if jsstr.IsSpace(r) {
				hasID = false
				id = ""
				break
			}
		}
	}

	seen := make(map[string]bool)
	var nodeList []string
	dir := ""
	for _, entry := range list {
		switch x := entry.(type) {
		case string:
			if jsstr.Trim(x) != "" && !seen[x] {
				seen[x] = true
				nodeList = append(nodeList, x)
			}
		case []string:
			for _, item := range x {
				if jsstr.Trim(item) != "" && !seen[item] {
					seen[item] = true
					nodeList = append(nodeList, item)
				}
			}
		case dirStmt:
			dir = x.value
		}
	}
	if dir == "" && db.options.InheritDir {
		if db.Direction != "" {
			dir = db.Direction
		} else {
			dir = db.options.Direction
		}
	}
	if !hasID {
		id = fmt.Sprintf("subGraph%d", db.subCount)
	}
	db.subCount++

	lt := LabelMarkdown
	if titleText != nil {
		lt = normLabelType(titleText.Type)
	}
	filtered := make([]string, 0, len(nodeList))
	for _, nodeID := range nodeList {
		if !db.members[nodeID] && nodeID != id {
			filtered = append(filtered, nodeID)
			db.members[nodeID] = true
		}
	}

	sg := &FlowSubgraph{
		ID:        id,
		Nodes:     filtered,
		Title:     jsstr.Trim(title),
		Dir:       dir,
		LabelType: lt,
	}
	if existing, ok := db.subgraphLookup[id]; ok {
		existing.Nodes = append(existing.Nodes, sg.Nodes...)
	} else {
		db.Subgraphs = append(db.Subgraphs, sg)
		db.subgraphLookup[id] = sg
	}
	return id
}

func (db *Model) destructLink(end, start string) flowLinkInfo {
	info := destructEndLink(end)
	if start == "" {
		return info
	}
	startInfo := destructStartLink(start)
	if startInfo.Stroke != info.Stroke {
		return flowLinkInfo{Type: "INVALID", Stroke: "INVALID"}
	}
	if startInfo.Type == "arrow_open" {
		startInfo.Type = info.Type
	} else {
		if startInfo.Type != info.Type {
			return flowLinkInfo{Type: "INVALID", Stroke: "INVALID"}
		}
		startInfo.Type = "double_" + startInfo.Type
	}
	if startInfo.Type == "double_arrow" {
		startInfo.Type = "double_arrow_point"
	}
	startInfo.Length = info.Length
	startInfo.HasLength = info.HasLength
	return startInfo
}

// subgraph returns the subgraph with the given ID, or nil.
func (db *Model) subgraph(id string) *FlowSubgraph {
	return db.subgraphLookup[id]
}
