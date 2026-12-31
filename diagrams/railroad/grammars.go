package railroad

import (
	"math"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// ==================== IR (railroad-beta) ====================

const (
	irKeyword = iota
	irNonterminal
	irZeroOrMore
	irOneOrMore
	irSequence
	irOptional
	irTerminal
	irSpecial
	irChoice
	irEquals
	irSemicolon
	irOpen
	irComma
	irClose
	irTitle
	irAccTitle
	irAccDescr
	irID
	irString
)

var irIDTok = idTok("RR_ID")

func irWord(name string) *common.TokenType { return litTok(name, irIDTok) }

var irTokens = func() []*common.TokenType {
	list := []*common.TokenType{
		openingTok("railroad-beta", irIDTok),
		irWord("nonterminal"),
		irWord("zeroOrMore"),
		irWord("oneOrMore"),
		irWord("sequence"),
		irWord("optional"),
		irWord("terminal"),
		irWord("special"),
		irWord("choice"),
		litTok("="),
		litTok(";"),
		litTok("("),
		litTok(","),
		litTok(")"),
		titleToken(`\w-`),
		tokAccTitle,
		tokAccDescr,
		irIDTok,
		quotedTok("RR_STRING"),
	}
	list = append(list, hiddenTokens("RR")...)
	list = append(list, &common.TokenType{Name: "RR_BLOCK_COMMENT", Pattern: reBlockCmt, Hidden: true, First: "/", Opener: reBlockOpen})
	return list
}()

func parseIr(src string, origin *srcpos.Origin) (parsedGrammar, error) {
	argument := func(r *common.Reader) string {
		r.I++
		r.Expect(irOpen)
		val := unescapeStr(r.Expect(irString))
		r.Expect(irClose)
		return val
	}
	type frame struct {
		kind int
		kids []*Node
	}
	expr := func(r *common.Reader) *Node {
		var open []frame
		for {
			var leaf *Node
			switch r.Kind() {
			case irTerminal:
				leaf = terminalNode(argument(r))
			case irNonterminal:
				leaf = nonterminalNode(argument(r))
			case irSpecial:
				leaf = specialNode(argument(r))
			case irSequence, irChoice, irOptional, irOneOrMore, irZeroOrMore:
				k := r.Kind()
				r.I++
				r.Expect(irOpen)
				open = append(open, frame{kind: k})
				continue
			default:
				r.Fail("an expression")
			}
			val := leaf
			for {
				if len(open) == 0 {
					return val
				}
				top := &open[len(open)-1]
				if top.kind == irOptional || top.kind == irOneOrMore || top.kind == irZeroOrMore {
					r.Expect(irClose)
					switch top.kind {
					case irOptional:
						val = optionalNode(val)
					case irOneOrMore:
						val = repetitionNode(val, 1, math.Inf(1))
					default:
						val = repetitionNode(val, 0, math.Inf(1))
					}
					open = open[:len(open)-1]
				} else {
					top.kids = append(top.kids, val)
					if r.Accept(irComma) {
						break
					}
					r.Expect(irClose)
					if top.kind == irSequence {
						val = sequenceNode(top.kids)
					} else {
						val = choiceNode(top.kids)
					}
					open = open[:len(open)-1]
				}
			}
		}
	}
	return parseGrammar(src, irTokens, irTitle, unescapeStr, origin, func(r *common.Reader) Rule {
		name := r.Expect(irID)
		r.Expect(irEquals)
		def := expr(r)
		r.Expect(irSemicolon)
		return Rule{Name: name, Definition: def}
	})
}

// ==================== EBNF (railroad-ebnf-beta) ====================

const (
	ebnfKeyword = iota
	ebnfDefines
	ebnfEquals
	ebnfSemicolon
	ebnfBar
	ebnfComma
	ebnfGroup
	ebnfGroupEnd
	ebnfOption
	ebnfOptionEnd
	ebnfRepeat
	ebnfRepeatEnd
	ebnfQuestion
	ebnfStar
	ebnfPlus
	ebnfMinus
	ebnfTitle
	ebnfAccTitle
	ebnfAccDescr
	ebnfID
	ebnfString
	ebnfSpecial
)

func ebnfSpecialSeq(src string, at, _ int) int {
	if src[at] != '?' {
		return -1
	}
	solid := false
	for i := at + 1; i < len(src); i += max(1, jsstr.SpaceAt(src, i)) {
		c := src[i]
		if c == '?' {
			if solid {
				return i + 1
			}
			return -1
		}
		if c == ';' {
			return -1
		}
		if jsstr.SpaceAt(src, i) == 0 {
			solid = true
		}
	}
	return -1
}

var (
	reISOCmt   = jsstr.Regexp(`^\(\*[\s\S]*?\*\)`)
	reISOOpen  = jsstr.Regexp(`^\(\*`)
	ebnfIDTok  = idTok("EBNF_ID")
	ebnfSpecT  = &common.TokenType{Name: "EBNF_SPECIAL_SEQUENCE", First: "?", Match: ebnfSpecialSeq}
	ebnfHidden = hiddenTokens("EBNF")
	ebnfISOCmt = &common.TokenType{Name: "EBNF_ISO_COMMENT", Pattern: reISOCmt, Hidden: true, First: "(", Opener: reISOOpen}
)

var ebnfTokens = func() []*common.TokenType {
	list := []*common.TokenType{
		openingTok("railroad-ebnf-beta", ebnfIDTok),
		litTok("::="),
		litTok("="),
		litTok(";"),
		litTok("|"),
		litTok(","),
		litTok("(", ebnfISOCmt),
		litTok(")"),
		litTok("["),
		litTok("]"),
		litTok("{"),
		litTok("}"),
		litTok("?", ebnfSpecT),
		litTok("*"),
		litTok("+"),
		litTok("-", ebnfHidden[1]),
		titleToken(`\w-`),
		tokAccTitle,
		tokAccDescr,
		ebnfIDTok,
		quotedTok("EBNF_STRING"),
		ebnfSpecT,
	}
	list = append(list, ebnfHidden...)
	list = append(list,
		&common.TokenType{Name: "EBNF_BLOCK_COMMENT", Pattern: reBlockCmt, Hidden: true, First: "/", Opener: reBlockOpen},
		ebnfISOCmt,
	)
	return list
}()

func parseEbnf(src string, origin *srcpos.Origin) (parsedGrammar, error) {
	type ebnfPostfix struct {
		kind   int // ebnfQuestion, ebnfStar, ebnfPlus, ebnfMinus
		except *Node
	}
	type ebnfTerm struct {
		base      *Node
		postfixes []ebnfPostfix
	}
	buildTerm := func(t ebnfTerm) *Node {
		res := t.base
		for _, pf := range t.postfixes {
			switch pf.kind {
			case ebnfQuestion:
				res = optionalNode(res)
			case ebnfMinus:
				res = &Node{Type: NodeSequence, Elements: []*Node{res, terminalNode("-"), pf.except}}
			case ebnfPlus:
				res = repetitionNode(res, 1, math.Inf(1))
			default:
				res = repetitionNode(res, 0, math.Inf(1))
			}
		}
		return res
	}
	type ebnfSeq struct {
		terms []ebnfTerm
	}
	type ebnfFrame struct {
		alts    []*ebnfSeq
		seq     *ebnfSeq
		hasTerm bool
		bracket int // ebnfGroup, ebnfOption, ebnfRepeat
		close   int
		except  bool
	}
	newFrame := func(bracket, closeTok int, except bool) ebnfFrame {
		s := &ebnfSeq{}
		return ebnfFrame{alts: []*ebnfSeq{s}, seq: s, bracket: bracket, close: closeTok, except: except}
	}
	buildChoice := func(alts []*ebnfSeq) *Node {
		nodes := make([]*Node, len(alts))
		for i, s := range alts {
			els := make([]*Node, len(s.terms))
			for j, t := range s.terms {
				els[j] = buildTerm(t)
			}
			nodes[i] = sequenceNode(els)
		}
		return choiceNode(nodes)
	}
	definition := func(r *common.Reader) *Node {
		var stack []ebnfFrame
		top := newFrame(-1, -2, false)
		except := false
		for {
			var primary *Node
			k := r.Kind()
			switch k {
			case ebnfString:
				primary = terminalNode(unescapeStr(r.Take()))
			case ebnfID:
				primary = nonterminalNode(r.Take())
			case ebnfSpecial:
				s := r.Take()
				primary = specialNode(jsstr.Trim(s[1 : len(s)-1]))
			case ebnfGroup, ebnfOption, ebnfRepeat:
				r.I++
				stack = append(stack, top)
				top = newFrame(k, k+1, except)
				except = false
				continue
			default:
				r.Fail("a terminal, a name, or an opening bracket")
			}
			for {
				if except {
					last := &top.seq.terms[len(top.seq.terms)-1]
					last.postfixes = append(last.postfixes, ebnfPostfix{kind: ebnfMinus, except: primary})
					except = false
				} else {
					top.seq.terms = append(top.seq.terms, ebnfTerm{base: primary})
					top.hasTerm = true
				}
				last := &top.seq.terms[len(top.seq.terms)-1]
				for {
					pk := r.Kind()
					if pk == ebnfQuestion || pk == ebnfStar || pk == ebnfPlus {
						r.Take()
						last.postfixes = append(last.postfixes, ebnfPostfix{kind: pk})
					} else {
						break
					}
				}
				nk := r.Kind()
				if nk == top.close {
					r.I++
					inner := buildChoice(top.alts)
					switch top.bracket {
					case ebnfOption:
						primary = optionalNode(inner)
					case ebnfRepeat:
						primary = repetitionNode(inner, 0, math.Inf(1))
					default:
						primary = inner
					}
					except = top.except
					top = stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					continue
				}
				if nk == ebnfMinus {
					r.I++
					except = true
				} else if nk == ebnfComma {
					r.I++
				} else if nk == ebnfBar {
					r.I++
					top.seq = &ebnfSeq{}
					top.alts = append(top.alts, top.seq)
				} else if nk != ebnfString && nk != ebnfID && nk != ebnfSpecial && nk != ebnfGroup && nk != ebnfOption && nk != ebnfRepeat {
					if len(stack) == 0 {
						return buildChoice(top.alts)
					}
					r.Fail("token of type '" + ebnfTokens[top.close].Name + "'")
				}
				break
			}
		}
	}
	return parseGrammar(src, ebnfTokens, ebnfTitle, unescapeStr, origin, func(r *common.Reader) Rule {
		name := r.Expect(ebnfID)
		if !r.Accept(ebnfEquals) {
			r.Expect(ebnfDefines)
		}
		def := definition(r)
		r.Expect(ebnfSemicolon)
		return Rule{Name: name, Definition: def}
	})
}

// ==================== ABNF (railroad-abnf-beta) ====================

const (
	abnfKeyword = iota
	abnfEquals
	abnfSemicolon
	abnfSlash
	abnfGroup
	abnfGroupEnd
	abnfOption
	abnfOptionEnd
	abnfTitle
	abnfAccTitle
	abnfAccDescr
	abnfName
	abnfString
	abnfNumber
	abnfRepeat
	abnfExact
)

var (
	reAbnfName   = jsstr.Regexp(`^[A-Za-z][A-Za-z0-9-]*`)
	reAbnfCmt    = jsstr.Regexp(`^;[^\n\r]*`)
	reAbnfStr    = jsstr.Regexp(`^"[^"]*"`)
	reAbnfNumVal = jsstr.Regexp(`^%[xXdDbB][0-9A-Fa-f]+(?:-[0-9A-Fa-f]+|\.[0-9A-Fa-f]+)*`)
	reAbnfRepeat = jsstr.Regexp(`^[0-9]*\*[0-9]*`)
	reAbnfExact  = jsstr.Regexp(`^[0-9]+`)
	abnfNameTok  = &common.TokenType{Name: "ABNF_RULENAME", Pattern: reAbnfName, First: letters}
	abnfCmtTok   = &common.TokenType{Name: "ABNF_COMMENT", Pattern: reAbnfCmt, Hidden: true, First: ";"}
)

var abnfTokens = func() []*common.TokenType {
	list := []*common.TokenType{
		openingTok("railroad-abnf-beta", abnfNameTok),
		litTok("="),
		litTok(";", abnfCmtTok),
		litTok("/"),
		litTok("("),
		litTok(")"),
		litTok("["),
		litTok("]"),
		titleToken(`A-Za-z0-9-`),
		tokAccTitle,
		tokAccDescr,
		abnfNameTok,
		{Name: "ABNF_STRING", Pattern: reAbnfStr, First: `"`},
		{Name: "ABNF_NUMVAL", Pattern: reAbnfNumVal, First: "%"},
		{Name: "ABNF_REPEAT", Pattern: reAbnfRepeat, First: "0123456789*"},
		{Name: "ABNF_EXACT_REPEAT", Pattern: reAbnfExact, First: "0123456789"},
	}
	list = append(list, hiddenTokens("ABNF")...)
	list = append(list, abnfCmtTok)
	return list
}()

func parseAbnf(src string, origin *srcpos.Origin) (parsedGrammar, error) {
	applyRepeat := func(el *Node, repeat string) *Node {
		if repeat == "" {
			return el
		}
		star := strings.IndexByte(repeat, '*')
		exact := star == -1
		minV := 0
		if star > 0 || exact {
			part := repeat
			if star > 0 {
				part = repeat[:star]
			}
			minV, _ = strconv.Atoi(part)
		}
		maxV := math.Inf(1)
		if exact {
			maxV = float64(minV)
		} else if star < len(repeat)-1 {
			v, _ := strconv.Atoi(repeat[star+1:])
			maxV = float64(v)
		}
		if minV == 0 && maxV == 1 {
			return optionalNode(el)
		}
		return repetitionNode(el, minV, maxV)
	}
	type abnfFrame struct {
		alts    [][]*Node
		concat  []*Node
		bracket int
		close   int
		repeat  string
	}
	newFrame := func(bracket, closeTok int, repeat string) abnfFrame {
		return abnfFrame{alts: [][]*Node{nil}, bracket: bracket, close: closeTok, repeat: repeat}
	}
	buildAlt := func(alts [][]*Node) *Node {
		nodes := make([]*Node, len(alts))
		for i, c := range alts {
			nodes[i] = sequenceNode(c)
		}
		return choiceNode(nodes)
	}
	alternation := func(r *common.Reader) *Node {
		var stack []abnfFrame
		top := newFrame(-1, -2, "")
		for {
			repeat := ""
			if r.Kind() == abnfRepeat || r.Kind() == abnfExact {
				repeat = r.Take()
			}
			var primary *Node
			k := r.Kind()
			switch k {
			case abnfString:
				s := r.Take()
				primary = terminalNode(s[1 : len(s)-1])
			case abnfNumber:
				primary = terminalNode(r.Take())
			case abnfName:
				primary = nonterminalNode(r.Take())
			case abnfGroup, abnfOption:
				r.I++
				stack = append(stack, top)
				top = newFrame(k, k+1, repeat)
				continue
			default:
				r.Fail("a string, a number, a name, or an opening bracket")
			}
			for {
				top.alts[len(top.alts)-1] = append(top.alts[len(top.alts)-1], applyRepeat(primary, repeat))
				nk := r.Kind()
				if nk == top.close {
					r.I++
					inner := buildAlt(top.alts)
					if top.bracket == abnfOption {
						primary = optionalNode(inner)
					} else {
						primary = inner
					}
					repeat = top.repeat
					top = stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					continue
				}
				if nk == abnfSlash {
					r.I++
					top.alts = append(top.alts, nil)
				} else if nk != abnfString && nk != abnfNumber && nk != abnfName && nk != abnfGroup && nk != abnfOption && nk != abnfRepeat && nk != abnfExact {
					if len(stack) == 0 {
						return buildAlt(top.alts)
					}
					r.Fail("token of type '" + abnfTokens[top.close].Name + "'")
				}
				break
			}
		}
	}
	return parseGrammar(src, abnfTokens, abnfTitle, func(s string) string { return s[1 : len(s)-1] }, origin, func(r *common.Reader) Rule {
		name := r.Expect(abnfName)
		r.Expect(abnfEquals)
		def := alternation(r)
		r.Expect(abnfSemicolon)
		return Rule{Name: name, Definition: def}
	})
}

// ==================== PEG (railroad-peg-beta) ====================

const (
	pegKeyword = iota
	pegArrow
	pegSemicolon
	pegSlash
	pegAnd
	pegNot
	pegQuestion
	pegStar
	pegPlus
	pegGroup
	pegGroupEnd
	pegDot
	pegTitle
	pegAccTitle
	pegAccDescr
	pegID
	pegString
)

var (
	rePegLineCmt = jsstr.Regexp(`^#[^\n\r]*`)
	pegIDTok     = idTok("PEG_ID")
)

var pegTokens = func() []*common.TokenType {
	list := []*common.TokenType{
		openingTok("railroad-peg-beta", pegIDTok),
		litTok("<-"),
		litTok(";"),
		litTok("/"),
		litTok("&"),
		litTok("!"),
		litTok("?"),
		litTok("*"),
		litTok("+"),
		litTok("("),
		litTok(")"),
		litTok("."),
		titleToken(`\w-`),
		tokAccTitle,
		tokAccDescr,
		pegIDTok,
		quotedTok("PEG_STRING"),
	}
	list = append(list, hiddenTokens("PEG")...)
	list = append(list, &common.TokenType{Name: "PEG_LINE_COMMENT", Pattern: rePegLineCmt, Hidden: true, First: "#"})
	return list
}()

func pegLabel(n *Node) string {
	switch n.Type {
	case NodeTerminal:
		return `"` + n.Value + `"`
	case NodeNonTerminal:
		return n.Name
	case NodeSpecial:
		return n.Text
	default:
		return "(...)"
	}
}

func parsePeg(src string, origin *srcpos.Origin) (parsedGrammar, error) {
	type pegFrame struct {
		alts [][]*Node
		op   string
	}
	buildChoice := func(alts [][]*Node) *Node {
		nodes := make([]*Node, len(alts))
		for i, s := range alts {
			nodes[i] = sequenceNode(s)
		}
		return choiceNode(nodes)
	}
	definition := func(r *common.Reader) *Node {
		var stack []pegFrame
		top := pegFrame{alts: [][]*Node{nil}}
		for {
			op := ""
			if r.Kind() == pegAnd || r.Kind() == pegNot {
				op = r.Take()
			}
			var primary *Node
			switch r.Kind() {
			case pegString:
				primary = terminalNode(unescapeStr(r.Take()))
			case pegID:
				primary = nonterminalNode(r.Take())
			case pegDot:
				primary = specialNode(r.Take())
			case pegGroup:
				r.I++
				stack = append(stack, top)
				top = pegFrame{alts: [][]*Node{nil}, op: op}
				continue
			default:
				r.Fail("a literal, a name, a dot, or an opening parenthesis")
			}
			for {
				el := primary
				if r.Kind() == pegQuestion || r.Kind() == pegStar || r.Kind() == pegPlus {
					sf := r.Take()
					switch sf {
					case "?":
						el = optionalNode(el)
					case "+":
						el = repetitionNode(el, 1, math.Inf(1))
					default:
						el = repetitionNode(el, 0, math.Inf(1))
					}
				}
				if op != "" {
					el = specialNode(op + pegLabel(el))
				}
				top.alts[len(top.alts)-1] = append(top.alts[len(top.alts)-1], el)
				nk := r.Kind()
				if nk == pegGroupEnd && len(stack) > 0 {
					r.I++
					primary = buildChoice(top.alts)
					op = top.op
					top = stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					continue
				}
				if nk == pegSlash {
					r.I++
					top.alts = append(top.alts, nil)
				} else if nk != pegAnd && nk != pegNot && nk != pegString && nk != pegID && nk != pegDot && nk != pegGroup {
					if len(stack) == 0 {
						return buildChoice(top.alts)
					}
					r.Fail("token of type ')'")
				}
				break
			}
		}
	}
	return parseGrammar(src, pegTokens, pegTitle, unescapeStr, origin, func(r *common.Reader) Rule {
		name := r.Expect(pegID)
		r.Expect(pegArrow)
		def := definition(r)
		r.Expect(pegSemicolon)
		return Rule{Name: name, Definition: def}
	})
}
