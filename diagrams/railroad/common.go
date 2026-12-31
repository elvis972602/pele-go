// Package railroad implements railroad diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package railroad

import (
	"math"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

// NodeKind identifies the kind of railroad AST node.
type NodeKind int

// Node kinds.
const (
	NodeTerminal NodeKind = iota
	NodeNonTerminal
	NodeSpecial
	NodeSequence
	NodeChoice
	NodeOptional
	NodeRepetition
)

// Node represents a node in the railroad grammar model.
type Node struct {
	Type         NodeKind
	Value        string
	Name         string
	Text         string
	Elements     []*Node
	Alternatives []*Node
	Element      *Node
	Min          int
	Max          float64 // math.Inf(1) when unbounded
}

// Rule is a named grammar rule.
type Rule struct {
	Name       string
	Definition *Node
}

// Model is a parsed railroad diagram.
//
// It corresponds to RailroadModel and RailroadDb in upstream Pele.
type Model struct {
	Notation string
	Title    string
	AccTitle string
	AccDescr string
	Rules    []Rule
	byName   map[string]Rule
}

func (m *Model) addRule(r Rule) {
	m.Rules = append(m.Rules, r)
	m.byName[r.Name] = r
}

func (n *Node) children() []*Node {
	switch n.Type {
	case NodeSequence:
		return n.Elements
	case NodeChoice:
		return n.Alternatives
	case NodeOptional, NodeRepetition:
		if n.Element != nil {
			return []*Node{n.Element}
		}
	}
	return nil
}

func terminalNode(value string) *Node   { return &Node{Type: NodeTerminal, Value: value} }
func nonterminalNode(name string) *Node { return &Node{Type: NodeNonTerminal, Name: name} }
func specialNode(txt string) *Node      { return &Node{Type: NodeSpecial, Text: txt} }
func optionalNode(el *Node) *Node       { return &Node{Type: NodeOptional, Element: el} }
func repetitionNode(el *Node, minV int, maxV float64) *Node {
	return &Node{Type: NodeRepetition, Element: el, Min: minV, Max: maxV}
}
func sequenceNode(elements []*Node) *Node {
	if len(elements) == 1 {
		return elements[0]
	}
	return &Node{Type: NodeSequence, Elements: elements}
}
func choiceNode(alts []*Node) *Node {
	if len(alts) == 1 {
		return alts[0]
	}
	return &Node{Type: NodeChoice, Alternatives: alts}
}

const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

func accDescrScanner() common.Scanner {
	unclosed := math.MaxInt
	return func(src string, at, _ int) int {
		if !strings.HasPrefix(src[at:], "accDescr") {
			return -1
		}
		n := len(src)
		i := at + 8
		for i < n && (src[i] == ' ' || src[i] == '\t') {
			i++
		}
		if i < n && src[i] == ':' {
			for i++; i < n; i++ {
				c := src[i]
				if c == '\n' || c == '\r' || (c == '%' && i+1 < n && src[i+1] == '%') {
					break
				}
			}
			return i
		}
		i = jsstr.SkipSpace(src, i)
		if i >= n || src[i] != '{' || i >= unclosed {
			return -1
		}
		idx := strings.IndexByte(src[i+1:], '}')
		if idx == -1 {
			unclosed = i
			return -1
		}
		return i + 1 + idx + 1
	}
}

var (
	reAccTitle  = jsstr.Regexp(`^accTitle[\t ]*:(?:[^\n\r]*?%%|[^\n\r]*)`)
	reID        = jsstr.Regexp(`^[A-Z_a-z][\w-]*`)
	reQuoted    = jsstr.Regexp(`^(?:"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')`)
	reWS        = jsstr.Regexp(`^[\t \r\n]+`)
	reBlockCmt  = jsstr.Regexp(`^/\*[\s\S]*?\*/`)
	reBlockOpen = jsstr.Regexp(`^/\*`)
)

func titleToken(wordChars string) *common.TokenType {
	// Go regexp does not support lookahead (?=%%) or (?!...), so use a fast Match scanner.
	reSuffix := jsstr.Regexp(`^[` + wordChars + `]`)
	return &common.TokenType{
		Name:  "TITLE",
		First: "t",
		Match: func(src string, at, _ int) int {
			if !strings.HasPrefix(src[at:], "title") {
				return -1
			}
			i := at + 5
			n := len(src)
			if i < n && (src[i] == '\t' || src[i] == ' ') {
				for i < n && src[i] != '\n' && src[i] != '\r' {
					if src[i] == '%' && i+1 < n && src[i+1] == '%' {
						return i
					}
					i++
				}
				return i
			}
			if i < n && reSuffix.MatchString(src[i:]) {
				return -1
			}
			return i
		},
	}
}

var tokAccTitle = &common.TokenType{
	Name:  "ACC_TITLE",
	First: "a",
	Match: func(src string, at, _ int) int {
		if !strings.HasPrefix(src[at:], "accTitle") {
			return -1
		}
		i := at + 8
		n := len(src)
		for i < n && (src[i] == '\t' || src[i] == ' ') {
			i++
		}
		if i >= n || src[i] != ':' {
			return -1
		}
		for i++; i < n && src[i] != '\n' && src[i] != '\r'; i++ {
			if src[i] == '%' && i+1 < n && src[i+1] == '%' {
				break
			}
		}
		return i
	},
}

var tokAccDescr = &common.TokenType{
	Name:    "ACC_DESCR",
	First:   "a",
	Scanner: accDescrScanner,
}

func litTok(name string, longer ...*common.TokenType) *common.TokenType {
	return &common.TokenType{Name: name, Literal: name, Longer: longer}
}

func openingTok(word string, name *common.TokenType) *common.TokenType {
	kw := common.Keyword(word)
	kw.Longer = []*common.TokenType{name}
	return kw
}

func idTok(name string) *common.TokenType {
	return &common.TokenType{Name: name, Pattern: reID, First: letters + "_"}
}

func quotedTok(name string) *common.TokenType {
	return &common.TokenType{Name: name, Pattern: reQuoted, First: `"'`}
}

func hiddenTokens(prefix string) []*common.TokenType {
	yamlTok := *common.TokYAML
	yamlTok.Name = prefix + "_YAML"
	yamlTok.First = "-"
	dirTok := *common.TokDirective
	dirTok.Name = prefix + "_DIRECTIVE"
	dirTok.First = "\t %"
	cmtTok := *common.TokSingleLineComment
	cmtTok.Name = prefix + "_SINGLE_LINE_COMMENT"
	cmtTok.First = "\t %"
	return []*common.TokenType{
		{Name: prefix + "_WHITESPACE", Pattern: reWS, Hidden: true, First: "\t \r\n"},
		&yamlTok,
		&dirTok,
		&cmtTok,
	}
}

func unescapeStr(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s[1 : len(s)-1]
	}
	end := len(s) - 1
	var b strings.Builder
	for i := 1; i < end; i++ {
		c := s[i]
		if c == '\\' && i+1 < end {
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(s[i])
			}
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

type parsedGrammar struct {
	title    string
	accTitle string
	accDescr string
	rules    []Rule
}

func parseGrammar(
	src string,
	tokTypes []*common.TokenType,
	meta int,
	unquote func(string) string,
	origin *srcpos.Origin,
	parseRule func(r *common.Reader) Rule,
) (parsedGrammar, error) {
	toks, err := common.Tokenize(src, tokTypes, "railroad", origin)
	if err != nil {
		return parsedGrammar{}, err
	}
	var out parsedGrammar
	err = perr.Recover(func() error {
		r := common.NewReader(toks, tokTypes, "railroad", origin)
		r.Expect(0)
		for {
			k := r.Kind()
			if k == meta {
				t := common.TitleValue(r.Take())
				if t == `"` || t == "'" {
					// One quote both opens and closes: upstream takes the title for empty.
					out.title = ""
				} else if len(t) >= 2 && (t[0] == '"' || t[0] == '\'') && t[len(t)-1] == t[0] {
					out.title = unquote(t)
				} else {
					out.title = t
				}
			} else if k == meta+1 {
				out.accTitle = common.AccTitleValue(r.Take())
			} else if k == meta+2 {
				out.accDescr = common.AccDescrValue(r.Take())
			} else {
				break
			}
		}
		for r.Kind() != -1 {
			out.rules = append(out.rules, parseRule(r))
		}
		return nil
	})
	return out, err
}

var (
	reKeyword  = jsstr.Regexp(`(?i)^\s*railroad-(ebnf-|abnf-|peg-)?beta`)
	reLeadWS   = jsstr.Regexp(`^\s+`)
	reLineLead = jsstr.Regexp(`\n\s+`)
)

func notationOf(src string) string {
	m := reKeyword.FindStringSubmatch(src)
	if m == nil {
		return ""
	}
	switch strings.ToLower(m[1]) {
	case "ebnf-":
		return "ebnf"
	case "abnf-":
		return "abnf"
	case "peg-":
		return "peg"
	default:
		return "railroad"
	}
}

func parseRailroad(source, title string, origin *srcpos.Origin) (*Model, error) {
	notation := notationOf(source)
	if notation == "" {
		return nil, perr.Of("railroad", perr.New("No railroad diagram keyword found.", core.ErrSyntax))
	}
	var g parsedGrammar
	var err error
	switch notation {
	case "ebnf":
		g, err = parseEbnf(source, origin)
	case "abnf":
		g, err = parseAbnf(source, origin)
	case "peg":
		g, err = parsePeg(source, origin)
	default:
		g, err = parseIr(source, origin)
	}
	if err != nil {
		return nil, err
	}
	m := &Model{
		Notation: notation,
		Title:    title,
		byName:   make(map[string]Rule),
	}
	if g.accDescr != "" {
		m.AccDescr = reLineLead.ReplaceAllString(g.accDescr, "\n")
	}
	if g.accTitle != "" {
		m.AccTitle = reLeadWS.ReplaceAllString(g.accTitle, "")
	}
	if g.title != "" {
		m.Title = g.title
	}
	for _, r := range g.rules {
		m.addRule(r)
	}
	return m, nil
}

// Diagram is the railroad diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypeRailroad,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		return parseRailroad(in.Source, in.Title, origin)
	},
	Render: renderRailroad,
}
