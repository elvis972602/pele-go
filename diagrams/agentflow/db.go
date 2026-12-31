package agentflow

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/types"
	"github.com/elvis972602/pele-go/internal/util"
)

var toolShapes = map[string]bool{
	"subroutine":       true,
	"subprocess":       true,
	"subproc":          true,
	"framed-rectangle": true,
	"tool":             true,
}

func isToolDefinition(v *AgentNode) bool {
	return toolShapes[v.Type]
}

func normLabelType(t string) LabelType {
	if t == "markdown" || t == "string" || t == "text" {
		return t
	}
	return "markdown"
}

func unquote(s string) string {
	if strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) && len(s) >= 2 {
		return s[1 : len(s)-1]
	}
	return s
}

func stripProtoKeys(v any) any {
	switch x := v.(type) {
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = stripProtoKeys(item)
		}
		return out
	case *core.Map[string, any]:
		out := core.NewMap[string, any]()
		for _, e := range x.Entries() {
			if e.Key == "__proto__" || e.Key == "constructor" || e.Key == "prototype" {
				continue
			}
			out.Set(e.Key, stripProtoKeys(e.Value))
		}
		return out
	default:
		return v
	}
}

func mergeMetadata(into Metadata, doc any) Metadata {
	if into == nil {
		into = core.NewMap[string, any]()
	}
	if m, ok := doc.(*core.Map[string, any]); ok {
		for _, e := range m.Entries() {
			into.Set(e.Key, e.Value)
		}
	}
	return into
}

func metaGet(m Metadata, key string) (any, bool) {
	if m == nil {
		return nil, false
	}
	return m.Get(key)
}

// metaString returns the value of key if it is a string.
func metaString(m Metadata, key string) string {
	v, _ := metaGet(m, key)
	s, _ := v.(string)
	return s
}

var (
	reBlockScalar   = jsstr.Regexp(`:\s*[>|][\d+-]*\s*$`)
	reTrailingComma = jsstr.Regexp(`,([\t ]*)$`)
	reLeadSpaces    = jsstr.Regexp(`^\s+`)
	reAccIndent     = jsstr.Regexp(`\n\s+`)
	reAnySpace      = jsstr.Regexp(`\s`)
)

func stripLineTrailingCommas(body string) string {
	inSingle, inDouble := false, false
	flowDepth := 0
	inBlock := false
	blockIndent := 0
	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := jsstr.TrimStart(line)
		indent := len(line) - len(trimmed)
		if inBlock {
			if jsstr.Trim(line) == "" || indent > blockIndent {
				out = append(out, line)
				continue
			}
			inBlock = false
		}
		commentStart := -1
		for i := 0; i < len(line); i++ {
			ch := line[i]
			switch {
			case inDouble:
				if ch == '\\' {
					i++
				} else if ch == '"' {
					inDouble = false
				}
			case inSingle:
				if ch == '\'' {
					inSingle = false
				}
			case ch == '"':
				inDouble = true
			case ch == '\'':
				inSingle = true
			case ch == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
				commentStart = i
				i = len(line)
			case ch == '[' || ch == '{':
				flowDepth++
			case ch == ']' || ch == '}':
				if flowDepth > 0 {
					flowDepth--
				}
			}
		}
		if inSingle || inDouble || flowDepth > 0 {
			out = append(out, line)
			continue
		}
		code, comment := line, ""
		if commentStart >= 0 {
			code = line[:commentStart]
			comment = line[commentStart:]
		}
		if reBlockScalar.MatchString(code) {
			inBlock = true
			blockIndent = indent
			out = append(out, line)
			continue
		}
		out = append(out, reTrailingComma.ReplaceAllString(code, "$1")+comment)
	}
	return strings.Join(out, "\n")
}

func computeEdgeSemantic(typ, stroke string) string {
	if typ == "arrow_point" && stroke == "normal" {
		return "sequence"
	}
	if typ == "arrow_cross" && stroke == "normal" {
		return "failure"
	}
	if typ == "arrow_open" && stroke == "dotted" {
		return "reference"
	}
	return ""
}

