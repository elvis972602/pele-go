package class

import (
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

const tokenCount = tPunctuation + 1

var (
	alphanumTok = func() [tokenCount]bool {
		var t [tokenCount]bool
		t[tUnicodeText] = true
		t[tAlpha] = true
		t[tMinus] = true
		return t
	}()
	stylePartTok = func() [tokenCount]bool {
		var t [tokenCount]bool
		t[tAlpha] = true
		t[tColon] = true
		t[tBrkt] = true
		t[tStyle] = true
		t[tPct] = true
		t[tLabel] = true
		return t
	}()
	endTypeTok = func() [tokenCount]int {
		var t [tokenCount]int
		t[tAggregation] = 1
		t[tExtension] = 2
		t[tComposition] = 3
		t[tDependency] = 4
		t[tLollipop] = 5
		return t
	}()
)

const nameTokensMsg = "'UNICODE_TEXT', 'NUM', 'ALPHA', 'MINUS', 'BQUOTE_STR'"

type nsFrame struct {
	id      string
	classes []string
	notes   []string
}

// parseClassDiagram parses a class diagram source into db.
func parseClassDiagram(src string, db *Model, origin *srcpos.Origin) {
	toks := tokenize(src)
	types := toks.types
	texts := toks.texts
	starts := toks.starts
	i := 0

	fail := func(expected string) {
		t := types[i]
		if t == tError {
			perr.Throw(perr.SyntaxError(origin, "class", src, starts[i], "", true))
		}
		perr.Throw(perr.Unexpected(origin, "class", src, starts[i], expected, tokenNames[t]))
	}
	expect := func(typ int) string {
		if types[i] != typ {
			fail("'" + tokenNames[typ] + "'")
		}
		s := texts[i]
		i++
		return s
	}
	alphaNum := func() string {
		if !alphanumTok[types[i]] {
			fail("'UNICODE_TEXT', 'NUM', 'ALPHA', 'MINUS'")
		}
		s := texts[i]
		i++
		return s
	}
	readName := func(generic bool) string {
		var sb strings.Builder
		for {
			if types[i] == tBQuoteStr {
				sb.WriteString(texts[i])
				i++
				break
			}
			if !alphanumTok[types[i]] {
				fail(nameTokensMsg)
			}
			sb.WriteString(texts[i])
			i++
			t := types[i]
			if t == tDot {
				sb.WriteByte('.')
				i++
			} else if !alphanumTok[t] && t != tBQuoteStr {
				break
			}
		}
		if generic && types[i] == tGenericType {
			sb.WriteByte('~')
			sb.WriteString(texts[i])
			sb.WriteByte('~')
			i++
		}
		return sb.String()
	}
	classLabel := func() string {
		i++
		lbl := expect(tStr)
		expect(tSQE)
		return lbl
	}
	members := func() []string {
		if types[i] != tMember {
			fail("'STRUCT_STOP', 'MEMBER'")
		}
		var list []string
		for types[i] == tMember {
			list = append(list, texts[i])
			i++
		}
		expect(tStructStop)
		for l, r := 0, len(list)-1; l < r; l, r = l+1, r-1 {
			list[l], list[r] = list[r], list[l]
		}
		return list
	}
	classStatement := func() string {
		i++
		id := readName(true)
		db.addClass(id)
		if types[i] == tSQS {
			db.setClassLabel(id, classLabel())
		}
		switch types[i] {
		case tStyleSeparator:
			i++
			css := alphaNum()
			db.setCSSClass(id, css)
			if types[i] == tStructStart {
				i++
				db.addMembers(id, members())
			}
		case tStructStart:
			i++
			if types[i] == tStructStop {
				i++
			} else {
				db.addMembers(id, members())
			}
		case tAnnotationStart:
			i++
			ann := alphaNum()
			expect(tAnnotationEnd)
			db.addAnnotation(id, ann)
			if types[i] == tStructStart {
				i++
				if types[i] == tStructStop {
					i++
				} else {
					db.addMembers(id, members())
				}
			}
		}
		return id
	}
	noteStatement := func() string {
		if types[i] == tNote {
			i++
			return db.addNote(expect(tStr), "")
		}
		i++
		id := readName(true)
		return db.addNote(expect(tStr), id)
	}
	namespaceStatement := func() {
		var open []nsFrame
		for {
			i++
			ns := readName(false)
			var id string
			if types[i] == tSQS {
				id = db.addNamespace(ns, classLabel())
			} else {
				id = db.addNamespace(ns, "")
			}
			expect(tStructStart)
			if types[i] == tNewline {
				i++
			}
			open = append(open, nsFrame{id: id})
			item := true
			for item {
				frame := &open[len(open)-1]
				t := types[i]
				if t == tNamespace {
					break
				}
				switch t {
				case tClass:
					frame.classes = append(frame.classes, classStatement())
				case tNote, tNoteFor:
					frame.notes = append(frame.notes, noteStatement())
				default:
					fail("'NAMESPACE', 'CLASS', 'NOTE_FOR', 'NOTE'")
				}
				for {
					if types[i] == tNewline {
						next := types[i+1]
						if next == tNamespace || next == tClass || next == tNote || next == tNoteFor {
							i++
							break
						}
						i++
					}
					expect(tStructStop)
					done := open[len(open)-1]
					open = open[:len(open)-1]
					db.addClassesToNamespace(done.id, done.classes, done.notes)
					db.popNamespace()
					if len(open) == 0 {
						item = false
						break
					}
				}
			}
			if len(open) == 0 {
				return
			}
		}
	}
	relationEnd := func() int {
		t := endTypeTok[types[i]]
		if t == 0 {
			return relNone
		}
		i++
		return t - 1
	}
	classOrRelation := func() {
		id1 := readName(true)
		t := types[i]
		if t == tLabel {
			db.addMember(id1, db.cleanupLabel(texts[i]))
			i++
			return
		}
		title1 := "none"
		if t == tStr {
			title1 = texts[i]
			i++
			t = types[i]
		} else if endTypeTok[t] == 0 && t != tLine && t != tDottedLine {
			return
		}
		type1 := relationEnd()
		t = types[i]
		if t != tLine && t != tDottedLine {
			fail("'AGGREGATION', 'EXTENSION', 'COMPOSITION', 'DEPENDENCY', 'LOLLIPOP', 'LINE', 'DOTTED_LINE'")
		}
		i++
		type2 := relationEnd()
		title2 := "none"
		if types[i] == tStr {
			title2 = texts[i]
			i++
		}
		id2 := readName(true)
		lt := lineTypeDotted
		if t == tLine {
			lt = lineTypeSolid
		}
		rel := ClassRelation{
			ID1:            id1,
			ID2:            id2,
			Relation:       RelationSpec{Type1: type1, Type2: type2, LineType: lt},
			RelationTitle1: title1,
			RelationTitle2: title2,
		}
		if types[i] == tLabel {
			rel.Title = db.cleanupLabel(texts[i])
			i++
		}
		db.addRelation(rel)
	}
	readStyles := func() []string {
		var out []string
		for {
			if !stylePartTok[types[i]] {
				fail("'ALPHA', 'NUM', 'COLON', 'UNIT', 'SPACE', 'BRKT', 'STYLE', 'PCT', 'LABEL'")
			}
			var sb strings.Builder
			sb.WriteString(texts[i])
			i++
			for stylePartTok[types[i]] {
				sb.WriteString(texts[i])
				i++
			}
			out = append(out, sb.String())
			if types[i] != tComma {
				return out
			}
			i++
		}
	}
	tooltip := func(id string) {
		if types[i] == tStr {
			db.setTooltip(id, texts[i])
			i++
		}
	}
	linkStatement := func(id string) {
		href := expect(tStr)
		tip := ""
		hasTip := false
		if types[i] == tStr {
			tip = texts[i]
			hasTip = true
			i++
		}
		target := ""
		if types[i] == tLinkTarget {
			target = texts[i]
			i++
		}
		db.setLink(id, href, target)
		if hasTip {
			db.setTooltip(id, tip)
		}
	}
	statement := func() {
		t := types[i]
		switch t {
		case tUnicodeText, tAlpha, tMinus, tBQuoteStr:
			classOrRelation()
			return
		case tNamespace:
			namespaceStatement()
			return
		case tClass:
			classStatement()
			return
		case tMember:
			i++
			return
		case tAnnotationStart:
			i++
			ann := alphaNum()
			expect(tAnnotationEnd)
			db.addAnnotation(readName(true), ann)
			return
		case tCallback:
			i++
			id := readName(true)
			expect(tStr)
			db.setClickEvent(id)
			tooltip(id)
			return
		case tLink:
			i++
			linkStatement(readName(true))
			return
		case tClick:
			i++
			id := readName(true)
			if types[i] == tHref {
				i++
				linkStatement(id)
				return
			}
			expect(tCallbackName)
			if types[i] == tCallbackArgs {
				i++
			}
			db.setClickEvent(id)
			tooltip(id)
			return
		case tStyle:
			i++
			id := expect(tAlpha)
			db.setCSSStyle(id, readStyles())
			return
		case tCSSClass:
			i++
			ids := expect(tStr)
			db.setCSSClass(ids, expect(tAlpha))
			return
		case tNote, tNoteFor:
			noteStatement()
			return
		case tClassDef:
			i++
			ids := []string{expect(tAlpha)}
			for types[i] == tComma {
				i++
				ids = append(ids, expect(tAlpha))
			}
			db.defineClass(ids, readStyles())
			return
		case tDirectionTB, tDirectionBT, tDirectionRL, tDirectionLR:
			i++
			switch t {
			case tDirectionTB:
				db.setDirection("TB")
			case tDirectionBT:
				db.setDirection("BT")
			case tDirectionRL:
				db.setDirection("RL")
			default:
				db.setDirection("LR")
			}
			return
		case tAccTitle:
			i++
			db.setAccTitle(jsstr.Trim(expect(tAccTitleValue)))
			return
		case tAccDescr:
			i++
			db.setAccDescription(jsstr.Trim(expect(tAccDescrValue)))
			return
		case tAccDescrMultilineValue:
			db.setAccDescription(jsstr.Trim(texts[i]))
			i++
			return
		}
		fail("'acc_title', 'acc_descr', 'acc_descr_multiline_value', 'NAMESPACE', 'ANNOTATION_START', 'CLASS', 'MEMBER', 'NOTE_FOR', 'NOTE', 'CLASSDEF', 'direction_tb', 'CALLBACK', 'LINK', 'CLICK', 'STYLE', 'CSSCLASS', 'ALPHA', 'MINUS', 'BQUOTE_STR'")
	}

	header := types[i] == tClassDiagram
	if header {
		i++
		expect(tNewline)
	}
	for {
		statement()
		if types[i] != tNewline {
			break
		}
		i++
		if types[i] == tEOF || types[i] == tEnd {
			break
		}
	}
	if header {
		expect(tEOF)
	}
	expect(tEnd)
}
