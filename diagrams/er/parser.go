package er

import (
	"slices"
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

var cardinalityMap = map[int]Cardinality{
	tokZeroOrOne:  CardZeroOrOne,
	tokZeroOrMore: CardZeroOrMore,
	tokOneOrMore:  CardOneOrMore,
	tokOnlyOne:    CardOnlyOne,
	tokMDParent:   CardMDParent,
}

var erDirections = [4]string{"TB", "BT", "RL", "LR"}

const (
	erNameExpected  = "'UNICODE_TEXT', 'NUM', 'ENTITY_NAME', 'DECIMAL_NUM', 'ENTITY_ONE'"
	erCardsExpected = "'ZERO_OR_ONE', 'ZERO_OR_MORE', 'ONE_OR_MORE', 'ONLY_ONE', 'MD_PARENT'"
	erLineExpected  = "'EOF', 'NEWLINE', 'title', 'acc_title', 'acc_descr', 'acc_descr_multiline_value', 'SUBGRAPH', 'direction_tb', " +
		"'direction_bt', 'direction_rl', 'direction_lr', 'CLASSDEF', 'CLASS', 'STYLE', " +
		erNameExpected
)

type erFrame struct {
	id    string
	title string
	list  []docItem
}

// parseEr parses ER diagram source into db.
func parseEr(src string, db *Model, origin *srcpos.Origin) {
	stream := tokenize(src)
	types, texts, starts := stream.types, stream.texts, stream.starts
	i := 0

	fail := func(expected string) {
		t := types[i]
		if t == tokError {
			perr.Throw(perr.SyntaxError(origin, "er", src, starts[i], "", true))
		}
		got := tokenNames[t]
		if t == tokChar {
			got = texts[i]
		}
		perr.Throw(perr.SyntaxError(origin, "er", src, starts[i], "Expecting "+expected+", got '"+got+"'", false))
	}

	expect := func(typ int) string {
		if types[i] != typ {
			fail("'" + tokenNames[typ] + "'")
		}
		s := texts[i]
		i++
		return s
	}

	separator := func() {
		t := types[i]
		if t != tokNewline && t != tokSemi && t != tokEOF {
			fail("'EOF', 'NEWLINE', 'SEMI'")
		}
		i++
	}

	isName := func(t int) bool {
		return t == tokUnicodeText || t == tokEntityName || t == tokNum || t == tokDecimalNum || t == tokEntityOne
	}

	entityName := func() string {
		t := types[i]
		if !isName(t) {
			fail(erNameExpected)
		}
		s := texts[i]
		i++
		if t == tokEntityName {
			return s[1 : len(s)-1]
		}
		return s
	}

	idList := func() []string {
		var ids []string
		for {
			t := types[i]
			if t != tokUnicodeText && t != tokStyleText {
				fail("'UNICODE_TEXT', 'STYLE_TEXT'")
			}
			ids = append(ids, texts[i])
			i++
			if types[i] != tokComma {
				return ids
			}
			i++
		}
	}

	isStyleComponent := func(t int) bool {
		return t == tokStyleText || t == tokNum || t == tokColon || t == tokBrkt
	}

	stylesOpt := func() []string {
		var styles []string
		for {
			if !isStyleComponent(types[i]) {
				fail("'STYLE_TEXT', 'COLON', 'NUM', 'BRKT'")
			}
			var sb strings.Builder
			sb.WriteString(texts[i])
			i++
			for isStyleComponent(types[i]) {
				sb.WriteString(texts[i])
				i++
			}
			styles = append(styles, sb.String())
			if types[i] != tokComma {
				return styles
			}
			i++
		}
	}

	relSpec := func() RelSpec {
		cardB := cardinalityMap[types[i]]
		i++
		r := types[i]
		if r != tokIdentifying && r != tokNonIdentifying {
			fail("'NON_IDENTIFYING', 'IDENTIFYING'")
		}
		relType := IdentNonIdentifying
		if r == tokIdentifying {
			relType = IdentIdentifying
		}
		i++
		cardA, ok := cardinalityMap[types[i]]
		if !ok {
			fail(erCardsExpected)
		}
		i++
		return RelSpec{CardA: cardA, RelType: relType, CardB: cardB}
	}

	role := func() string {
		t := types[i]
		if t != tokWord && t != tokEntityName && t != tokUnicodeText {
			fail("'UNICODE_TEXT', 'ENTITY_NAME', 'WORD'")
		}
		s := texts[i]
		i++
		if t == tokUnicodeText {
			return s
		}
		return s[1 : len(s)-1]
	}

	isChar := func(ch string) bool {
		return types[i] == tokChar && texts[i] == ch
	}

	attributes := func() []parsedAttribute {
		var list []parsedAttribute
		for {
			typ := expect(tokAttributeWord)
			if isChar("?") {
				typ += texts[i]
				i++
			}
			if types[i] != tokAttributeWord {
				if strings.HasSuffix(typ, "?") {
					fail("'ATTRIBUTE_WORD'")
				} else {
					fail("'ATTRIBUTE_WORD', '?'")
				}
			}
			attr := parsedAttribute{Type: typ, Name: texts[i]}
			i++
			if types[i] == tokAttributeKey {
				keys := []string{texts[i]}
				i++
				for isChar(",") {
					i++
					keys = append(keys, expect(tokAttributeKey))
				}
				attr.Keys = keys
			}
			if types[i] == tokComment {
				s := texts[i]
				i++
				attr.Comment = s[1 : len(s)-1]
			}
			list = append(list, attr)
			if types[i] == tokBlockStop {
				break
			}
		}
		slices.Reverse(list)
		return list
	}

	block := func() []parsedAttribute {
		if types[i] != tokBlockStart {
			return nil
		}
		i++
		if types[i] == tokBlockStop {
			i++
			return nil
		}
		list := attributes()
		i++
		return list
	}

	entityStatement := func() []string {
		a := entityName()
		t := types[i]
		if t == tokSQS {
			i++
			alias := entityName()
			expect(tokSQE)
			var classes []string
			if types[i] == tokStyleSeparator {
				i++
				classes = idList()
			}
			attrs := block()
			db.addEntity(a, alias)
			if len(attrs) > 0 {
				db.addAttributes(a, attrs)
			}
			if len(classes) > 0 {
				db.setClass([]string{a}, classes)
			}
			return []string{a}
		}
		var classes []string
		if t == tokStyleSeparator {
			i++
			classes = idList()
			t = types[i]
		}
		if _, isCard := cardinalityMap[t]; isCard {
			spec := relSpec()
			b := entityName()
			var classesB []string
			if types[i] == tokStyleSeparator {
				i++
				classesB = idList()
			}
			expect(tokColon)
			label := role()
			db.addEntity(a, "")
			db.addEntity(b, "")
			db.addRelationship(a, label, b, spec)
			if len(classes) > 0 {
				db.setClass([]string{a}, classes)
			}
			if len(classesB) > 0 {
				db.setClass([]string{b}, classesB)
			}
			return []string{a, b}
		}
		attrs := block()
		db.addEntity(a, "")
		if len(attrs) > 0 {
			db.addAttributes(a, attrs)
		}
		if len(classes) > 0 {
			db.setClass([]string{a}, classes)
		}
		return []string{a}
	}

	expect(tokErDiagram)
	frames := []*erFrame{{}}
	frame := frames[0]
	nested := false

	for {
		t := types[i]
		switch t {
		case tokNewline:
			i++
		case tokEOF:
			i++
			if nested {
				fail("'END', " + erLineExpected)
			}
			return
		case tokEndKw:
			if !nested {
				fail(erLineExpected)
			}
			i++
			id := db.addSubGraph(frame.id, frame.list, frame.title, "")
			frames = frames[:len(frames)-1]
			frame = frames[len(frames)-1]
			nested = len(frames) > 1
			if nested {
				frame.list = append(frame.list, docItem{Text: id})
			}
		case tokSubgraph:
			i++
			id := entityName()
			title := id
			if types[i] == tokSQS {
				i++
				title = entityName()
				for isName(types[i]) {
					title += " " + entityName()
				}
				expect(tokSQE)
			}
			separator()
			frame = &erFrame{id: id, title: title}
			frames = append(frames, frame)
			nested = true
		case tokAccTitle:
			i++
			val := jsstr.Trim(expect(tokAccTitleValue))
			db.setAccTitle(val)
			if nested {
				frame.list = append(frame.list, docItem{Text: val})
			}
		case tokAccDescr:
			i++
			val := jsstr.Trim(expect(tokAccDescrValue))
			db.setAccDescription(val)
			if nested {
				frame.list = append(frame.list, docItem{Text: val})
			}
		case tokAccDescrMultilineValue:
			val := jsstr.Trim(texts[i])
			i++
			db.setAccDescription(val)
			if nested {
				frame.list = append(frame.list, docItem{Text: val})
			}
		case tokDirectionTB, tokDirectionBT, tokDirectionRL, tokDirectionLR:
			i++
			val := erDirections[t-tokDirectionTB]
			if nested {
				frame.list = append(frame.list, docItem{IsDir: true, Dir: val})
			} else {
				db.setDirection(val)
			}
		case tokClassDef:
			kw := texts[i]
			i++
			ids := idList()
			styles := stylesOpt()
			separator()
			db.addClass(ids, styles)
			if nested {
				frame.list = append(frame.list, docItem{Text: kw})
			}
		case tokClass:
			kw := texts[i]
			i++
			ids := idList()
			db.setClass(ids, idList())
			if nested {
				frame.list = append(frame.list, docItem{Text: kw})
			}
		case tokStyle:
			kw := texts[i]
			i++
			ids := idList()
			styles := stylesOpt()
			separator()
			db.addCSSStyles(ids, styles)
			if nested {
				frame.list = append(frame.list, docItem{Text: kw})
			}
		default:
			if !isName(t) {
				if nested {
					fail("'END', " + erLineExpected)
				} else {
					fail(erLineExpected)
				}
			}
			names := entityStatement()
			if nested {
				for _, name := range names {
					frame.list = append(frame.list, docItem{Text: name})
				}
			}
		}
	}
}