func destructEndLink(raw string) (typ, stroke string, length int) {
	str := jsstr.Trim(raw)
	line := str
	if len(str) > 0 {
		line = str[:len(str)-1]
	}
	typ = "arrow_open"
	if len(str) > 0 {
		switch str[len(str)-1] {
		case 'x':
			typ = "arrow_cross"
		case '>':
			typ = "arrow_point"
		case '-', '.':
			line = str
		}
	}
	stroke = "normal"
	length = len(line) - 1
	dots := strings.Count(line, ".")
	if dots > 0 {
		stroke = "dotted"
		length = dots
	}
	return typ, stroke, length
}

// newModel creates an empty Model.
func newModel(opts modelOptions) *Model {
	return &Model{
		Type:           "agentflow",
		Nodes:          core.NewMap[string, *AgentNode](),
		Connectors:     core.NewMap[string, *AgentNode](),
		Classes:        core.NewMap[string, *AgentClassDef](),
		Tooltips:       make(map[string]string),
		LineOffset:     opts.LineOffset,
		subgraphLookup: make(map[string]*AgentSubgraph),
		globalNodes:    make(map[string]bool),
		members:        make(map[string]bool),
		edgeByID:       make(map[string]*AgentEdge),
		pairCount:      make(map[string]int),
		bareMappings:   make(map[*ElementMapping]bool),
		firstMapping:   make(map[string]*ElementMapping),
		reported:       make(map[string][]Diagnostic),
		opts:           opts,
	}
}

func (db *Model) parseMetadata(id, source string, loc *loc) any {
	multiline := strings.ContainsRune(source, '\n')
	yamlSrc := "{\n" + source + "\n}"
	if multiline {
		yamlSrc = source + "\n"
	}
	parsed, err := util.ParseYaml(yamlSrc)
	if err != nil {
		if multiline {
			stripped := stripLineTrailingCommas(source)
			if stripped != source {
				if retried, err2 := util.ParseYaml(stripped + "\n"); err2 == nil {
					return stripProtoKeys(retried)
				}
			}
		}
		line, col := db.errorAt(loc)
		at := ""
		if loc != nil {
			at = fmt.Sprintf(" (%d:%d)", line, col)
		}
		pe := perr.Of("agentflow", perr.New(fmt.Sprintf(`Metadata of "%s" is not valid YAML. %s%s`, id, err.Error(), at), core.ErrSyntax))
		pe.Line = line
		pe.Column = col
		perr.Throw(pe)
	}
	if parsed == nil {
		return core.NewMap[string, any]()
	}
	return stripProtoKeys(parsed)
}

// errorAt returns the line and column of loc in the original source.
func (db *Model) errorAt(loc *loc) (int, int) {
	if loc == nil {
		return 0, 0
	}
	src := db.opts.Source
	start := 0
	for line := 1; line < loc.FirstLine; line++ {
		// The lexer also counts a lone \r as a line break. Past the last \n,
		// upstream continues from the start of the source.
		if i := strings.IndexByte(src[start:], '\n'); i >= 0 {
			start += i + 1
		} else {
			start = 0
		}
	}
	at := srcpos.Locate(db.opts.Origin, src, start+jsstr.UTF16ToByteOffset(src[start:], loc.FirstColumn))
	return at.Line, at.Column
}

func (db *Model) shapeError(msg string, loc *loc) *core.Error {
	line, col := db.errorAt(loc)
	pe := perr.Of("agentflow", perr.New(msg, core.ErrSemantic))
	pe.Line = line
	pe.Column = col
	return pe
}

