package flowchart

import (
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

var (
	isIDTok = makeTokSet(tNum, tNodeString, tDown, tMinus, tDefault, tComma, tColon, tAmp, tBrkt, tMult, tUnicodeText)
	isAlnum = makeTokSet(tNum, tUnicodeText, tNodeString, tDir, tDown, tMinus, tComma, tColon, tAmp, tBrkt, tMult)
	isNoTag = makeTokSet(tNum, tNodeString, tSpace, tMinus, tAmp, tUnicodeText, tColon, tMult, tBrkt,
		tStyle, tLinkStyle, tClassDef, tClass, tClick, tGraph, tDir, tSubgraph, tSubEnd, tDown, tUp, tStartLink)
	isStylePart = makeTokSet(tNum, tNodeString, tColon, tSpace, tBrkt, tStyle)
)

func makeTokSet(toks ...int) [tEOF + 1]uint8 {
	var set [tEOF + 1]uint8
	for _, t := range toks {
		set[t] = 1
	}
	return set
}

type sgFrame struct {
	id      *flowText
	title   *flowText
	list    []docItem
	collect bool
}

const (
	textTokensMsg = "'UNICODE_TEXT', 'TEXT', 'TAGSTART'"
	stmtStartMsg  = "'SEMI', 'NEWLINE', 'SPACE', 'EOF', 'subgraph', 'acc_title', 'acc_descr', 'acc_descr_multiline_value', 'STYLE', 'LINKSTYLE', 'CLASSDEF', 'CLASS', 'CLICK', 'NODE_STRING'"
)

var (
	directionsList = [5]string{"TB", "BT", "RL", "LR", "TD"}
	reBraceTrail   = jsstr.Regexp(`}\s*\n`)
)

// parseFlowchart parses preprocessed flowchart/swimlane source into db.
func parseFlowchart(source string, db *Model, origin *srcpos.Origin) {
	src := source
	if strings.ContainsRune(source, '}') {
		src = reBraceTrail.ReplaceAllString(source, "}\n")
	}
	toks := tokenize(src)
	types, texts, starts := toks.types, toks.texts, toks.starts
	i := 0
	pendingData := ""
	hasPendingData := false

	fail := func(expected string) {
		t := types[i]
		at := starts[i]
		var edits []srcpos.Edit
		if src != source {
			matches := reBraceTrail.FindAllStringIndex(source, -1)
			edits = make([]srcpos.Edit, len(matches))
			for k, m := range matches {
				edits[k] = srcpos.Edit{From: m[0], To: m[1], Length: 2}
			}
			at = srcpos.InputOffset([][]srcpos.Edit{edits}, at)
		}
		if t == tError {
			perr.Throw(perr.SyntaxError(origin, "flowchart", source, at, "", true))
		}
		e := perr.Unexpected(origin, "flowchart", source, at, expected, tokenNames[t])
		// A missing closer can make the lexer consume several more lines.
		// Remember the opener while token boundaries are still available.
		if t == tEnd || t == tEOF {
			j := i - 1
			for j >= 0 && (types[j] == tText || types[j] == tTagStart || types[j] == tTagEnd || types[j] == tUnicodeText || types[j] == tStr || types[j] == tMdStr) {
				j--
			}
			if j >= 0 {
				switch types[j] {
				case tSQS, tPS, tDiamondStart, tStadiumStart, tCylinderStart, tSubroutineStart, tDoubleCircleStart:
					loc := srcpos.Locate(origin, source, srcpos.StepInput(edits, starts[j]))
					e.LabelLine, e.LabelColumn = loc.Line, loc.Column
				}
			}
		}
		perr.Throw(e)
	}

	expect := func(typ int, also string) string {
		if types[i] != typ {
			exp := "'" + tokenNames[typ] + "'"
			if also != "" {
				exp += ", " + also
			}
			fail(exp)
		}
		s := texts[i]
		i++
		return s
	}

	separator := func() {
		t := types[i]
		if t != tNewline && t != tSemi && t != tEOF {
			fail("'SEMI', 'NEWLINE', 'EOF'")
		}
		i++
	}

	idString := func() string {
		if isIDTok[types[i]] == 0 {
			fail("'NODE_STRING'")
		}
		var b strings.Builder
		b.WriteString(texts[i])
		i++
		for isIDTok[types[i]] == 1 {
			b.WriteString(texts[i])
			i++
		}
		return b.String()
	}

	alphaNum := func() string {
		if isAlnum[types[i]] == 0 {
			fail("'NODE_STRING'")
		}
		var b strings.Builder
		b.WriteString(texts[i])
		i++
		for isAlnum[types[i]] == 1 {
			b.WriteString(texts[i])
			i++
		}
		return b.String()
	}

	parseText := func() flowText {
		t := types[i]
		var lt LabelType
		switch t {
		case tStr:
			lt = LabelString
		case tMdStr:
			lt = LabelMarkdown
		case tText, tTagStart, tTagEnd, tUnicodeText:
			lt = LabelText
		default:
			fail(textTokensMsg + ", 'TAGEND', 'STR', 'MD_STR'")
		}
		var b strings.Builder
		b.WriteString(texts[i])
		i++
		for {
			nt := types[i]
			if nt != tText && nt != tTagStart && nt != tTagEnd && nt != tUnicodeText {
				break
			}
			b.WriteString(texts[i])
			i++
		}
		return flowText{Text: b.String(), Type: lt}
	}

	closed := func(typ int) { expect(typ, textTokensMsg) }

	parseEdgeText := func() flowText {
		t := types[i]
		var lt LabelType
		switch t {
		case tStr:
			lt = LabelString
		case tMdStr:
			lt = LabelMarkdown
		case tEdgeText, tUnicodeText:
			lt = LabelText
		default:
			fail("'EDGE_TEXT', 'STR', 'MD_STR'")
		}
		var b strings.Builder
		b.WriteString(texts[i])
		i++
		for types[i] == tEdgeText || types[i] == tUnicodeText {
			b.WriteString(texts[i])
			i++
		}
		return flowText{Text: b.String(), Type: lt}
	}

	textNoTags := func() flowText {
		t := types[i]
		var lt LabelType
		if t == tStr {
			lt = LabelText
		} else if t == tMdStr {
			lt = LabelMarkdown
		} else if isNoTag[t] == 1 {
			lt = LabelText
		} else {
			fail("'NODE_STRING', 'STR', 'MD_STR'")
		}
		var b strings.Builder
		b.WriteString(texts[i])
		i++
		for isNoTag[types[i]] == 1 {
			b.WriteString(texts[i])
			i++
		}
		return flowText{Text: b.String(), Type: lt}
	}

	shapeData := func() string {
		var b strings.Builder
		b.WriteString(texts[i])
		i++
		for types[i] == tShapeData {
			b.WriteString(texts[i])
			i++
		}
		return b.String()
	}

	vertex := func() string {
		id := idString()
		switch types[i] {
		case tSQS:
			i++
			label := parseText()
			closed(tSQE)
			db.addVertex(id, &label, "square", nil, nil, "", nil, "", false)
		case tDoubleCircleStart:
			i++
			label := parseText()
			closed(tDoubleCircleEnd)
			db.addVertex(id, &label, "doublecircle", nil, nil, "", nil, "", false)
		case tPS:
			i++
			if types[i] == tPS {
				i++
				label := parseText()
				closed(tPE)
				expect(tPE, "")
				db.addVertex(id, &label, "circle", nil, nil, "", nil, "", false)
			} else {
				label := parseText()
				closed(tPE)
				db.addVertex(id, &label, "round", nil, nil, "", nil, "", false)
			}
		case tEllipseStart:
			i++
			label := parseText()
			closed(tEllipseEnd)
			db.addVertex(id, &label, "ellipse", nil, nil, "", nil, "", false)
		case tStadiumStart:
			i++
			label := parseText()
			closed(tStadiumEnd)
			db.addVertex(id, &label, "stadium", nil, nil, "", nil, "", false)
		case tSubroutineStart:
			i++
			label := parseText()
			closed(tSubroutineEnd)
			db.addVertex(id, &label, "subroutine", nil, nil, "", nil, "", false)
		case tVertexWithPropsStart:
			i++
			field := expect(tNodeString, "")
			expect(tColon, "")
			val := expect(tNodeString, "")
			expect(tPipe, "")
			label := parseText()
			closed(tSQE)
			db.addVertex(id, &label, "rect", nil, nil, "", map[string]string{field: val}, "", false)
		case tCylinderStart:
			i++
			label := parseText()
			closed(tCylinderEnd)
			db.addVertex(id, &label, "cylinder", nil, nil, "", nil, "", false)
		case tDiamondStart:
			i++
			if types[i] == tDiamondStart {
				i++
				label := parseText()
				closed(tDiamondStop)
				expect(tDiamondStop, "")
				db.addVertex(id, &label, "hexagon", nil, nil, "", nil, "", false)
			} else {
				label := parseText()
				closed(tDiamondStop)
				db.addVertex(id, &label, "diamond", nil, nil, "", nil, "", false)
			}
		case tTagEnd:
			i++
			label := parseText()
			closed(tSQE)
			db.addVertex(id, &label, "odd", nil, nil, "", nil, "", false)
		case tTrapStart:
			i++
			label := parseText()
			if types[i] == tInvTrapEnd {
				i++
				db.addVertex(id, &label, "lean_right", nil, nil, "", nil, "", false)
			} else {
				closed(tTrapEnd)
				db.addVertex(id, &label, "trapezoid", nil, nil, "", nil, "", false)
			}
		case tInvTrapStart:
			i++
			label := parseText()
			if types[i] == tTrapEnd {
				i++
				db.addVertex(id, &label, "lean_left", nil, nil, "", nil, "", false)
			} else {
				closed(tInvTrapEnd)
				db.addVertex(id, &label, "inv_trapezoid", nil, nil, "", nil, "", false)
			}
		default:
			db.addVertex(id, nil, "", nil, nil, "", nil, "", false)
		}
		return id
	}

	styledVertex := func() string {
		id := vertex()
		if types[i] == tStyleSeparator {
			i++
			db.setClass(id, idString())
		}
		return id
	}

	parseNode := func() []string {
		ids := []string{styledVertex()}
		pendingData = ""
		hasPendingData = false
		for {
			data := ""
			hasData := false
			if types[i] == tShapeData {
				data = shapeData()
				hasData = true
			}
			if types[i] != tSpace {
				pendingData = data
				hasPendingData = hasData
				return ids
			}
			for {
				i++
				if types[i] != tSpace {
					break
				}
			}
			if types[i] != tAmp {
				if hasData {
					fail("'AMP'")
				}
				return ids
			}
			i++
			if types[i] != tSpace {
				fail("'SPACE'")
			}
			for {
				i++
				if types[i] != tSpace {
					break
				}
			}
			next := styledVertex()
			if hasData {
				db.addVertex(ids[len(ids)-1], nil, "", nil, nil, "", nil, data, true)
			}
			ids = append(ids, next)
		}
	}

	parseLink := func() flowLinkInfo {
		id := ""
		if types[i] == tLinkID {
			id = texts[i]
			i++
		}
		if types[i] == tLink {
			info := db.destructLink(texts[i], "")
			i++
			if id != "" {
				info.ID = id
			}
			if types[i] == tPipe {
				i++
				lbl := parseText()
				info.Text = &lbl
				closed(tPipe)
				if types[i] == tSpace {
					i++
				}
			}
			return info
		}
		if types[i] == tStartLink {
			start := texts[i]
			i++
			lbl := parseEdgeText()
			end := expect(tLink, "'EDGE_TEXT'")
			info := db.destructLink(end, start)
			info.Text = &lbl
			if id != "" {
				info.ID = id
			}
			return info
		}
		fail("'LINK', 'START_LINK'")
		return flowLinkInfo{}
	}

	vertexStatement := func(collect bool) []string {
		stmt := parseNode()
		if hasPendingData {
			db.addVertex(stmt[len(stmt)-1], nil, "", nil, nil, "", nil, pendingData, true)
		}
		nodes := stmt
		for {
			t := types[i]
			if t != tLink && t != tStartLink && t != tLinkID {
				return nodes
			}
			info := parseLink()
			next := parseNode()
			if hasPendingData {
				db.addVertex(next[len(next)-1], nil, "", nil, nil, "", nil, pendingData, true)
			}
			db.addLink(stmt, next, &info)
			if collect {
				merged := make([]string, 0, len(next)+len(nodes))
				merged = append(merged, next...)
				merged = append(merged, nodes...)
				nodes = merged
			}
			stmt = next
		}
	}

	parseStyle := func() string {
		if isStylePart[types[i]] == 0 {
			fail("'NODE_STRING', 'NUM', 'COLON', 'BRKT'")
		}
		var b strings.Builder
		b.WriteString(texts[i])
		i++
		for isStylePart[types[i]] == 1 {
			b.WriteString(texts[i])
			i++
		}
		return b.String()
	}

	stylesOpt := func() []string {
		out := []string{parseStyle()}
		for types[i] == tComma {
			i++
			out = append(out, parseStyle())
		}
		return out
	}

	linkStyleStatement := func() {
		i++
		expect(tSpace, "")
		var positions []string
		if types[i] == tDefault {
			positions = []string{texts[i]}
			i++
		} else {
			positions = []string{expect(tNum, "'DEFAULT'")}
			for types[i] == tComma {
				i++
				positions = append(positions, expect(tNum, ""))
			}
		}
		expect(tSpace, "")
		if types[i] != tInterpolate {
			db.updateLink(positions, stylesOpt())
			return
		}
		i++
		expect(tSpace, "")
		interpolate := alphaNum()
		if types[i] == tSpace {
			i++
			styles := stylesOpt()
			db.updateLinkInterpolate(positions, interpolate)
			db.updateLink(positions, styles)
		} else {
			db.updateLinkInterpolate(positions, interpolate)
		}
	}

	linkTail := func(id, rawURL string) {
		if types[i] != tSpace {
			db.setLink(id, rawURL, "")
			return
		}
		i++
		if types[i] == tLinkTarget {
			db.setLink(id, rawURL, texts[i])
			i++
			return
		}
		tooltip := expect(tStr, "'LINK_TARGET'")
		if types[i] == tSpace {
			i++
			db.setLink(id, rawURL, expect(tLinkTarget, ""))
		} else {
			db.setLink(id, rawURL, "")
		}
		db.setTooltip(id, tooltip)
	}

	clickStatement := func() {
		id := texts[i]
		i++
		switch types[i] {
		case tCallbackName:
			i++
			if types[i] == tCallbackArgs {
				i++
			}
			tooltip := ""
			hasTooltip := false
			if types[i] == tSpace {
				i++
				tooltip = expect(tStr, "")
				hasTooltip = true
			}
			db.setClickEvent(id)
			if hasTooltip {
				db.setTooltip(id, tooltip)
			}
		case tHref:
			i++
			linkTail(id, expect(tStr, ""))
		case tStr:
			u := texts[i]
			i++
			linkTail(id, u)
		default:
			alphaNum()
			if types[i] == tSpace {
				i++
				tooltip := expect(tStr, "")
				db.setClickEvent(id)
				db.setTooltip(id, tooltip)
			} else {
				db.setClickEvent(id)
			}
		}
	}

	subgraphHeader := func() sgFrame {
		i++
		t := types[i]
		if t == tNewline || t == tSemi || t == tEOF {
			i++
			return sgFrame{}
		}
		expect(tSpace, "'SEMI', 'NEWLINE', 'EOF'")
		id := textNoTags()
		title := &id
		if types[i] == tSQS {
			i++
			lbl := parseText()
			title = &lbl
			closed(tSQE)
		}
		t = types[i]
		if t != tNewline && t != tSemi && t != tEOF {
			fail("'SEMI', 'NEWLINE', 'EOF', 'SQS'")
		}
		i++
		return sgFrame{id: &id, title: title}
	}

	statement := func(collect bool) docItem {
		t := types[i]
		switch t {
		case tStyle:
			i++
			expect(tSpace, "")
			id := idString()
			expect(tSpace, "")
			db.addVertex(id, nil, "", stylesOpt(), nil, "", nil, "", false)
			separator()
			return []string(nil)
		case tLinkStyle:
			linkStyleStatement()
			separator()
			return []string(nil)
		case tClassDef:
			i++
			expect(tSpace, "")
			id := idString()
			expect(tSpace, "")
			db.addClass(id, stylesOpt())
			separator()
			return []string(nil)
		case tClass:
			i++
			expect(tSpace, "")
			ids := idString()
			expect(tSpace, "")
			db.setClass(ids, idString())
			separator()
			return []string(nil)
		case tClick:
			clickStatement()
			separator()
			return []string(nil)
		case tDirectionTB, tDirectionBT, tDirectionRL, tDirectionLR, tDirectionTD:
			i++
			return dirStmt{value: directionsList[t-tDirectionTB]}
		case tAccTitle:
			i++
			val := jsstr.Trim(expect(tAccTitleValue, ""))
			db.setAccTitle(val)
			return val
		case tAccDescr:
			i++
			val := jsstr.Trim(expect(tAccDescrValue, ""))
			db.setAccDescription(val)
			return val
		case tAccDescrMultilineValue:
			val := jsstr.Trim(texts[i])
			i++
			db.setAccDescription(val)
			return val
		default:
			if isIDTok[t] == 0 {
				fail(stmtStartMsg)
			}
			nodes := vertexStatement(collect)
			separator()
			return nodes
		}
	}

	document := func() {
		var open []sgFrame
		var list []docItem
		collect := false
		for {
			t := types[i]
			if t == tEnd {
				break
			}
			if t == tSubEnd {
				if len(open) == 0 {
					break
				}
				frame := open[len(open)-1]
				open = open[:len(open)-1]
				i++
				id := db.addSubGraph(frame.id, list, frame.title)
				list = frame.list
				collect = frame.collect
				if collect {
					list = append(list, id)
				}
			} else if t == tSemi || t == tNewline || t == tSpace || t == tEOF {
				if collect {
					list = append(list, texts[i])
				}
				i++
			} else if t == tSubgraph {
				frame := subgraphHeader()
				frame.list = list
				frame.collect = collect
				open = append(open, frame)
				list = nil
				collect = true
			} else {
				item := statement(collect)
				if collect {
					if arr, ok := item.([]string); !ok || len(arr) > 0 {
						list = append(list, item)
					}
				}
			}
		}
		if len(open) > 0 {
			fail("'end'")
		}
	}

	for types[i] == tSpace || types[i] == tNewline {
		i++
	}
	expect(tGraph, "'SPACE', 'NEWLINE'")
	if types[i] == tNoDir {
		i++
		db.setDirection("TB")
	} else {
		dir := expect(tDir, "'NODIR'")
		t := types[i]
		if t == tSpace {
			for {
				i++
				if types[i] != tSpace {
					break
				}
			}
			t = types[i]
			if t != tNewline {
				fail("'NEWLINE', 'SPACE'")
			}
		} else if t != tSemi && t != tNewline {
			fail("'SEMI', 'NEWLINE', 'SPACE'")
		}
		i++
		db.setDirection(dir)
	}
	document()
	if types[i] != tEnd {
		fail(stmtStartMsg)
	}
}
