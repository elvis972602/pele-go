package agentflow

import (
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

var (
	isIDTok        [tokEOF + 1]bool
	isAlphanumTok  [tokEOF + 1]bool
	isNoTagsTok    [tokEOF + 1]bool
	isStylePartTok [tokEOF + 1]bool
	isSepTok       [tokEOF + 1]bool
	isTrailingTok  [tokEOF + 1]bool
)

func init() {
	for _, t := range []int{tokNUM, tokNodeString, tokDOWN, tokMINUS, tokDEFAULT, tokCOMMA, tokCOLON, tokAMP, tokBRKT, tokMULT, tokUnicodeText} {
		isIDTok[t] = true
	}
	for _, t := range []int{tokNUM, tokUnicodeText, tokNodeString, tokDIR, tokDOWN, tokMINUS, tokCOMMA, tokCOLON, tokAMP, tokBRKT, tokMULT} {
		isAlphanumTok[t] = true
	}
	for _, t := range []int{tokNUM, tokNodeString, tokSPACE, tokMINUS, tokAMP, tokUnicodeText, tokCOLON, tokMULT, tokBRKT, tokSTYLE, tokLINKSTYLE, tokCLASSDEF, tokCLASS, tokCLICK, tokGRAPH, tokDIR, tokFlow, tokConnector, tokGlobal, tokEnd, tokDOWN, tokUP, tokStartLink} {
		isNoTagsTok[t] = true
	}
	for _, t := range []int{tokNUM, tokNodeString, tokCOLON, tokSPACE, tokBRKT, tokSTYLE} {
		isStylePartTok[t] = true
	}
	for _, t := range []int{tokNEWLINE, tokSEMI, tokEOF, tokCOMMENT} {
		isSepTok[t] = true
	}
	for _, t := range []int{tokCOMMENT, tokNEWLINE, tokSPACE, tokEOF} {
		isTrailingTok[t] = true
	}
}

const (
	textTokens     = "'UNICODE_TEXT', 'TEXT', 'TAGSTART'"
	separators     = "'COMMENT', 'SEMI', 'NEWLINE', 'EOF'"
	statementStart = "'COMMENT', 'SEMI', 'NEWLINE', 'SPACE', 'EOF', 'flow', 'global', 'connector', 'acc_title', 'acc_descr', 'acc_descr_multiline_value', 'STYLE', 'LINKSTYLE', 'CLASSDEF', 'CLASS', 'CLICK', 'NODE_STRING'"
)

var (
	afDirections = [5]string{"TB", "BT", "RL", "LR", "TD"}
	reBraceTrail = jsstr.Regexp(`}[^\S\n]*\n`)
)

type parseFrame struct {
	global   bool
	at       int
	id       *flowText
	title    *flowText
	data     string
	hasData  bool
	dataFrom int
	dataTo   int
	list     []docItem
	collect  bool
}

// parseAgentflow parses an agentflow-beta diagram source string into db.
func parseAgentflow(source string, db *Model, origin *srcpos.Origin) {
	src := source
	if strings.ContainsRune(source, '}') {
		src = reBraceTrail.ReplaceAllString(source, "}\n")
	}
	toks := tokenize(src)
	i := 0
	pendingData := ""
	hasPendingData := false
	dataFrom, dataTo := 0, 0

	fail := func(expected string) {
		t := toks.types[i]
		from := toks.starts[i]
		if t == tokEOF || t == tokEND {
			k := i
			for k > 0 && isTrailingTok[toks.types[k-1]] {
				k--
			}
			from = len(jsstr.TrimEnd(src[:toks.starts[k]]))
		}
		if src != source {
			var edits []srcpos.Edit
			for _, m := range reBraceTrail.FindAllStringIndex(source, -1) {
				edits = append(edits, srcpos.Edit{From: m[0], To: m[1], Length: 2})
			}
			from = srcpos.InputOffset([][]srcpos.Edit{edits}, from)
		}
		if t == tokERROR {
			perr.Throw(perr.SyntaxError(origin, "agentflow", source, from, "", true))
		}
		perr.Throw(perr.SyntaxError(origin, "agentflow", source, from, "Expecting "+expected+", got '"+tokenNames[t]+"'", false))
	}
	span := func(a, b int) loc {
		return loc{
			FirstLine:   toks.locs[4*a],
			FirstColumn: toks.locs[4*a+1],
			LastLine:    toks.locs[4*b+2],
			LastColumn:  toks.locs[4*b+3],
		}
	}
	expect := func(typ int, also string) string {
		if toks.types[i] != typ {
			msg := "'" + tokenNames[typ] + "'"
			if also != "" {
				msg += ", " + also
			}
			fail(msg)
		}
		s := toks.texts[i]
		i++
		return s
	}
	separator := func() {
		if !isSepTok[toks.types[i]] {
			fail(separators)
		}
		i++
	}
	idString := func() string {
		if !isIDTok[toks.types[i]] {
			fail("'NODE_STRING'")
		}
		var b strings.Builder
		b.WriteString(toks.texts[i])
		i++
		for isIDTok[toks.types[i]] {
			b.WriteString(toks.texts[i])
			i++
		}
		return b.String()
	}
	alphaNum := func() string {
		if !isAlphanumTok[toks.types[i]] {
			fail("'NODE_STRING'")
		}
		var b strings.Builder
		b.WriteString(toks.texts[i])
		i++
		for isAlphanumTok[toks.types[i]] {
			b.WriteString(toks.texts[i])
			i++
		}
		return b.String()
	}
	readText := func() *flowText {
		t := toks.types[i]
		lt := ""
		switch t {
		case tokSTR:
			lt = "string"
		case tokMDStr:
			lt = "markdown"
		case tokTEXT, tokTAGSTART, tokTAGEND, tokUnicodeText:
			lt = "text"
		default:
			fail(textTokens + ", 'TAGEND', 'STR', 'MD_STR'")
		}
		var b strings.Builder
		b.WriteString(toks.texts[i])
		i++
		for {
			nt := toks.types[i]
			if nt != tokTEXT && nt != tokTAGSTART && nt != tokTAGEND && nt != tokUnicodeText {
				break
			}
			b.WriteString(toks.texts[i])
			i++
		}
		return &flowText{Text: b.String(), Type: lt}
	}
	closed := func(typ int) {
		expect(typ, textTokens)
	}
	readEdgeText := func() *flowText {
		t := toks.types[i]
		lt := ""
		switch t {
		case tokSTR:
			lt = "string"
		case tokMDStr:
			lt = "markdown"
		case tokEdgeText, tokUnicodeText:
			lt = "text"
		default:
			fail("'EDGE_TEXT', 'STR', 'MD_STR'")
		}
		var b strings.Builder
		b.WriteString(toks.texts[i])
		i++
		for toks.types[i] == tokEdgeText || toks.types[i] == tokUnicodeText {
			b.WriteString(toks.texts[i])
			i++
		}
		return &flowText{Text: b.String(), Type: lt}
	}
	readTextNoTags := func() *flowText {
		t := toks.types[i]
		lt := ""
		switch {
		case t == tokSTR:
			lt = "text"
		case t == tokMDStr:
			lt = "markdown"
		case isNoTagsTok[t]:
			lt = "text"
		default:
			fail("'NODE_STRING', 'STR', 'MD_STR'")
		}
		var b strings.Builder
		b.WriteString(toks.texts[i])
		i++
		for isNoTagsTok[toks.types[i]] {
			b.WriteString(toks.texts[i])
			i++
		}
		return &flowText{Text: b.String(), Type: lt}
	}
	readShapeData := func() string {
		dataFrom = i
		var b strings.Builder
		b.WriteString(toks.texts[i])
		i++
		for toks.types[i] == tokShapeData {
			b.WriteString(toks.texts[i])
			i++
		}
		dataTo = i - 1
		return b.String()
	}
	attach := func(id, data string, from, to int) {
		loc := span(from, to)
		db.addVertex(id, nil, "", nil, nil, "", nil, data, true, &loc)
		db.extendVertexMapping(id, &loc)
	}
	attachData := func(id string, f *parseFrame) {
		if !f.hasData {
			return
		}
		loc := span(f.dataFrom, f.dataTo)
		db.addVertex(id, nil, "", nil, nil, "", nil, f.data, true, &loc)
	}
	vertex := func() string {
		from := i
		id := idString()
		var label *flowText
		typ := ""
		var props map[string]string
		switch toks.types[i] {
		case tokSQS:
			i++
			label = readText()
			closed(tokSQE)
			typ = "square"
		case tokDOUBLECIRCLESTART:
			i++
			label = readText()
			closed(tokDOUBLECIRCLEEND)
			typ = "doublecircle"
		case tokPS:
			i++
			if toks.types[i] == tokPS {
				i++
				label = readText()
				closed(tokPE)
				expect(tokPE, "")
				typ = "circle"
			} else {
				label = readText()
				closed(tokPE)
				typ = "round"
			}
		case tokEllipseStart:
			i++
			label = readText()
			closed(tokEllipseEnd)
			typ = "ellipse"
		case tokSTADIUMSTART:
			i++
			label = readText()
			closed(tokSTADIUMEND)
			typ = "stadium"
		case tokSUBROUTINESTART:
			i++
			label = readText()
			closed(tokSUBROUTINEEND)
			typ = "subroutine"
		case tokVertexWithPropsStart:
			i++
			field := expect(tokNodeString, "")
			expect(tokCOLON, "")
			value := expect(tokNodeString, "")
			expect(tokPIPE, "")
			label = readText()
			closed(tokSQE)
			typ = "rect"
			props = map[string]string{field: value}
		case tokCYLINDERSTART:
			i++
			label = readText()
			closed(tokCYLINDEREND)
			typ = "cylinder"
		case tokDiamondStart:
			i++
			if toks.types[i] == tokDiamondStart {
				i++
				label = readText()
				closed(tokDiamondStop)
				expect(tokDiamondStop, "")
				typ = "hexagon"
			} else {
				label = readText()
				closed(tokDiamondStop)
				typ = "diamond"
			}
		case tokTAGEND:
			i++
			label = readText()
			closed(tokSQE)
			typ = "odd"
		case tokTRAPSTART:
			i++
			label = readText()
			if toks.types[i] == tokINVTRAPEND {
				i++
				typ = "lean_right"
			} else {
				closed(tokTRAPEND)
				typ = "trapezoid"
			}
		case tokINVTRAPSTART:
			i++
			label = readText()
			if toks.types[i] == tokTRAPEND {
				i++
				typ = "lean_left"
			} else {
				closed(tokINVTRAPEND)
				typ = "inv_trapezoid"
			}
		}
		db.addVertex(id, label, typ, nil, nil, "", props, "", false, nil)
		loc := span(from, i-1)
		db.addVertexMapping(id, typ != "", &loc)
		return id
	}
	styledVertex := func() string {
		id := vertex()
		if toks.types[i] == tokStyleSeparator {
			i++
			db.setClass(id, idString())
		}
		return id
	}
	node := func() []string {
		ids := []string{styledVertex()}
		hasPendingData = false
		pendingData = ""
		for {
			hasData := toks.types[i] == tokShapeData
			data := ""
			if hasData {
				data = readShapeData()
			}
			from, to := dataFrom, dataTo
			if toks.types[i] != tokSPACE {
				pendingData = data
				hasPendingData = hasData
				return ids
			}
			for toks.types[i] == tokSPACE {
				i++
			}
			if toks.types[i] != tokAMP {
				if hasData {
					fail("'AMP'")
				}
				return ids
			}
			i++
			if toks.types[i] != tokSPACE {
				fail("'SPACE'")
			}
			for toks.types[i] == tokSPACE {
				i++
			}
			next := styledVertex()
			if hasData {
				attach(ids[len(ids)-1], data, from, to)
			}
			ids = append(ids, next)
		}
	}
	readLink := func() *linkInfo {
		id := ""
		hasID := false
		if toks.types[i] == tokLinkID {
			id = toks.texts[i]
			hasID = true
			i++
		}
		if toks.types[i] == tokLINK {
			info := db.destructLink(toks.texts[i], "", false)
			i++
			if hasID {
				info.ID = id
				info.HasID = true
			}
			if toks.types[i] == tokPIPE {
				i++
				info.Text = readText()
				closed(tokPIPE)
				if toks.types[i] == tokSPACE {
					i++
				}
			}
			return info
		}
		if toks.types[i] == tokStartLink {
			start := toks.texts[i]
			i++
			label := readEdgeText()
			end := expect(tokLINK, "'EDGE_TEXT'")
			info := db.destructLink(end, start, true)
			info.Text = label
			if hasID {
				info.ID = id
				info.HasID = true
			}
			return info
		}
		fail("'LINK', 'START_LINK'")
		return nil
	}
	vertexStatement := func() []string {
		from := i
		stmt := node()
		if hasPendingData {
			attach(stmt[len(stmt)-1], pendingData, dataFrom, dataTo)
		}
		nodes := stmt
		for {
			t := toks.types[i]
			if t != tokLINK && t != tokStartLink && t != tokLinkID {
				return nodes
			}
			info := readLink()
			next := node()
			if hasPendingData {
				attach(next[len(next)-1], pendingData, dataFrom, dataTo)
			}
			db.addLink(stmt, next, info)
			loc := span(from, i-1)
			db.addEdgeMapping(next, &loc)
			combined := make([]string, len(next)+len(nodes))
			copy(combined, next)
			copy(combined[len(next):], nodes)
			nodes = combined
			stmt = next
		}
	}
	readStyle := func() string {
		if !isStylePartTok[toks.types[i]] {
			fail("'NODE_STRING', 'NUM', 'COLON', 'BRKT'")
		}
		var b strings.Builder
		b.WriteString(toks.texts[i])
		i++
		for isStylePartTok[toks.types[i]] {
			b.WriteString(toks.texts[i])
			i++
		}
		return b.String()
	}
	stylesOpt := func() []string {
		out := []string{readStyle()}
		for toks.types[i] == tokCOMMA {
			i++
			out = append(out, readStyle())
		}
		return out
	}
	linkStyleStatement := func() {
		i++
		expect(tokSPACE, "")
		var positions []string
		if toks.types[i] == tokDEFAULT {
			positions = []string{toks.texts[i]}
			i++
		} else {
			positions = []string{expect(tokNUM, "'DEFAULT'")}
			for toks.types[i] == tokCOMMA {
				i++
				positions = append(positions, expect(tokNUM, ""))
			}
		}
		expect(tokSPACE, "")
		if toks.types[i] != tokINTERPOLATE {
			db.updateLink(positions, stylesOpt())
			return
		}
		i++
		expect(tokSPACE, "")
		interpolate := alphaNum()
		if toks.types[i] == tokSPACE {
			i++
			styles := stylesOpt()
			db.updateLinkInterpolate(positions, interpolate)
			db.updateLink(positions, styles)
		} else {
			db.updateLinkInterpolate(positions, interpolate)
		}
	}
	linkTail := func(id, url string) {
		if toks.types[i] != tokSPACE {
			db.setLink(id, url, "")
			return
		}
		i++
		if toks.types[i] == tokLinkTarget {
			db.setLink(id, url, toks.texts[i])
			i++
			return
		}
		tooltip := expect(tokSTR, "'LINK_TARGET'")
		if toks.types[i] == tokSPACE {
			i++
			db.setLink(id, url, expect(tokLinkTarget, ""))
		} else {
			db.setLink(id, url, "")
		}
		db.setTooltip(id, tooltip)
	}
	clickStatement := func() {
		id := toks.texts[i]
		i++
		switch toks.types[i] {
		case tokCallbackname:
			i++
			if toks.types[i] == tokCallbackargs {
				i++
			}
			if toks.types[i] == tokSPACE {
				i++
				db.setTooltip(id, expect(tokSTR, ""))
			}
			db.setClickEvent(id)
		case tokHREF:
			i++
			linkTail(id, expect(tokSTR, ""))
		case tokSTR:
			url := toks.texts[i]
			i++
			linkTail(id, url)
		default:
			_ = alphaNum()
			if toks.types[i] == tokSPACE {
				i++
				tooltip := expect(tokSTR, "")
				db.setClickEvent(id)
				db.setTooltip(id, tooltip)
			} else {
				db.setClickEvent(id)
			}
		}
	}
	header := func(at int) parseFrame {
		expect(tokSPACE, separators)
		id := readTextNoTags()
		title := &flowText{Text: "", Type: "text"}
		if toks.types[i] == tokSQS {
			i++
			title = readText()
			closed(tokSQE)
		}
		hasData := toks.types[i] == tokShapeData
		data := ""
		if hasData {
			data = readShapeData()
		}
		if !isSepTok[toks.types[i]] {
			fail(separators + ", 'SHAPE_DATA'")
		}
		return parseFrame{at: at, id: id, title: title, data: data, hasData: hasData, dataFrom: dataFrom, dataTo: dataTo}
	}
	statement := func() (docItem, bool) {
		t := toks.types[i]
		switch t {
		case tokSTYLE:
			i++
			expect(tokSPACE, "")
			id := idString()
			expect(tokSPACE, "")
			db.addVertex(id, nil, "", stylesOpt(), nil, "", nil, "", false, nil)
			separator()
			return docItem{}, false
		case tokLINKSTYLE:
			linkStyleStatement()
			separator()
			return docItem{}, false
		case tokCLASSDEF:
			i++
			expect(tokSPACE, "")
			id := idString()
			expect(tokSPACE, "")
			db.addClass(id, stylesOpt())
			separator()
			return docItem{}, false
		case tokCLASS:
			i++
			expect(tokSPACE, "")
			ids := idString()
			expect(tokSPACE, "")
			db.setClass(ids, idString())
			separator()
			return docItem{}, false
		case tokCLICK:
			clickStatement()
			separator()
			return docItem{}, false
		case tokConnector:
			at := i
			i++
			frame := header(at)
			sep := i
			i++
			id := db.addConnector(frame.id, frame.title)
			attachData(id, &frame)
			sLoc := span(frame.at, frame.at)
			eLoc := span(sep, sep)
			db.addConnectorMapping(frame.id, &sLoc, &eLoc)
			return docItem{Kind: 0, Str: id}, true
		case tokDirectionTB, tokDirectionBT, tokDirectionRL, tokDirectionLR, tokDirectionTD:
			i++
			return docItem{Kind: 2, Value: afDirections[t-tokDirectionTB]}, true
		case tokAccTitle:
			i++
			val := jsstr.Trim(expect(tokAccTitleValue, ""))
			db.setAccTitle(val)
			return docItem{Kind: 0, Str: val}, true
		case tokAccDescr:
			i++
			val := jsstr.Trim(expect(tokAccDescrValue, ""))
			db.setAccDescription(val)
			return docItem{Kind: 0, Str: val}, true
		case tokAccDescrMultilineValue:
			val := jsstr.Trim(toks.texts[i])
			i++
			db.setAccDescription(val)
			return docItem{Kind: 0, Str: val}, true
		default:
			if !isIDTok[t] {
				fail(statementStart)
			}
			nodes := vertexStatement()
			separator()
			return docItem{Kind: 1, Strs: nodes}, len(nodes) > 0
		}
	}

	document := func() {
		var open []parseFrame
		var list []docItem
		collect := false
		for {
			t := toks.types[i]
			if t == tokEND {
				break
			}
			switch t {
			case tokEnd:
				if len(open) == 0 {
					goto done
				}
				frame := open[len(open)-1]
				open = open[:len(open)-1]
				at := i
				i++
				if frame.global {
					db.addGlobal(list)
					list = frame.list
					collect = frame.collect
					continue
				}
				id := db.addSubGraph(frame.id, list, frame.title)
				attachData(id, &frame)
				sLoc := span(frame.at, frame.at)
				eLoc := span(at, at)
				db.addSubgraphMapping(frame.id, &sLoc, &eLoc)
				list = frame.list
				collect = frame.collect
				if collect {
					list = append(list, docItem{Kind: 0, Str: id})
				}
			case tokSEMI, tokNEWLINE, tokSPACE, tokEOF:
				if collect {
					list = append(list, docItem{Kind: 0, Str: toks.texts[i]})
				}
				i++
			case tokCOMMENT:
				i++
			case tokFlow, tokGlobal:
				at := i
				i++
				var frame parseFrame
				if t == tokGlobal || isSepTok[toks.types[i]] {
					frame = parseFrame{global: t == tokGlobal, at: at, list: list, collect: collect}
					separator()
				} else {
					frame = header(at)
					frame.list = list
					frame.collect = collect
					i++
				}
				open = append(open, frame)
				list = nil
				collect = true
			default:
				item, keep := statement()
				if collect && keep {
					list = append(list, item)
				}
			}
		}
	done:
		if len(open) > 0 {
			fail("'end'")
		}
	}

	for toks.types[i] == tokSPACE || toks.types[i] == tokNEWLINE || toks.types[i] == tokCOMMENT {
		i++
	}
	expect(tokGRAPH, "'SPACE', 'NEWLINE', 'COMMENT'")
	if toks.types[i] == tokNODIR {
		i++
		db.setDirection("TB")
	} else {
		dir := expect(tokDIR, "'NODIR'")
		t := toks.types[i]
		if t == tokSPACE {
			for toks.types[i] == tokSPACE {
				i++
			}
			if toks.types[i] != tokNEWLINE {
				fail("'NEWLINE', 'SPACE'")
			}
		} else if t != tokSEMI && t != tokNEWLINE && t != tokCOMMENT {
			fail("'COMMENT', 'SEMI', 'NEWLINE', 'SPACE'")
		}
		i++
		db.setDirection(dir)
	}
	document()
	if toks.types[i] != tokEND {
		fail(statementStart)
	}
}