func (db *Model) addVertex(id string, textObj *flowText, typ string, style []string, classes []string, dir string, props map[string]string, metadata string, hasMetadata bool, metadataLoc *loc) {
	if jsstr.Trim(id) == "" {
		return
	}
	var doc any
	var fields Metadata
	authoredShape := ""
	if hasMetadata {
		doc = db.parseMetadata(id, metadata, metadataLoc)
		if m, ok := doc.(*core.Map[string, any]); ok {
			fields = m
			if s, ok := m.Get("shape"); ok {
				if ss, ok := s.(string); ok {
					authoredShape = ss
					m.Set("shape", resolveShapeAlias(ss))
				}
			}
		}
	}

	if sg, ok := db.subgraphLookup[id]; ok && types.Truthy(doc) {
		sg.Metadata = mergeMetadata(sg.Metadata, doc)
		return
	}
	if conn, ok := db.Connectors.Get(id); ok && types.Truthy(doc) {
		conn.Metadata = mergeMetadata(conn.Metadata, doc)
		return
	}
	if id == "connectors" {
		return
	}
	if edge, ok := db.edgeByID[id]; ok {
		if fields != nil {
			if v, ok := fields.Get("animate"); ok {
				edge.Animate = v
			}
			if v, ok := fields.Get("animation"); ok {
				edge.Animation = v
			}
			if v, ok := fields.Get("curve"); ok {
				edge.Interpolate = common.CurveName(v)
			}
		}
		if types.Truthy(doc) {
			edge.Metadata = mergeMetadata(edge.Metadata, doc)
		}
		return
	}

	v, ok := db.Nodes.Get(id)
	if !ok {
		v = &AgentNode{ID: id, LabelType: "text"}
		db.Nodes.Set(id, v)
	}
	if textObj != nil {
		v.LabelType = textObj.Type
		v.Text = unquote(jsstr.Trim(textObj.Text))
		v.HasText = true
	} else if !v.HasText {
		v.Text = id
		v.HasText = true
	}
	if typ != "" {
		v.Type = typ
	}
	v.Styles = append(v.Styles, style...)
	v.Classes = append(v.Classes, classes...)
	if dir != "" {
		v.Dir = dir
	}
	if v.Props == nil {
		v.Props = make(map[string]string)
	}
	for k, val := range props {
		v.Props[k] = val
	}

	if !types.Truthy(doc) {
		return
	}
	v.Metadata = mergeMetadata(v.Metadata, doc)
	if fields == nil {
		return
	}
	if sv, _ := fields.Get("shape"); types.Truthy(sv) {
		shape, isStr := sv.(string)
		if !isStr {
			perr.Throw(db.shapeError(fmt.Sprintf("No such shape: %s.", util.YamlJSON(sv)), metadataLoc))
		}
		if authoredShape != strings.ToLower(authoredShape) || strings.ContainsRune(authoredShape, '_') {
			perr.Throw(db.shapeError(fmt.Sprintf("No such shape: %s. Shape names should be lowercase.", authoredShape), metadataLoc))
		}
		if !isValidShape(shape) {
			perr.Throw(db.shapeError(fmt.Sprintf("No such shape: %s.", shape), metadataLoc))
		}
		v.Type = shape
	}
	if lv, _ := fields.Get("label"); types.Truthy(lv) {
		v.Text = util.YamlString(lv)
		v.HasText = true
		v.LabelType = normLabelType(metaString(fields, "labelType"))
	}
}

func (db *Model) addSingleLink(start, end string, info *linkInfo, id string) {
	edge := &AgentEdge{
		Start:       start,
		End:         end,
		LabelType:   "text",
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
		edge.EdgeSemantic = info.EdgeSemantic
	}
	pair := start + "\x00" + end
	existing := db.pairCount[pair]
	if id != "" {
		if _, taken := db.edgeByID[id]; !taken {
			edge.ID = id
			edge.IsUserDefinedID = true
		}
	}
	if edge.ID == "" {
		suffix := "0"
		if existing != 0 {
			suffix = strconv.Itoa(existing + 1)
		}
		edge.ID = "L_" + start + "_" + end + "_" + suffix
	}
	if db.opts.MaxEdges > 0 && len(db.Edges) >= db.opts.MaxEdges {
		perr.Throw(perr.Of("agentflow", perr.New(fmt.Sprintf("Edge limit exceeded. The limit is %d.", db.opts.MaxEdges), core.ErrLimit)))
	}
	db.Edges = append(db.Edges, edge)
	db.pairCount[pair] = existing + 1
	if _, ok := db.edgeByID[edge.ID]; !ok {
		db.edgeByID[edge.ID] = edge
	}
}

