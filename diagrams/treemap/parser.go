package treemap

import (
	"strings"

	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/srcpos"
)

const (
	tAccDescr = iota
	tAccTitle
	tTitle
	tKeyword
	tClassDef
	tStyleSeparator
	tSeparator
	tComma
	tIndentation
	tWhitespace
	tComment
	tNewline
	tID
	tNumber
	tString
)

var treemapTokens = []*common.TokenType{
	common.TokAccDescr,
	common.TokAccTitle,
	common.TitleBefore(`\w`),
	{Name: "TREEMAP_KEYWORD", Pattern: jsstr.Regexp(`^(?:treemap-beta|treemap)`)},
	{Name: "CLASS_DEF", Pattern: jsstr.Regexp(`^classDef\s+([a-zA-Z_][a-zA-Z0-9_]+)(?:\s+([^;\r\n]*))?(?:;)?`)},
	{Name: "STYLE_SEPARATOR", Literal: ":::"},
	{Name: "SEPARATOR", Literal: ":"},
	{Name: "COMMA", Literal: ","},
	{Name: "INDENTATION", Pattern: jsstr.Regexp(`^[ \t]{1,}`)},
	{Name: "WS", Pattern: jsstr.Regexp(`^[ \t]+`), Hidden: true},
	{Name: "ML_COMMENT", Pattern: jsstr.Regexp(`^%%[^\n]*`), Hidden: true},
	{Name: "NL", Pattern: jsstr.Regexp(`^\r?\n`), Hidden: true},
	{Name: "ID2", Pattern: jsstr.Regexp(`^[a-zA-Z_][a-zA-Z0-9_]*`)},
	{Name: "NUMBER2", Pattern: jsstr.Regexp(`^[0-9_.,]+`)},
	{Name: "STRING2", Pattern: jsstr.Regexp(`^(?:"[^"]*"|'[^']*')`)},
}

var reClassDef = jsstr.Regexp(`classDef\s+([A-Z_a-z]\w+)(?:\s+([^\n\r;]*))?;?`)

type rowKind int

const (
	rowTreemap rowKind = iota
	rowClassDef
)

type astRow struct {
	kind          rowKind
	indent        int
	isLeaf        bool
	name          string
	value         float64
	classSelector string
	className     string
	styleText     string
}

type treemapAst struct {
	title    string
	accTitle string
	accDescr string
	rows     []astRow
}

func parseTreemap(src string, origin *srcpos.Origin) (treemapAst, error) {
	toks, err := common.Tokenize(src, treemapTokens, "treemap", origin)
	if err != nil {
		return treemapAst{}, err
	}
	r := common.NewReader(toks, treemapTokens, "treemap", origin)
	kinds := r.Kinds
	var ast treemapAst

	classSelector := func() string {
		if r.Accept(tStyleSeparator) {
			return r.Expect(tID)
		}
		return ""
	}

	r.Expect(tKeyword)
	for r.Kind() != -1 {
		kind := r.Kind()
		if kind == tAccDescr {
			ast.accDescr = common.AccDescrValue(r.Take())
			continue
		}
		if kind == tAccTitle {
			ast.accTitle = common.AccTitleValue(r.Take())
			continue
		}
		if kind == tTitle {
			ast.title = common.TitleValue(r.Take())
			continue
		}
		if kind != tIndentation && kind != tString && kind != tClassDef {
			r.Fail("a node, a class definition, or a title")
		}

		indent := 0
		if kind == tIndentation {
			indent = len(r.Take())
		}
		if r.Kind() == tClassDef {
			m := reClassDef.FindStringSubmatch(r.Take())
			ast.rows = append(ast.rows, astRow{
				kind:      rowClassDef,
				indent:    indent,
				className: m[1],
				styleText: m[2],
			})
			continue
		}

		raw := r.Expect(tString)
		name := raw[1 : len(raw)-1]
		after := r.I
		if kinds[r.I] == tIndentation {
			after = r.I + 1
		}
		row := astRow{
			kind:   rowTreemap,
			indent: indent,
			name:   name,
		}
		if kinds[after] == tSeparator || kinds[after] == tComma {
			r.I = after + 1
			r.Accept(tIndentation)
			numStr := strings.ReplaceAll(r.Expect(tNumber), ",", "")
			row.isLeaf = true
			row.value = jsstr.ParseFloat(numStr)
		}
		row.classSelector = classSelector()
		ast.rows = append(ast.rows, row)
	}
	return ast, nil
}
