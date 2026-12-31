package c4

import (
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

var c4Kinds = [...]string{
	"person",
	"external_person",
	"system",
	"system_db",
	"system_queue",
	"external_system",
	"external_system_db",
	"external_system_queue",
	"container",
	"container_db",
	"container_queue",
	"external_container",
	"external_container_db",
	"external_container_queue",
	"component",
	"component_db",
	"component_queue",
	"external_component",
	"external_component_db",
	"external_component_queue",
}

var (
	c4RelTypes  = [...]string{"rel", "birel", "rel_u", "rel_d", "rel_l", "rel_r", "rel_b", "rel"}
	c4NodeTypes = [...]string{"node", "nodeL", "nodeR"}
)

const (
	c4Headers    = "'direction_tb', 'direction_bt', 'direction_rl', 'direction_lr', 'C4_CONTEXT', 'C4_CONTAINER', 'C4_COMPONENT', 'C4_DYNAMIC', 'C4_DEPLOYMENT'"
	c4Attributes = "'STR', 'STR_KEY', 'ATTRIBUTE', 'ATTRIBUTE_EMPTY'"
)

const (
	pItem = iota
	pDiagram
	pItemOrEnd
	pAfterOther
	pAfterDiagram
)

func isOther(t int) bool {
	return t == tokTitle || t == tokAccDescription || t == tokAccTitle || t == tokAccDescr || t == tokAccDescrMultilineValue
}

func isDiagram(t int) bool {
	return t >= tokPERSON && t <= tokUpdateLayoutConfig
}

// parseC4 parses a C4 diagram source string into db.
func parseC4(src string, db *Model, origin *srcpos.Origin) {
	toks := tokenize(src)
	i := 0

	text := func(at int) string {
		return src[toks.starts[at]:toks.ends[at]]
	}
	fail := func(expected string) {
		t := toks.types[i]
		if t == tokERROR {
			perr.Throw(perr.SyntaxError(origin, "c4", src, toks.starts[i], "", true))
		}
		perr.Throw(perr.SyntaxError(origin, "c4", src, toks.starts[i], "Expecting "+expected+", got '"+tokenNames[t]+"'", false))
	}
	expect := func(typ int) {
		if toks.types[i] != typ {
			fail("'" + tokenNames[typ] + "'")
		}
		i++
	}

	attributes := func() []c4Attr {
		var attrs []c4Attr
		for {
			t := toks.types[i]
			switch t {
			case tokSTR:
				attrs = append(attrs, c4Attr{Str: jsstr.Trim(text(i))})
				i++
			case tokAttributeEmpty:
				attrs = append(attrs, c4Attr{Str: ""})
				i++
			case tokStrKey:
				i++
				if toks.types[i] != tokStrValue {
					fail("'STR_VALUE'")
				}
				attrs = append(attrs, c4Attr{
					IsNamed: true,
					Named: C4Named{
						Key:   jsstr.Trim(text(i - 1)),
						Value: jsstr.Trim(text(i)),
					},
				})
				i++
			default:
				if len(attrs) == 0 {
					fail(c4Attributes)
				}
				return attrs
			}
		}
	}

	other := func(t int) {
		switch t {
		case tokTitle:
			db.setTitle(jsstr.From(text(i), 6))
			i++
		case tokAccDescription:
			db.setAccDescription(jsstr.From(text(i), 15))
			i++
		case tokAccDescrMultilineValue:
			db.setAccDescription(jsstr.Trim(text(i)))
			i++
		default:
			i++
			if t == tokAccTitle {
				if toks.types[i] != tokAccTitleValue {
					fail("'acc_title_value'")
				}
				db.setTitle(jsstr.Trim(text(i)))
				i++
			} else {
				if toks.types[i] != tokAccDescrValue {
					fail("'acc_descr_value'")
				}
				db.setAccDescription(jsstr.Trim(text(i)))
				i++
			}
		}
	}

	spliceAttr := func(attrs []c4Attr, idx int, val string) []c4Attr {
		if idx > len(attrs) {
			idx = len(attrs)
		}
		attrs = append(attrs, c4Attr{})
		copy(attrs[idx+1:], attrs[idx:])
		attrs[idx] = c4Attr{Str: val}
		return attrs
	}

	diagram := func(t int) bool {
		i++
		attrs := attributes()
		switch {
		case t <= tokSystemExtQueue:
			db.addPersonOrSystem(c4Kinds[t-tokPERSON], attrs)
		case t <= tokContainerExtQueue:
			db.addContainer(c4Kinds[t-tokPERSON], attrs)
		case t <= tokComponentExtQueue:
			db.addComponent(c4Kinds[t-tokPERSON], attrs)
		case t <= tokNodeR:
			switch t {
			case tokEnterpriseBoundary:
				attrs = spliceAttr(attrs, 2, "ENTERPRISE")
			case tokSystemBoundary:
				attrs = spliceAttr(attrs, 2, "SYSTEM")
			case tokContainerBoundary:
				attrs = spliceAttr(attrs, 2, "CONTAINER")
			}
			if t >= tokNODE {
				db.addDeploymentNode(c4NodeTypes[t-tokNODE], attrs)
			} else if t == tokContainerBoundary {
				db.addContainerBoundary(attrs)
			} else {
				db.addPersonOrSystemBoundary(attrs, "system")
			}
			if toks.types[i] == tokLBRACE {
				i++
				expect(tokNEWLINE)
			} else if toks.types[i] == tokNEWLINE {
				i++
				expect(tokLBRACE)
				if toks.types[i] == tokNEWLINE {
					i++
				}
			} else {
				fail("'NEWLINE', 'LBRACE'")
			}
			return true
		case t <= tokRelIndex:
			if t == tokRelIndex && len(attrs) > 0 {
				attrs = attrs[1:]
			}
			db.addRel(c4RelTypes[t-tokREL], attrs)
		case t == tokUpdateElStyle:
			db.updateElStyle(attrs)
		case t == tokUpdateRelStyle:
			db.updateRelStyle(attrs)
		default:
			db.updateLayoutConfig(attrs)
		}
		return false
	}

	header := toks.types[i]
	if header < tokC4Context || header > tokC4Deployment {
		fail(c4Headers)
	}
	i++
	expect(tokNEWLINE)

	depth := 0
	state := pItem
	for {
		t := toks.types[i]
		if state == pAfterOther || state == pAfterDiagram {
			if t == tokNEWLINE {
				i++
				state = pItemOrEnd
				continue
			}
			if state == pAfterOther && isDiagram(t) {
				state = pDiagram
				continue
			}
		} else if isDiagram(t) {
			if diagram(t) {
				depth++
				state = pDiagram
			} else {
				state = pAfterDiagram
			}
			continue
		} else if isOther(t) && state != pDiagram {
			other(t)
			state = pAfterOther
			continue
		} else if state != pItemOrEnd {
			fail("'title', 'accDescription', 'acc_title', 'acc_descr', 'acc_descr_multiline_value', 'PERSON', 'REL'")
		}

		if depth > 0 {
			if t != tokRBRACE {
				fail("'NEWLINE', 'RBRACE'")
			}
			i++
			db.popBoundaryParseStack()
			depth--
			state = pAfterDiagram
		} else {
			if t != tokEOF {
				fail("'NEWLINE', 'EOF'")
			}
			i++
			expect(tokEND)
			db.setC4Type(text(0))
			return
		}
	}
}