func (db *Model) addLink(starts, ends []string, linkData *linkInfo) {
	id := ""
	if linkData != nil && linkData.HasID {
		id = strings.Replace(linkData.ID, "@", "", 1)
	}
	lastStart := starts[len(starts)-1]
	firstEnd := ends[0]
	for _, s := range starts {
		for _, e := range ends {
			useID := ""
			if s == lastStart && e == firstEnd {
				useID = id
			}
			db.addSingleLink(s, e, linkData, useID)
		}
	}
}

func (db *Model) edgeAt(pos string) *AgentEdge {
	idx, err := strconv.Atoi(pos)
	if err != nil || idx < 0 || idx >= len(db.Edges) {
		perr.Throw(perr.Of("agentflow", perr.New(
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

func (db *Model) updateLink(positions, style []string) {
	for _, pos := range positions {
		if pos == "default" {
			db.DefaultEdgeStyle = style
			continue
		}
		edge := db.edgeAt(pos)
		edge.Style = style
		hasFill := false
		for _, s := range style {
			if strings.HasPrefix(s, "fill") {
				hasFill = true
				break
			}
		}
		if len(style) > 0 && !hasFill {
			edge.Style = append(edge.Style, "fill:none")
		}
	}
}

func (db *Model) addClass(ids string, styles []string) {
	joined := strings.Join(styles, ",")
	joined = strings.ReplaceAll(joined, `\,`, "§§§")
	joined = strings.ReplaceAll(joined, ",", ";")
	joined = strings.ReplaceAll(joined, "§§§", ",")
	parts := strings.Split(joined, ";")
	for _, id := range strings.Split(ids, ",") {
		def, ok := db.Classes.Get(id)
		if !ok {
			def = &AgentClassDef{ID: id}
			db.Classes.Set(id, def)
		}
		for _, s := range parts {
			if strings.Contains(s, "color") {
				def.TextStyles = append(def.TextStyles, strings.Replace(s, "fill", "bgFill", 1))
			}
			def.Styles = append(def.Styles, s)
		}
	}
}

func (db *Model) setDirection(dir string) {
	d := jsstr.Trim(dir)
	if strings.Contains(d, "<") {
		d = "RL"
	}
	if strings.Contains(d, "^") {
		d = "BT"
	}
	if strings.Contains(d, ">") {
		d = "LR"
	}
	if strings.Contains(d, "v") {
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
		db.Tooltips[id] = tooltip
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

func (db *Model) setAccTitle(text string) {
	db.AccTitle = reLeadSpaces.ReplaceAllString(text, "")
}

func (db *Model) setAccDescription(text string) {
	db.AccDescr = reAccIndent.ReplaceAllString(text, "\n")
}

func (db *Model) addSubGraph(idText *flowText, list []docItem, titleText *flowText) string {
	id := ""
	if idText != nil {
		id = jsstr.Trim(idText.Text)
	}
	title := ""
	lt := "text"
	if titleText != nil {
		title = titleText.Text
		lt = titleText.Type
	}
	if idText != nil && idText == titleText && reAnySpace.MatchString(title) {
		id = ""
	}
	seen := make(map[string]bool)
	var nodeList []string
	dir := ""
	for _, entry := range list {
		switch entry.Kind {
		case 0:
			if jsstr.Trim(entry.Str) != "" && !seen[entry.Str] {
				seen[entry.Str] = true
				nodeList = append(nodeList, entry.Str)
			}
		case 1:
			for _, item := range entry.Strs {
				if jsstr.Trim(item) != "" && !seen[item] {
					seen[item] = true
					nodeList = append(nodeList, item)
				}
			}
		case 2:
			dir = entry.Value
		}
	}
	if dir == "" && db.opts.InheritDir {
		if db.Direction != "" {
			dir = db.Direction
		} else {
			dir = db.opts.Direction
		}
	}
	if id == "" {
		id = "subGraph" + strconv.Itoa(db.subCount)
	}
	db.subCount++

	var nodes []string
	for _, nodeID := range nodeList {
		if nodeID != id && !db.globalNodes[nodeID] && !db.members[nodeID] {
			nodes = append(nodes, nodeID)
			db.members[nodeID] = true
		}
	}
	if existing, ok := db.subgraphLookup[id]; ok {
		existing.Nodes = append(existing.Nodes, nodes...)
		if t := jsstr.Trim(title); t != "" {
			existing.Title = t
		}
		if dir != "" {
			existing.Dir = dir
		}
		return id
	}
	sg := &AgentSubgraph{
		ID:        id,
		Nodes:     nodes,
		Title:     jsstr.Trim(title),
		Dir:       dir,
		LabelType: normLabelType(lt),
		Type:      "flow",
	}
	db.Subgraphs = append(db.Subgraphs, sg)
	db.subgraphLookup[id] = sg
	return id
}

func (db *Model) addGlobal(list []docItem) {
	release := false
	add := func(item string) {
		id := jsstr.Trim(item)
		if id == "" {
			return
		}
		db.globalNodes[id] = true
		if db.members[id] {
			delete(db.members, id)
			release = true
		}
	}
	for _, entry := range list {
		if entry.Kind == 0 {
			add(entry.Str)
		} else if entry.Kind == 1 {
			for _, item := range entry.Strs {
				add(item)
			}
		}
	}
	if !release {
		return
	}
	for _, sg := range db.Subgraphs {
		kept := sg.Nodes[:0]
		for _, nodeID := range sg.Nodes {
			if !db.globalNodes[nodeID] {
				kept = append(kept, nodeID)
			}
		}
		sg.Nodes = kept
	}
}

func (db *Model) addConnector(textObj, titleObj *flowText) string {
	id := ""
	if textObj != nil {
		id = jsstr.Trim(textObj.Text)
	}
	if id == "" {
		return ""
	}
	title := ""
	if titleObj != nil {
		title = jsstr.Trim(titleObj.Text)
	}
	if conn, ok := db.Connectors.Get(id); ok {
		if title != "" {
			conn.Text = title
			conn.HasText = true
		}
	} else {
		txt := id
		if title != "" {
			txt = title
		}
		created := &AgentNode{
			ID:          id,
			LabelType:   "text",
			IsConnector: true,
			Text:        txt,
			HasText:     true,
		}
		db.Connectors.Set(id, created)
		db.Nodes.Set(id, created)
	}
	return id
}

func (db *Model) destructLink(end, start string, hasStart bool) *linkInfo {
	typ, stroke, length := destructEndLink(end)
	if hasStart {
		ss := "normal"
		if strings.ContainsRune(start, '.') {
			ss = "dotted"
		}
		if ss != stroke {
			return &linkInfo{Type: "INVALID", Stroke: "INVALID"}
		}
	}
	return &linkInfo{
		Type:         typ,
		Stroke:       stroke,
		Length:       length,
		HasLength:    true,
		EdgeSemantic: computeEdgeSemantic(typ, stroke),
	}
}

func (db *Model) vertexKind(v *AgentNode) string {
	if isToolDefinition(v) {
		return "tool"
	}
	shape := resolveShapeAlias(v.Type)
	switch shape {
	case "hexagon", "hex":
		return "action"
	case "lean-right", "lean_right":
		return "input"
	case "lin-doc", "lined-document":
		return "refdoc"
	case "diamond":
		return "decision"
	default:
		return "task"
	}
}

func (db *Model) posFromLoc(loc *loc) ElementPosition {
	if loc == nil {
		return ElementPosition{StartLine: db.LineOffset, EndLine: db.LineOffset}
	}
	return ElementPosition{
		StartLine:   loc.FirstLine + db.LineOffset,
		StartColumn: loc.FirstColumn,
		EndLine:     loc.LastLine + db.LineOffset,
		EndColumn:   loc.LastColumn,
	}
}

func (db *Model) pushMapping(id, typ string, pos ElementPosition) *ElementMapping {
	m := &ElementMapping{ID: id, Type: typ, Position: pos}
	db.Mappings = append(db.Mappings, m)
	if _, ok := db.firstMapping[id]; !ok {
		db.firstMapping[id] = m
	}
	return m
}

func (db *Model) addVertexMapping(id string, hasShape bool, loc *loc) {
	if id == "" {
		return
	}
	m := db.pushMapping(id, "vertex", db.posFromLoc(loc))
	if !hasShape {
		db.bareMappings[m] = true
	}
}

func (db *Model) extendVertexMapping(id string, loc *loc) {
	if id == "" || loc == nil {
		return
	}
	end := db.posFromLoc(loc)
	for i := len(db.Mappings) - 1; i >= 0; i-- {
		m := db.Mappings[i]
		if m.Type != "vertex" || m.ID != id {
			continue
		}
		if db.bareMappings[m] {
			delete(db.bareMappings, m)
			m.Type = "attachment"
		}
		if end.EndLine > m.Position.EndLine || (end.EndLine == m.Position.EndLine && end.EndColumn > m.Position.EndColumn) {
			m.Position.EndLine = end.EndLine
			m.Position.EndColumn = end.EndColumn
		}
		return
	}
	db.pushMapping(id, "attachment", end)
}

func (db *Model) addEdgeMapping(toNodes []string, loc *loc) {
	var ids []string
	for _, n := range toNodes {
		if n != "" {
			ids = append(ids, n)
		}
	}
	id := "edge"
	if len(ids) > 0 {
		id = strings.Join(ids, ">")
	}
	db.pushMapping(id, "edge", db.posFromLoc(loc))
}

func (db *Model) blockMapping(id, typ string, startLoc, endLoc *loc) {
	if id == "" {
		return
	}
	start := db.posFromLoc(startLoc)
	end := start
	if endLoc != nil {
		end = db.posFromLoc(endLoc)
	}
	db.pushMapping(id, typ, ElementPosition{
		StartLine:   start.StartLine,
		StartColumn: start.StartColumn,
		EndLine:     end.EndLine,
		EndColumn:   end.EndColumn,
	})
}

func (db *Model) addSubgraphMapping(idText *flowText, startLoc, endLoc *loc) {
	id := ""
	if idText != nil {
		id = idText.Text
	}
	db.blockMapping(id, "subgraph", startLoc, endLoc)
}

func (db *Model) addConnectorMapping(idText *flowText, startLoc, endLoc *loc) {
	id := ""
	if idText != nil {
		id = jsstr.Trim(idText.Text)
	}
	db.blockMapping(id, "connector", startLoc, endLoc)
}

func (db *Model) emitDiag(id, severity, msg, nodeID, edgeID string) {
	anchor := nodeID
	if anchor == "" {
		anchor = edgeID
	}
	d := Diagnostic{ID: id, Severity: severity, Message: msg, NodeID: nodeID, EdgeID: edgeID}
	if m, ok := db.firstMapping[anchor]; ok {
		pos := m.Position
		d.Position = &pos
	}
	for _, prev := range db.reported[anchor] {
		if prev.ID == id && prev.Severity == severity && prev.Message == msg && prev.NodeID == nodeID && prev.EdgeID == edgeID {
			return
		}
	}
	db.reported[anchor] = append(db.reported[anchor], d)
	db.Diagnostics = append(db.Diagnostics, d)
}

func (db *Model) emitWarning(id, msg, nodeID, edgeID string) {
	db.emitDiag(id, "warning", msg, nodeID, edgeID)
}

func (db *Model) emitError(id, msg, nodeID, edgeID string) {
	db.emitDiag(id, "error", msg, nodeID, edgeID)
}
