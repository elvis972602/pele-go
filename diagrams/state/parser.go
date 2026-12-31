package state

import (
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

var directions = [4]string{"TB", "BT", "RL", "LR"}

const statementExpected = `'NL', 'ID', 'HIDE_EMPTY', 'scale', 'COMPOSIT_STATE', 'STATE_DESCR', 'FORK', 'JOIN', 'CHOICE', 'CONCURRENT', 'note', ` +
	`'acc_title', 'acc_descr', 'acc_descr_multiline_value', 'CLICK', 'classDef', 'style', 'class', 'direction_tb', ` +
	`'direction_bt', 'direction_rl', 'direction_lr', 'EDGE_STATE'`

// parseState parses a Mermaid state diagram into db.
func parseState(src string, db *Model, origin *srcpos.Origin) []Stmt {
	toks := tokenize(src)
	i := 0

	fail := func(expected string) {
		t := toks.types[i]
		if t == tokError {
			if toks.hasErr {
				loc := srcpos.Locate(origin, src, toks.starts[i])
				perr.Throw(&core.Error{
					Message: toks.errMsg,
					Code:    core.ErrSyntax,
					Type:    "state",
					Line:    loc.Line,
					Column:  loc.Column,
					Snippet: loc.Snippet,
				})
			}
			perr.Throw(perr.SyntaxError(origin, "state", src, toks.starts[i], "", true))
		}
		perr.Throw(perr.SyntaxError(origin, "state", src, toks.starts[i], "Expecting "+expected+", got '"+tokenNames[t]+"'", false))
	}
	expect := func(typ int) string {
		if toks.types[i] != typ {
			fail("'" + tokenNames[typ] + "'")
		}
		txt := toks.texts[i]
		i++
		return txt
	}
	idStatement := func() *StateStmt {
		t := toks.types[i]
		if t != tokID && t != tokEdgeState {
			fail("'ID', 'EDGE_STATE'")
		}
		id := jsstr.Trim(toks.texts[i])
		i++
		if toks.types[i] != tokStyleSeparator {
			return &StateStmt{ID: id, Type: "default", HasDesc: true, DescStr: ""}
		}
		i++
		cls := jsstr.Trim(expect(tokID))
		return &StateStmt{ID: id, Classes: []string{cls}, Type: "default", HasDesc: true, DescStr: ""}
	}

	for toks.types[i] == tokNL {
		i++
	}
	if toks.types[i] != tokSD {
		fail("'NL', 'SD'")
	}
	i++

	doc := []Stmt{}
	var outer [][]Stmt
	var outerOwners []*StateStmt

	add := func(value Stmt) {
		if s, ok := value.(StringStmt); ok && string(s) == "nl" {
			return
		}
		doc = append(doc, value)
	}
	open := func(id, description string) {
		i++
		inner := []Stmt{}
		st := &StateStmt{ID: id, Type: "default", HasDesc: true, DescStr: description, Doc: inner}
		doc = append(doc, st)
		outer = append(outer, doc)
		outerOwners = append(outerOwners, st)
		doc = inner
	}

	for {
		t := toks.types[i]
		switch t {
		case tokNL:
			i++
		case tokID, tokEdgeState:
			first := idStatement()
			if toks.types[i] == tokDescr {
				first.HasDesc = true
				first.DescIsList = false
				first.DescStr = db.trimColon(toks.texts[i])
				i++
				add(first)
			} else if toks.types[i] == tokArrow {
				i++
				second := idStatement()
				if toks.types[i] == tokDescr {
					desc := db.trimColon(toks.texts[i])
					i++
					add(&RelationStmt{State1: first, State2: second, Description: desc})
				} else {
					add(&RelationStmt{State1: first, State2: second})
				}
			} else {
				add(first)
			}
		case tokHideEmpty:
			add(StringStmt(toks.texts[i]))
			i++
		case tokScale:
			i++
			expect(tokWidth)
			add(StringStmt(toks.texts[i-2]))
		case tokCompositState:
			if toks.types[i+1] == tokStructStart {
				id := toks.texts[i]
				i++
				open(id, "")
			} else {
				add(StringStmt(toks.texts[i]))
				i++
			}
		case tokStateDescr:
			description := toks.texts[i]
			i++
			expect(tokAs)
			id := expect(tokID)
			if toks.types[i] == tokStructStart {
				open(id, description)
			} else if strings.Contains(id, ":") {
				parts := strings.Split(id, ":")
				add(&StateStmt{ID: parts[0], Type: "default", HasDesc: true, DescIsList: true, DescList: []string{jsstr.Trim(description), parts[1]}})
			} else {
				add(&StateStmt{ID: id, Type: "default", HasDesc: true, DescStr: jsstr.Trim(description)})
			}
		case tokFork:
			add(&StateStmt{ID: toks.texts[i], Type: "fork"})
			i++
		case tokJoin:
			add(&StateStmt{ID: toks.texts[i], Type: "join"})
			i++
		case tokChoice:
			add(&StateStmt{ID: toks.texts[i], Type: "choice"})
			i++
		case tokConcurrent:
			i++
			add(&StateStmt{ID: db.getDividerID(), Type: "divider"})
		case tokNote:
			keyword := toks.texts[i]
			i++
			if toks.types[i] == tokLeftOf || toks.types[i] == tokRightOf {
				position := jsstr.Trim(toks.texts[i])
				i++
				id := jsstr.Trim(expect(tokID))
				noteText := jsstr.Trim(expect(tokNoteText))
				add(&StateStmt{ID: id, Note: &StateNote{Position: position, Text: noteText}})
			} else {
				if toks.types[i] != tokNoteText {
					fail("'NOTE_TEXT', 'left_of', 'right_of'")
				}
				i++
				expect(tokAs)
				expect(tokID)
				add(StringStmt(keyword))
			}
		case tokDirectionTB, tokDirectionBT, tokDirectionRL, tokDirectionLR:
			value := directions[t-tokDirectionTB]
			i++
			db.setDirection(value)
			add(&DirectionStmt{Value: value})
		case tokAccTitle:
			i++
			value := jsstr.Trim(expect(tokAccTitleValue))
			db.setAccTitle(value)
			add(StringStmt(value))
		case tokAccDescr:
			i++
			value := jsstr.Trim(expect(tokAccDescrValue))
			db.setAccDescription(value)
			add(StringStmt(value))
		case tokAccDescrMultilineValue:
			value := jsstr.Trim(toks.texts[i])
			i++
			db.setAccDescription(value)
			add(StringStmt(value))
		case tokClick:
			i++
			id := idStatement()
			var urlStr, tooltip string
			if toks.types[i] == tokHref {
				i++
				urlStr = expect(tokString)
			} else {
				if toks.types[i] != tokString {
					fail("'STRING', 'HREF'")
				}
				urlStr = toks.texts[i]
				i++
				tooltip = expect(tokString)
			}
			expect(tokNL)
			add(&ClickStmt{ID: id, URL: urlStr, Tooltip: tooltip})
		case tokClassDef:
			i++
			id := jsstr.Trim(expect(tokClassDefID))
			classes := jsstr.Trim(expect(tokClassDefStyleOpts))
			add(&ClassDefStmt{ID: id, Classes: classes})
		case tokStyle:
			i++
			id := jsstr.Trim(expect(tokStyleIDs))
			styleClass := jsstr.Trim(expect(tokStyleDefStyleOpts))
			add(&StyleStmt{ID: id, StyleClass: styleClass})
		case tokClass:
			i++
			id := jsstr.Trim(expect(tokClassEntityIDs))
			styleClass := jsstr.Trim(expect(tokStyleClass))
			add(&ApplyClassStmt{ID: id, StyleClass: styleClass})
		case tokStructStop:
			if len(outer) == 0 {
				fail("'$end', " + statementExpected)
			}
			i++
			// Store the finalized inner slice back onto its owning StateStmt!
			owner := outerOwners[len(outerOwners)-1]
			outerOwners = outerOwners[:len(outerOwners)-1]
			owner.Doc = doc
			doc = outer[len(outer)-1]
			outer = outer[:len(outer)-1]
		case tokEnd:
			if len(outer) > 0 {
				fail("'STRUCT_STOP', " + statementExpected)
			}
			db.setRootDoc(doc)
			return doc
		default:
			if len(outer) > 0 {
				fail("'STRUCT_STOP', " + statementExpected)
			}
			fail("'$end', " + statementExpected)
		}
	}
}
