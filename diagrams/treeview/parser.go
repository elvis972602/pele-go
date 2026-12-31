package treeview

import (
	"strings"

	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

const (
	tKeyword = iota
	tAccDescr
	tAccTitle
	tTitle
	tClassAnnotation
	tIconAnnotation
	tDescAnnotation
	tIndentation
	tQuotedName
	tWS
	tComment
	tNewline
	tBareName
)

func annotationAt(src string, at int) bool {
	if strings.HasPrefix(src[at:], "##") || strings.HasPrefix(src[at:], "icon(") {
		return true
	}
	if !strings.HasPrefix(src[at:], ":::") {
		return false
	}
	i := at + 3
	for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if i >= len(src) {
		return false
	}
	c := src[i]
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_'
}

func matchBareName(src string, at, _ int) int {
	if at >= len(src) {
		return -1
	}
	first := src[at]
	if first == ' ' || first == '\t' || first == '\n' || first == '\r' || first == '"' || first == '\'' {
		return -1
	}
	if strings.HasPrefix(src[at:], ":::") || strings.HasPrefix(src[at:], "icon(") || strings.HasPrefix(src[at:], "##") {
		return -1
	}
	n := len(src)
	i := at + 1
	for i < n {
		c := src[i]
		if c == '\n' || c == '\r' {
			break
		}
		if c == ' ' || c == '\t' {
			j := i + 1
			for j < n && (src[j] == ' ' || src[j] == '\t') {
				j++
			}
			if annotationAt(src, j) {
				break
			}
			i = j
		} else {
			i++
		}
	}
	return i
}

func matchTreeTitle(src string, at, _ int) int {
	n := len(src)
	p := at
	for p < n && (src[p] == ' ' || src[p] == '\t') {
		p++
	}
	if !strings.HasPrefix(src[p:], "title") {
		return -1
	}
	p += 5
	if p < n && (src[p] == ' ' || src[p] == '\t') {
		p++
		for p < n && src[p] != '\n' && src[p] != '\r' {
			if src[p] == '%' && p+1 < n && src[p+1] == '%' {
				break
			}
			p++
		}
		return p
	}
	if p < n && src[p] != '\n' && src[p] != '\r' && !strings.HasPrefix(src[p:], "%%") {
		return -1
	}
	return p
}

var tokBareName = &common.TokenType{
	Name:  "BARE_NAME",
	Match: matchBareName,
}

func makeTreeViewTokens() []*common.TokenType {
	kw := common.Keyword("treeView-beta")
	kw.Longer = []*common.TokenType{tokBareName}
	return []*common.TokenType{
		kw,
		common.NewAccDescrToken(""),
		common.TokAccTitle,
		{Name: "TITLE", First: "\t t", Match: matchTreeTitle},
		{Name: "CLASS_ANNOTATION", Pattern: jsstr.Regexp(`^[ \t]+:::[ \t]*[A-Za-z_][\w-]*`), First: "\t "},
		{Name: "ICON_ANNOTATION", Pattern: jsstr.Regexp(`^[ \t]+icon\([\w-]*(?::[\w-]+)?\)`), First: "\t "},
		{Name: "DESC_ANNOTATION", Pattern: jsstr.Regexp(`^[ \t]+##[^\n\r]*`), First: "\t "},
		{Name: "INDENTATION", Pattern: jsstr.Regexp(`^[ \t]+`), First: "\t "},
		{Name: "QUOTED_NAME", Pattern: jsstr.Regexp(`^(?:"[^"]*"|'[^']*')`), First: `"'`},
		{Name: "WS", Pattern: jsstr.Regexp(`^[ \t]+`), Hidden: true, First: "\t "},
		{Name: "ML_COMMENT", Pattern: jsstr.Regexp(`^%%[^\n]*`), Hidden: true, First: "%"},
		{Name: "NL", Pattern: jsstr.Regexp(`^\r?\n`), Hidden: true, First: "\r\n"},
		tokBareName,
	}
}

type treeNodeAst struct {
	indent          int
	hasIndent       bool
	name            string
	classAnnotation string
	iconAnnotation  string
	hasIcon         bool
	descAnnotation  string
}

type treeViewAst struct {
	title    string
	accTitle string
	accDescr string
	nodes    []treeNodeAst
}

func trimBlanksEnd(s string) string {
	end := len(s)
	for end > 0 && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[:end]
}

func parseTreeView(src string, origin *srcpos.Origin) (treeViewAst, error) {
	tokensDef := makeTreeViewTokens()
	toks, err := common.Tokenize(src, tokensDef, "treeView", origin)
	if err != nil {
		return treeViewAst{}, err
	}
	r := common.NewReader(toks, tokensDef, "treeView", origin)
	var ast treeViewAst
	r.Expect(tKeyword)
	for {
		switch r.Kind() {
		case tAccDescr:
			ast.accDescr = common.AccDescrValue(r.Take())
		case tAccTitle:
			ast.accTitle = common.AccTitleValue(r.Take())
		case tTitle:
			ast.title = common.TitleValue(r.Take())
		default:
			goto nodesLoop
		}
	}
nodesLoop:
	for r.Kind() != -1 {
		var node treeNodeAst
		if r.Kind() == tIndentation {
			node.indent = len(r.Take())
			node.hasIndent = true
		}
		if r.Kind() == tQuotedName {
			txt := r.Take()
			node.name = txt[1 : len(txt)-1]
		} else if r.Kind() == tBareName {
			node.name = trimBlanksEnd(r.Take())
		} else {
			r.Fail("a name")
		}
		for {
			switch r.Kind() {
			case tClassAnnotation:
				t := jsstr.Trim(r.Take())
				node.classAnnotation = jsstr.Trim(t[3:])
			case tIconAnnotation:
				t := jsstr.Trim(r.Take())
				node.iconAnnotation = t[5 : len(t)-1]
				node.hasIcon = true
			case tDescAnnotation:
				t := jsstr.Trim(r.Take())
				node.descAnnotation = jsstr.Trim(t[2:])
			default:
				goto doneNode
			}
		}
	doneNode:
		ast.nodes = append(ast.nodes, node)
	}
	return ast, nil
}
