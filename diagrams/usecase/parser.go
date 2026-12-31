package usecase

import (
	"fmt"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

const (
	flagLine          = 1
	flagRelation      = 2
	flagStylePart     = 4
	flagFollowsName   = 8
	flagBoundaryLine  = 16
	flagClosesLabel   = 32
	flagMetadataFirst = 64
)

const (
	arrowsSpec     = "DEPENDENCY_ARROW|GENERALIZATION|FORWARD_SOLID|BACKWARD_SOLID|MARKERLESS_SOLID|FORWARD_CIRCLE|BACKWARD_CIRCLE|FORWARD_CROSS|BACKWARD_CROSS"
	namesSpec      = "IDENTIFIER|PLAIN_STRING|MARKDOWN_STRING"
	labelsSpec     = "PLAIN_STRING|MARKDOWN_STRING|LABEL_TEXT"
	statementsSpec = "ACC_TITLE_LINE|ACC_DESCR_LINE|ACC_DESCR_BLOCK|DIRECTION|ACTOR|SYSTEM_BOUNDARY|NOTE|JSON_DECLARATION_START|CLASS_DEF|CLASS|STYLE"
	stylePartsSpec = "WORD|PLAIN_STRING|NUMBER|HASH_COLOR|CSS_IDENTIFIER|CSS_ESCAPED_COMMA|DASH|DOT|PERCENT|CSS_PUNCTUATION|COLON|LPAREN|RPAREN|LBRACKET|RBRACKET|LBRACE|RBRACE|AT|MARKERLESS_SOLID"
)

var tokenFlags = func() [tRParen + 1]byte {
	var f [tRParen + 1]byte
	set := func(spec string, bits byte) {
		for _, name := range strings.Split(spec, "|") {
			if name == "WORD" {
				for t := tUsecase; t <= tIdentifier; t++ {
					f[t] |= bits
				}
			} else if idx := tokenIndex(name); idx >= 0 {
				f[idx] |= bits
			}
		}
	}
	set("NEWLINE|COMMENT|"+statementsSpec+"|"+namesSpec, flagLine)
	set("IDENTIFIER|"+arrowsSpec, flagRelation)
	set(stylePartsSpec, flagStylePart)
	set("STEREOTYPE_START|CLASS_SEPARATOR|IDENTIFIER|"+arrowsSpec+"|NEWLINE|EOF", flagFollowsName)
	set("NEWLINE|COMMENT|ACTOR|"+namesSpec, flagBoundaryLine)
	set("FORWARD_SOLID|MARKERLESS_SOLID|FORWARD_CIRCLE|FORWARD_CROSS", flagClosesLabel)
	set("NEWLINE|IDENTIFIER|PLAIN_STRING|RBRACE", flagMetadataFirst)
	return f
}()

var forbiddenKeywords = map[string]bool{
	"allowmixing": true,
	"newpage":     true,
	"package":     true,
	"rectangle":   true,
	"skinparam":   true,
}

var reNonWord = jsstr.Regexp(`\W`)

type item struct {
	id             string
	label          draftLabel
	span           Span
	generated      bool
	shape          string
	metadata       []draftProperty
	stereotype     string
	stereotypeSpan Span
	hasStereoSpan  bool
	classes        []string
	classSpans     []Span
	explicit       bool
	nodeSpan       Span
}

type relTail struct {
	explicitID     string
	explicitIDSpan Span
	hasExplicitID  bool
	typ            string
	arrowType      int
	label          *draftLabel
	minlen         int
	target         item
	span           Span
}

func isWordToken(typ int) bool {
	return typ >= tUsecase && typ <= tIdentifier
}

func isLabelTextToken(typ int) bool {
	return typ >= tUsecase && typ <= tLabelSymbol
}

func isKeyToken(typ int) bool {
	return typ == tIdentifier || typ == tPlainString
}

func generatedID(lbl string) string {
	return reNonWord.ReplaceAllStringFunc(lbl, func(s string) string {
		return strings.Repeat("_", jsstr.UTF16Len(s))
	})
}

func toOccurrences(props []draftProperty) []MetadataOccurrence {
	out := make([]MetadataOccurrence, len(props))
	for i, pr := range props {
		out[i] = MetadataOccurrence{Key: pr.key, Span: pr.span, KeySpan: pr.keySpan, ValueSpan: pr.valueSpan}
	}
	return out
}

func statementSequences() string {
	names := strings.Split(namesSpec, "|")
	var parts []string
	parts = append(parts, statementsSpec)
	for _, nm := range names {
		for _, nxt := range []string{"NEWLINE", "IDENTIFIER", "PLAIN_STRING", "RBRACE"} {
			parts = append(parts, nm+", METADATA_START, "+nxt)
		}
	}
	follows := strings.Split("STEREOTYPE_START|CLASS_SEPARATOR|IDENTIFIER|"+arrowsSpec+"|NEWLINE|EOF", "|")
	for i, nm := range names {
		fl := follows
		if i == 0 {
			fl = append([]string{"LPAREN", "LBRACKET"}, follows...)
		}
		for _, nxt := range fl {
			parts = append(parts, nm+", "+nxt)
		}
	}
	for _, nm := range names {
		for _, nxt := range []string{"NEWLINE", "IDENTIFIER", "PLAIN_STRING", "RBRACE"} {
			parts = append(parts, nm+", METADATA_START, "+nxt)
		}
	}
	return strings.Join(parts, "|")
}

// parseUsecase parses a usecase-beta diagram source into a Model.
func parseUsecase(src string, title string, hasTitle bool, origin *srcpos.Origin) *Model {
	toks := tokenize(src, origin)
	types := toks.types
	starts := toks.starts
	ends := toks.ends
	p := 0
	lastEnd := 0
	d := &drafts{}
	var parent *draftBoundary
	type pendingJSONItem struct {
		j       *draftJSON
		literal int
	}
	var pendingJSON []pendingJSONItem
	edgeCount := 0
	noteCount := 0

	image := func(k int) string { return src[starts[k]:ends[k]] }
	spanOf := func(k int) Span { return Span{starts[k], ends[k]} }
	fail := func(detail string) {
		line, col := lineColumn(origin, src, starts[p])
		err := perr.New(fmt.Sprintf("Error parsing usecase diagram: %s at %s",
			detail, locationText(origin, src, starts[p], ends[p])), core.ErrSyntax)
		err.Type = "usecase"
		err.Line = line
		err.Column = col
		perr.Throw(err)
	}
	mismatch := func(name string) {
		fail(fmt.Sprintf("Expecting token of type --> %s <-- but found --> '%s' <--", name, image(p)))
	}
	expect := func(typ int) int {
		if types[p] != typ {
			mismatch(tokenNames[typ])
		}
		k := p
		p++
		return k
	}
	noAlternative := func(expected string) {
		seqs := strings.Split(expected, "|")
		for i, s := range seqs {
			seqs[i] = fmt.Sprintf("  %d. [%s]", i+1, s)
		}
		fail("Expecting: one of these possible Token sequences:\n" + strings.Join(seqs, "\n") + "\nbut found: '" + image(p) + "'")
	}
	lineEnd := func() {
		if p > 0 {
			lastEnd = ends[p-1]
		}
		if types[p] == tNewline {
			p++
		} else if types[p] != tEOF {
			noAlternative("NEWLINE|EOF")
		}
	}
	content := func(k int) Span {
		trim := 0
		if types[k] == tMarkdownString {
			trim = 2
		} else if types[k] == tPlainString {
			trim = 1
		}
		return Span{starts[k] + trim, ends[k] - trim}
	}
	tokenLabel := func(k int) draftLabel {
		at := content(k)
		lt := "text"
		if types[k] == tMarkdownString {
			lt = "markdown"
		}
		return draftLabel{text: src[at[0]:at[1]], typ: lt, span: at}
	}
	readLabel := func() draftLabel {
		typ := types[p]
		if typ == tPlainString || typ == tMarkdownString {
			k := p
			p++
			return tokenLabel(k)
		}
		if !isLabelTextToken(typ) {
			noAlternative(labelsSpec)
		}
		first := p
		for isLabelTextToken(types[p]) {
			p++
		}
		at := Span{starts[first], ends[p-1]}
		return draftLabel{text: src[at[0]:at[1]], typ: "text", span: at}
	}
	readProperty := func() draftProperty {
		key := p
		if !isKeyToken(types[p]) {
			noAlternative("IDENTIFIER|PLAIN_STRING")
		}
		p++
		expect(tColon)
		val := p
		vt := types[p]
		if !isKeyToken(vt) && vt != tTrue && vt != tFalse {
			noAlternative("IDENTIFIER|PLAIN_STRING|TRUE|FALSE")
		}
		p++
		ks := content(key)
		vs := content(val)
		var v any
		if vt == tTrue {
			v = true
		} else if vt == tFalse {
			v = false
		} else {
			v = src[vs[0]:vs[1]]
		}
		return draftProperty{
			key:       src[ks[0]:ks[1]],
			value:     v,
			span:      Span{starts[key], ends[val]},
			keySpan:   ks,
			valueSpan: vs,
		}
	}
	separatorAhead := func() bool {
		a, b, c := types[p], types[p+1], types[p+2]
		if a == tComma {
			return isKeyToken(b) || (b == tNewline && (c == tNewline || isKeyToken(c)))
		}
		if a != tNewline {
			return false
		}
		return b == tComma || isKeyToken(b) || (b == tNewline && (c == tNewline || c == tComma || isKeyToken(c)))
	}
	readMetadata := func() []draftProperty {
		expect(tMetadataStart)
		var props []draftProperty
		for types[p] == tNewline {
			p++
		}
		if isKeyToken(types[p]) {
			props = append(props, readProperty())
			for separatorAhead() {
				if types[p] == tComma {
					p++
				} else {
					for types[p] == tNewline {
						p++
					}
					if types[p] == tComma {
						p++
					}
				}
				for types[p] == tNewline {
					p++
				}
				props = append(props, readProperty())
			}
			if types[p] == tComma {
				p++
			}
			for types[p] == tNewline {
				p++
			}
		}
		expect(tRBrace)
		return props
	}
	classSuffix := func(classes *[]string, spans *[]Span) {
		for {
			p++
			id := expect(tIdentifier)
			*classes = append(*classes, image(id))
			*spans = append(*spans, spanOf(id))
			if types[p] != tComma {
				return
			}
		}
	}
	readName := func(brackets bool) item {
		k := p
		typ := types[p]
		it := item{span: content(k), generated: typ != tIdentifier}
		switch typ {
		case tIdentifier:
			p++
			it.id = image(k)
			open := types[p]
			if open == tLParen || (brackets && open == tLBracket) {
				p++
				it.label = readLabel()
				if open == tLParen {
					expect(tRParen)
					it.shape = "ellipse"
				} else {
					expect(tRBracket)
					it.shape = "rect"
				}
			} else {
				it.label = tokenLabel(k)
			}
		case tPlainString, tMarkdownString:
			p++
			it.label = tokenLabel(k)
			it.id = generatedID(it.label.text)
		default:
			noAlternative(namesSpec)
		}
		return it
	}
	readElement := func(isActor bool) item {
		first := p
		it := readName(!isActor)
		if isActor {
			it.shape = ""
		}
		if types[p] == tMetadataStart {
			it.metadata = readMetadata()
		}
		if types[p] == tStereotypeStart {
			p++
			txt := expect(tStereotypeText)
			expect(tStereotypeEnd)
			it.stereotype = jsstr.Trim(image(txt))
			it.stereotypeSpan = spanOf(txt)
			it.hasStereoSpan = true
		}
		if types[p] == tClassSeparator {
			classSuffix(&it.classes, &it.classSpans)
		}
		it.explicit = it.shape != "" || len(it.metadata) > 0 || it.stereotype != ""
		it.nodeSpan = Span{starts[first], ends[p-1]}
		return it
	}
	toDraft := func(it item, kind string) draftElement {
		return draftElement{
			named:      named{id: it.id, label: it.label, span: it.span, generated: it.generated},
			kind:       kind,
			parent:     parent,
			shape:      it.shape,
			metadata:   it.metadata,
			stereotype: it.stereotype,
			classes:    it.classes,
		}
	}
	toEndpoint := func(it item, declares bool) draftEndpoint {
		return draftEndpoint{
			named:    named{id: it.id, label: it.label, span: it.span, generated: it.generated},
			declares: declares,
			classed:  len(it.classes) > 0,
		}
	}
	toOccurrence := func(it item, defines bool) NodeOccurrence {
		return NodeOccurrence{
			ID:             it.id,
			Span:           it.nodeSpan,
			IDSpan:         it.span,
			LabelSpan:      it.label.span,
			HasLabelSpan:   true,
			Defines:        defines,
			StereotypeSpan: it.stereotypeSpan,
			HasStereotype:  it.hasStereoSpan,
			Metadata:       toOccurrences(it.metadata),
			ClassSpans:     it.classSpans,
		}
	}
	labeledRight := func(closers byte) bool {
		if types[p] < tUsecase || types[p] > tMarkdownString {
			return false
		}
		for k := p + 1; ; k++ {
			t := types[k]
			if t == tMarkerlessSolid || (tokenFlags[t]&closers) != 0 {
				return true
			}
			if t < tUsecase || t > tMarkdownString {
				return false
			}
		}
	}
	minimumLength := func(k int) int {
		sub := 1
		if types[k] == tMarkerlessSolid {
			sub = 0
		}
		dashes := ends[k] - starts[k] - sub
		return max(1, dashes-1)
	}
	readRelationTail := func() relTail {
		first := p
		tail := relTail{typ: "association", arrowType: arrowSolidArrow, minlen: 1}
		if types[p] == tIdentifier && types[p+1] == tAt {
			tail.explicitID = image(p)
			tail.explicitIDSpan = spanOf(p)
			tail.hasExplicitID = true
			p += 2
		}
		k := p
		typ := types[p]
		p++
		switch typ {
		case tDependencyArrow:
			expect(tColon)
			if types[p] != tInclude && types[p] != tExtend {
				noAlternative("INCLUDE|EXTEND")
			}
			if types[p] == tInclude {
				tail.typ = "include"
			} else {
				tail.typ = "extend"
			}
			lbl := draftLabel{text: tail.typ, typ: "text", span: spanOf(p)}
			tail.label = &lbl
			p++
		case tGeneralization:
			tail.typ = "generalization"
		case tForwardSolid:
			tail.minlen = minimumLength(k)
		case tBackwardSolid:
			tail.arrowType = arrowBackArrow
			if ends[k]-starts[k] == 3 && labeledRight(0) {
				lbl := readLabel()
				tail.label = &lbl
				tail.minlen = minimumLength(expect(tMarkerlessSolid))
			} else {
				tail.minlen = minimumLength(k)
			}
		case tMarkerlessSolid:
			tail.arrowType = arrowLineSolid
			if ends[k]-starts[k] == 2 && labeledRight(flagClosesLabel) {
				lbl := readLabel()
				tail.label = &lbl
				closeTok := types[p]
				switch closeTok {
				case tForwardSolid:
					tail.arrowType = arrowSolidArrow
				case tForwardCircle:
					tail.arrowType = arrowCircleArrow
				case tForwardCross:
					tail.arrowType = arrowCrossArrow
				case tMarkerlessSolid:
				default:
					noAlternative("FORWARD_SOLID|MARKERLESS_SOLID|FORWARD_CIRCLE|FORWARD_CROSS")
				}
				if tail.arrowType == arrowSolidArrow || tail.arrowType == arrowLineSolid {
					tail.minlen = minimumLength(p)
				}
				p++
			} else {
				tail.minlen = minimumLength(k)
			}
		case tForwardCircle:
			tail.arrowType = arrowCircleArrow
		case tForwardCross:
			tail.arrowType = arrowCrossArrow
		case tBackwardCircle, tBackwardCross:
			if typ == tBackwardCircle {
				tail.arrowType = arrowCircleArrowReversed
			} else {
				tail.arrowType = arrowCrossArrowReversed
			}
			if labeledRight(0) {
				lbl := readLabel()
				tail.label = &lbl
				expect(tMarkerlessSolid)
			}
		default:
			p--
			noAlternative(arrowsSpec)
		}
		tail.target = readElement(false)
		tail.span = Span{starts[first], ends[p-1]}
		return tail
	}
	makeRelationship := func(source item, decl bool, tail relTail, nodes []NodeOccurrence) GraphStatement {
		target := tail.target
		if target.explicit {
			d.elements = append(d.elements, toDraft(target, "usecase"))
		}
		d.relationships = append(d.relationships, draftRelationship{
			source:    toEndpoint(source, decl),
			target:    toEndpoint(target, target.explicit),
			span:      tail.span,
			id:        tail.explicitID,
			idSpan:    tail.explicitIDSpan,
			hasIDSpan: tail.hasExplicitID,
			typ:       tail.typ,
			arrowType: tail.arrowType,
			label:     tail.label,
			minlen:    tail.minlen,
		})
		nodes = append(nodes, toOccurrence(target, target.explicit))
		eid := tail.explicitID
		if eid == "" {
			eid = fmt.Sprintf("edge-%d", edgeCount)
			edgeCount++
		}
		eo := EdgeOccurrence{ID: eid, IDSpan: tail.explicitIDSpan, HasIDSpan: tail.hasExplicitID}
		if tail.label != nil {
			eo.LabelSpan = tail.label.span
			eo.HasLabelSpan = true
		}
		return GraphStatement{Kind: "edge", Nodes: nodes, Edges: []EdgeOccurrence{eo}}
	}
	readActors := func(top bool) GraphStatement {
		p++
		items := []item{readElement(true)}
		var tail *relTail
		if types[p] == tComma {
			for types[p] == tComma {
				p++
				items = append(items, readElement(true))
			}
		} else if top && (tokenFlags[types[p]]&flagRelation) != 0 {
			rt := readRelationTail()
			tail = &rt
		}
		lineEnd()
		nodes := make([]NodeOccurrence, len(items))
		for i, it := range items {
			d.elements = append(d.elements, toDraft(it, "actor"))
			nodes[i] = toOccurrence(it, true)
		}
		if tail != nil {
			return makeRelationship(items[0], true, *tail, nodes)
		}
		return GraphStatement{Kind: "node", Nodes: nodes}
	}
	readEntity := func(top bool) GraphStatement {
		source := readElement(false)
		var tail *relTail
		if top && (tokenFlags[types[p]]&flagRelation) != 0 {
			rt := readRelationTail()
			tail = &rt
		}
		lineEnd()
		if tail == nil {
			source.explicit = true
			if source.shape == "" {
				source.shape = "ellipse"
			}
		}
		if source.explicit {
			d.elements = append(d.elements, toDraft(source, "usecase"))
		}
		nodes := []NodeOccurrence{toOccurrence(source, source.explicit)}
		if tail != nil {
			return makeRelationship(source, source.explicit, *tail, nodes)
		}
		return GraphStatement{Kind: "node", Nodes: nodes}
	}
	readStyle := func() string {
		first := p
		typ := types[p]
		if isWordToken(typ) || typ == tCSSIdentifier {
			p++
		} else if typ == tMarkerlessSolid {
			p++
			if !isWordToken(types[p]) {
				mismatch("WORD")
			}
			p++
		} else {
			noAlternative("WORD|CSS_IDENTIFIER|MARKERLESS_SOLID")
		}
		expect(tColon)
		if (tokenFlags[types[p]] & flagStylePart) == 0 {
			fail("Expecting: expecting at least one iteration which starts with one of these possible Token sequences::\n  <[" +
				strings.ReplaceAll(stylePartsSpec, "|", "] ,[") + "]>\nbut found: '" + image(p) + "'")
		}
		for (tokenFlags[types[p]] & flagStylePart) != 0 {
			p++
		}
		return strings.ReplaceAll(src[starts[first]:ends[p-1]], `\,`, ",")
	}
	readStyles := func() []string {
		out := []string{readStyle()}
		for types[p] == tComma {
			p++
			out = append(out, readStyle())
		}
		return out
	}
	readIdentifiers := func() []int {
		out := []int{expect(tIdentifier)}
		for types[p] == tComma {
			p++
			out = append(out, expect(tIdentifier))
		}
		return out
	}
	reference := func(k int) NodeOccurrence {
		at := content(k)
		return NodeOccurrence{ID: image(k), Span: at, IDSpan: at}
	}

	var readLine func(top bool) GraphStatement
	readBoundary := func() GraphStatement {
		p++
		namedItem := readName(true)
		grp := draftBoundary{
			named:   named{id: namedItem.id, label: namedItem.label, span: namedItem.span, generated: namedItem.generated},
			classes: namedItem.classes,
		}
		var inline []draftProperty
		if types[p] == tMetadataStart {
			inline = readMetadata()
		}
		if types[p] == tClassSeparator {
			classSuffix(&grp.classes, &namedItem.classSpans)
		}
		lineEnd()
		d.boundaries = append(d.boundaries, grp)
		parent = &grp
		var children []GraphStatement
		for (tokenFlags[types[p]] & flagBoundaryLine) != 0 {
			children = append(children, readLine(false))
		}
		parent = nil
		endTok := expect(tEnd)
		lineEnd()
		out := GraphStatement{
			Kind:       "group",
			Group:      grp.id,
			IDSpan:     grp.span,
			TitleSpan:  grp.label.span,
			EndSpan:    spanOf(endTok),
			ClassSpans: namedItem.classSpans,
			Children:   children,
		}
		if len(inline) > 0 {
			out.Metadata = toOccurrences(inline)
			stmt := out
			d.metadata = append(d.metadata, draftMetadata{target: grp.id, span: grp.span, properties: inline, statement: &stmt})
		}
		return out
	}

	topStatement := func() GraphStatement {
		k := p
		typ := types[p]
		var out GraphStatement
		switch typ {
		case tAccTitleLine, tAccDescrLine, tAccDescrBlock:
			p++
			txt := image(k)
			if typ == tAccDescrBlock {
				d.accDescription = jsstr.Trim(txt[strings.IndexByte(txt, '{')+1 : strings.LastIndexByte(txt, '}')])
				out.Kind = "accDescr"
			} else if typ == tAccDescrLine {
				d.accDescription = jsstr.Trim(txt[strings.IndexByte(txt, ':')+1:])
				out.Kind = "accDescr"
			} else {
				d.accTitle = jsstr.Trim(txt[strings.IndexByte(txt, ':')+1:])
				out.Kind = "accTitle"
			}
		case tDirection:
			p++
			val := types[p]
			if val < tTD || val > tRL {
				noAlternative("TD|TB|BT|LR|RL")
			}
			if val == tTD {
				d.direction = "TB"
			} else {
				d.direction = image(p)
			}
			p++
			out.Kind = "direction"
		case tActor:
			return readActors(true)
		case tSystemBoundary:
			return readBoundary()
		case tNote:
			p++
			expect(tFor)
			target := expect(tIdentifier)
			lbl := readLabel()
			d.notes = append(d.notes, draftNote{target: image(target), span: spanOf(target), label: lbl})
			out = GraphStatement{
				Kind:    "note",
				Ref:     fmt.Sprintf("note-%d", noteCount),
				RefSpan: lbl.span,
				Nodes:   []NodeOccurrence{reference(target)},
			}
			noteCount++
		case tJSONDeclarationStart:
			p++
			lit := expect(tJSONObjectLiteral)
			var classes []string
			var classSpans []Span
			if types[p] == tClassSeparator {
				classSuffix(&classes, &classSpans)
			}
			from := starts[k] + 4
			for from < len(src) && (src[from] == ' ' || src[from] == '\t') {
				from++
			}
			to := from
			for to < len(src) && isWordByte(src[to]) {
				to++
			}
			j := &draftJSON{id: src[from:to], value: map[string]any{}, propertyOrder: map[string][]string{}, span: Span{from, to}, classes: classes}
			d.jsons = append(d.jsons, j)
			pendingJSON = append(pendingJSON, pendingJSONItem{j: j, literal: lit})
			out = GraphStatement{
				Kind:       "json",
				Nodes:      []NodeOccurrence{{ID: j.id, Span: j.span, IDSpan: j.span, Defines: true, ClassSpans: classSpans}},
				ClassSpans: classSpans,
			}
		case tClassDef:
			p++
			ids := readIdentifiers()
			idStrs := make([]string, len(ids))
			for i, idx := range ids {
				idStrs[i] = image(idx)
			}
			d.classDefs = append(d.classDefs, draftClassDef{ids: idStrs, styles: readStyles()})
			out = GraphStatement{Kind: "classDef", Ref: image(ids[0]), RefSpan: spanOf(ids[0])}
		case tClass:
			p++
			targets := readIdentifiers()
			classes := readIdentifiers()
			ts := make([]draftClassTarget, len(targets))
			nodes := make([]NodeOccurrence, len(targets))
			for i, idx := range targets {
				ts[i] = draftClassTarget{id: image(idx), span: spanOf(idx)}
				nodes[i] = reference(idx)
			}
			cs := make([]string, len(classes))
			for i, idx := range classes {
				cs[i] = image(idx)
			}
			d.classes = append(d.classes, draftClassAssign{targets: ts, classes: cs})
			out = GraphStatement{Kind: "classAssign", Ref: image(classes[0]), RefSpan: spanOf(classes[0]), Nodes: nodes}
		case tStyle:
			p++
			target := expect(tIdentifier)
			d.styles = append(d.styles, draftStyle{target: image(target), span: spanOf(target), styles: readStyles()})
			out = GraphStatement{Kind: "style", Nodes: []NodeOccurrence{reference(target)}}
		default:
			next := types[p+1]
			if next == tMetadataStart {
				if (tokenFlags[types[p+2]] & flagMetadataFirst) == 0 {
					noAlternative(statementSequences())
				}
				p++
				target := reference(k)
				if typ != tIdentifier {
					target.ID = generatedID(src[target.Span[0]:target.Span[1]])
				}
				assigned := readMetadata()
				out = GraphStatement{
					Kind:     "metadata",
					Nodes:    []NodeOccurrence{target},
					Metadata: toOccurrences(assigned),
				}
				stmt := out
				d.metadata = append(d.metadata, draftMetadata{target: target.ID, span: target.Span, properties: assigned, statement: &stmt})
			} else {
				follows := (tokenFlags[next]&flagFollowsName) != 0 || (typ == tIdentifier && (next == tLParen || next == tLBracket))
				if !follows || (typ == tIdentifier && forbiddenKeywords[strings.ToLower(image(k))]) {
					noAlternative(statementSequences())
				}
				return readEntity(true)
			}
		}
		lineEnd()
		return out
	}

	readLine = func(top bool) GraphStatement {
		k := p
		typ := types[p]
		if typ == tNewline {
			p++
			return GraphStatement{Kind: "blank", Span: spanOf(k)}
		}
		if typ == tComment {
			p++
			lineEnd()
			return GraphStatement{Kind: "comment", Span: spanOf(k)}
		}
		var out GraphStatement
		if top {
			out = topStatement()
		} else if typ == tActor {
			out = readActors(false)
		} else {
			out = readEntity(false)
		}
		out.Span = Span{starts[k], lastEnd}
		for i := range out.Edges {
			out.Edges[i].Span = out.Span
		}
		return out
	}

	header := expect(tUsecase)
	lineEnd()
	var statements []GraphStatement
	for (tokenFlags[types[p]] & flagLine) != 0 {
		statements = append(statements, readLine(true))
	}
	if types[p] != tEOF {
		fail("Redundant input, expecting EOF but found: " + image(p))
	}
	for _, item := range pendingJSON {
		parsed := parseOrderedJSON(image(item.literal), func() (int, int) {
			return lineColumn(origin, src, starts[item.literal])
		})
		item.j.value = parsed.value
		item.j.propertyOrder = parsed.propertyOrder
	}
	return resolveUsecase(src, d, spanOf(header), statements, title, hasTitle, origin)
}
